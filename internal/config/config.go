package config

import (
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// DeploymentMode menentukan cara platform dipasang (spec §2.14).
type DeploymentMode string

const (
	DeploymentCloud  DeploymentMode = "cloud"
	DeploymentOnPrem DeploymentMode = "on_prem"
)

func (m DeploymentMode) Valid() bool {
	return m == DeploymentCloud || m == DeploymentOnPrem
}

type Config struct {
	App          AppConfig
	Database     DatabaseConfig
	Auth         AuthConfig
	CORS         CORSConfig
	Subscription SubscriptionConfig
	Webhook      WebhookConfig
	RateLimit    RateLimitConfig
	Mail         MailConfig
}

// WebhookConfig mengatur enkripsi secret & worker pengiriman webhook.
type WebhookConfig struct {
	// SecretKey — kunci AES-256 (base64, 32 byte) untuk mengenkripsi secret webhook.
	SecretKey string
	// AllowInsecureURL — izinkan URL http (hanya dev/test; production wajib https).
	AllowInsecureURL bool
	PollInterval     time.Duration
	BatchSize        int
	Timeout          time.Duration
}

// devWebhookSecretKey dipakai di luar production bila WEBHOOK_SECRET_KEY kosong.
// JANGAN dipakai di production (Validate menolaknya).
const devWebhookSecretKey = "ZGV2LW9ubHktd2ViaG9vay1zZWNyZXQta2V5LTMyYiE="

// devMailSecretKey dipakai di luar production bila MAIL_SECRET_KEY kosong.
const devMailSecretKey = "ZGV2LW9ubHktbWFpbC1zZWNyZXQta2V5LTMyYnl0ZSE="

type AppConfig struct {
	// AuditRetention — masa simpan jejak audit; 0 = selamanya.
	AuditRetention time.Duration
	// EventRetention — masa simpan event dan riwayat webhook; UsageRecordRetention — masa simpan catatan
	// laporan pemakaian beserta idempotency_key-nya. 0 = selamanya.
	EventRetention       time.Duration
	UsageRecordRetention time.Duration
	Env                  string
	Port                 string
	LogFormat            string
	LocalesDir           string
	DeploymentMode       DeploymentMode
	IssuerURL            string
	ShutdownTimeout      time.Duration
	// AllowPrivateHTTPAppURLs — izinkan launch_url / redirect_uris solution memakai http ke IP
	// privat (mis. 192.168.x.x) untuk pengembangan via LAN. Production wajib false (https).
	AllowPrivateHTTPAppURLs bool
	// TrustedProxies — IP / CIDR reverse proxy yang header X-Forwarded-For-nya dipercaya.
	// Kosong = tidak ada: IP klien diambil dari koneksi langsung.
	TrustedProxies []string
}

type DatabaseConfig struct {
	Host            string
	Port            string
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// DSN mengembalikan URL koneksi PostgreSQL (dipakai pgx untuk app, worker, dan migrate).
func (d DatabaseConfig) DSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(d.User, d.Password),
		Host:     d.Host + ":" + d.Port,
		Path:     "/" + d.Name,
		RawQuery: "sslmode=" + d.SSLMode,
	}
	return u.String()
}

type AuthConfig struct {
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	// KeyStoreDir — direktori private key JWT untuk FileKeyStore.
	KeyStoreDir string
	// ConsoleSolutionCode — code solution console platform (identity provider SSO).
	ConsoleSolutionCode string
	// LockoutMaxAttempts & LockoutDuration — kunci pemeriksaan password per akun.
	LockoutMaxAttempts int
	// InvitationTTL — umur undangan dan tautan aktivasi.
	InvitationTTL time.Duration
	// PhoneCallingCode — kode negara untuk nomor tanpa kode negara (mis. 62).
	PhoneCallingCode string
	// PasswordMinLength & PasswordHistory — berlaku untuk password baru di semua solution.
	PasswordMinLength, PasswordHistory int
	// RegistrationEnabled — izinkan pendaftaran mandiri; lihat Config.RegistrationOpen.
	RegistrationEnabled bool
	// ResetTokenTTL — token lewat email; ResetLinkTTL — link yang diserahkan admin company.
	ResetTokenTTL, ResetLinkTTL time.Duration
	// ConsoleURL — alamat console; tujuan link di email.
	ConsoleURL      string
	LockoutDuration time.Duration
}

// MailConfig mengatur pengiriman email. Enabled=false untuk instalasi tanpa SMTP (mis. on-prem).
type MailConfig struct {
	Enabled bool
	// SMTPHost kosong di luar production → email hanya ditulis ke log.
	SMTPHost, SMTPPort, SMTPUsername, SMTPPassword string
	SMTPTLS                                        string // starttls | tls | none
	From                                           string
	// SecretKey — kunci AES-256 (base64, 32 byte) untuk isi antrean email.
	SecretKey string
	Timeout   time.Duration
}

// RateLimitConfig — batas per jendela; 0 = tidak dibatasi.
type RateLimitConfig struct {
	Window time.Duration
	// LoginPerIdentifier — percobaan login per email / identifier.
	LoginPerIdentifier int
	// LoginPerIP — login. Cukup longgar untuk satu kantor di balik NAT atau backend solution
	// yang meneruskan login.
	LoginPerIP int
	// TokenPerIP — refresh, token-exchange, dan /oauth/token.
	TokenPerIP int
	// IntrospectPerIP — /oauth/introspect.
	IntrospectPerIP int
	// RecoveryPerIP — lupa/reset password & verifikasi email. RecoveryPerIdentifier — email per
	// identifier per jam.
	RecoveryPerIP, RecoveryPerIdentifier int
}

// SubscriptionConfig — batas akses langganan past_due, dihitung sejak akhir periode.
type SubscriptionConfig struct {
	// Grace — akses tetap penuh. ReadOnly — sesudahnya baca saja sampai batas ini, lalu tanpa akses.
	Grace, ReadOnly time.Duration
}

type CORSConfig struct {
	AllowOrigins []string
}

// Load membaca konfigurasi dari environment (dan file .env bila ada).
func Load() (*Config, error) {
	_ = godotenv.Load(".env")

	cfg := &Config{
		App: AppConfig{
			Env:                     getEnv("APP_ENV", "development"),
			Port:                    getEnv("APP_PORT", "8080"),
			LogFormat:               getEnv("LOG_FORMAT", ""),
			LocalesDir:              getEnv("LOCALES_DIR", "locales"),
			DeploymentMode:          DeploymentMode(getEnv("DEPLOYMENT_MODE", string(DeploymentCloud))),
			IssuerURL:               getEnv("ISSUER_URL", "http://localhost:8080"),
			TrustedProxies:          splitCSV(getEnv("TRUSTED_PROXIES", "")),
			AllowPrivateHTTPAppURLs: getEnv("ALLOW_PRIVATE_HTTP_APP_URLS", "false") == "true",
		},
		Database: DatabaseConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "platform"),
			Password: getEnv("DB_PASS", "secret"),
			Name:     getEnv("DB_NAME", "platform"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
		Auth: AuthConfig{
			KeyStoreDir:         getEnv("KEYSTORE_DIR", "data/keys"),
			PhoneCallingCode:    getEnv("DEFAULT_PHONE_CALLING_CODE", "62"),
			RegistrationEnabled: getEnv("REGISTRATION_ENABLED", "false") == "true",
			ConsoleURL:          getEnv("CONSOLE_URL", "http://localhost:3000"),
			ConsoleSolutionCode: getEnv("CONSOLE_SOLUTION_CODE", "platform-console"),
		},
		CORS: CORSConfig{
			AllowOrigins: corsOrigins(),
		},
	}
	cfg.Webhook.SecretKey = getEnv("WEBHOOK_SECRET_KEY", "")
	if cfg.Webhook.SecretKey == "" && cfg.App.Env != "production" {
		cfg.Webhook.SecretKey = devWebhookSecretKey
	}
	cfg.Webhook.AllowInsecureURL = cfg.App.Env != "production"

	var err error
	if cfg.App.ShutdownTimeout, err = parseDuration("APP_SHUTDOWN_TIMEOUT", "15s"); err != nil {
		return nil, err
	}
	if cfg.Database.MaxOpenConns, err = parseInt("DB_MAX_OPEN_CONNS", 25); err != nil {
		return nil, err
	}
	if cfg.Database.MaxIdleConns, err = parseInt("DB_MAX_IDLE_CONNS", 5); err != nil {
		return nil, err
	}
	if cfg.Database.ConnMaxLifetime, err = parseDuration("DB_CONN_MAX_LIFETIME", "5m"); err != nil {
		return nil, err
	}
	if cfg.Auth.AccessTokenTTL, err = parseDuration("ACCESS_TOKEN_TTL", "15m"); err != nil {
		return nil, err
	}
	if cfg.Auth.RefreshTokenTTL, err = parseDuration("REFRESH_TOKEN_TTL", "720h"); err != nil {
		return nil, err
	}

	if cfg.Auth.LockoutMaxAttempts, err = parseInt("LOCKOUT_MAX_ATTEMPTS", 5); err != nil {
		return nil, err
	}
	if cfg.Auth.LockoutDuration, err = parseDuration("LOCKOUT_DURATION", "15m"); err != nil {
		return nil, err
	}
	if cfg.RateLimit.Window, err = parseDuration("RATE_LIMIT_WINDOW", "1m"); err != nil {
		return nil, err
	}
	if cfg.RateLimit.LoginPerIdentifier, err = parseInt("RATE_LIMIT_LOGIN_PER_IDENTIFIER", 10); err != nil {
		return nil, err
	}
	if cfg.RateLimit.LoginPerIP, err = parseInt("RATE_LIMIT_LOGIN_PER_IP", 60); err != nil {
		return nil, err
	}
	if cfg.RateLimit.TokenPerIP, err = parseInt("RATE_LIMIT_TOKEN_PER_IP", 600); err != nil {
		return nil, err
	}

	if cfg.RateLimit.IntrospectPerIP, err = parseInt("RATE_LIMIT_INTROSPECT_PER_IP", 6000); err != nil {
		return nil, err
	}
	if cfg.RateLimit.RecoveryPerIP, err = parseInt("RATE_LIMIT_RECOVERY_PER_IP", 60); err != nil {
		return nil, err
	}
	if cfg.RateLimit.RecoveryPerIdentifier, err = parseInt("RATE_LIMIT_RECOVERY_PER_IDENTIFIER", 5); err != nil {
		return nil, err
	}
	if cfg.Auth.PasswordMinLength, err = parseInt("PASSWORD_MIN_LENGTH", 12); err != nil {
		return nil, err
	}
	if cfg.Auth.PasswordHistory, err = parseInt("PASSWORD_HISTORY_COUNT", 5); err != nil {
		return nil, err
	}
	if cfg.Auth.ResetTokenTTL, err = parseDuration("RESET_TOKEN_TTL", "30m"); err != nil {
		return nil, err
	}
	if cfg.Auth.InvitationTTL, err = parseDuration("INVITATION_TTL", "168h"); err != nil {
		return nil, err
	}
	if cfg.Subscription.Grace, err = parseDuration("SUBSCRIPTION_GRACE", "168h"); err != nil {
		return nil, err
	}
	if cfg.Subscription.ReadOnly, err = parseDuration("SUBSCRIPTION_READ_ONLY", "720h"); err != nil {
		return nil, err
	}
	if cfg.App.AuditRetention, err = parseDuration("AUDIT_RETENTION", "8760h"); err != nil {
		return nil, err
	}
	if cfg.App.EventRetention, err = parseDuration("EVENT_RETENTION", "2160h"); err != nil {
		return nil, err
	}
	if cfg.App.UsageRecordRetention, err = parseDuration("USAGE_RECORD_RETENTION", "9600h"); err != nil {
		return nil, err
	}
	if cfg.Auth.ResetLinkTTL, err = parseDuration("RESET_LINK_TTL", "24h"); err != nil {
		return nil, err
	}
	cfg.Mail = MailConfig{
		Enabled:  getEnv("MAIL_ENABLED", "true") == "true",
		SMTPHost: getEnv("SMTP_HOST", ""), SMTPPort: getEnv("SMTP_PORT", "587"),
		SMTPUsername: getEnv("SMTP_USERNAME", ""), SMTPPassword: getEnv("SMTP_PASSWORD", ""),
		SMTPTLS: getEnv("SMTP_TLS", "starttls"), From: getEnv("MAIL_FROM", "Platform <no-reply@localhost.localdomain>"),
		SecretKey: getEnv("MAIL_SECRET_KEY", ""),
	}
	if cfg.Mail.SecretKey == "" && cfg.App.Env != "production" {
		cfg.Mail.SecretKey = devMailSecretKey
	}
	if cfg.Mail.Timeout, err = parseDuration("SMTP_TIMEOUT", "20s"); err != nil {
		return nil, err
	}

	if cfg.Webhook.PollInterval, err = parseDuration("WEBHOOK_POLL_INTERVAL", "2s"); err != nil {
		return nil, err
	}
	if cfg.Webhook.Timeout, err = parseDuration("WEBHOOK_TIMEOUT", "10s"); err != nil {
		return nil, err
	}
	if cfg.Webhook.BatchSize, err = parseInt("WEBHOOK_BATCH_SIZE", 50); err != nil {
		return nil, err
	}

	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// RegistrationOpen — pendaftaran mandiri diaktifkan, email menyala, dan bukan on-prem (di sana akun
// hanya dibuat admin pelanggan).
func (c *Config) RegistrationOpen() bool {
	return c.Auth.RegistrationEnabled && c.Mail.Enabled && c.App.DeploymentMode == DeploymentCloud
}

func (c *Config) Validate() error {
	if !c.App.DeploymentMode.Valid() {
		return fmt.Errorf("config: DEPLOYMENT_MODE harus %q atau %q, didapat %q",
			DeploymentCloud, DeploymentOnPrem, c.App.DeploymentMode)
	}
	if c.App.IssuerURL == "" {
		return fmt.Errorf("config: ISSUER_URL wajib diisi")
	}
	for _, p := range c.App.TrustedProxies {
		if _, err := netip.ParsePrefix(p); err == nil {
			continue
		}
		if _, err := netip.ParseAddr(p); err != nil {
			return fmt.Errorf("config: TRUSTED_PROXIES tidak valid: %q", p)
		}
	}
	if c.Auth.LockoutMaxAttempts < 1 || c.Auth.LockoutDuration <= 0 {
		return fmt.Errorf("config: LOCKOUT_MAX_ATTEMPTS dan LOCKOUT_DURATION harus lebih dari 0")
	}
	if c.Auth.PasswordMinLength < 8 || c.Auth.PasswordMinLength > 64 || c.Auth.PasswordHistory < 0 {
		return fmt.Errorf("config: PASSWORD_MIN_LENGTH harus 8-64 dan PASSWORD_HISTORY_COUNT tidak boleh negatif")
	}
	if n, err := strconv.Atoi(c.Auth.PhoneCallingCode); err != nil || n < 1 || n > 999 || c.Auth.PhoneCallingCode[0] == '0' || c.Auth.PhoneCallingCode[0] == '+' {
		return fmt.Errorf("config: DEFAULT_PHONE_CALLING_CODE harus kode negara tanpa tanda +, mis. 62")
	}
	if c.Auth.ResetTokenTTL < time.Minute || c.Auth.ResetLinkTTL < time.Minute || c.Auth.InvitationTTL < time.Minute {
		return fmt.Errorf("config: RESET_TOKEN_TTL, RESET_LINK_TTL, dan INVITATION_TTL minimal 1m")
	}
	if c.Subscription.Grace < 0 || c.Subscription.ReadOnly < c.Subscription.Grace {
		return fmt.Errorf("config: SUBSCRIPTION_GRACE tidak boleh negatif dan SUBSCRIPTION_READ_ONLY minimal sama dengannya")
	}
	if c.App.AuditRetention != 0 && c.App.AuditRetention < 720*time.Hour {
		return fmt.Errorf("config: AUDIT_RETENTION minimal 720h, atau 0 untuk menyimpan selamanya")
	}
	for name, v := range map[string]time.Duration{"EVENT_RETENTION": c.App.EventRetention, "USAGE_RECORD_RETENTION": c.App.UsageRecordRetention} {
		if v != 0 && v < 720*time.Hour {
			return fmt.Errorf("config: %s minimal 720h, atau 0 untuk menyimpan selamanya", name)
		}
	}
	if c.Auth.RegistrationEnabled && !c.Mail.Enabled {
		return fmt.Errorf("config: REGISTRATION_ENABLED membutuhkan MAIL_ENABLED=true")
	}
	if err := c.validateMail(); err != nil {
		return err
	}
	if c.RateLimit.Window < time.Second {
		return fmt.Errorf("config: RATE_LIMIT_WINDOW minimal 1s")
	}
	if c.App.Env == "production" && (c.Webhook.SecretKey == "" || c.Webhook.SecretKey == devWebhookSecretKey) {
		return fmt.Errorf("config: WEBHOOK_SECRET_KEY wajib diisi di production")
	}
	return nil
}

func (c *Config) validateMail() error {
	switch c.Mail.SMTPTLS {
	case "starttls", "tls", "none":
	default:
		return fmt.Errorf("config: SMTP_TLS harus starttls, tls, atau none")
	}
	u, err := url.Parse(c.Auth.ConsoleURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Fragment != "" || u.RawQuery != "" {
		return fmt.Errorf("config: CONSOLE_URL tidak valid: %q", c.Auth.ConsoleURL)
	}
	if c.App.Env != "production" {
		return nil
	}
	// Link reset & aktivasi membawa token, jadi console wajib https.
	if c.App.DeploymentMode == DeploymentCloud && u.Scheme != "https" {
		return fmt.Errorf("config: CONSOLE_URL wajib https di production")
	}
	if !c.Mail.Enabled {
		return nil
	}
	if c.Mail.SMTPHost == "" || os.Getenv("MAIL_FROM") == "" {
		return fmt.Errorf("config: SMTP_HOST dan MAIL_FROM wajib diisi di production (atau MAIL_ENABLED=false)")
	}
	if c.Mail.SecretKey == "" || c.Mail.SecretKey == devMailSecretKey {
		return fmt.Errorf("config: MAIL_SECRET_KEY wajib diisi di production (atau MAIL_ENABLED=false)")
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func parseDuration(key, fallback string) (time.Duration, error) {
	raw := getEnv(key, fallback)
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("config: %s tidak valid (%q): %w", key, raw, err)
	}
	return d, nil
}

func parseInt(key string, fallback int) (int, error) {
	raw := getEnv(key, strconv.Itoa(fallback))
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("config: %s tidak valid (%q): %w", key, raw, err)
	}
	return n, nil
}

// corsOrigins — tidak diset → "*"; diset kosong → tanpa origin statis (hanya origin solution
// dari console, lihat middleware.CORS).
func corsOrigins() []string {
	v, ok := os.LookupEnv("CORS_ALLOW_ORIGINS")
	if !ok {
		return []string{"*"}
	}
	return splitCSV(v)
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
