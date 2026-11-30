package api_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/bootstrap"
	"platform-service/internal/testhelper"
)

const adminAuditPath = "/api/v1/admin/audit-logs"

func auditPath(companyID string) string { return companyPath(companyID) + "/audit-logs" }

type auditItem struct {
	ID         int64          `json:"id"`
	Action     string         `json:"action"`
	ActorType  string         `json:"actor_type"`
	ActorID    *string        `json:"actor_id"`
	ActorName  *string        `json:"actor_name"`
	CompanyID  *string        `json:"company_id"`
	SolutionID *string        `json:"solution_id"`
	TargetType *string        `json:"target_type"`
	TargetID   *string        `json:"target_id"`
	TargetName *string        `json:"target_name"`
	Metadata   map[string]any `json:"metadata"`
	IP         *string        `json:"ip"`
	UserAgent  *string        `json:"user_agent"`
	RequestID  *string        `json:"request_id"`
}

type auditPage struct {
	Data []auditItem `json:"data"`
	Meta struct {
		Total int64 `json:"total"`
	} `json:"meta"`
}

func auditList(t *testing.T, path string, q url.Values, h map[string]string) auditPage {
	t.Helper()
	w := testSrv.GET(path+"?"+q.Encode(), h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got auditPage
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	return got
}

// auditOf — catatan untuk satu target, terbaru dulu.
func auditOf(t *testing.T, action, targetID string) []auditItem {
	t.Helper()
	return auditList(t, adminAuditPath, url.Values{"action": {action}, "target_id": {targetID}, "limit": {"100"}}, adminHeader()).Data
}

func oneAudit(t *testing.T, action, targetID string) auditItem {
	t.Helper()
	got := auditOf(t, action, targetID)
	require.Len(t, got, 1, action)
	return got[0]
}

// auditAs — pencatatan tanpa target (mis. access.denied) berdasarkan pelaku.
func auditAs(t *testing.T, action, actorID string) auditPage {
	t.Helper()
	return auditList(t, adminAuditPath, url.Values{"action": {action}, "actor_id": {actorID}, "limit": {"100"}}, adminHeader())
}

// ── Baca ─────────────────────────────────────────────────────────────────────

func TestAudit_ListCompany_Access(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	strangerH, _, _ := mustCompanyOwner(t)
	member := mustAddMember(t, companyID)
	solID := mustCreateSolution(t, testhelper.UniqueCode("au"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:read", "users:write"), ""))
	assert.Equal(t, 401, testSrv.GET(auditPath(companyID)).Code)
	assert.Equal(t, 403, testSrv.GET(auditPath(companyID), strangerH).Code)
	assert.Equal(t, 403, testSrv.GET(auditPath(companyID), companyToken(member, companyID)).Code, "tanpa audit.read")
	assert.Equal(t, 403, testSrv.GET(auditPath(companyID), svc).Code, "token service")
	assert.Equal(t, 404, testSrv.GET(auditPath(uuid.NewString()), adminHeader()).Code)
	assert.Equal(t, 200, testSrv.GET(auditPath(companyID), ownerH).Code)
	// Pemegang audit.read di dua company: token hanya untuk company yang sedang aktif.
	bothH, bothID, first := mustCompanyOwner(t)
	second := mustCreateCompany(t, bothH)
	assert.Equal(t, 403, testSrv.GET(auditPath(second), companyToken(bothID, first)).Code)
	assert.Equal(t, 200, testSrv.GET(auditPath(second), companyToken(bothID, second)).Code)
	for _, bad := range []string{"actor_type=robot", "solution_id=x", "from=kemarin"} {
		code := testSrv.GET(auditPath(companyID)+"?"+bad, ownerH).Code
		assert.True(t, code == 400 || code == 422, "%s → %d", bad, code)
	}
}

func TestAudit_ListAll_Access(t *testing.T) {
	ownerH, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 401, testSrv.GET(adminAuditPath).Code)
	assert.Equal(t, 403, testSrv.GET(adminAuditPath, ownerH).Code)
	code := testSrv.GET(adminAuditPath+"?company_id=x", adminHeader()).Code
	assert.True(t, code == 400 || code == 422)
}

func TestAudit_ListCompany_OnlyOwnCompany(t *testing.T) {
	aH, _, a := mustCompanyOwner(t)
	_, _, b := mustCompanyOwner(t)
	mustCreateBranch(t, aH, a, testhelper.UniqueCode("br"))
	for _, q := range []url.Values{{}, {"company_id": {b}}} {
		page := auditList(t, auditPath(a), q, aH)
		assert.NotEmpty(t, page.Data)
		for _, it := range page.Data {
			assert.Equal(t, a, *it.CompanyID)
		}
	}
	got := auditList(t, adminAuditPath, url.Values{"company_id": {b}}, adminHeader())
	require.NotEmpty(t, got.Data)
	for _, it := range got.Data {
		assert.Equal(t, b, *it.CompanyID)
	}
}

func TestAudit_FiltersAndPagination(t *testing.T) {
	h, ownerID, companyID := mustCompanyOwner(t)
	for range 3 {
		mustCreateBranch(t, h, companyID, testhelper.UniqueCode("br"))
	}
	list := func(q url.Values) auditPage { return auditList(t, auditPath(companyID), q, h) }
	page := list(url.Values{"action": {"branch.created"}, "limit": {"2"}})
	assert.Equal(t, int64(3), page.Meta.Total)
	require.Len(t, page.Data, 2)
	assert.Greater(t, page.Data[0].ID, page.Data[1].ID, "terbaru dulu")
	asc := list(url.Values{"action": {"branch."}, "sort_type": {"asc"}})
	require.Len(t, asc.Data, 3)
	assert.Less(t, asc.Data[0].ID, asc.Data[1].ID)
	assert.Len(t, list(url.Values{"action": {"branch.created"}, "page": {"2"}, "limit": {"2"}}).Data, 1)
	assert.Empty(t, list(url.Values{"action": {"branch"}}).Data, "tanpa titik = kode persis")
	assert.Empty(t, list(url.Values{"action": {"%."}}).Data, "bukan pola LIKE")

	q := func(kv ...string) url.Values {
		v := url.Values{"action": {"branch."}}
		for i := 0; i < len(kv); i += 2 {
			v.Set(kv[i], kv[i+1])
		}
		return v
	}
	now := time.Now()
	for _, tt := range []struct {
		q    url.Values
		want int
	}{
		{q("actor_id", ownerID), 3}, {q("actor_id", uuid.NewString()), 0},
		{q("actor_type", "user"), 3}, {q("actor_type", "service"), 0},
		{q("target_type", "branch"), 3}, {q("target_type", "user"), 0},
		{q("target_id", *page.Data[0].TargetID), 1}, {q("solution_id", uuid.NewString()), 0},
		{q("from", now.Add(-time.Minute).Format(time.RFC3339)), 3}, {q("from", now.Add(time.Minute).Format(time.RFC3339)), 0},
		{q("to", now.Add(time.Minute).Format(time.RFC3339)), 3}, {q("to", now.Add(-time.Hour).Format(time.RFC3339)), 0},
	} {
		assert.Len(t, list(tt.q).Data, tt.want, "%v", tt.q)
	}
}

// Company melihat bahwa platform admin bertindak, tetapi bukan siapa dan dari mana.
func TestAudit_PlatformAdminMaskedForCompany(t *testing.T) {
	h, _, companyID := mustCompanyOwner(t)
	member := mustCreateUser(t, testhelper.UniqueEmail("m"))
	require.Equal(t, 201, testSrv.POSTFrom("198.51.100.4:1", membersPath(companyID), map[string]any{"user_id": member}, adminHeader()).Code)
	q := url.Values{"action": {"company_member.added"}, "target_id": {member}}
	got := auditList(t, auditPath(companyID), q, h).Data
	require.Len(t, got, 1)
	assert.Equal(t, "admin", got[0].ActorType)
	assert.Nil(t, got[0].ActorID)
	assert.Nil(t, got[0].ActorName)
	assert.Nil(t, got[0].IP)
	assert.Nil(t, got[0].UserAgent)
	assert.Nil(t, got[0].RequestID)

	full := auditList(t, auditPath(companyID), q, adminHeader()).Data
	require.Len(t, full, 1)
	require.NotNil(t, full[0].ActorID)
	assert.NotNil(t, full[0].ActorName)
	assert.NotNil(t, full[0].RequestID)
	assert.Equal(t, "198.51.100.4", *full[0].IP)
	assert.Empty(t, auditList(t, auditPath(companyID), url.Values{"actor_id": {*full[0].ActorID}}, h).Data, "tidak bisa ditebak lewat filter")
	assert.NotEmpty(t, auditList(t, auditPath(companyID), url.Values{"actor_id": {*full[0].ActorID}}, adminHeader()).Data)
}

// ── Pencatatan dari event ────────────────────────────────────────────────────

func TestAudit_RecordsActorOriginAndNames(t *testing.T) {
	h, ownerID, companyID := mustCompanyOwner(t)
	h["User-Agent"] = "Uji/1.0"
	u := newInvitee(t)
	mustInvite(t, companyID, u.id, h)
	got := oneAudit(t, "company_member.added", u.id)
	assert.Equal(t, "user", got.ActorType)
	assert.Equal(t, ownerID, *got.ActorID)
	assert.NotNil(t, got.ActorName)
	assert.NotNil(t, got.TargetName)
	assert.Equal(t, "Uji/1.0", *got.UserAgent)
	assert.Equal(t, "invited", got.Metadata["status"])

	require.Equal(t, 200, accept(companyID, u.h))
	up := oneAudit(t, "company_member.updated", u.id)
	assert.Equal(t, u.id, *up.ActorID, "pemilik akun yang menerima")
	require.Equal(t, 200, testSrv.DELETE(memberPath(companyID, u.id), h).Code)
	assert.Equal(t, ownerID, *oneAudit(t, "company_member.removed", u.id).ActorID)
}

func TestAudit_RolesAndAssignmentsByService(t *testing.T) {
	f := newAuthzFixture(t)
	w := testSrv.POST(assignPath(f.companyID, f.staffID), map[string]any{"role_id": f.hrAdmin}, f.svc)
	if w.Code == 403 { // fixture tanpa roles:write
		f.assign(t, f.hrAdmin, "", "")
	}
	a := oneAudit(t, "role_assignment.created", f.staffID)
	assert.Equal(t, f.companyID, *a.CompanyID)
	assert.Equal(t, f.hrAdmin, a.Metadata["role_id"])
	assert.NotEmpty(t, a.Metadata["role_code"])
	assert.NotEmpty(t, auditOf(t, "role.created", f.hrAdmin))
	perms := auditOf(t, "role.permissions_changed", f.hrAdmin)
	require.NotEmpty(t, perms)
	assert.NotEmpty(t, perms[0].Metadata["permissions"])
}

func TestAudit_ServiceActor(t *testing.T) {
	_, _, companyID := mustCompanyOwner(t)
	solID := mustCreateSolution(t, testhelper.UniqueCode("au"))
	c := mustCreateClient(t, solID, "users:write")
	svc := testhelper.BearerHeader(mustServiceToken(t, c, ""))
	u := newInvitee(t)
	mustInvite(t, companyID, u.id, svc)
	got := oneAudit(t, "company_member.added", u.id)
	assert.Equal(t, "service", got.ActorType)
	assert.Equal(t, c.ClientID, *got.ActorID)
	assert.NotNil(t, got.ActorName)
}

// Transaksi gagal → tidak ada catatan.
func TestAudit_RolledBackWithChange(t *testing.T) {
	h, _, companyID := mustCompanyOwner(t)
	username := uniqueUsername()
	mustCreateMemberWith(t, companyID, map[string]any{"username": username})
	count := func() int64 {
		return auditList(t, auditPath(companyID), url.Values{"action": {"user.created"}}, h).Meta.Total
	}
	before := count()
	require.Equal(t, 409, testSrv.POST(usersPath(companyID), map[string]any{"name": "X", "username": username, "password": testPassword}, h).Code)
	assert.Equal(t, before, count())
}

// ── Login ────────────────────────────────────────────────────────────────────

func TestAudit_LoginSuccess(t *testing.T) {
	u := newLoginUser(t)
	tok := mustLogin(t, u.email, u.code)
	got := oneAudit(t, "auth.login", u.id)
	assert.Equal(t, "user", got.ActorType)
	assert.Equal(t, u.id, *got.ActorID)
	assert.Equal(t, tok.SessionID, got.Metadata["session_id"])
	assert.NotNil(t, got.SolutionID)
	assert.Nil(t, got.CompanyID)

	ownerH, ownerID, companyID := mustCompanyOwner(t)
	var email string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT email FROM users WHERE id = $1`, ownerID).Scan(&email))
	mustLogin(t, email, testConsoleSolution)
	logs := auditList(t, auditPath(companyID), url.Values{"action": {"auth.login"}, "target_id": {ownerID}}, ownerH).Data
	assert.Len(t, logs, 1, "login yang langsung masuk company terlihat di company itu")
}

func TestAudit_LoginFailedAndLocked(t *testing.T) {
	u := newLoginUser(t)
	w := testSrv.POSTFrom("203.0.113.7:1234", "/api/v1/auth/login", u.body("Salah-Password-1"))
	require.Equal(t, 401, w.Code)
	got := oneAudit(t, "auth.login_failed", u.id)
	assert.Equal(t, "anonymous", got.ActorType)
	assert.Nil(t, got.ActorID)
	assert.Nil(t, got.CompanyID)
	assert.Equal(t, "203.0.113.7", *got.IP)
	for range 5 {
		u.login("Salah-Password-1")
	}
	assert.Len(t, auditOf(t, "auth.login_failed", u.id), 5)
	assert.Len(t, auditOf(t, "auth.login_locked", u.id), 1)
	assert.Empty(t, auditOf(t, "auth.login", u.id))
}

func TestAudit_LoginUnknownAccount(t *testing.T) {
	ip := "203.0.113.99"
	typed := "PasswordSalahKolom-" + uuid.NewString()
	w := testSrv.POSTFrom(ip+":1", "/api/v1/auth/login", map[string]any{"identifier": typed, "password": typed + "x", "solution": testConsoleSolution})
	require.Equal(t, 401, w.Code)
	var n, leaked int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_logs WHERE ip = $1 AND action = 'auth.login_failed' AND target_id IS NULL`, ip).Scan(&n))
	assert.Equal(t, 1, n)
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_logs a WHERE a::text ILIKE '%' || $1 || '%'`, typed).Scan(&leaked))
	assert.Zero(t, leaked)
}

func TestAudit_LoginInactiveUser(t *testing.T) {
	u := newLoginUser(t)
	testhelper.SetUserStatus(t, testSrv.DB, u.id, "suspended")
	require.Equal(t, 403, u.login(testPassword))
	assert.Equal(t, "user_not_active", oneAudit(t, "auth.login_failed", u.id).Metadata["reason"])
}

func TestAudit_SSOReuseAndRevoke(t *testing.T) {
	console, userID, _ := mustConsoleMember(t)
	sso := mustSSOSession(t, console)
	got := oneAudit(t, "auth.sso_login", userID)
	assert.Equal(t, sso.SessionID, got.Metadata["session_id"])
	assert.Equal(t, userID, *got.ActorID)

	require.Equal(t, 200, refreshCode(console.RefreshToken))
	ageRotations(t, console.SessionID)
	require.Equal(t, 401, refreshCode(console.RefreshToken))
	assert.Equal(t, "anonymous", oneAudit(t, "auth.refresh_token_reused", userID).ActorType)
	rev := oneAudit(t, "user.sessions_revoked", userID)
	assert.Equal(t, "refresh_token_reuse", rev.Metadata["reason"])
	assert.Equal(t, float64(2), rev.Metadata["count"])
}

// ── Akun ─────────────────────────────────────────────────────────────────────

func TestAudit_PasswordLifecycle(t *testing.T) {
	ownerH, ownerID, companyID := mustCompanyOwner(t)
	username := uniqueUsername()
	got := mustCreateNoPassword(t, companyID, map[string]any{"username": username}, ownerH)
	created := oneAudit(t, "user.created", got.UserID)
	assert.Equal(t, companyID, *created.CompanyID)
	act := oneAudit(t, "user.activation_issued", got.UserID)
	assert.Equal(t, "link", act.Metadata["delivery"])
	assert.Equal(t, ownerID, *act.ActorID)

	require.Equal(t, 200, reset(tokenIn(t, *got.Activation.Link), testPassword))
	changed := oneAudit(t, "user.password_changed", got.UserID)
	assert.Equal(t, "activation", changed.Metadata["method"])
	assert.Equal(t, got.UserID, *changed.ActorID)
	assert.Equal(t, companyID, *changed.CompanyID)

	link := mustResetLink(t, companyID, got.UserID, ownerH)
	assert.Equal(t, "link", oneAudit(t, "user.password_reset_issued", got.UserID).Metadata["delivery"])
	require.Equal(t, 200, reset(link, newTestPassword))
	assert.Equal(t, "password_reset", auditOf(t, "user.password_changed", got.UserID)[0].Metadata["method"])

	w := testSrv.POST("/api/v1/auth/login", map[string]any{"identifier": username, "password": newTestPassword, "solution": testConsoleSolution})
	h := testhelper.BearerHeader(decodeTokens(w.Body.Bytes()).AccessToken)
	require.Equal(t, 422, testSrv.PATCH("/api/v1/users/me", map[string]any{"password": "PasswordKetiga-3", "current_password": "salah"}, h).Code)
	assert.Equal(t, false, oneAudit(t, "user.password_check_failed", got.UserID).Metadata["locked"])
	require.Equal(t, 200, testSrv.PATCH("/api/v1/users/me", map[string]any{"password": "PasswordKetiga-3", "current_password": newTestPassword}, h).Code)
	last := auditOf(t, "user.password_changed", got.UserID)
	require.Len(t, last, 3)
	assert.Equal(t, "password_changed", last[0].Metadata["method"])
	assert.Nil(t, last[0].CompanyID)

	// Tidak ada secret maupun identifier di kolom mana pun.
	for _, secret := range []string{username, testPassword, newTestPassword, "PasswordKetiga-3", link, tokenIn(t, *got.Activation.Link)} {
		var n int
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_logs a WHERE strpos(a::text, $1) > 0`, secret).Scan(&n))
		assert.Zero(t, n)
	}
}

func TestAudit_EmailFlows(t *testing.T) {
	u := newInvitee(t)
	forgot(u.email)
	msgs := runMail(t, u.email)
	require.Len(t, msgs, 1)
	issued := oneAudit(t, "user.password_reset_issued", u.id)
	assert.Equal(t, "system", issued.ActorType)
	assert.Nil(t, issued.CompanyID)
	assert.Equal(t, "email", issued.Metadata["delivery"])

	next := testhelper.UniqueEmail("ganti")
	require.Equal(t, 200, testSrv.PATCH("/api/v1/users/me", map[string]any{"email": next, "current_password": testPassword}, u.h).Code)
	oneAudit(t, "user.email_change_requested", u.id)
	token := tokenIn(t, runMail(t, next)[0].Text)
	require.Equal(t, 200, testSrv.POST("/api/v1/auth/email/verify", map[string]any{"token": token}).Code)
	ch := oneAudit(t, "user.identifiers_changed", u.id)
	assert.Equal(t, []any{"email"}, ch.Metadata["fields"])
	assert.Equal(t, u.id, *ch.ActorID)
	oneAudit(t, "user.email_verified", u.id)
}

func TestAudit_IdentifiersByCompany(t *testing.T) {
	ownerH, ownerID, companyID := mustCompanyOwner(t)
	m := mustCreateMemberWith(t, companyID, map[string]any{"username": uniqueUsername()})
	_, phone := uniquePhone()
	patch := func(body map[string]any) int {
		return testSrv.PATCH(identifiersPath(companyID, m.UserID), body, ownerH).Code
	}
	require.Equal(t, 200, patch(map[string]any{"phone": phone, "username": uniqueUsername()}))
	got := oneAudit(t, "user.identifiers_changed", m.UserID)
	assert.Equal(t, []any{"phone", "username"}, got.Metadata["fields"])
	assert.Equal(t, companyID, *got.CompanyID)
	assert.Equal(t, ownerID, *got.ActorID)
	require.Equal(t, 200, patch(map[string]any{"phone": phone}))
	assert.Len(t, auditOf(t, "user.identifiers_changed", m.UserID), 1, "tidak berubah = tidak dicatat")
}

func TestAudit_AdminUserChanges(t *testing.T) {
	id := mustCreateUser(t, testhelper.UniqueEmail("au"))
	assert.Equal(t, "admin", oneAudit(t, "user.created", id).ActorType)
	path := "/api/v1/users/" + id
	require.Equal(t, 200, testSrv.PATCH(path, map[string]any{"is_platform_admin": true, "password": newTestPassword}, adminHeader()).Code)
	assert.Equal(t, true, oneAudit(t, "user.platform_admin_changed", id).Metadata["is_platform_admin"])
	assert.Equal(t, "password_reset", oneAudit(t, "user.password_changed", id).Metadata["method"])
	require.Equal(t, 200, testSrv.PATCH(path, map[string]any{"is_platform_admin": true}, adminHeader()).Code)
	assert.Len(t, auditOf(t, "user.platform_admin_changed", id), 1)
	require.Equal(t, 200, testSrv.PATCH(path+"/status", map[string]any{"status": "suspended"}, adminHeader()).Code)
	assert.Equal(t, "suspended", oneAudit(t, "user.status_changed", id).Metadata["status"])
}

// ── Client, solution, webhook ────────────────────────────────────────────────

func TestAudit_ClientLifecycle(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("au"))
	assert.Equal(t, "active", oneAudit(t, "solution.created", solID).Metadata["status"])
	require.Equal(t, 200, testSrv.PATCH("/api/v1/solutions/"+solID, map[string]any{"redirect_uris": []string{"https://a.example.test/cb"}}, adminHeader()).Code)
	assert.Equal(t, []any{"https://a.example.test/cb"}, oneAudit(t, "solution.updated", solID).Metadata["redirect_uris"])

	c := mustCreateClient(t, solID, "users:read")
	var id string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT id FROM solution_clients WHERE client_id = $1`, c.ClientID).Scan(&id))
	got := oneAudit(t, "client.created", id)
	assert.Equal(t, []any{"users:read"}, got.Metadata["scopes"])
	assert.Equal(t, solID, *got.SolutionID)
	token := func(secret string) int {
		return testSrv.POSTForm("/api/v1/oauth/token", url.Values{"grant_type": {"client_credentials"}, "client_id": {c.ClientID}, "client_secret": {secret}}).Code
	}
	assert.Equal(t, 401, token("salah"))
	assert.Equal(t, "anonymous", oneAudit(t, "auth.client_failed", id).ActorType)

	cp := clientPath(id)
	require.Equal(t, 200, testSrv.PATCH(cp, map[string]any{"scopes": []string{"users:read", "org:read"}}, adminHeader()).Code)
	oneAudit(t, "client.updated", id)
	require.Equal(t, 200, testSrv.POST(cp+"/rotate-secret", nil, adminHeader()).Code)
	oneAudit(t, "client.secret_rotated", id)
	for range 2 {
		require.Equal(t, 200, testSrv.POST(cp+"/revoke", nil, adminHeader()).Code)
	}
	oneAudit(t, "client.revoked", id)
	assert.Equal(t, 401, token(c.ClientSecret))
	assert.Len(t, auditOf(t, "auth.client_failed", id), 2)
	var leaked int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_logs a WHERE strpos(a::text, $1) > 0`, c.ClientSecret).Scan(&leaked))
	assert.Zero(t, leaked)
}

func TestAudit_WebhookHostOnly(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("au"))
	wh := mustCreateWebhook(t, solID, "http://127.0.0.1:1/hook/token-rahasia?k=rahasia", "company.updated")
	got := oneAudit(t, "webhook_endpoint.created", wh.ID)
	assert.Equal(t, "127.0.0.1:1", got.Metadata["host"])
	assert.NotContains(t, fmt.Sprint(got.Metadata), "rahasia")
}

// ── Penolakan ────────────────────────────────────────────────────────────────

func TestAudit_AccessDenied(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	_, _, other := mustCompanyOwner(t)
	member := mustAddMember(t, companyID)
	h := companyToken(member, companyID)
	body := map[string]any{"name": "X", "code": "XX"}
	require.Equal(t, 403, testSrv.POST(companyPath(companyID)+"/branches", body, h).Code)
	require.Equal(t, 403, testSrv.POST(companyPath(other)+"/branches", body, h).Code)
	require.Equal(t, 403, testSrv.GET(adminAuditPath, h).Code, "baca tidak dicatat")
	got := auditAs(t, "access.denied", member)
	require.Equal(t, int64(2), got.Meta.Total)
	for _, it := range got.Data {
		assert.Equal(t, companyID, *it.CompanyID, "company dari token, bukan path")
		assert.Equal(t, "/api/v1/companies/:companyId/branches", it.Metadata["route"])
		assert.Equal(t, "POST", it.Metadata["method"])
		assert.NotEmpty(t, it.Metadata["reason"])
	}
	assert.Len(t, auditList(t, auditPath(companyID), url.Values{"action": {"access.denied"}}, ownerH).Data, 2)
	assert.Empty(t, auditList(t, adminAuditPath, url.Values{"action": {"access.denied"}, "company_id": {other}}, adminHeader()).Data)
	// Gagal validasi dan 404 bukan penolakan akses.
	require.Equal(t, 422, testSrv.POST(companyPath(companyID)+"/branches", map[string]any{}, ownerH).Code)
}

func TestAudit_AccessDenied_LimitedPerActor(t *testing.T) {
	user := uuid.NewString()
	h := testhelper.BearerHeader(testSrv.Auth.Issue(principalUser(user, "")))
	for range 125 {
		require.Equal(t, 403, testSrv.POST("/api/v1/solutions", map[string]any{}, h).Code)
	}
	n := auditAs(t, "access.denied", user).Meta.Total
	// Jendela tetap per jam: pergantian jam di tengah test paling banyak menggandakan jatah.
	assert.GreaterOrEqual(t, n, int64(60))
	assert.Less(t, n, int64(125))
}

func TestAudit_LicenseManagedNotRecorded(t *testing.T) {
	user := uuid.NewString()
	p := principalUser(user, "")
	p.IsPlatformAdmin = true
	h := testhelper.BearerHeader(testSrv.Auth.Issue(p))
	require.Equal(t, 403, testOnPremSrv.POST("/api/v1/solutions", map[string]any{"code": "x", "name": "x"}, h).Code)
	assert.Zero(t, auditAs(t, "access.denied", user).Meta.Total)
}

// User agent rusak tidak boleh menggagalkan login.
func TestAudit_BrokenUserAgent(t *testing.T) {
	u := newLoginUser(t)
	w := testSrv.POST("/api/v1/auth/login", u.body("Salah-Password-1"), map[string]string{"User-Agent": "bad\xff\xfeua"})
	require.Equal(t, 401, w.Code)
	assert.Equal(t, "badua", *oneAudit(t, "auth.login_failed", u.id).UserAgent)
}

// ── Hanya tambah & retensi ───────────────────────────────────────────────────

func TestAudit_AppendOnly(t *testing.T) {
	ctx := context.Background()
	u := newLoginUser(t)
	u.login("Salah-Password-1")
	id := oneAudit(t, "auth.login_failed", u.id).ID
	for _, q := range []string{
		`UPDATE audit_logs SET action = 'x' WHERE id = $1`, `DELETE FROM audit_logs WHERE id = $1`,
	} {
		_, err := testSrv.DB.ExecContext(ctx, q, id)
		assert.ErrorContains(t, err, "hanya boleh ditambah", q)
	}
	_, err := testSrv.DB.ExecContext(ctx, `TRUNCATE audit_logs`)
	assert.ErrorContains(t, err, "hanya boleh ditambah")

	// Izin retensi pun tidak berlaku untuk catatan baru atau UPDATE.
	for _, q := range []string{`DELETE FROM audit_logs WHERE id = $1`, `UPDATE audit_logs SET action = 'x' WHERE id = $1`} {
		tx, err := testSrv.DB.BeginTx(ctx, &sql.TxOptions{})
		require.NoError(t, err)
		_, err = tx.ExecContext(ctx, `SET LOCAL platform.audit_retention = 'on'`)
		require.NoError(t, err)
		_, err = tx.ExecContext(ctx, q, id)
		assert.ErrorContains(t, err, "hanya boleh ditambah")
		require.NoError(t, tx.Rollback())
	}
}

func TestAudit_Retention(t *testing.T) {
	ctx := context.Background()
	key := testhelper.UniqueCode("ret")
	insert := func(age string) {
		_, err := testSrv.DB.ExecContext(ctx, `INSERT INTO audit_logs (actor_type, action, created_at) VALUES ('system', $1, NOW() - $2::interval)`, key, age)
		require.NoError(t, err)
	}
	count := func() (n int) {
		require.NoError(t, testSrv.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = $1`, key).Scan(&n))
		return n
	}
	insert("400 days")
	_, err := testSrv.DB.ExecContext(ctx, `DELETE FROM audit_logs WHERE action = $1`, key)
	require.ErrorContains(t, err, "hanya boleh ditambah", "catatan lama pun hanya lewat job retensi")
	insert("366 days")
	insert("364 days")
	insert("0 days")
	cfg := *testSrv.Config
	cfg.App.AuditRetention = 0
	n, err := bootstrap.NewAuditLogCleaner(&cfg, testSrv.DB).Clean(ctx, time.Now())
	require.NoError(t, err)
	assert.Zero(t, n, "0 = selamanya")

	cfg.App.AuditRetention = 365 * 24 * time.Hour
	_, err = bootstrap.NewAuditLogCleaner(&cfg, testSrv.DB).Clean(ctx, time.Now())
	require.NoError(t, err)
	assert.Equal(t, 2, count())

	// Lebih dari satu batch.
	_, err = testSrv.DB.ExecContext(ctx, `INSERT INTO audit_logs (actor_type, action, created_at) SELECT 'system', $1, NOW() - interval '500 days' FROM generate_series(1, 5001)`, key)
	require.NoError(t, err)
	_, err = bootstrap.NewAuditLogCleaner(&cfg, testSrv.DB).Clean(ctx, time.Now())
	require.NoError(t, err)
	assert.Equal(t, 2, count())
}

func TestAudit_CompanyResetByEmail(t *testing.T) {
	ownerH, ownerID, companyID := mustCompanyOwner(t)
	m := mustCreateMemberWith(t, companyID, map[string]any{"email": testhelper.UniqueEmail("rs")})
	markVerified(t, m.UserID)
	require.Equal(t, 200, companyReset(companyID, m.UserID, "email", ownerH))
	got := oneAudit(t, "user.password_reset_issued", m.UserID)
	assert.Equal(t, "email", got.Metadata["delivery"])
	assert.Equal(t, ownerID, *got.ActorID)
	assert.Equal(t, companyID, *got.CompanyID)
}

func TestAudit_UnknownClient(t *testing.T) {
	ua, typed := uuid.NewString(), uuid.NewString()
	w := testSrv.POSTForm("/api/v1/oauth/token", url.Values{"grant_type": {"client_credentials"}, "client_id": {typed}, "client_secret": {"x"}},
		map[string]string{"User-Agent": ua})
	require.Equal(t, 401, w.Code)
	var row string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT a::text FROM audit_logs a WHERE user_agent = $1 AND action = 'auth.client_failed' AND target_id IS NULL`, ua).Scan(&row))
	assert.NotContains(t, row, typed)
}
