package api_test

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/bootstrap"
	"platform-service/internal/config"
	"platform-service/internal/testhelper"
)

const newTestPassword = "PasswordBaru123"

// loginUser: user aktif + solution aktif, belum login.
type loginUser struct{ id, email, code string }

func newLoginUser(t *testing.T) loginUser {
	t.Helper()
	u := loginUser{email: testhelper.UniqueEmail("sec"), code: testhelper.UniqueCode("sec")}
	u.id = mustCreateUser(t, u.email)
	testhelper.MustSeedSolution(t, testSrv.DB, u.code, "active")
	return u
}

func (u loginUser) body(password string) map[string]any {
	return map[string]any{"email": u.email, "password": password, "solution": u.code}
}

func (u loginUser) login(password string) int {
	return testSrv.POST("/api/v1/auth/login", u.body(password)).Code
}

func refreshCode(token string) int {
	return testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": token}).Code
}

func meCode(tok tokenPair) int {
	return testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(tok.AccessToken)).Code
}

// mustSSOSession menukar sesi console menjadi sesi solution baru.
func mustSSOSession(t *testing.T, console tokenPair) tokenPair {
	t.Helper()
	s := mustCreateSSOSolution(t)
	verifier, challenge := pkcePair(t)
	code := mustAuthorize(t, console.AccessToken, authorizeBody(s, challenge)).Code
	w := testSrv.POST("/api/v1/auth/token-exchange", exchangeBody(code, verifier, s.RedirectURI))
	require.Equal(t, 200, w.Code, w.Body.String())
	return decodeTokens(w.Body.Bytes())
}

type revokedEvent struct {
	SessionIDs []string `json:"session_ids"`
	Reason     string   `json:"reason"`
}

func revokedEvents(t *testing.T, userID string) []revokedEvent {
	t.Helper()
	rows, err := testSrv.DB.QueryContext(context.Background(), `
		SELECT payload FROM events WHERE event_type = 'user.sessions_revoked' AND payload->>'user_id' = $1
		ORDER BY occurred_at`, userID)
	require.NoError(t, err)
	defer rows.Close()
	var out []revokedEvent
	for rows.Next() {
		var raw []byte
		require.NoError(t, rows.Scan(&raw))
		var e revokedEvent
		require.NoError(t, json.Unmarshal(raw, &e))
		out = append(out, e)
	}
	require.NoError(t, rows.Err())
	return out
}

// ── Lockout ──────────────────────────────────────────────────────────────────

func TestLockout_LocksAfterMaxAttempts(t *testing.T) {
	u := newLoginUser(t)
	for range 5 {
		assert.Equal(t, 401, u.login("salah"))
	}
	// Password benar pun ditolak dengan respons yang sama seperti password salah.
	locked := testSrv.POST("/api/v1/auth/login", u.body(testPassword))
	wrong := testSrv.POST("/api/v1/auth/login", newLoginUser(t).body("salah"))
	assert.Equal(t, 401, locked.Code)
	assert.JSONEq(t, wrong.Body.String(), locked.Body.String())

	// Percobaan selama terkunci tidak memperpanjang kunci.
	until := func() (v time.Time) {
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
			`SELECT MAX(locked_until) FROM login_guards WHERE key_hash = encode(sha256(convert_to('user:' || $1, 'UTF8')), 'hex')`, u.id).Scan(&v))
		return v
	}
	before := until()
	u.login("salah")
	assert.Equal(t, before, until())

	// Kunci lewat → bisa login lagi, dan hitungan mulai dari awal.
	_, err := testSrv.DB.ExecContext(context.Background(), `
		UPDATE login_guards SET locked_until = NOW() - interval '1 second', updated_at = NOW() - interval '16 minutes'
		WHERE key_hash = encode(sha256(convert_to('user:' || $1, 'UTF8')), 'hex')`, u.id)
	require.NoError(t, err)
	assert.Equal(t, 401, u.login("salah"))
	assert.Equal(t, 200, u.login(testPassword))
}

func TestLockout_SuccessResetsCounter(t *testing.T) {
	u := newLoginUser(t)
	for range 3 {
		for range 4 {
			require.Equal(t, 401, u.login("salah"))
		}
		require.Equal(t, 200, u.login(testPassword))
	}
}

func TestLockout_OldFailuresExpire(t *testing.T) {
	u := newLoginUser(t)
	for range 4 {
		u.login("salah")
	}
	_, err := testSrv.DB.ExecContext(context.Background(), `
		UPDATE login_guards SET updated_at = NOW() - interval '16 minutes'
		WHERE key_hash = encode(sha256(convert_to('user:' || $1, 'UTF8')), 'hex')`, u.id)
	require.NoError(t, err)
	u.login("salah")
	assert.Equal(t, 200, u.login(testPassword))
}

// Identifier tidak terdaftar diperlakukan sama: penghitung tercatat, respons identik.
func TestLockout_UnknownIdentifierIndistinguishable(t *testing.T) {
	u := newLoginUser(t)
	ghost := loginUser{email: testhelper.UniqueEmail("ghost"), code: u.code}
	for range 7 {
		a := testSrv.POST("/api/v1/auth/login", u.body("salah"))
		b := testSrv.POST("/api/v1/auth/login", ghost.body("salah"))
		assert.Equal(t, a.Code, b.Code)
		assert.JSONEq(t, a.Body.String(), b.Body.String())
	}
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `
		SELECT COUNT(*) FROM login_guards WHERE locked_until IS NOT NULL
		AND key_hash = encode(sha256(convert_to('identifier:' || $1, 'UTF8')), 'hex')`, strings.ToLower(ghost.email)).Scan(&n))
	assert.Equal(t, 1, n)
}

// Tebakan paralel tidak boleh melampaui batas: paling banyak 5 percobaan benar-benar diperiksa.
func TestLockout_ConcurrentAttemptsCounted(t *testing.T) {
	u := newLoginUser(t)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			u.login("salah")
		}()
	}
	wg.Wait()
	var count int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `
		SELECT failed_count FROM login_guards WHERE locked_until > NOW()
		AND key_hash = encode(sha256(convert_to('user:' || $1, 'UTF8')), 'hex')`, u.id).Scan(&count))
	assert.Equal(t, 5, count)
	assert.Equal(t, 401, u.login(testPassword))
}

func TestLockout_AppliesToCurrentPassword(t *testing.T) {
	u := newLoginUser(t)
	tok := mustLogin(t, u.email, u.code)
	change := func(current string) int {
		return testSrv.PATCH("/api/v1/users/me", map[string]any{"password": newTestPassword, "current_password": current},
			testhelper.BearerHeader(tok.AccessToken)).Code
	}
	for range 5 {
		assert.Equal(t, 422, change("salah"))
	}
	assert.Equal(t, 422, change(testPassword), "terkunci")
	assert.Equal(t, 401, u.login(testPassword), "kunci yang sama dengan login")

	// Reset oleh admin membuka kunci.
	require.Equal(t, 200, testSrv.PATCH(userPath(u.id), map[string]any{"password": newTestPassword}, adminHeader()).Code)
	assert.Equal(t, 200, u.login(newTestPassword))
}

// ── Rate limit & trusted proxy ───────────────────────────────────────────────

func TestRateLimit_LoginPerIdentifier(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, LoginPerIdentifier: 3}))
	u := newLoginUser(t)
	for range 3 {
		require.Equal(t, 200, srv.POST("/api/v1/auth/login", u.body(testPassword)).Code)
	}
	upper := u.body(testPassword)
	upper["email"] = " " + strings.ToUpper(u.email)
	w := srv.POST("/api/v1/auth/login", upper)
	require.Equal(t, 429, w.Code, "huruf besar / spasi tidak meloloskan")
	assert.Equal(t, "ERR_TOO_MANY_REQUESTS", testhelper.DecodeError(t, w).ErrorCode)
	retry, err := strconv.Atoi(w.Header().Get("Retry-After"))
	require.NoError(t, err)
	assert.True(t, retry > 0 && retry <= 3600, "Retry-After=%d", retry)

	assert.Equal(t, 200, srv.POST("/api/v1/auth/login", newLoginUser(t).body(testPassword)).Code, "identifier lain")

	// Identifier tidak terdaftar ikut dibatasi (tidak bisa dibedakan).
	ghost := loginUser{email: testhelper.UniqueEmail("ghost"), code: u.code}
	for range 3 {
		require.Equal(t, 401, srv.POST("/api/v1/auth/login", ghost.body("x")).Code)
	}
	assert.Equal(t, 429, srv.POST("/api/v1/auth/login", ghost.body("x")).Code)
}

func uniqueIP() string {
	id := uuid.New()
	return "10." + strconv.Itoa(int(id[0])) + "." + strconv.Itoa(int(id[1])) + "." + strconv.Itoa(int(id[2]))
}

func TestRateLimit_PerIP(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, LoginPerIP: 2, TokenPerIP: 2}))
	for _, path := range []string{"/api/v1/auth/login", "/api/v1/auth/refresh", "/api/v1/auth/token-exchange", "/api/v1/oauth/token"} {
		ip := uniqueIP()
		for range 2 {
			assert.NotEqual(t, 429, srv.POSTFrom(ip+":1234", path, map[string]any{}).Code, path)
		}
		w := srv.POSTFrom(ip+":5678", path, map[string]any{})
		assert.Equal(t, 429, w.Code, path)
		assert.NotEmpty(t, w.Header().Get("Retry-After"), path)
		assert.NotEqual(t, 429, srv.POSTFrom(uniqueIP()+":1", path, map[string]any{}).Code, "IP lain")
		if path == "/api/v1/oauth/token" {
			var body map[string]string
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			assert.Equal(t, "temporarily_unavailable", body["error"], "format OAuth tanpa envelope")
		}
	}
	// refresh & token-exchange berbagi penghitung; login terpisah.
	ip := uniqueIP()
	for range 2 {
		srv.POSTFrom(ip+":1", "/api/v1/auth/refresh", map[string]any{})
	}
	assert.Equal(t, 429, srv.POSTFrom(ip+":1", "/api/v1/auth/token-exchange", map[string]any{}).Code)
	assert.NotEqual(t, 429, srv.POSTFrom(ip+":1", "/api/v1/auth/login", map[string]any{}).Code)
}

func TestRateLimit_IPv6GroupedByPrefix(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, LoginPerIP: 1}))
	id := uuid.New()
	prefix := "2001:db8:" + strconv.FormatInt(int64(id[0])<<8|int64(id[1]), 16) + ":" + strconv.FormatInt(int64(id[2])<<8|int64(id[3]), 16)
	assert.NotEqual(t, 429, srv.POSTFrom("["+prefix+"::1]:1", "/api/v1/auth/login", map[string]any{}).Code)
	assert.Equal(t, 429, srv.POSTFrom("["+prefix+"::ffff]:1", "/api/v1/auth/login", map[string]any{}).Code, "/64 yang sama")
}

func TestTrustedProxies_ForwardedForCannotBeSpoofed(t *testing.T) {
	limit := testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, LoginPerIP: 1})
	post := func(srv *testhelper.TestServer, remote, forwarded string) int {
		return srv.POSTFrom(remote+":1", "/api/v1/auth/login", map[string]any{}, map[string]string{"X-Forwarded-For": forwarded}).Code
	}

	// Default: header diabaikan, jadi mengganti-ganti isinya tidak meloloskan.
	direct, remote := testSrv.MustDerive(limit), uniqueIP()
	assert.NotEqual(t, 429, post(direct, remote, uniqueIP()))
	assert.Equal(t, 429, post(direct, remote, uniqueIP()))

	// Lewat proxy terpercaya: klien dibedakan dari header; pengirim lain tetap diabaikan.
	proxy := uniqueIP()
	behind := testSrv.MustDerive(limit, testhelper.WithTrustedProxies(proxy))
	client := uniqueIP()
	assert.NotEqual(t, 429, post(behind, proxy, client))
	assert.NotEqual(t, 429, post(behind, proxy, uniqueIP()))
	assert.Equal(t, 429, post(behind, proxy, client))
	assert.Equal(t, 429, post(behind, proxy, uniqueIP()+", "+client), "awalan buatan klien diabaikan")
	outsider := uniqueIP()
	assert.NotEqual(t, 429, post(behind, outsider, uniqueIP()))
	assert.Equal(t, 429, post(behind, outsider, uniqueIP()))
}

// ── Reuse refresh token ──────────────────────────────────────────────────────

func ageRotations(t *testing.T, sessionID string) {
	t.Helper()
	_, err := testSrv.DB.ExecContext(context.Background(),
		`UPDATE auth_refresh_token_history SET rotated_at = rotated_at - interval '31 seconds' WHERE session_id = $1`, sessionID)
	require.NoError(t, err)
}

func TestRefreshReuse_WithinGrace_SessionKept(t *testing.T) {
	tok, userID, _ := mustLoginNewUser(t)
	w := testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": tok.RefreshToken})
	require.Equal(t, 200, w.Code)
	next := decodeTokens(w.Body.Bytes())

	assert.Equal(t, 401, refreshCode(tok.RefreshToken))
	assert.Equal(t, 200, meCode(next))
	assert.Empty(t, revokedEvents(t, userID))
}

func TestRefreshReuse_AfterGrace_RevokesSessionTree(t *testing.T) {
	console, userID, _ := mustConsoleMember(t)
	child := mustSSOSession(t, console)
	w := testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": console.RefreshToken})
	require.Equal(t, 200, w.Code)
	next := decodeTokens(w.Body.Bytes())
	ageRotations(t, console.SessionID)

	assert.Equal(t, 401, refreshCode(console.RefreshToken), "token lama dipakai lagi")
	assert.Equal(t, 401, meCode(next), "sesi dicabut")
	assert.Equal(t, 401, meCode(child), "sesi turunan dicabut")
	assert.Equal(t, 401, refreshCode(next.RefreshToken))

	ev := revokedEvents(t, userID)
	require.Len(t, ev, 1)
	assert.Equal(t, "refresh_token_reuse", ev[0].Reason)
	assert.ElementsMatch(t, []string{console.SessionID, child.SessionID}, ev[0].SessionIDs)

	// Dipakai lagi setelah dicabut: tidak ada event tambahan.
	assert.Equal(t, 401, refreshCode(console.RefreshToken))
	assert.Len(t, revokedEvents(t, userID), 1)
}

func TestRefreshReuse_OlderTokensAndSwitchCompany(t *testing.T) {
	u := newUserWithSolution(t)
	companyID := u.mustOwnedCompany(t, true)
	switched := mustSwitchCompany(t, u.tok.AccessToken, companyID) // rotasi 1
	w := testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": switched.RefreshToken})
	require.Equal(t, 200, w.Code) // rotasi 2
	latest := decodeTokens(w.Body.Bytes())
	ageRotations(t, u.tok.SessionID)

	assert.Equal(t, 401, refreshCode(u.tok.RefreshToken), "token sebelum switch, dua rotasi lalu")
	assert.Equal(t, 401, meCode(latest))
}

func TestRefreshReuse_UnknownTokenHarmless(t *testing.T) {
	tok, userID, _ := mustLoginNewUser(t)
	assert.Equal(t, 401, refreshCode("token-acak-tidak-dikenal"))
	assert.Equal(t, 200, meCode(tok))
	assert.Empty(t, revokedEvents(t, userID))
}

func TestRefresh_ConcurrentOneWins(t *testing.T) {
	for range 10 {
		tok, _, _ := mustLoginNewUser(t)
		var (
			wg    sync.WaitGroup
			mu    sync.Mutex
			wins  []tokenPair
			codes = map[int]int{}
		)
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				w := testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": tok.RefreshToken})
				mu.Lock()
				defer mu.Unlock()
				codes[w.Code]++
				if w.Code == 200 {
					wins = append(wins, decodeTokens(w.Body.Bytes()))
				}
			}()
		}
		wg.Wait()
		require.Equal(t, map[int]int{200: 1, 401: 3}, codes)
		assert.Equal(t, 200, meCode(wins[0]), "sesi tidak tercabut")
	}
}

// ── Sesi ─────────────────────────────────────────────────────────────────────

type sessionItem struct {
	ID        string `json:"id"`
	IsCurrent bool   `json:"is_current"`
	Solution  struct {
		Code string `json:"code"`
	} `json:"solution"`
	ParentSessionID *string `json:"parent_session_id"`
}

func listSessions(t *testing.T, tok tokenPair) []sessionItem {
	t.Helper()
	w := testSrv.GET("/api/v1/auth/sessions", testhelper.BearerHeader(tok.AccessToken))
	require.Equal(t, 200, w.Code, w.Body.String())
	var got []sessionItem
	testhelper.DecodeBody(t, w, &got)
	return got
}

func TestSessions_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET("/api/v1/auth/sessions").Code)
	assert.Equal(t, 401, testSrv.DELETE("/api/v1/auth/sessions/"+uuid.NewString()).Code)
	assert.Equal(t, 401, testSrv.POST("/api/v1/auth/logout-all", nil).Code)
}

func TestSessions_Forbidden_ServiceToken(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("ss"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:read"), ""))
	assert.Equal(t, 403, testSrv.GET("/api/v1/auth/sessions", svc).Code)
	assert.Equal(t, 403, testSrv.DELETE("/api/v1/auth/sessions/"+uuid.NewString(), svc).Code)
	assert.Equal(t, 403, testSrv.POST("/api/v1/auth/logout-all", nil, svc).Code)
}

func TestSessions_List(t *testing.T) {
	u := newLoginUser(t)
	a, b := mustLogin(t, u.email, u.code), mustLogin(t, u.email, u.code)
	expired := mustLogin(t, u.email, u.code)
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE auth_sessions SET expires_at = NOW() - interval '1 minute' WHERE id = $1`, expired.SessionID)
	require.NoError(t, err)
	mustLoginNewUser(t)

	items := listSessions(t, a)
	require.Len(t, items, 2, "tanpa sesi kedaluwarsa & sesi user lain")
	for _, it := range items {
		assert.Contains(t, []string{a.SessionID, b.SessionID}, it.ID)
		assert.Equal(t, it.ID == a.SessionID, it.IsCurrent)
		assert.Equal(t, u.code, it.Solution.Code)
	}
	w := testSrv.GET("/api/v1/auth/sessions?limit=1", testhelper.BearerHeader(a.AccessToken))
	assert.Contains(t, w.Body.String(), `"total":2`)
	assert.NotContains(t, w.Body.String(), "refresh_token")
}

func TestSessions_Revoke(t *testing.T) {
	console, userID, _ := mustConsoleMember(t)
	child := mustSSOSession(t, console)
	path := "/api/v1/auth/sessions/"
	h := testhelper.BearerHeader(child.AccessToken)

	stranger, _, _ := mustLoginNewUser(t)
	assert.Equal(t, 404, testSrv.DELETE(path+console.SessionID, testhelper.BearerHeader(stranger.AccessToken)).Code, "sesi orang lain")
	assert.Equal(t, 404, testSrv.DELETE(path+uuid.NewString(), h).Code)
	assert.Equal(t, 422, testSrv.DELETE(path+"x", h).Code)
	assert.Equal(t, 200, meCode(console))

	// Mencabut sesi induk ikut mencabut turunannya.
	require.Equal(t, 200, testSrv.DELETE(path+console.SessionID, h).Code)
	assert.Equal(t, 401, meCode(console))
	assert.Equal(t, 401, meCode(child))
	ev := revokedEvents(t, userID)
	require.Len(t, ev, 1)
	assert.Equal(t, "session_revoked", ev[0].Reason)
	assert.ElementsMatch(t, []string{console.SessionID, child.SessionID}, ev[0].SessionIDs)
}

func TestSessions_RevokeChildKeepsParent(t *testing.T) {
	console, _, _ := mustConsoleMember(t)
	child := mustSSOSession(t, console)
	h := testhelper.BearerHeader(console.AccessToken)
	require.Equal(t, 200, testSrv.DELETE("/api/v1/auth/sessions/"+child.SessionID, h).Code)
	require.Equal(t, 200, testSrv.DELETE("/api/v1/auth/sessions/"+child.SessionID, h).Code, "idempotent")
	assert.Equal(t, 401, meCode(child))
	assert.Equal(t, 200, meCode(console))
}

func TestSessions_LogoutAll(t *testing.T) {
	u := newLoginUser(t)
	a, b := mustLogin(t, u.email, u.code), mustLogin(t, u.email, u.code)
	other, _, _ := mustLoginNewUser(t)
	require.Equal(t, 200, testSrv.POST("/api/v1/auth/logout-all", nil, testhelper.BearerHeader(a.AccessToken)).Code)
	assert.Equal(t, 401, meCode(a))
	assert.Equal(t, 401, meCode(b))
	assert.Equal(t, 401, refreshCode(b.RefreshToken))
	assert.Equal(t, 200, meCode(other), "user lain tidak terpengaruh")
	ev := revokedEvents(t, u.id)
	require.Len(t, ev, 1)
	assert.ElementsMatch(t, []string{a.SessionID, b.SessionID}, ev[0].SessionIDs)
}

func TestSessions_LogoutWritesEvent(t *testing.T) {
	console, userID, _ := mustConsoleMember(t)
	child := mustSSOSession(t, console)
	require.Equal(t, 200, testSrv.POST("/api/v1/auth/logout", nil, testhelper.BearerHeader(console.AccessToken)).Code)
	ev := revokedEvents(t, userID)
	require.Len(t, ev, 1)
	assert.Equal(t, "logout", ev[0].Reason)
	assert.ElementsMatch(t, []string{console.SessionID, child.SessionID}, ev[0].SessionIDs)
}

// ── Password berubah → sesi dicabut ──────────────────────────────────────────

func TestPasswordChange_RevokesOtherSessions(t *testing.T) {
	console, userID, _ := mustConsoleMember(t)
	current, sibling := mustSSOSession(t, console), mustSSOSession(t, console)
	w := testSrv.PATCH("/api/v1/users/me", map[string]any{"password": newTestPassword, "current_password": testPassword},
		testhelper.BearerHeader(current.AccessToken))
	require.Equal(t, 200, w.Code, w.Body.String())

	assert.Equal(t, 200, meCode(current), "sesi ini")
	assert.Equal(t, 200, meCode(console), "sesi induk")
	assert.Equal(t, 401, meCode(sibling), "sesi lain")
	ev := revokedEvents(t, userID)
	require.Len(t, ev, 1)
	assert.Equal(t, revokedEvent{SessionIDs: []string{sibling.SessionID}, Reason: "password_changed"}, ev[0])
}

func TestPasswordChange_NameOnlyKeepsSessions(t *testing.T) {
	u := newLoginUser(t)
	a, b := mustLogin(t, u.email, u.code), mustLogin(t, u.email, u.code)
	require.Equal(t, 200, testSrv.PATCH("/api/v1/users/me", map[string]any{"name": "X"}, testhelper.BearerHeader(a.AccessToken)).Code)
	assert.Equal(t, 200, meCode(b))
}

func TestPasswordReset_ByAdmin_RevokesAllSessions(t *testing.T) {
	u := newLoginUser(t)
	a, b := mustLogin(t, u.email, u.code), mustLogin(t, u.email, u.code)
	require.Equal(t, 200, testSrv.PATCH(userPath(u.id), map[string]any{"password": newTestPassword}, adminHeader()).Code)
	assert.Equal(t, 401, meCode(a))
	assert.Equal(t, 401, meCode(b))
	ev := revokedEvents(t, u.id)
	require.Len(t, ev, 1)
	assert.Equal(t, "password_reset", ev[0].Reason)
}

// Login dengan password lama yang berjalan bersamaan dengan reset tidak boleh menyisakan sesi hidup.
func TestPasswordReset_ConcurrentLoginLeavesNoSession(t *testing.T) {
	for range 25 {
		u := newLoginUser(t)
		var (
			wg    sync.WaitGroup
			mu    sync.Mutex
			alive []tokenPair
		)
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				w := testSrv.POST("/api/v1/auth/login", u.body(testPassword))
				if w.Code == 200 {
					mu.Lock()
					alive = append(alive, decodeTokens(w.Body.Bytes()))
					mu.Unlock()
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			testSrv.PATCH(userPath(u.id), map[string]any{"password": newTestPassword}, adminHeader())
		}()
		wg.Wait()
		for _, tok := range alive {
			assert.Equal(t, 401, meCode(tok))
		}
	}
}

// Tukar kode SSO bersamaan dengan logout console: tidak ada sesi turunan yang tertinggal hidup.
func TestLogout_ConcurrentExchangeLeavesNoChild(t *testing.T) {
	s := mustCreateSSOSolution(t)
	for range 25 {
		console, _, _ := mustConsoleMember(t)
		var (
			wg    sync.WaitGroup
			mu    sync.Mutex
			alive []tokenPair
		)
		for range 3 {
			verifier, challenge := pkcePair(t)
			code := mustAuthorize(t, console.AccessToken, authorizeBody(s, challenge)).Code
			wg.Add(1)
			go func() {
				defer wg.Done()
				w := testSrv.POST("/api/v1/auth/token-exchange", exchangeBody(code, verifier, s.RedirectURI))
				if w.Code == 200 {
					mu.Lock()
					alive = append(alive, decodeTokens(w.Body.Bytes()))
					mu.Unlock()
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			testSrv.POST("/api/v1/auth/logout", nil, testhelper.BearerHeader(console.AccessToken))
		}()
		wg.Wait()
		for _, tok := range alive {
			assert.Equal(t, 401, meCode(tok))
		}
	}
}

// ── Event & pembersihan ──────────────────────────────────────────────────────

func TestSessionsRevoked_RoutedToSubscribedSolution(t *testing.T) {
	u := newUserWithSolution(t)
	u.mustOwnedCompany(t, true)
	require.Equal(t, 200, testSrv.POST("/api/v1/auth/logout", nil, testhelper.BearerHeader(u.tok.AccessToken)).Code)

	solID := mustSolutionID(t, u.code)
	mustCreateWebhook(t, solID, unreachableHookURL, "user.sessions_revoked")
	token := mustServiceToken(t, mustCreateClient(t, solID, "events:read"), "")
	q := url.Values{"event_type": {"user.sessions_revoked"}, "since": {time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)}}
	page := listEvents(t, token, q)
	require.Len(t, page.Data, 1)
	assert.Contains(t, string(page.Data[0].Data), u.userID)
}

func TestAuthDataCleaner(t *testing.T) {
	ctx := context.Background()
	live, _, _ := mustLoginNewUser(t)
	dead, _, _ := mustLoginNewUser(t)
	for _, tok := range []tokenPair{live, dead} {
		require.Equal(t, 200, refreshCode(tok.RefreshToken))
	}
	exec := func(q string, args ...any) {
		_, err := testSrv.DB.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	exec(`UPDATE auth_sessions SET revoked_at = NOW() WHERE id = $1`, dead.SessionID)
	key := func(s string) string { return strings.Repeat(s, 64) }
	exec(`INSERT INTO rate_limit_counters VALUES ($1, NOW(), 1, NOW() - interval '1 second'), ($2, NOW(), 1, NOW() + interval '1 hour')`, key("a"), key("b"))
	exec(`INSERT INTO login_guards VALUES ($1, 1, NULL, NOW() - interval '1 hour'), ($2, 5, NOW() + interval '1 hour', NOW() - interval '1 hour')`, key("c"), key("d"))

	_, err := bootstrap.NewAuthDataCleaner(testSrv.Config, testSrv.DB).Clean(ctx, time.Now())
	require.NoError(t, err)
	count := func(q string, arg any) (n int) {
		require.NoError(t, testSrv.DB.QueryRowContext(ctx, q, arg).Scan(&n))
		return n
	}
	assert.Equal(t, 1, count(`SELECT COUNT(*) FROM auth_refresh_token_history WHERE session_id = $1`, live.SessionID))
	assert.Zero(t, count(`SELECT COUNT(*) FROM auth_refresh_token_history WHERE session_id = $1`, dead.SessionID))
	assert.Zero(t, count(`SELECT COUNT(*) FROM rate_limit_counters WHERE key_hash = $1`, key("a")))
	assert.Equal(t, 1, count(`SELECT COUNT(*) FROM rate_limit_counters WHERE key_hash = $1`, key("b")))
	assert.Zero(t, count(`SELECT COUNT(*) FROM login_guards WHERE key_hash = $1`, key("c")))
	assert.Equal(t, 1, count(`SELECT COUNT(*) FROM login_guards WHERE key_hash = $1`, key("d")), "masih terkunci")
	exec(`DELETE FROM login_guards WHERE key_hash = $1`, key("d"))
}
