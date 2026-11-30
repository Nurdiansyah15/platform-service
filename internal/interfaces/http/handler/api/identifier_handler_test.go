package api_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/config"
	"platform-service/internal/testhelper"
)

// uniquePhone — nomor lokal Indonesia (0812xxxxxxxxx) dan bentuk E.164-nya.
func uniquePhone() (local, e164 string) {
	n := fmt.Sprintf("812%09d", rand.IntN(1_000_000_000))
	return "0" + n, "+62" + n
}

func uniqueUsername() string { return "u" + strings.ReplaceAll(uuid.NewString(), "-", "")[:12] }

func usersPath(companyID string) string { return "/api/v1/companies/" + companyID + "/users" }

func identifiersPath(companyID, userID string) string {
	return usersPath(companyID) + "/" + userID + "/identifiers"
}

type identifierData struct {
	UserID          string  `json:"user_id"`
	ID              string  `json:"id"`
	Email           *string `json:"email"`
	Phone           *string `json:"phone"`
	Username        *string `json:"username"`
	EmailVerifiedAt *string `json:"email_verified_at"`
	PendingEmail    *string `json:"pending_email"`
}

// mustCreateMemberWith membuat akun + member dengan identifier tertentu.
func mustCreateMemberWith(t *testing.T, companyID string, ids map[string]any) identifierData {
	t.Helper()
	body := map[string]any{"name": "Budi", "password": testPassword}
	for k, v := range ids {
		body[k] = v
	}
	w := testSrv.POST(usersPath(companyID), body, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var got identifierData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func loginAs(field, value, password string) int {
	return testSrv.POST("/api/v1/auth/login", map[string]any{field: value, "password": password, "solution": testConsoleSolution}).Code
}

// ── Login ────────────────────────────────────────────────────────────────────

func TestLogin_AnyIdentifier(t *testing.T) {
	companyID := mustCreateCompany(t, adminHeader())
	email, username := testhelper.UniqueEmail("id"), uniqueUsername()
	local, e164 := uniquePhone()
	got := mustCreateMemberWith(t, companyID, map[string]any{"email": email, "phone": local, "username": strings.ToUpper(username)})
	assert.Equal(t, e164, *got.Phone, "disimpan E.164")
	assert.Equal(t, username, *got.Username, "disimpan huruf kecil")

	for _, id := range []string{
		email, strings.ToUpper(email), " " + email, username, strings.ToUpper(username), local, e164, strings.TrimPrefix(e164, "+"),
		local[:4] + "-" + local[4:8] + " " + local[8:], "+62 " + local,
	} {
		assert.Equal(t, 200, loginAs("identifier", id, testPassword), id)
		assert.Equal(t, 401, loginAs("identifier", id, "salah"), id)
		assert.Equal(t, 200, loginAs("identifier", id, testPassword), id)
	}
	assert.Equal(t, 200, loginAs("email", email, testPassword), "field lama")
}

func TestLogin_AccountWithoutEmail(t *testing.T) {
	companyID := mustCreateCompany(t, adminHeader())
	username := uniqueUsername()
	u := mustCreateMemberWith(t, companyID, map[string]any{"username": username})
	assert.Nil(t, u.Email)
	w := testSrv.POST("/api/v1/auth/login", map[string]any{"identifier": username, "password": testPassword, "solution": testConsoleSolution})
	require.Equal(t, 200, w.Code)
	h := testhelper.BearerHeader(decodeTokens(w.Body.Bytes()).AccessToken)
	assert.Contains(t, testSrv.GET("/api/v1/auth/me", h).Body.String(), `"email":null`)
	assert.Equal(t, 422, testSrv.POST("/api/v1/users/me/email/verification", nil, h).Code, "tidak punya email")

	// Lupa password: respons sama, tidak ada email yang dikirim.
	assert.Equal(t, 202, forgot(username))
	assert.Empty(t, runMail(t, ""))
	// Pemulihan lewat link admin.
	assert.Equal(t, 422, companyReset(companyID, u.UserID, "email", adminHeader()))
	require.Equal(t, 200, reset(mustResetLink(t, companyID, u.UserID, adminHeader()), newTestPassword))
	assert.Equal(t, 200, loginAs("identifier", username, newTestPassword))
}

func TestLogin_IdentifierPayload(t *testing.T) {
	base := func(kv ...string) int {
		body := map[string]any{"password": testPassword, "solution": testConsoleSolution}
		for i := 0; i+1 < len(kv); i += 2 {
			body[kv[i]] = kv[i+1]
		}
		return testSrv.POST("/api/v1/auth/login", body).Code
	}
	assert.Equal(t, 422, base())
	assert.Equal(t, 422, base("identifier", "budi", "email", "a@b.co"), "isi salah satu saja")
	for _, odd := range []string{"0", "+", "a b", "@", "0812", "ab", "+62;DROP TABLE"} {
		assert.Equal(t, 401, base("identifier", odd), odd)
	}
}

// Akun ada / tidak ada tidak bisa dibedakan, untuk semua jenis identifier.
func TestLogin_UnknownIdentifierIndistinguishable(t *testing.T) {
	companyID := mustCreateCompany(t, adminHeader())
	local, _ := uniquePhone()
	username := uniqueUsername()
	mustCreateMemberWith(t, companyID, map[string]any{"phone": local, "username": username})
	ghostPhone, _ := uniquePhone()
	for known, ghost := range map[string]string{local: ghostPhone, username: uniqueUsername()} {
		for range 2 {
			a := testSrv.POST("/api/v1/auth/login", map[string]any{"identifier": known, "password": "x", "solution": testConsoleSolution})
			b := testSrv.POST("/api/v1/auth/login", map[string]any{"identifier": ghost, "password": "x", "solution": testConsoleSolution})
			assert.Equal(t, a.Code, b.Code)
			assert.JSONEq(t, a.Body.String(), b.Body.String())
		}
	}
}

// Lockout dihitung per akun, jadi berganti-ganti identifier tidak menambah kesempatan.
func TestLogin_LockoutSharedAcrossIdentifiers(t *testing.T) {
	companyID := mustCreateCompany(t, adminHeader())
	email, username := testhelper.UniqueEmail("lock"), uniqueUsername()
	local, _ := uniquePhone()
	mustCreateMemberWith(t, companyID, map[string]any{"email": email, "phone": local, "username": username})
	for _, id := range []string{email, local, username, email, local} {
		assert.Equal(t, 401, loginAs("identifier", id, "salah"))
	}
	for _, id := range []string{email, local, username} {
		assert.Equal(t, 401, loginAs("identifier", id, testPassword), "terkunci lewat semua identifier")
	}
}

func TestLogin_RateLimitNormalizesIdentifier(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, LoginPerIdentifier: 2}))
	local, e164 := uniquePhone()
	post := func(id string) int {
		return srv.POST("/api/v1/auth/login", map[string]any{"identifier": id, "password": "x", "solution": testConsoleSolution}).Code
	}
	assert.Equal(t, 401, post(local))
	assert.Equal(t, 401, post(e164))
	assert.Equal(t, 429, post(local[:4]+" "+local[4:]), "variasi penulisan = penghitung yang sama")
}

// ── Keunikan ─────────────────────────────────────────────────────────────────

func TestIdentifier_UniqueAcrossCompanies(t *testing.T) {
	c1, c2 := mustCreateCompany(t, adminHeader()), mustCreateCompany(t, adminHeader())
	local, e164 := uniquePhone()
	username, email := uniqueUsername(), testhelper.UniqueEmail("uniq")
	mustCreateMemberWith(t, c1, map[string]any{"email": email, "phone": local, "username": username})

	create := func(ids map[string]any) string {
		body := map[string]any{"name": "X", "password": testPassword}
		for k, v := range ids {
			body[k] = v
		}
		w := testSrv.POST(usersPath(c2), body, adminHeader())
		require.Equal(t, 409, w.Code, w.Body.String())
		return errorMessage(t, testhelper.DecodeError(t, w))
	}
	assert.Contains(t, create(map[string]any{"phone": e164}), "phone")
	assert.Contains(t, create(map[string]any{"phone": strings.TrimPrefix(e164, "+"), "username": uniqueUsername()}), "phone")
	assert.Contains(t, create(map[string]any{"username": strings.ToUpper(username)}), "username")
	assert.Contains(t, create(map[string]any{"email": strings.ToUpper(email)}), "mail")

	w := testSrv.POST("/api/v1/users", map[string]any{"name": "X", "username": username}, adminHeader())
	assert.Equal(t, 409, w.Code, "lewat admin platform")
}

func TestIdentifier_ConcurrentCreateOnlyOne(t *testing.T) {
	companyID := mustCreateCompany(t, adminHeader())
	for range 5 {
		local, e164 := uniquePhone()
		var (
			wg    sync.WaitGroup
			mu    sync.Mutex
			codes = map[int]int{}
		)
		for i := range 4 {
			phone := local
			if i%2 == 1 {
				phone = e164
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				w := testSrv.POST(usersPath(companyID), map[string]any{"name": "X", "phone": phone, "password": testPassword}, adminHeader())
				mu.Lock()
				codes[w.Code]++
				mu.Unlock()
			}()
		}
		wg.Wait()
		assert.Equal(t, map[int]int{201: 1, 409: 3}, codes)
	}
}

func TestIdentifier_CreateInvalid(t *testing.T) {
	companyID := mustCreateCompany(t, adminHeader())
	for name, ids := range map[string]map[string]any{
		"tanpa identifier":        {},
		"semua kosong":            {"email": "", "phone": "", "username": " "},
		"telepon salah":           {"phone": "123"},
		"username mirip telepon":  {"username": "081234567890"},
		"username mirip email":    {"username": "budi@x.co"},
		"username terlalu pendek": {"username": "ab"},
		"email salah":             {"email": "bukan-email", "username": uniqueUsername()},
	} {
		body := map[string]any{"name": "X", "password": testPassword}
		for k, v := range ids {
			body[k] = v
		}
		assert.Equal(t, 422, testSrv.POST(usersPath(companyID), body, adminHeader()).Code, name)
		assert.Equal(t, 422, testSrv.POST("/api/v1/users", body, adminHeader()).Code, name)
	}
}

// Database menolak data yang melanggar aturan walau usecase terlewat.
func TestIdentifier_DatabaseConstraints(t *testing.T) {
	for _, q := range []string{
		`INSERT INTO users (name) VALUES ('X')`,
		`INSERT INTO users (name, phone) VALUES ('X', '081234567890')`,
		`INSERT INTO users (name, username) VALUES ('X', '0812abc')`,
		`INSERT INTO users (name, username) VALUES ('X', 'a@b.co')`,
		`INSERT INTO users (name, username) VALUES ('X', 'Budi')`,
	} {
		_, err := testSrv.DB.ExecContext(context.Background(), q)
		assert.Error(t, err, q)
	}
}

// ── Member & pencarian ───────────────────────────────────────────────────────

func TestMember_AddByAnyIdentifier(t *testing.T) {
	home := mustCreateCompany(t, adminHeader())
	local, e164 := uniquePhone()
	username := uniqueUsername()
	u := mustCreateMemberWith(t, home, map[string]any{"phone": local, "username": username})
	for _, body := range []map[string]any{{"phone": e164}, {"username": strings.ToUpper(username)}, {"user_id": u.UserID}} {
		c := mustCreateCompany(t, adminHeader())
		w := testSrv.POST(membersPath(c), body, adminHeader())
		require.Equal(t, 201, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), u.UserID)
	}
	c := mustCreateCompany(t, adminHeader())
	for name, body := range map[string]map[string]any{
		"dua identitas":          {"phone": e164, "username": username},
		"tidak terdaftar":        {"username": uniqueUsername()},
		"telepon salah":          {"phone": "123"},
		"username di kolom lain": {"phone": username},
		"telepon di kolom lain":  {"username": e164},
		"kosong":                 {"phone": ""},
	} {
		assert.Equal(t, 422, testSrv.POST(membersPath(c), body, adminHeader()).Code, name)
	}
}

func TestSearch_ByPhoneAndUsername(t *testing.T) {
	companyID := mustCreateCompany(t, adminHeader())
	local, e164 := uniquePhone()
	username := uniqueUsername()
	u := mustCreateMemberWith(t, companyID, map[string]any{"phone": local, "username": username})
	other := mustCreateCompany(t, adminHeader())
	paths := map[string]string{
		"member":    membersPath(companyID) + "?search=",
		"users":     "/api/v1/users?search=",
		"candidate": "/api/v1/companies/" + other + "/member-candidates?search=",
	}
	for name, path := range paths {
		for _, q := range []string{local, strings.TrimPrefix(e164, "+"), username, username[:8]} {
			assert.Contains(t, testSrv.GET(path+q, adminHeader()).Body.String(), u.UserID, "%s %s", name, q)
		}
		// Potongan nomor tidak cocok, agar daftar nomor tidak bisa ditelusuri.
		assert.NotContains(t, testSrv.GET(path+local[:9], adminHeader()).Body.String(), u.UserID, name)
	}
	assert.NotContains(t, testSrv.GET(paths["candidate"]+username, adminHeader()).Body.String(), e164, "nomor tidak ditampilkan ke company lain")
}

func TestRoleHolders_AccountWithoutEmail(t *testing.T) {
	f := newAuthzFixture(t)
	u := mustCreateMemberWith(t, f.companyID, map[string]any{"username": uniqueUsername()})
	require.Equal(t, 201, testSrv.POST(assignPath(f.companyID, u.UserID), map[string]any{"role_id": f.hrAdmin}, f.ownerH).Code)
	w := testSrv.GET("/api/v1/companies/"+f.companyID+"/roles/"+f.hrAdmin+"/members", f.ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), *u.Username)
	assert.Contains(t, w.Body.String(), `"email":null`)
}

// ── Profil sendiri ───────────────────────────────────────────────────────────

func patchMe(body map[string]any, h map[string]string) int {
	return testSrv.PATCH("/api/v1/users/me", body, h).Code
}

func TestProfile_PhoneAndUsername(t *testing.T) {
	u := newLoginUser(t)
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	local, e164 := uniquePhone()
	username := uniqueUsername()
	w := testSrv.PATCH("/api/v1/users/me", map[string]any{"phone": local, "username": username}, h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got identifierData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, e164, *got.Phone)
	assert.Equal(t, u.email, *got.Email, "email tidak berubah")
	var payload string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT payload::text FROM events WHERE event_type = 'user.updated' AND payload->>'user_id' = $1 ORDER BY occurred_at DESC LIMIT 1`, u.id).Scan(&payload))
	assert.Contains(t, payload, e164)
	assert.Contains(t, payload, username)

	assert.Equal(t, 422, patchMe(map[string]any{"phone": "123"}, h))
	require.Equal(t, 200, patchMe(map[string]any{"phone": ""}, h))
	assert.Equal(t, 401, loginAs("identifier", local, testPassword), "nomor dilepas")
	other := newLoginUser(t)
	otherH := testhelper.BearerHeader(mustLogin(t, other.email, other.code).AccessToken)
	assert.Equal(t, 409, patchMe(map[string]any{"username": username}, otherH))
	assert.Equal(t, 200, patchMe(map[string]any{"phone": local}, otherH), "nomor yang dilepas bisa dipakai")
}

func TestProfile_LastIdentifierCannotBeCleared(t *testing.T) {
	companyID := mustCreateCompany(t, adminHeader())
	username := uniqueUsername()
	u := mustCreateMemberWith(t, companyID, map[string]any{"username": username})
	w := testSrv.POST("/api/v1/auth/login", map[string]any{"identifier": username, "password": testPassword, "solution": testConsoleSolution})
	h := testhelper.BearerHeader(decodeTokens(w.Body.Bytes()).AccessToken)
	assert.Equal(t, 422, patchMe(map[string]any{"username": ""}, h))
	assert.Equal(t, 422, testSrv.PATCH(userPath(u.UserID), map[string]any{"username": ""}, adminHeader()).Code)
	assert.Equal(t, 422, testSrv.PATCH(identifiersPath(companyID, u.UserID), map[string]any{"username": ""}, adminHeader()).Code)
	assert.Equal(t, 200, loginAs("identifier", username, testPassword))
}

func TestProfile_EmailChange(t *testing.T) {
	u := newLoginUser(t)
	markVerified(t, u.id)
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	fresh := testhelper.UniqueEmail("baru")

	assert.Equal(t, 422, patchMe(map[string]any{"email": fresh}, h), "tanpa password lama")
	assert.Equal(t, 422, patchMe(map[string]any{"email": fresh, "current_password": "salah"}, h))
	assert.Equal(t, 422, patchMe(map[string]any{"email": "bukan-email", "current_password": testPassword}, h))
	assert.Equal(t, 422, patchMe(map[string]any{"email": "", "current_password": testPassword}, h))

	w := testSrv.PATCH("/api/v1/users/me", map[string]any{"email": strings.ToUpper(fresh), "current_password": testPassword}, h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got identifierData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, u.email, *got.Email, "belum berubah sebelum dikonfirmasi")
	assert.NotNil(t, got.EmailVerifiedAt)
	require.NotNil(t, got.PendingEmail)
	assert.Equal(t, fresh, *got.PendingEmail)

	require.Equal(t, 202, forgot(u.email))
	m, d := newMailRunner(t)
	_, err := d.RunOnce(context.Background())
	require.NoError(t, err)
	require.Len(t, m.sent[fresh], 1)
	require.Len(t, m.sent[u.email], 1)
	change, resetTok := tokenIn(t, m.sent[fresh][0].Text), tokenIn(t, m.sent[u.email][0].Text)
	verify := func(token string) int {
		return testSrv.POST("/api/v1/auth/email/verify", map[string]any{"token": token}).Code
	}

	assert.Equal(t, 400, reset(change, newTestPassword), "token ganti email bukan token reset")
	require.Equal(t, 200, verify(change))
	assert.Equal(t, 400, verify(change), "sekali pakai")
	assert.Equal(t, 400, reset(resetTok, newTestPassword), "token ke alamat lama dibatalkan")
	assert.True(t, emailVerified(t, u.id))
	assert.Equal(t, 401, u.login(testPassword), "email lama")
	u2 := u
	u2.email = fresh
	assert.Equal(t, 200, u2.login(testPassword))
	notice := runMail(t, u.email)
	require.Len(t, notice, 1, "alamat lama diberi tahu")
	assert.NotContains(t, notice[0].Text, "#token=")
}

func TestProfile_EmailChange_TakenAddressNotRevealed(t *testing.T) {
	taken, u := newLoginUser(t), newLoginUser(t)
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	w := testSrv.PATCH("/api/v1/users/me", map[string]any{"email": taken.email, "current_password": testPassword}, h)
	require.Equal(t, 200, w.Code, "sama dengan alamat yang belum dipakai")
	assert.Contains(t, w.Body.String(), `"pending_email":"`+taken.email)
	assert.Empty(t, runMail(t, taken.email))

	// Alamat dipakai akun lain setelah tautan dikirim → konflik saat konfirmasi, token tidak hangus.
	fresh := testhelper.UniqueEmail("rebut")
	require.Equal(t, 200, patchMe(map[string]any{"email": fresh, "current_password": testPassword}, h))
	token := tokenIn(t, runMail(t, fresh)[0].Text)
	mustCreateUser(t, fresh)
	assert.Equal(t, 409, testSrv.POST("/api/v1/auth/email/verify", map[string]any{"token": token}).Code)
	assert.Equal(t, 200, u.login(testPassword), "email lama tetap")
}

func TestProfile_EmailChange_WithPasswordChange(t *testing.T) {
	u := newLoginUser(t)
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	fresh := testhelper.UniqueEmail("keduanya")
	require.Equal(t, 200, patchMe(map[string]any{"email": fresh, "password": newTestPassword, "current_password": testPassword}, h))
	token := tokenIn(t, runMail(t, fresh)[0].Text)
	assert.Equal(t, 200, testSrv.POST("/api/v1/auth/email/verify", map[string]any{"token": token}).Code)
}

func TestProfile_EmailChange_LimitedAndMailDisabled(t *testing.T) {
	u := newLoginUser(t)
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	body := func() map[string]any {
		return map[string]any{"email": testhelper.UniqueEmail("x"), "current_password": testPassword}
	}
	limited := testSrv.MustDerive(testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, RecoveryPerIdentifier: 2}))
	assert.Equal(t, 200, limited.PATCH("/api/v1/users/me", body(), h).Code)
	assert.Equal(t, 200, limited.PATCH("/api/v1/users/me", body(), h).Code)
	assert.Equal(t, 429, limited.PATCH("/api/v1/users/me", body(), h).Code)
	assert.Equal(t, 422, testSrv.MustDerive(testhelper.WithMailDisabled()).PATCH("/api/v1/users/me", body(), h).Code)
}

// ── Diubah admin company ─────────────────────────────────────────────────────

func TestCompanyIdentifiers_Access(t *testing.T) {
	ownerH, ownerID, companyID := mustCompanyOwner(t)
	member, peer := mustAddMember(t, companyID), mustAddMember(t, companyID)
	body := func() map[string]any { return map[string]any{"username": uniqueUsername()} }
	patch := func(c, u string, h map[string]string) int {
		return testSrv.PATCH(identifiersPath(c, u), body(), h).Code
	}

	assert.Equal(t, 401, testSrv.PATCH(identifiersPath(companyID, member), body()).Code)
	assert.Equal(t, 403, patch(companyID, member, companyToken(peer, companyID)), "tanpa member.manage")
	strangerH, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 403, patch(companyID, member, strangerH))
	assert.Equal(t, 404, patch(companyID, uuid.NewString(), ownerH))
	assert.Equal(t, 404, patch(companyID, mustCreateUser(t, testhelper.UniqueEmail("x")), ownerH), "bukan member")
	assert.Equal(t, 403, patch(companyID, ownerID, ownerH), "diri sendiri lewat profil")
	solID := mustCreateSolution(t, testhelper.UniqueCode("ci"))
	assert.Equal(t, 403, patch(companyID, member, testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:read"), ""))))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:write"), ""))
	assert.Equal(t, 200, patch(companyID, member, svc))
	assert.Equal(t, 200, patch(companyID, member, ownerH))
	for name, bad := range map[string]map[string]any{"email": {"email": "x"}, "telepon": {"phone": "1"}, "username": {"username": "1a"}} {
		assert.Equal(t, 422, testSrv.PATCH(identifiersPath(companyID, member), bad, ownerH).Code, name)
	}
	taken := uniqueUsername()
	mustCreateMemberWith(t, companyID, map[string]any{"username": taken})
	assert.Equal(t, 409, testSrv.PATCH(identifiersPath(companyID, member), map[string]any{"username": taken}, ownerH).Code)
}

func TestCompanyIdentifiers_ProtectedTargets(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	solID := mustCreateSolution(t, testhelper.UniqueCode("ci"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:write"), ""))
	patch := func(u string, h map[string]string) int {
		return testSrv.PATCH(identifiersPath(companyID, u), map[string]any{"email": testhelper.UniqueEmail("ambil")}, h).Code
	}
	shared := mustAddMember(t, companyID)
	require.Equal(t, 201, testSrv.POST(membersPath(mustCreateCompany(t, adminHeader())), map[string]any{"user_id": shared}, adminHeader()).Code)
	assert.Equal(t, 403, patch(shared, ownerH), "dipakai company lain")

	boss := mustAddMember(t, companyID)
	console := roleIDByCode(t, mustSolutionID(t, testConsoleSolution), "company_admin")
	require.Equal(t, 201, testSrv.POST(assignPath(companyID, boss), map[string]any{"role_id": console}, adminHeader()).Code)
	assert.Equal(t, 403, patch(boss, svc), "token service pada company_admin")
	assert.Equal(t, 200, patch(boss, ownerH))

	admin := mustAddMember(t, companyID)
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE users SET is_platform_admin = TRUE WHERE id = $1`, admin)
	require.NoError(t, err)
	assert.Equal(t, 403, patch(admin, ownerH), "platform admin")
}

func TestCompanyIdentifiers_EmailChangeEffects(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newLoginUser(t)
	require.Equal(t, 201, testSrv.POST(membersPath(companyID), map[string]any{"user_id": u.id}, adminHeader()).Code)
	markVerified(t, u.id)
	token := mustForgotToken(t, u)

	local, e164 := uniquePhone()
	w := testSrv.PATCH(identifiersPath(companyID, u.id), map[string]any{"phone": local}, ownerH)
	require.Equal(t, 200, w.Code)
	assert.True(t, emailVerified(t, u.id), "ganti telepon tidak memengaruhi email")

	fresh := testhelper.UniqueEmail("koreksi")
	w = testSrv.PATCH(identifiersPath(companyID, u.id), map[string]any{"email": fresh}, ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got identifierData
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, fresh, *got.Email)
	assert.Equal(t, e164, *got.Phone)
	assert.Nil(t, got.EmailVerifiedAt, "email baru belum terverifikasi")
	assert.Equal(t, 400, reset(token, newTestPassword), "token lama dibatalkan")
	assert.Len(t, runMail(t, u.email), 1, "alamat lama diberi tahu")
	assert.Equal(t, 422, companyReset(companyID, u.id, "email", ownerH), "tidak bisa dikirim ke email yang belum terbukti")
}

// Pembatalan token tidak boleh hanya bergantung pada kecocokan alamat: link admin tidak punya
// alamat, dan email bisa kembali ke nilai semula.
func TestIdentifiers_EmailChangeInvalidatesEveryToken(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newLoginUser(t)
	require.Equal(t, 201, testSrv.POST(membersPath(companyID), map[string]any{"user_id": u.id}, adminHeader()).Code)
	setEmail := func(email string) {
		require.Equal(t, 200, testSrv.PATCH(identifiersPath(companyID, u.id), map[string]any{"email": email}, ownerH).Code)
	}

	link := mustResetLink(t, companyID, u.id, ownerH)
	setEmail(testhelper.UniqueEmail("a"))
	assert.Equal(t, 400, reset(link, newTestPassword), "link admin")

	setEmail(u.email)
	runMail(t, "") // buang pemberitahuan ke alamat lama
	token := mustForgotToken(t, u)
	setEmail(testhelper.UniqueEmail("b"))
	setEmail(u.email)
	assert.Equal(t, 400, reset(token, newTestPassword), "email kembali ke nilai semula")
}

// Token ganti email tidak berlaku untuk reset walau alamatnya sudah menjadi email akun.
func TestIdentifiers_EmailChangeTokenIsNotResetToken(t *testing.T) {
	u := newLoginUser(t)
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	fresh := testhelper.UniqueEmail("tujuan")
	require.Equal(t, 200, patchMe(map[string]any{"email": fresh, "current_password": testPassword}, h))
	token := tokenIn(t, runMail(t, fresh)[0].Text)
	_, err := testSrv.DB.ExecContext(context.Background(), `UPDATE users SET email = $2 WHERE id = $1`, u.id, fresh)
	require.NoError(t, err)
	assert.Equal(t, 400, reset(token, newTestPassword))
}
