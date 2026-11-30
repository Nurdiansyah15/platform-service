package api_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/app/port"
	"platform-service/internal/app/usecase/mail"
	"platform-service/internal/bootstrap"
	"platform-service/internal/config"
	"platform-service/internal/testhelper"
)

// captureMailer menampung email per alamat; fail mensimulasikan SMTP mati.
type captureMailer struct {
	mu   sync.Mutex
	sent map[string][]port.MailMessage
	fail bool
}

func (m *captureMailer) Send(_ context.Context, msg port.MailMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errors.New("smtp mati")
	}
	m.sent[msg.To] = append(m.sent[msg.To], msg)
	return nil
}

func newMailRunner(t *testing.T) (*captureMailer, *mail.Dispatcher) {
	t.Helper()
	m := &captureMailer{sent: map[string][]port.MailMessage{}}
	d, err := bootstrap.NewMailDispatcher(testSrv.Config, testSrv.DB, slog.New(slog.NewTextHandler(io.Discard, nil)), m)
	require.NoError(t, err)
	return m, d
}

// runMail memproses antrean dan mengembalikan email untuk alamat tersebut.
func runMail(t *testing.T, email string) []port.MailMessage {
	t.Helper()
	m, d := newMailRunner(t)
	_, err := d.RunOnce(context.Background())
	require.NoError(t, err)
	return m.sent[email]
}

var tokenPattern = regexp.MustCompile(`https://console\.test/(reset-password|verify-email)#token=([A-Za-z0-9_-]{43})`)

func tokenIn(t *testing.T, text string) string {
	t.Helper()
	m := tokenPattern.FindStringSubmatch(text)
	require.NotNil(t, m, text)
	return m[2]
}

func forgot(identifier string) int {
	return testSrv.POST("/api/v1/auth/password/forgot", map[string]any{"identifier": identifier}).Code
}

func reset(token, password string) int {
	return testSrv.POST("/api/v1/auth/password/reset", map[string]any{"token": token, "new_password": password}).Code
}

func mustForgotToken(t *testing.T, u loginUser) string {
	t.Helper()
	require.Equal(t, 202, forgot(u.email))
	msgs := runMail(t, u.email)
	require.Len(t, msgs, 1)
	return tokenIn(t, msgs[0].Text)
}

func emailVerified(t *testing.T, userID string) bool {
	t.Helper()
	var v bool
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT email_verified_at IS NOT NULL FROM users WHERE id = $1`, userID).Scan(&v))
	return v
}

func markVerified(t *testing.T, userID string) {
	t.Helper()
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE users SET email_verified_at = NOW() WHERE id = $1`, userID)
	require.NoError(t, err)
}

// ── Kebijakan password ───────────────────────────────────────────────────────

func TestPasswordPolicy_Public(t *testing.T) {
	w := testSrv.GET("/api/v1/auth/password/policy")
	require.Equal(t, 200, w.Code)
	var got struct {
		MinLength int `json:"min_length"`
		MaxBytes  int `json:"max_bytes"`
		History   int `json:"history"`
	}
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, 12, got.MinLength)
	assert.Equal(t, 72, got.MaxBytes)
	assert.Equal(t, 5, got.History)
}

func TestPasswordPolicy_EnforcedEverywhere(t *testing.T) {
	u := newLoginUser(t)
	tok := mustLogin(t, u.email, u.code)
	_, _, companyID := mustCompanyOwner(t)
	for _, weak := range []string{"Pendek1!", "hanyahurufsaja", "123456789012"} {
		body := map[string]any{"email": testhelper.UniqueEmail("w"), "name": "X", "password": weak}
		assert.Equal(t, 422, testSrv.POST("/api/v1/users", body, adminHeader()).Code, "create user")
		assert.Equal(t, 422, testSrv.POST("/api/v1/companies/"+companyID+"/users", body, adminHeader()).Code, "create user company")
		assert.Equal(t, 422, testSrv.PATCH(userPath(u.id), map[string]any{"password": weak}, adminHeader()).Code, "reset admin")
		assert.Equal(t, 422, testSrv.PATCH("/api/v1/users/me", map[string]any{"password": weak, "current_password": testPassword},
			testhelper.BearerHeader(tok.AccessToken)).Code, "ganti sendiri")
	}
}

func TestPasswordHistory(t *testing.T) {
	u := newLoginUser(t)
	tok := mustLogin(t, u.email, u.code)
	current := testPassword
	change := func(next string) int {
		return testSrv.PATCH("/api/v1/users/me", map[string]any{"password": next, "current_password": current},
			testhelper.BearerHeader(tok.AccessToken)).Code
	}
	assert.Equal(t, 422, change(testPassword), "sama dengan sekarang")
	for _, next := range []string{"PasswordBaru-1", "PasswordBaru-2", "PasswordBaru-3", "PasswordBaru-4"} {
		require.Equal(t, 200, change(next))
		current = next
	}
	assert.Equal(t, 422, change(testPassword), "masih dalam 5 terakhir")
	require.Equal(t, 200, change("PasswordBaru-5"))
	current = "PasswordBaru-5"
	assert.Equal(t, 422, change("PasswordBaru-1"))
	assert.Equal(t, 200, change(testPassword), "sudah keluar dari 5 terakhir")
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM user_password_history WHERE user_id = $1`, u.id).Scan(&n))
	assert.Equal(t, 5, n)
}

// ── Lupa password ────────────────────────────────────────────────────────────

func TestForgot_InvalidPayload(t *testing.T) {
	assert.Equal(t, 422, testSrv.POST("/api/v1/auth/password/forgot", map[string]any{}).Code)
}

func TestForgot_SameResponseForUnknownAccount(t *testing.T) {
	u := newLoginUser(t)
	ghost := testhelper.UniqueEmail("ghost")
	suspended := newLoginUser(t)
	testhelper.SetUserStatus(t, testSrv.DB, suspended.id, "suspended")

	count := func() (n int) {
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM email_outbox`).Scan(&n))
		return n
	}
	var bodies []string
	for _, id := range []string{u.email, ghost, suspended.email, "bukan-email"} {
		before := count()
		w := testSrv.POST("/api/v1/auth/password/forgot", map[string]any{"identifier": id})
		assert.Equal(t, 202, w.Code)
		assert.Equal(t, before+1, count(), "langkah yang sama untuk akun ada / tidak")
		bodies = append(bodies, w.Body.String())
	}
	for _, b := range bodies {
		assert.JSONEq(t, bodies[0], b)
	}
	m, d := newMailRunner(t)
	_, err := d.RunOnce(context.Background())
	require.NoError(t, err)
	assert.Len(t, m.sent[u.email], 1)
	assert.Empty(t, m.sent[ghost])
	assert.Empty(t, m.sent[suspended.email])
}

func TestForgot_PayloadEncryptedAndErased(t *testing.T) {
	u := newLoginUser(t)
	require.Equal(t, 202, forgot(u.email))
	leaked := func() (n int) {
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
			`SELECT COUNT(*) FROM email_outbox WHERE payload_encrypted LIKE '%' || $1 || '%'`, u.email).Scan(&n))
		return n
	}
	assert.Zero(t, leaked())
	token := tokenIn(t, runMail(t, u.email)[0].Text)
	var remaining int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM email_outbox WHERE status <> 'pending' AND payload_encrypted IS NOT NULL`).Scan(&remaining))
	assert.Zero(t, remaining)
	var raw int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM user_tokens WHERE token_hash = $1`, token).Scan(&raw))
	assert.Zero(t, raw, "token mentah tidak disimpan")
}

func TestForgot_LocaleAndSolution(t *testing.T) {
	u := newLoginUser(t)
	s := mustCreateSSOSolution(t)
	w := testSrv.POST("/api/v1/auth/password/forgot", map[string]any{"identifier": strings.ToUpper(u.email), "solution": s.Code},
		map[string]string{"Accept-Language": "id"})
	require.Equal(t, 202, w.Code)
	msg := runMail(t, u.email)[0]
	assert.Contains(t, msg.Subject, "Reset password Solution "+s.Code)
	assert.Contains(t, msg.Text, "30 menit")

	w = testSrv.POST("/api/v1/auth/password/reset", map[string]any{"token": tokenIn(t, msg.Text), "new_password": newTestPassword})
	require.Equal(t, 200, w.Code, w.Body.String())
	var got struct {
		ReturnURL *string `json:"return_url"`
	}
	testhelper.DecodeBody(t, w, &got)
	require.NotNil(t, got.ReturnURL)
	assert.Equal(t, s.LaunchURL, *got.ReturnURL)
}

func TestForgot_RateLimited(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, RecoveryPerIdentifier: 2, RecoveryPerIP: 3}))
	ghost := testhelper.UniqueEmail("ghost")
	post := func(id string) int {
		return srv.POST("/api/v1/auth/password/forgot", map[string]any{"identifier": id}).Code
	}
	assert.Equal(t, 202, post(ghost))
	assert.Equal(t, 202, post(" "+strings.ToUpper(ghost)))
	assert.Equal(t, 429, post(ghost))
	for _, path := range []string{"/api/v1/auth/password/forgot", "/api/v1/auth/password/reset", "/api/v1/auth/email/verify"} {
		ip := uniqueIP()
		for range 3 {
			assert.NotEqual(t, 429, srv.POSTFrom(ip+":1", path, map[string]any{}).Code)
		}
		assert.Equal(t, 429, srv.POSTFrom(ip+":1", path, map[string]any{}).Code, path)
	}
}

func TestForgot_MailDisabled(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithMailDisabled())
	u := newLoginUser(t)
	assert.Equal(t, 202, srv.POST("/api/v1/auth/password/forgot", map[string]any{"identifier": u.email}).Code)
	assert.Empty(t, runMail(t, u.email))
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	assert.Equal(t, 422, srv.POST("/api/v1/users/me/email/verification", nil, h).Code)
	_, _, companyID := mustCompanyOwner(t)
	member := mustAddMember(t, companyID)
	markVerified(t, member)
	path := "/api/v1/companies/" + companyID + "/users/" + member + "/password-reset"
	assert.Equal(t, 422, srv.POST(path, map[string]any{"delivery": "email"}, adminHeader()).Code)
	assert.Equal(t, 200, srv.POST(path, map[string]any{"delivery": "link"}, adminHeader()).Code, "link tetap bisa")
}

// ── Reset ────────────────────────────────────────────────────────────────────

func TestReset_Success(t *testing.T) {
	u := newLoginUser(t)
	tok := mustLogin(t, u.email, u.code)
	for range 5 {
		u.login("salah")
	}
	token := mustForgotToken(t, u)
	require.False(t, emailVerified(t, u.id))

	require.Equal(t, 200, reset(token, newTestPassword))
	assert.Equal(t, 401, meCode(tok), "semua sesi dicabut")
	assert.Equal(t, 200, u.login(newTestPassword), "lockout dibuka")
	assert.Equal(t, 401, u.login(testPassword))
	assert.True(t, emailVerified(t, u.id), "token dari email membuktikan kepemilikan")
	assert.Equal(t, "password_reset", revokedEvents(t, u.id)[0].Reason)
	assert.Equal(t, 400, reset(token, "PasswordLain-99"), "sekali pakai")
}

func TestReset_InvalidToken(t *testing.T) {
	assert.Equal(t, 422, testSrv.POST("/api/v1/auth/password/reset", map[string]any{}).Code)
	assert.Equal(t, 400, reset("token-palsu", newTestPassword))

	u := newLoginUser(t)
	token := mustForgotToken(t, u)
	exec := func(q string, args ...any) {
		_, err := testSrv.DB.ExecContext(context.Background(), q, args...)
		require.NoError(t, err)
	}
	exec(`UPDATE user_tokens SET expires_at = NOW() - interval '1 second' WHERE user_id = $1`, u.id)
	assert.Equal(t, 400, reset(token, newTestPassword), "kedaluwarsa")

	token = mustForgotToken(t, u)
	testhelper.SetUserStatus(t, testSrv.DB, u.id, "suspended")
	assert.Equal(t, 400, reset(token, newTestPassword), "akun tidak aktif")
	testhelper.SetUserStatus(t, testSrv.DB, u.id, "active")
	assert.Equal(t, 200, reset(token, newTestPassword), "token tidak hangus oleh kegagalan")
}

func TestReset_WeakPasswordKeepsToken(t *testing.T) {
	u := newLoginUser(t)
	token := mustForgotToken(t, u)
	assert.Equal(t, 422, reset(token, "pendek"))
	assert.Equal(t, 422, reset(token, testPassword), "password sekarang")
	assert.Equal(t, 200, reset(token, newTestPassword))
}

func TestReset_NewTokenReplacesOld(t *testing.T) {
	u := newLoginUser(t)
	old := mustForgotToken(t, u)
	fresh := mustForgotToken(t, u)
	assert.Equal(t, 400, reset(old, newTestPassword))
	assert.Equal(t, 200, reset(fresh, newTestPassword))
}

func TestReset_InvalidatedByOtherChanges(t *testing.T) {
	a := newLoginUser(t)
	token := mustForgotToken(t, a)
	h := testhelper.BearerHeader(mustLogin(t, a.email, a.code).AccessToken)
	require.Equal(t, 200, testSrv.PATCH("/api/v1/users/me", map[string]any{"password": newTestPassword, "current_password": testPassword}, h).Code)
	assert.Equal(t, 400, reset(token, "PasswordLain-99"), "password diganti")

	b := newLoginUser(t)
	markVerified(t, b.id)
	token = mustForgotToken(t, b)
	require.Equal(t, 200, testSrv.PATCH(userPath(b.id), map[string]any{"email": testhelper.UniqueEmail("baru")}, adminHeader()).Code)
	assert.Equal(t, 400, reset(token, newTestPassword), "email diganti")
	assert.False(t, emailVerified(t, b.id), "email baru belum terverifikasi")

	// Lapis kedua: email berubah tanpa pembatalan token (mis. langsung di DB).
	d := newLoginUser(t)
	token = mustForgotToken(t, d)
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE users SET email = $2 WHERE id = $1`, d.id, testhelper.UniqueEmail("lain"))
	require.NoError(t, err)
	assert.Equal(t, 400, reset(token, newTestPassword), "email tujuan bukan lagi milik akun")

	// Ganti nama tidak memengaruhi token maupun verifikasi.
	c := newLoginUser(t)
	markVerified(t, c.id)
	token = mustForgotToken(t, c)
	require.Equal(t, 200, testSrv.PATCH(userPath(c.id), map[string]any{"name": "Nama Baru"}, adminHeader()).Code)
	assert.True(t, emailVerified(t, c.id))
	assert.Equal(t, 200, reset(token, newTestPassword))
}

func TestReset_ConcurrentOnlyOneSucceeds(t *testing.T) {
	for range 10 {
		u := newLoginUser(t)
		token := mustForgotToken(t, u)
		var (
			wg    sync.WaitGroup
			mu    sync.Mutex
			codes = map[int]int{}
		)
		for i := range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				code := reset(token, "PasswordParalel-"+string(rune('0'+i)))
				mu.Lock()
				codes[code]++
				mu.Unlock()
			}()
		}
		wg.Wait()
		assert.Equal(t, map[int]int{200: 1, 400: 3}, codes)
	}
}

// Menyimpan profil bersamaan dengan reset tidak boleh mengembalikan password lama.
func TestReset_ConcurrentProfileUpdateDoesNotRestorePassword(t *testing.T) {
	for range 15 {
		u := newLoginUser(t)
		token := mustForgotToken(t, u)
		var (
			wg   sync.WaitGroup
			code int
		)
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				testSrv.PATCH(userPath(u.id), map[string]any{"name": "Nama " + uuid.NewString()}, adminHeader())
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			code = reset(token, newTestPassword)
		}()
		wg.Wait()
		require.Equal(t, 200, code)
		assert.Equal(t, 200, u.login(newTestPassword))
	}
}

// Tukar kode SSO, login, dan reset bersamaan: tidak ada deadlock (500) dan tidak ada sesi tersisa.
func TestReset_ConcurrentWithExchange(t *testing.T) {
	s := mustCreateSSOSolution(t)
	for range 15 {
		u := newLoginUser(t)
		console := mustLogin(t, u.email, testConsoleSolution)
		token := mustForgotToken(t, u)
		var (
			wg    sync.WaitGroup
			mu    sync.Mutex
			alive []tokenPair
			code  int
		)
		for range 3 {
			verifier, challenge := pkcePair(t)
			ac := mustAuthorize(t, console.AccessToken, authorizeBody(s, challenge)).Code
			wg.Add(1)
			go func() {
				defer wg.Done()
				w := testSrv.POST("/api/v1/auth/token-exchange", exchangeBody(ac, verifier, s.RedirectURI))
				mu.Lock()
				defer mu.Unlock()
				assert.NotEqual(t, 500, w.Code, w.Body.String())
				if w.Code == 200 {
					alive = append(alive, decodeTokens(w.Body.Bytes()))
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			code = reset(token, newTestPassword)
		}()
		wg.Wait()
		require.Equal(t, 200, code)
		for _, tok := range alive {
			assert.Equal(t, 401, meCode(tok))
		}
	}
}

// ── Verifikasi email ─────────────────────────────────────────────────────────

func TestVerifyEmail(t *testing.T) {
	assert.Equal(t, 401, testSrv.POST("/api/v1/users/me/email/verification", nil).Code)
	assert.Equal(t, 422, testSrv.POST("/api/v1/auth/email/verify", map[string]any{}).Code)

	u := newLoginUser(t)
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	require.Equal(t, 202, testSrv.POST("/api/v1/users/me/email/verification", nil, h).Code)
	msg := runMail(t, u.email)[0]
	assert.Contains(t, msg.Text, "/verify-email#token=")
	token := tokenIn(t, msg.Text)

	verify := func(tok string) int {
		return testSrv.POST("/api/v1/auth/email/verify", map[string]any{"token": tok}).Code
	}
	assert.Equal(t, 400, reset(token, newTestPassword), "token verifikasi bukan token reset")
	assert.Equal(t, 400, verify(mustForgotToken(t, u)), "token reset bukan token verifikasi")
	require.Equal(t, 200, verify(token))
	assert.True(t, emailVerified(t, u.id))
	assert.Equal(t, 400, verify(token), "sekali pakai")
	assert.Contains(t, testSrv.GET("/api/v1/users/me", h).Body.String(), `"email_verified_at":"`)

	// Sudah terverifikasi → tidak ada email lagi.
	require.Equal(t, 202, testSrv.POST("/api/v1/users/me/email/verification", nil, h).Code)
	assert.Empty(t, runMail(t, u.email))
}

// ── Reset oleh company ───────────────────────────────────────────────────────

type companyResetData struct {
	Delivery string  `json:"delivery"`
	Link     *string `json:"link"`
}

func companyResetPath(companyID, userID string) string {
	return "/api/v1/companies/" + companyID + "/users/" + userID + "/password-reset"
}

func companyReset(companyID, userID, delivery string, h map[string]string) int {
	return testSrv.POST(companyResetPath(companyID, userID), map[string]any{"delivery": delivery}, h).Code
}

func mustResetLink(t *testing.T, companyID, userID string, h map[string]string) string {
	t.Helper()
	w := testSrv.POST(companyResetPath(companyID, userID), map[string]any{"delivery": "link"}, h)
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	var got companyResetData
	testhelper.DecodeBody(t, w, &got)
	require.NotNil(t, got.Link)
	return tokenIn(t, *got.Link)
}

func TestCompanyReset_Access(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	member, peer := mustAddMember(t, companyID), mustAddMember(t, companyID)
	assert.Equal(t, 401, testSrv.POST(companyResetPath(companyID, member), map[string]any{"delivery": "link"}).Code)
	assert.Equal(t, 422, companyReset(companyID, member, "sms", ownerH))
	assert.Equal(t, 403, companyReset(companyID, member, "link", companyToken(peer, companyID)), "tanpa member.manage")
	strangerH, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 403, companyReset(companyID, member, "link", strangerH))
	assert.Equal(t, 404, companyReset(companyID, uuid.NewString(), "link", ownerH))
	assert.Equal(t, 404, companyReset(companyID, mustCreateUser(t, testhelper.UniqueEmail("x")), "link", ownerH), "bukan member")
	assert.Equal(t, 404, companyReset(uuid.NewString(), member, "link", adminHeader()))
	solID := mustCreateSolution(t, testhelper.UniqueCode("cr"))
	noScope := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:read"), ""))
	assert.Equal(t, 403, companyReset(companyID, member, "link", noScope))

	require.Less(t, testSrv.DELETE("/api/v1/companies/"+companyID+"/members/"+member, ownerH).Code, 300)
	assert.Equal(t, 404, companyReset(companyID, member, "link", ownerH), "sudah dikeluarkan")
}

func TestCompanyReset_LinkFlow(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newLoginUser(t)
	require.Equal(t, 201, testSrv.POST(membersPath(companyID), map[string]any{"user_id": u.id}, adminHeader()).Code)
	tok := mustLogin(t, u.email, u.code)
	old := mustResetLink(t, companyID, u.id, ownerH)
	token := mustResetLink(t, companyID, u.id, ownerH)
	assert.Equal(t, 400, reset(old, newTestPassword), "link lama dibatalkan")
	require.Equal(t, 200, reset(token, newTestPassword))
	assert.Equal(t, 200, u.login(newTestPassword))
	assert.Equal(t, 401, meCode(tok))
	assert.False(t, emailVerified(t, u.id), "link dari admin tidak membuktikan kepemilikan email")
	assert.Empty(t, runMail(t, u.email))
}

func TestCompanyReset_ProtectedTargets(t *testing.T) {
	ownerH, ownerID, companyID := mustCompanyOwner(t)
	solID := mustCreateSolution(t, testhelper.UniqueCode("cr"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:write"), ""))
	exec := func(q string, args ...any) {
		_, err := testSrv.DB.ExecContext(context.Background(), q, args...)
		require.NoError(t, err)
	}

	assert.Equal(t, 403, companyReset(companyID, ownerID, "link", ownerH), "diri sendiri")

	admin := mustAddMember(t, companyID)
	markVerified(t, admin)
	exec(`UPDATE users SET is_platform_admin = TRUE WHERE id = $1`, admin)
	assert.Equal(t, 403, companyReset(companyID, admin, "link", ownerH), "platform admin")
	assert.Equal(t, 403, companyReset(companyID, admin, "email", ownerH), "platform admin lewat email")

	// Akun yang juga dipakai company lain: link ditolak, email boleh.
	shared := mustAddMember(t, companyID)
	markVerified(t, shared)
	other := mustCreateCompany(t, adminHeader())
	require.Equal(t, 201, testSrv.POST(membersPath(other), map[string]any{"user_id": shared, "status": "invited"}, adminHeader()).Code)
	assert.Equal(t, 403, companyReset(companyID, shared, "link", ownerH), "diundang di company lain")
	assert.Equal(t, 403, companyReset(companyID, shared, "link", svc))
	assert.Equal(t, 403, companyReset(companyID, shared, "link", adminHeader()), "platform admin pun tidak lewat company")
	assert.Equal(t, 200, companyReset(companyID, shared, "email", ownerH))

	// Pemegang role console: hanya pemegang seluruh permission platform; token service tidak bisa.
	boss := mustAddMember(t, companyID)
	console := roleIDByCode(t, mustSolutionID(t, testConsoleSolution), "company_admin")
	require.Equal(t, 201, testSrv.POST(assignPath(companyID, boss), map[string]any{"role_id": console}, adminHeader()).Code)
	assert.Equal(t, 403, companyReset(companyID, boss, "link", svc))
	assert.Equal(t, 200, companyReset(companyID, boss, "link", ownerH))

	// Admin HR yang hanya memegang member.manage tidak bisa mengambil alih company_admin.
	consoleID := mustSolutionID(t, testConsoleSolution)
	limited := mustCreateRole(t, companyRolesPath(companyID, consoleID), "hrd", ownerH)
	require.Equal(t, 200, testSrv.PUT(companyRolePermissionsPath(companyID, limited), permsBody([]string{"member.manage"}), ownerH).Code)
	hrd := mustAddMember(t, companyID)
	require.Equal(t, 201, testSrv.POST(assignPath(companyID, hrd), map[string]any{"role_id": limited}, ownerH).Code)
	hrdH := companyToken(hrd, companyID)
	assert.Equal(t, 403, companyReset(companyID, boss, "link", hrdH))
	assert.Equal(t, 200, companyReset(companyID, mustAddMember(t, companyID), "link", hrdH))

	exec(`UPDATE users SET status = 'suspended' WHERE id = $1`, boss)
	assert.Equal(t, 403, companyReset(companyID, boss, "link", ownerH), "akun tidak aktif")
}

// Keadaan target berubah setelah link diterbitkan → link tidak berlaku lagi.
func TestCompanyReset_LinkRecheckedOnUse(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	solID := mustCreateSolution(t, testhelper.UniqueCode("cr"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:write"), ""))

	joined := mustAddMember(t, companyID)
	token := mustResetLink(t, companyID, joined, ownerH)
	other := mustCreateCompany(t, adminHeader())
	require.Equal(t, 201, testSrv.POST(membersPath(other), map[string]any{"user_id": joined}, adminHeader()).Code)
	assert.Equal(t, 400, reset(token, newTestPassword), "bergabung ke company lain")

	removed := mustAddMember(t, companyID)
	token = mustResetLink(t, companyID, removed, ownerH)
	require.Less(t, testSrv.DELETE("/api/v1/companies/"+companyID+"/members/"+removed, ownerH).Code, 300)
	assert.Equal(t, 400, reset(token, newTestPassword), "dikeluarkan dari company")

	promoted := mustAddMember(t, companyID)
	token = mustResetLink(t, companyID, promoted, svc)
	console := roleIDByCode(t, mustSolutionID(t, testConsoleSolution), "company_admin")
	require.Equal(t, 201, testSrv.POST(assignPath(companyID, promoted), map[string]any{"role_id": console}, adminHeader()).Code)
	assert.Equal(t, 400, reset(token, newTestPassword), "menjadi company_admin")

	elevated := mustAddMember(t, companyID)
	token = mustResetLink(t, companyID, elevated, ownerH)
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE users SET is_platform_admin = TRUE WHERE id = $1`, elevated)
	require.NoError(t, err)
	assert.Equal(t, 400, reset(token, newTestPassword), "menjadi platform admin")
}

func TestCompanyReset_EmailDelivery(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newLoginUser(t)
	require.Equal(t, 201, testSrv.POST(membersPath(companyID), map[string]any{"user_id": u.id}, adminHeader()).Code)
	assert.Equal(t, 422, companyReset(companyID, u.id, "email", ownerH), "email belum terverifikasi")
	markVerified(t, u.id)
	w := testSrv.POST(companyResetPath(companyID, u.id), map[string]any{"delivery": "email"}, ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got companyResetData
	testhelper.DecodeBody(t, w, &got)
	assert.Nil(t, got.Link, "link tidak pernah ditampilkan ke admin")
	msgs := runMail(t, u.email)
	require.Len(t, msgs, 1)
	assert.Equal(t, 200, reset(tokenIn(t, msgs[0].Text), newTestPassword))
}

// ── Antrean email ────────────────────────────────────────────────────────────

func TestMailDispatcher_RetryThenDead(t *testing.T) {
	// Kosongkan antrean dari test lain.
	runMail(t, "")
	u := newLoginUser(t)
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	require.Equal(t, 202, testSrv.POST("/api/v1/users/me/email/verification", nil, h).Code)

	m, d := newMailRunner(t)
	m.fail = true
	now := time.Now()
	d.SetClock(func() time.Time { return now })
	row := func() (status string, attempts int, hasPayload bool) {
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `
			SELECT status, attempt_count, payload_encrypted IS NOT NULL FROM email_outbox ORDER BY created_at DESC LIMIT 1`).
			Scan(&status, &attempts, &hasPayload))
		return
	}
	_, err := d.RunOnce(context.Background())
	require.NoError(t, err)
	status, attempts, _ := row()
	assert.Equal(t, "pending", status)
	assert.Equal(t, 1, attempts)

	// Belum jatuh tempo → tidak dicoba.
	n, err := d.RunOnce(context.Background())
	require.NoError(t, err)
	assert.Zero(t, n)

	for range 5 {
		now = now.Add(10 * time.Minute)
		_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE email_outbox SET expires_at = expires_at + interval '10 minutes' WHERE status = 'pending'`)
		require.NoError(t, err)
		_, err = d.RunOnce(context.Background())
		require.NoError(t, err)
	}
	status, attempts, hasPayload := row()
	assert.Equal(t, "dead", status)
	assert.Equal(t, 6, attempts)
	assert.False(t, hasPayload, "isi dihapus setelah gagal permanen")

	m.fail = false
	now = now.Add(time.Hour)
	_, err = d.RunOnce(context.Background())
	require.NoError(t, err)
	assert.Empty(t, m.sent[u.email])
}

func TestMailDispatcher_ExpiredNotSent(t *testing.T) {
	u := newLoginUser(t)
	require.Equal(t, 202, forgot(u.email))
	m, d := newMailRunner(t)
	d.SetClock(func() time.Time { return time.Now().Add(31 * time.Minute) })
	_, err := d.RunOnce(context.Background())
	require.NoError(t, err)
	assert.Empty(t, m.sent[u.email])
}

func TestMailDispatcher_UnreadablePayload(t *testing.T) {
	_, err := testSrv.DB.ExecContext(context.Background(), `
		INSERT INTO email_outbox (payload_encrypted, next_attempt_at, expires_at) VALUES ('rusak', NOW(), NOW() + interval '1 hour')`)
	require.NoError(t, err)
	u := newLoginUser(t)
	require.Equal(t, 202, forgot(u.email))
	assert.Len(t, runMail(t, u.email), 1, "satu payload rusak tidak menahan yang lain")
	var pending int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM email_outbox WHERE status = 'pending'`).Scan(&pending))
	assert.Zero(t, pending)
}

func TestMailDispatcher_ConcurrentWorkersSendOnce(t *testing.T) {
	users := []loginUser{newLoginUser(t), newLoginUser(t), newLoginUser(t)}
	for _, u := range users {
		require.Equal(t, 202, forgot(u.email))
	}
	m, _ := newMailRunner(t)
	var wg sync.WaitGroup
	for range 4 {
		d, err := bootstrap.NewMailDispatcher(testSrv.Config, testSrv.DB, slog.New(slog.NewTextHandler(io.Discard, nil)), m)
		require.NoError(t, err)
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := d.RunOnce(context.Background())
			assert.NoError(t, err)
		}()
	}
	wg.Wait()
	d, err := bootstrap.NewMailDispatcher(testSrv.Config, testSrv.DB, slog.New(slog.NewTextHandler(io.Discard, nil)), m)
	require.NoError(t, err)
	_, err = d.RunOnce(context.Background())
	require.NoError(t, err)
	for _, u := range users {
		assert.Len(t, m.sent[u.email], 1)
	}
}
