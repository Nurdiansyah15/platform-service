package api_test

import (
	"context"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/app/port"
	"platform-service/internal/bootstrap"
	"platform-service/internal/config"
	"platform-service/internal/testhelper"
)

const (
	registerPath = "/api/v1/auth/register"
	completePath = "/api/v1/auth/register/complete"
)

var registerTokenPattern = regexp.MustCompile(`https://console\.test/register/complete#token=([A-Za-z0-9_-]{43})`)

var registrationSrv = sync.OnceValue(func() *testhelper.TestServer {
	return testSrv.MustDerive(testhelper.WithRegistration())
})

// runMailOn memproses antrean dengan konfigurasi server tertentu.
func runMailOn(t *testing.T, srv *testhelper.TestServer, email string) []port.MailMessage {
	t.Helper()
	m := &captureMailer{sent: map[string][]port.MailMessage{}}
	d, err := bootstrap.NewMailDispatcher(srv.Config, srv.DB, slog.New(slog.NewTextHandler(io.Discard, nil)), m)
	require.NoError(t, err)
	_, err = d.RunOnce(context.Background())
	require.NoError(t, err)
	return m.sent[email]
}

func mustRegisterToken(t *testing.T, email string) string {
	t.Helper()
	srv := registrationSrv()
	require.Equal(t, 202, srv.POST(registerPath, map[string]any{"email": email}).Code)
	msgs := runMailOn(t, srv, email)
	require.Len(t, msgs, 1)
	m := registerTokenPattern.FindStringSubmatch(msgs[0].Text)
	require.NotNil(t, m, msgs[0].Text)
	return m[1]
}

func complete(token, password string) int {
	return registrationSrv().POST(completePath, map[string]any{"token": token, "name": "Pendaftar", "password": password}).Code
}

func usersWithEmail(t *testing.T, email string) (n int) {
	t.Helper()
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM users WHERE email = $1`, email).Scan(&n))
	return n
}

// ── Register ─────────────────────────────────────────────────────────────────

func TestRegister_Disabled(t *testing.T) {
	email := testhelper.UniqueEmail("reg")
	token := mustRegisterToken(t, email)
	for name, srv := range map[string]*testhelper.TestServer{
		"default":    testSrv,
		"on-prem":    testSrv.MustDerive(testhelper.WithRegistration(), testhelper.WithDeploymentMode(config.DeploymentOnPrem)),
		"email mati": testSrv.MustDerive(testhelper.WithRegistration(), testhelper.WithMailDisabled()),
	} {
		assert.Equal(t, 403, srv.POST(registerPath, map[string]any{"email": email}).Code, name)
		assert.Equal(t, 403, srv.POST(completePath, map[string]any{"token": token, "name": "X", "password": newTestPassword}).Code, name)
		assert.Contains(t, srv.GET("/api/v1/auth/password/policy").Body.String(), `"registration_open":false`, name)
	}
	assert.Contains(t, registrationSrv().GET("/api/v1/auth/password/policy").Body.String(), `"registration_open":true`)

	// Permintaan yang masih antre saat pendaftaran dimatikan tidak diproses.
	queued := testhelper.UniqueEmail("reg")
	require.Equal(t, 202, registrationSrv().POST(registerPath, map[string]any{"email": queued}).Code)
	assert.Empty(t, runMailOn(t, testSrv, queued))
}

func TestRegister_InvalidPayload(t *testing.T) {
	for _, body := range []map[string]any{{}, {"email": ""}, {"email": "bukan-email"}} {
		assert.Equal(t, 422, registrationSrv().POST(registerPath, body).Code)
	}
}

func TestRegister_SameResponseForKnownAndUnknownEmail(t *testing.T) {
	srv := registrationSrv()
	known := newLoginUser(t)
	suspended := newLoginUser(t)
	testhelper.SetUserStatus(t, testSrv.DB, suspended.id, "suspended")
	fresh := testhelper.UniqueEmail("reg")

	count := func() (n int) {
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM email_outbox`).Scan(&n))
		return n
	}
	var bodies []string
	for _, email := range []string{known.email, suspended.email, fresh} {
		before := count()
		w := srv.POST(registerPath, map[string]any{"email": email})
		require.Equal(t, 202, w.Code)
		assert.Equal(t, before+1, count())
		bodies = append(bodies, w.Body.String())
	}
	assert.JSONEq(t, bodies[0], bodies[1])
	assert.JSONEq(t, bodies[0], bodies[2])

	m := &captureMailer{sent: map[string][]port.MailMessage{}}
	d, err := bootstrap.NewMailDispatcher(srv.Config, srv.DB, slog.New(slog.NewTextHandler(io.Discard, nil)), m)
	require.NoError(t, err)
	_, err = d.RunOnce(context.Background())
	require.NoError(t, err)
	require.Len(t, m.sent[known.email], 1, "pemilik akun diberi tahu")
	assert.NotContains(t, m.sent[known.email][0].Text, "token=")
	assert.Contains(t, m.sent[known.email][0].Text, "https://console.test/login")
	assert.Empty(t, m.sent[suspended.email])
	require.Len(t, m.sent[fresh], 1)
	assert.Regexp(t, registerTokenPattern, m.sent[fresh][0].Text)
	assert.True(t, strings.HasPrefix(m.sent[fresh][0].Text, "Hello,\n"))
	assert.Zero(t, usersWithEmail(t, fresh), "akun belum dibuat")
}

func TestRegister_RateLimited(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithRegistration(),
		testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, RecoveryPerIdentifier: 2, RecoveryPerIP: 3}))
	email := testhelper.UniqueEmail("reg")
	post := func(e string) int { return srv.POST(registerPath, map[string]any{"email": e}).Code }
	assert.Equal(t, 202, post(email))
	assert.Equal(t, 202, post(" "+strings.ToUpper(email)))
	assert.Equal(t, 429, post(email))
	for _, path := range []string{registerPath, completePath} {
		ip := uniqueIP()
		for range 3 {
			assert.NotEqual(t, 429, srv.POSTFrom(ip+":1", path, map[string]any{}).Code)
		}
		assert.Equal(t, 429, srv.POSTFrom(ip+":1", path, map[string]any{}).Code, path)
	}
}

// ── Complete ─────────────────────────────────────────────────────────────────

func TestRegisterComplete_Success(t *testing.T) {
	srv := registrationSrv()
	s := mustCreateSSOSolution(t)
	email := testhelper.UniqueEmail("reg")
	require.Equal(t, 202, srv.POST(registerPath, map[string]any{"email": strings.ToUpper(email), "solution": s.Code},
		map[string]string{"Accept-Language": "id"}).Code)
	msg := runMailOn(t, srv, email)[0]
	assert.Contains(t, msg.Subject, "Solution "+s.Code)
	token := registerTokenPattern.FindStringSubmatch(msg.Text)[1]

	var stored int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM email_registrations WHERE token_hash = $1`, token).Scan(&stored))
	assert.Zero(t, stored, "token mentah tidak disimpan")

	w := srv.POST(completePath, map[string]any{"token": token, "name": " Sari ", "password": newTestPassword})
	require.Equal(t, 201, w.Code, w.Body.String())
	var got struct {
		UserID    string  `json:"user_id"`
		Email     string  `json:"email"`
		ReturnURL *string `json:"return_url"`
	}
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, email, got.Email)
	require.NotNil(t, got.ReturnURL)
	assert.Equal(t, s.LaunchURL, *got.ReturnURL)
	assert.True(t, emailVerified(t, got.UserID))

	a := oneAudit(t, "user.created", got.UserID)
	assert.Equal(t, "registration", a.Metadata["method"])

	var admin bool
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT is_platform_admin FROM users WHERE id = $1 AND name = 'Sari'`, got.UserID).Scan(&admin))
	assert.False(t, admin)

	var history int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM user_password_history WHERE user_id = $1`, got.UserID).Scan(&history))
	assert.Equal(t, 1, history)

	// Alur lengkap: masuk, buat company, password tercatat di riwayat.
	tok := mustLoginWith(t, email, newTestPassword)
	assert.Nil(t, tok.CompanyID)
	mustCreateCompany(t, testhelper.BearerHeader(tok.AccessToken))
	w = testSrv.PATCH("/api/v1/users/me", map[string]any{"current_password": newTestPassword, "password": newTestPassword},
		testhelper.BearerHeader(tok.AccessToken))
	assert.Equal(t, 422, w.Code, "password yang sama tidak boleh dipakai ulang")
}

func mustLoginWith(t *testing.T, email, password string) tokenPair {
	t.Helper()
	w := testSrv.POST("/api/v1/auth/login", map[string]any{"identifier": email, "password": password, "solution": testConsoleSolution})
	require.Equal(t, 200, w.Code, w.Body.String())
	return decodeTokens(w.Body.Bytes())
}

func TestRegisterComplete_Invalid(t *testing.T) {
	email := testhelper.UniqueEmail("reg")
	token := mustRegisterToken(t, email)
	srv := registrationSrv()
	assert.Equal(t, 422, srv.POST(completePath, map[string]any{"token": token}).Code)
	assert.Equal(t, 422, srv.POST(completePath, map[string]any{"token": token, "name": "  ", "password": newTestPassword}).Code)
	assert.Equal(t, 422, complete(token, "pendek"))
	assert.Equal(t, 400, complete("tidak-ada", newTestPassword))
	assert.Equal(t, 400, reset(token, newTestPassword), "bukan token reset")
	u := newLoginUser(t)
	assert.Equal(t, 400, complete(mustForgotToken(t, u), newTestPassword), "token reset bukan token pendaftaran")

	require.Equal(t, 201, complete(token, newTestPassword), "kesalahan input tidak menghanguskan token")
	assert.Equal(t, 400, complete(token, newTestPassword), "sekali pakai")
}

func TestRegisterComplete_Expired(t *testing.T) {
	email := testhelper.UniqueEmail("reg")
	token := mustRegisterToken(t, email)
	exec := func(q string) {
		_, err := testSrv.DB.ExecContext(context.Background(), q, email)
		require.NoError(t, err)
	}
	exec(`UPDATE email_registrations SET expires_at = NOW() - INTERVAL '1 second' WHERE email = $1`)
	assert.Equal(t, 400, complete(token, newTestPassword))
	_, err := bootstrap.NewAuthDataCleaner(testSrv.Config, testSrv.DB).Clean(context.Background(), time.Now())
	require.NoError(t, err)
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM email_registrations WHERE email = $1`, email).Scan(&n))
	assert.Zero(t, n, "dibersihkan worker")
}

// Mendaftar ulang tidak membatalkan tautan lama, tetapi semuanya hangus setelah satu dipakai.
func TestRegisterComplete_MultipleLinks(t *testing.T) {
	email := testhelper.UniqueEmail("reg")
	first, second := mustRegisterToken(t, email), mustRegisterToken(t, email)
	assert.Equal(t, 201, complete(first, newTestPassword))
	assert.Equal(t, 400, complete(second, newTestPassword))
}

// Akun dengan email itu dibuat pihak lain sebelum tautan dipakai.
func TestRegisterComplete_EmailTakenMeanwhile(t *testing.T) {
	email := testhelper.UniqueEmail("reg")
	token := mustRegisterToken(t, email)
	mustCreateUser(t, email)
	assert.Equal(t, 409, complete(token, newTestPassword))
	assert.Equal(t, 401, loginAs("identifier", email, newTestPassword), "password akun yang ada tidak berubah")
}

// Pendaftaran yang belum selesai tidak menghalangi company membuat akun dengan email itu.
func TestRegister_DoesNotOccupyEmail(t *testing.T) {
	email := testhelper.UniqueEmail("reg")
	mustRegisterToken(t, email)
	ownerH, _, companyID := mustCompanyOwner(t)
	mustCreateCompanyUser(t, ownerH, companyID, email)
}

func TestRegisterComplete_ConcurrentOnlyOne(t *testing.T) {
	email := testhelper.UniqueEmail("reg")
	tokens := []string{mustRegisterToken(t, email), mustRegisterToken(t, email)}
	codes := make([]int, 8)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = complete(tokens[i%2], newTestPassword)
		}()
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		if c == 201 {
			ok++
			continue
		}
		assert.Contains(t, []int{400, 409}, c)
	}
	assert.Equal(t, 1, ok)
	assert.Equal(t, 1, usersWithEmail(t, email))
}
