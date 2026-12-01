package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/config"
)

func TestLoad_Defaults(t *testing.T) {
	t.Chdir(t.TempDir()) // tanpa .env
	t.Setenv("DB_PASS", "p@ss word")
	t.Setenv("DB_PORT", "5432")

	cfg, err := config.Load()

	require.NoError(t, err)
	assert.Equal(t, config.DeploymentCloud, cfg.App.DeploymentMode)
	assert.Equal(t, "8080", cfg.App.Port)
	assert.Equal(t, []string{"*"}, cfg.CORS.AllowOrigins)
	assert.Equal(t, "postgres://platform:p%40ss%20word@localhost:5432/platform?sslmode=disable", cfg.Database.DSN())
}

func TestLoad_OnPrem(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DEPLOYMENT_MODE", "on_prem")
	t.Setenv("CORS_ALLOW_ORIGINS", "https://a.example, https://b.example")

	cfg, err := config.Load()

	require.NoError(t, err)
	assert.Equal(t, config.DeploymentOnPrem, cfg.App.DeploymentMode)
	assert.Equal(t, []string{"https://a.example", "https://b.example"}, cfg.CORS.AllowOrigins)
}

func TestLoad_CORSEmptyMeansSolutionOriginsOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("CORS_ALLOW_ORIGINS", "")

	cfg, err := config.Load()

	require.NoError(t, err)
	assert.Empty(t, cfg.CORS.AllowOrigins)
}

func TestLoad_InvalidDeploymentMode(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("DEPLOYMENT_MODE", "hybrid")

	_, err := config.Load()

	assert.ErrorContains(t, err, "DEPLOYMENT_MODE")
}

func TestLoad_InvalidDuration(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("ACCESS_TOKEN_TTL", "15 minutes")

	_, err := config.Load()

	assert.ErrorContains(t, err, "ACCESS_TOKEN_TTL")
}

func TestLoad_WebhookSecretKey(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.NotEmpty(t, cfg.Webhook.SecretKey, "dev memakai kunci bawaan")
	assert.True(t, cfg.Webhook.AllowInsecureURL)

	t.Setenv("APP_ENV", "production")
	t.Setenv("MAIL_ENABLED", "false")
	t.Setenv("CONSOLE_URL", "https://console.example.com")
	_, err = config.Load()
	assert.ErrorContains(t, err, "WEBHOOK_SECRET_KEY")

	t.Setenv("WEBHOOK_SECRET_KEY", "cHJvZC1rZXktcHJvZC1rZXktcHJvZC1rZXktMzJiISE=")
	cfg, err = config.Load()
	require.NoError(t, err)
	assert.False(t, cfg.Webhook.AllowInsecureURL, "production wajib https")
}

func TestLoad_AuthProtection(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Empty(t, cfg.App.TrustedProxies, "default tidak mempercayai proxy mana pun")
	assert.Equal(t, 5, cfg.Auth.LockoutMaxAttempts)
	assert.Equal(t, 10, cfg.RateLimit.LoginPerIdentifier)

	t.Setenv("TRUSTED_PROXIES", "10.0.0.1, 172.16.0.0/12")
	cfg, err = config.Load()
	require.NoError(t, err)
	assert.Equal(t, []string{"10.0.0.1", "172.16.0.0/12"}, cfg.App.TrustedProxies)

	for key, bad := range map[string]string{"TRUSTED_PROXIES": "bukan-ip", "LOCKOUT_MAX_ATTEMPTS": "0", "RATE_LIMIT_WINDOW": "10ms"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, bad)
			_, err := config.Load()
			assert.Error(t, err)
		})
	}
}

func TestLoad_Mail(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("APP_ENV", "production")
	t.Setenv("WEBHOOK_SECRET_KEY", "dGVzdC1vbmx5LXdlYmhvb2stc2VjcmV0LWtleS0zMmI=")
	ok := map[string]string{
		"CONSOLE_URL": "https://console.example.com", "SMTP_HOST": "smtp.example.com", "MAIL_FROM": "Platform <a@example.com>",
		"MAIL_SECRET_KEY": "dGVzdC1vbmx5LXdlYmhvb2stc2VjcmV0LWtleS0zMmI=",
	}
	set := func(t *testing.T) {
		for k, v := range ok {
			t.Setenv(k, v)
		}
	}
	set(t)
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.True(t, cfg.Mail.Enabled)

	for name, kv := range map[string][2]string{
		"tanpa smtp": {"SMTP_HOST", ""}, "tanpa from": {"MAIL_FROM", ""}, "tanpa kunci": {"MAIL_SECRET_KEY", ""},
		"console http": {"CONSOLE_URL", "http://console.example.com"}, "console fragment": {"CONSOLE_URL", "https://c.example.com/#x"},
		"tls salah": {"SMTP_TLS", "ssl"}, "password pendek": {"PASSWORD_MIN_LENGTH", "4"}, "ttl": {"RESET_TOKEN_TTL", "1s"},
	} {
		t.Run(name, func(t *testing.T) {
			set(t)
			t.Setenv(kv[0], kv[1])
			_, err := config.Load()
			assert.Error(t, err)
		})
	}
	t.Run("email dimatikan", func(t *testing.T) {
		for _, k := range []string{"SMTP_HOST", "MAIL_FROM", "MAIL_SECRET_KEY"} {
			t.Setenv(k, "")
		}
		t.Setenv("MAIL_ENABLED", "false")
		_, err := config.Load()
		assert.NoError(t, err)
	})
}

func TestLoad_Registration(t *testing.T) {
	open := func(env map[string]string) (bool, error) {
		t.Setenv("REGISTRATION_ENABLED", "false")
		t.Setenv("MAIL_ENABLED", "true")
		t.Setenv("DEPLOYMENT_MODE", "cloud")
		for k, v := range env {
			t.Setenv(k, v)
		}
		cfg, err := config.Load()
		if err != nil {
			return false, err
		}
		return cfg.RegistrationOpen(), nil
	}
	for _, tc := range []struct {
		env  map[string]string
		want bool
	}{
		{nil, false},
		{map[string]string{"REGISTRATION_ENABLED": "true"}, true},
		{map[string]string{"REGISTRATION_ENABLED": "true", "DEPLOYMENT_MODE": "on_prem"}, false},
	} {
		got, err := open(tc.env)
		require.NoError(t, err)
		assert.Equal(t, tc.want, got, tc.env)
	}
	_, err := open(map[string]string{"REGISTRATION_ENABLED": "true", "MAIL_ENABLED": "false"})
	assert.Error(t, err)
}

func TestLoad_Subscription(t *testing.T) {
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, 168*time.Hour, cfg.Subscription.Grace)
	assert.Equal(t, 720*time.Hour, cfg.Subscription.ReadOnly)

	for _, tc := range []struct {
		grace, readOnly string
		ok              bool
	}{{"0s", "0s", true}, {"24h", "24h", true}, {"24h", "23h", false}, {"-1h", "24h", false}, {"x", "24h", false}, {"24h", "x", false}} {
		t.Setenv("SUBSCRIPTION_GRACE", tc.grace)
		t.Setenv("SUBSCRIPTION_READ_ONLY", tc.readOnly)
		_, err := config.Load()
		assert.Equal(t, tc.ok, err == nil, tc)
	}
}

func TestLoad_Retention(t *testing.T) {
	cfg, err := config.Load()
	require.NoError(t, err)
	assert.Equal(t, 90*24*time.Hour, cfg.App.EventRetention)
	assert.Equal(t, 400*24*time.Hour, cfg.App.UsageRecordRetention)

	for _, name := range []string{"EVENT_RETENTION", "USAGE_RECORD_RETENTION"} {
		t.Run(name, func(t *testing.T) {
			for v, ok := range map[string]bool{"0s": true, "720h": true, "719h": false, "-1h": false, "x": false} {
				t.Setenv(name, v)
				_, err := config.Load()
				assert.Equal(t, ok, err == nil, v)
			}
		})
	}
}
