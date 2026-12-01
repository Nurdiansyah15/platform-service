package api_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

const keySubscriptionRequired = "SUBSCRIPTION_REQUIRED"

func setGate(t *testing.T, solutionID, mode string) {
	t.Helper()
	exec(t, `UPDATE solutions SET access_mode = $2 WHERE id = $1`, solutionID, mode)
}

// gateFixture — company dengan satu member yang memegang role, pada solution ber-gate yang dilanggan.
type gateFixture struct {
	sso                                    ssoSolution
	companyID, userID, email, role, custom string
	plan, subID, assignment                string
	console                                tokenPair
	svc                                    map[string]string
	client                                 clientCredentials
}

func newGateFixture(t *testing.T) gateFixture {
	t.Helper()
	f := gateFixture{sso: mustCreateSSOSolution(t)}
	f.console, f.userID, f.companyID = mustConsoleMember(t)
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT email FROM users WHERE id = $1`, f.userID).Scan(&f.email))
	f.plan = mustCreatePlan(t, f.sso.ID, "basic", map[string]any{"is_default": true})
	f.subID = mustSubscribe(t, f.companyID, f.plan)
	mustSync(t, f.sso.ID, adminHeader(), catalog("v1", [2]string{"x.read", "R"}))
	f.role = mustCreateRole(t, solutionRolesPath(f.sso.ID), "reader", adminHeader())
	require.Equal(t, 200, testSrv.PUT(rolePermissionsPath(f.role), permsBody([]string{"x.read"}), adminHeader()).Code)
	f.custom = mustCreateRole(t, companyRolesPath(f.companyID, f.sso.ID), "custom", adminHeader())
	f.assignment = f.give(t, f.userID)
	f.client = mustCreateClient(t, f.sso.ID, "authz:check", "roles:write", "users:read", "users:write", "org:read", "org:write", "entitlements:read", "usage:write")
	f.svc = testhelper.BearerHeader(mustServiceToken(t, f.client, ""))
	setGate(t, f.sso.ID, "subscription")
	return f
}

func (f gateFixture) give(t *testing.T, userID string) string {
	t.Helper()
	w := testSrv.POST(assignPath(f.companyID, userID), map[string]any{"role_id": f.role}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var got struct {
		ID string `json:"id"`
	}
	testhelper.DecodeBody(t, w, &got)
	return got.ID
}

func (f gateFixture) member(t *testing.T) string {
	t.Helper()
	id := mustCreateUser(t, testhelper.UniqueEmail("gate"))
	require.Equal(t, 201, testSrv.POST(membersPath(f.companyID), map[string]any{"user_id": id}, adminHeader()).Code)
	return id
}

// level menempatkan langganan pada tingkat akses dan memastikan entitlement melaporkan hal yang sama.
func (f gateFixture) level(t *testing.T, want string) {
	t.Helper()
	status, ago := "active", -30*24*time.Hour
	switch want {
	case "read_only":
		status, ago = "past_due", 10*24*time.Hour
	case "none":
		status, ago = "past_due", 40*24*time.Hour
	}
	exec(t, `UPDATE subscriptions SET status = $2 WHERE id = $1`, f.subID, status)
	endPeriod(t, f.subID, ago)
	require.Equal(t, want, accessMode(t, subFixture{companyID: f.companyID, solutionID: f.sso.ID}))
}

func (f gateFixture) check(t *testing.T) bool {
	t.Helper()
	w := testSrv.POST("/api/v1/authz/check", map[string]any{"company_id": f.companyID, "user_id": f.userID, "permission": "x.read"}, f.svc)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got checkResult
	testhelper.DecodeBody(t, w, &got)
	return got.Allowed
}

func (f gateFixture) effective(t *testing.T) int {
	t.Helper()
	w := testSrv.GET("/api/v1/companies/"+f.companyID+"/users/"+f.userID+"/effective-permissions?solution_id="+f.sso.ID, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got []map[string]any
	testhelper.DecodeBody(t, w, &got)
	return len(got)
}

func (f gateFixture) holders(t *testing.T) int {
	t.Helper()
	return len(listHolders(t, holdersPath(f.companyID, "permission", "x.read", "solution_id", f.sso.ID), adminHeader()))
}

func (f gateFixture) selectable(t *testing.T, tok tokenPair) map[string]bool {
	t.Helper()
	w := testSrv.GET("/api/v1/auth/companies", testhelper.BearerHeader(tok.AccessToken))
	require.Equal(t, 200, w.Code, w.Body.String())
	var list []struct {
		ID       string `json:"id"`
		Required bool   `json:"subscription_required"`
	}
	testhelper.DecodeBody(t, w, &list)
	out := map[string]bool{}
	for _, it := range list {
		out[it.ID] = it.Required
	}
	return out
}

func (f gateFixture) app(t *testing.T, id string) any {
	t.Helper()
	var list []map[string]any
	testhelper.DecodeBody(t, testSrv.GET("/api/v1/auth/apps", testhelper.BearerHeader(f.console.AccessToken)), &list)
	for _, a := range list {
		if a["id"] == id {
			return a["subscription_required"]
		}
	}
	return "tidak tampil"
}

// ── Login, company, dan SSO ───────────────────────────────────────────────────

func TestGate_Auth_PerLevel(t *testing.T) {
	f := newGateFixture(t)
	for _, level := range []string{"full", "read_only", "none"} {
		t.Run(level, func(t *testing.T) {
			f.level(t, level)
			allowed := level != "none"

			tok := mustLogin(t, f.email, f.sso.Code)
			assert.Equal(t, allowed, tok.CompanyID != nil, "login satu company")

			sel := f.selectable(t, tok)
			require.Contains(t, sel, f.companyID, "company selalu tampil")
			assert.Equal(t, !allowed, sel[f.companyID])

			w := testSrv.POST("/api/v1/auth/switch-company", map[string]any{"company_id": f.companyID}, testhelper.BearerHeader(tok.AccessToken))
			if allowed {
				assert.Equal(t, 200, w.Code, w.Body.String())
			} else {
				assert.Equal(t, 403, w.Code, w.Body.String())
				assertErrorKey(t, w, keySubscriptionRequired)
				assert.Contains(t, w.Body.String(), `"error_code":"SUBSCRIPTION_REQUIRED"`)
			}

			verifier, challenge := pkcePair(t)
			for name, extra := range map[string]string{"company aktif console": "", "company diminta": f.companyID} {
				body := authorizeBody(f.sso, challenge)
				if extra != "" {
					body["company_id"] = extra
				}
				w = testSrv.POST("/api/v1/auth/authorize", body, testhelper.BearerHeader(f.console.AccessToken))
				if !allowed {
					assert.Equal(t, 403, w.Code, name)
					assertErrorKey(t, w, keySubscriptionRequired)
					continue
				}
				require.Equal(t, 200, w.Code, name+w.Body.String())
				var a authorizeData
				testhelper.DecodeBody(t, w, &a)
				assert.Equal(t, 200, testSrv.POST("/api/v1/auth/token-exchange", exchangeBody(a.Code, verifier, f.sso.RedirectURI)).Code, name)
			}
			assert.Equal(t, !allowed, f.app(t, f.sso.ID))
		})
	}
}

// Gate dan entitlement menghitung akses dari keadaan yang sama.
func TestGate_MatchesEntitlement(t *testing.T) {
	f := newGateFixture(t)
	// Login sebelum menjadi member, sehingga sesinya tanpa company dan tidak ikut terlepas.
	email := testhelper.UniqueEmail("gate")
	user := mustCreateUser(t, email)
	other := mustLogin(t, email, f.sso.Code)
	require.Equal(t, 201, testSrv.POST(membersPath(f.companyID), map[string]any{"user_id": user}, adminHeader()).Code)
	const day = 24 * time.Hour
	for _, tc := range []struct {
		name, set string
		ago       time.Duration
		want      string
	}{
		{"diperpanjang otomatis", `status = 'active'`, 60 * day, "full"},
		{"kontrak habis", `status = 'active', auto_renew = FALSE`, 60 * day, "none"},
		{"kontrak dengan plan terjadwal", `status = 'active', auto_renew = FALSE, pending_plan_id = plan_id, pending_cycle_id = plan_cycle_id`, 60 * day, "full"},
		{"batal terjadwal", `status = 'active', cancel_at_period_end = TRUE`, day, "none"},
		{"past_due dijeda", `status = 'past_due', paused_at = NOW() - INTERVAL '58 days'`, 60 * day, "full"},
		{"trial habis", `status = 'trialing', trial_ends_at = NOW()`, day, "read_only"},
		{"trial habis, dipilih lalu dibatalkan", `status = 'trialing', trial_ends_at = NOW(), convert_after_trial = TRUE, cancel_at_period_end = TRUE`, day, "none"},
		{"canceled", `status = 'canceled', canceled_at = NOW()`, -day, "none"},
		{"expired", `status = 'expired'`, -day, "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec(t, `UPDATE subscriptions SET status = 'active', auto_renew = TRUE, pending_plan_id = NULL, pending_cycle_id = NULL,
				cancel_at_period_end = FALSE, paused_at = NULL, trial_ends_at = NULL, convert_after_trial = FALSE, canceled_at = NULL WHERE id = $1`, f.subID)
			exec(t, `UPDATE subscriptions SET `+tc.set+` WHERE id = $1`, f.subID)
			endPeriod(t, f.subID, tc.ago)
			require.Equal(t, tc.want, accessMode(t, subFixture{companyID: f.companyID, solutionID: f.sso.ID}))
			assert.Equal(t, tc.want == "none", f.selectable(t, other)[f.companyID])
			assert.Equal(t, tc.want == "none", mustPreview(t, f.sso.ID).BlockedTotal == 1)
		})
	}
}

// Langganan berakhir di antara authorize dan tukar kode.
func TestGate_ExchangeCode(t *testing.T) {
	f := newGateFixture(t)
	verifier, challenge := pkcePair(t)
	a := mustAuthorize(t, f.console.AccessToken, authorizeBody(f.sso, challenge))
	f.level(t, "none")
	w := testSrv.POST("/api/v1/auth/token-exchange", exchangeBody(a.Code, verifier, f.sso.RedirectURI))
	assert.Equal(t, 400, w.Code, w.Body.String())
	assertErrorKey(t, w, "DOMAIN_AUTH_INVALID_GRANT")
}

func TestGate_RunningSession(t *testing.T) {
	f := newGateFixture(t)
	for _, level := range []string{"full", "read_only", "none"} {
		t.Run(level, func(t *testing.T) {
			f.level(t, "full")
			tok := mustLogin(t, f.email, f.sso.Code)
			require.NotNil(t, tok.CompanyID)
			f.level(t, level)
			allowed := level != "none"

			code := testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(tok.AccessToken)).Code
			var in struct {
				Active bool `json:"active"`
			}
			require.NoError(t, json.Unmarshal(introspect(f.client, tok.AccessToken).Body.Bytes(), &in))
			assert.Equal(t, allowed, in.Active, "introspeksi")
			w := testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": tok.RefreshToken})
			require.Equal(t, 200, w.Code, w.Body.String())
			next := decodeTokens(w.Body.Bytes())
			if allowed {
				assert.Equal(t, 200, code)
				assert.NotNil(t, next.CompanyID)
				return
			}
			assert.Equal(t, 401, code, "validasi token")
			assert.Nil(t, next.CompanyID, "sesi dilepas dari company")
			assert.Equal(t, 200, testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(next.AccessToken)).Code)
		})
	}
}

// Company yang akan dipasangi plan default tidak ditandai, agar tetap dapat dipilih.
func TestGate_AutoSubscribe(t *testing.T) {
	f := newAutoFixture(t)
	var list []map[string]any
	testhelper.DecodeBody(t, testSrv.GET("/api/v1/auth/companies", testhelper.BearerHeader(f.tok.AccessToken)), &list)
	require.Len(t, list, 1)
	assert.Equal(t, false, list[0]["subscription_required"])

	tok := mustLogin(t, f.email, f.code)
	require.NotNil(t, tok.CompanyID, "login langsung memasang plan default")
	assert.Equal(t, 1, countEventsBySolution(t, "subscription.created", f.solutionID))

	// Yang pernah berlangganan tidak dipasangi lagi, jadi ditandai.
	h := newAutoFixture(t)
	mustPostSub(t, mustSubscribe(t, h.companyID, h.free), "cancel", nil)
	testhelper.DecodeBody(t, testSrv.GET("/api/v1/auth/companies", testhelper.BearerHeader(h.tok.AccessToken)), &list)
	assert.Equal(t, true, list[0]["subscription_required"])

	// Tanpa pemasangan otomatis, company ditandai.
	g := newAutoFixture(t)
	for _, q := range []string{
		`UPDATE solutions SET auto_subscribe = FALSE WHERE id = $1`,
		`UPDATE solutions SET auto_subscribe = TRUE WHERE id = $1`,
		`UPDATE plans SET is_default = FALSE WHERE solution_id = $1`,
	} {
		exec(t, q, g.solutionID)
		testhelper.DecodeBody(t, testSrv.GET("/api/v1/auth/companies", testhelper.BearerHeader(g.tok.AccessToken)), &list)
		assert.Equal(t, q != `UPDATE solutions SET auto_subscribe = TRUE WHERE id = $1`, list[0]["subscription_required"], q)
	}
}

// ── Otorisasi ─────────────────────────────────────────────────────────────────

func TestGate_Authz_PerLevel(t *testing.T) {
	f := newGateFixture(t)
	for _, level := range []string{"full", "read_only", "none"} {
		t.Run(level, func(t *testing.T) {
			user := f.member(t)
			f.level(t, level)
			allowed := level != "none"
			assert.Equal(t, allowed, f.check(t))
			assert.Equal(t, allowed, f.effective(t) == 1)
			assert.Equal(t, allowed, f.holders(t) > 0)

			w := testSrv.POST(assignPath(f.companyID, user), map[string]any{"role_id": f.role}, adminHeader())
			bulk := testSrv.POST(bulkPath(f.companyID), map[string]any{"role_id": f.custom, "user_ids": []string{user}, "operation": "assign"}, adminHeader())
			custom := testSrv.POST(companyRolesPath(f.companyID, f.sso.ID), map[string]any{"code": "c_" + level, "name": "C"}, adminHeader())
			perms := testSrv.PUT(companyRolePermissionsPath(f.companyID, f.custom), permsBody([]string{"x.read"}), adminHeader())
			rename := testSrv.PATCH("/api/v1/companies/"+f.companyID+"/roles/"+f.custom, map[string]any{"name": "Baru"}, adminHeader())
			update := testSrv.PATCH("/api/v1/role-assignments/"+f.assignment, map[string]any{"scope_values": map[string]any{}}, adminHeader())
			if allowed {
				assert.Equal(t, 201, w.Code, w.Body.String())
				assert.Equal(t, 200, bulk.Code, bulk.Body.String())
				assert.Equal(t, 201, custom.Code, custom.Body.String())
				assert.Equal(t, 200, perms.Code, perms.Body.String())
				assert.Equal(t, 200, rename.Code, rename.Body.String())
				assert.Equal(t, 200, update.Code, update.Body.String())
				return
			}
			assertErrorKey(t, w, keySubscriptionRequired)
			assertErrorKey(t, bulk, keySubscriptionRequired)
			assertErrorKey(t, custom, keySubscriptionRequired)
			assertErrorKey(t, perms, keySubscriptionRequired)
			assertErrorKey(t, rename, keySubscriptionRequired)
			assertErrorKey(t, update, keySubscriptionRequired)
			replace := testSrv.PUT(assignPath(f.companyID, user)+"?solution_id="+f.sso.ID,
				map[string]any{"assignments": []any{map[string]any{"role_id": f.role}}}, adminHeader())
			assertErrorKey(t, replace, keySubscriptionRequired)
			assert.Equal(t, 403, replace.Code)
			var denied int
			require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
				`SELECT COUNT(*) FROM audit_logs WHERE metadata->>'reason' = $1`, keySubscriptionRequired).Scan(&denied))
			assert.Zero(t, denied, "bukan percobaan akses tanpa izin")
		})
	}
}

// Pembersihan tidak terhalang gate, termasuk oleh token service.
func TestGate_CleanupAllowed(t *testing.T) {
	for _, name := range []string{"platform admin", "service"} {
		t.Run(name, func(t *testing.T) {
			f := newGateFixture(t)
			h := adminHeader()
			if name == "service" {
				h = f.svc
			}
			users := []string{f.member(t), f.member(t), f.member(t), f.member(t)}
			var ids []string
			for _, u := range users {
				ids = append(ids, f.give(t, u))
			}
			f.level(t, "none")
			count := func() (n int) {
				require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM user_role_assignments WHERE role_id = $1`, f.role).Scan(&n))
				return n
			}
			require.Equal(t, 5, count())
			w := testSrv.DELETE("/api/v1/role-assignments/"+ids[0], h)
			assert.Less(t, w.Code, 300, w.Body.String())
			w = testSrv.POST(bulkPath(f.companyID), map[string]any{"role_id": f.role, "user_ids": []string{users[1]}, "operation": "revoke"}, h)
			assert.Equal(t, 200, w.Code, w.Body.String())
			path := assignPath(f.companyID, users[2])
			if name != "service" {
				path += "?solution_id=" + f.sso.ID
			}
			w = testSrv.PUT(path, map[string]any{"assignments": []any{}}, h)
			assert.Equal(t, 200, w.Code, w.Body.String())
			w = testSrv.DELETE(membersPath(f.companyID)+"/"+users[3], h)
			assert.Less(t, w.Code, 300, w.Body.String())
			assert.Equal(t, 1, count())
			w = testSrv.DELETE("/api/v1/companies/"+f.companyID+"/roles/"+f.custom, h)
			assert.Less(t, w.Code, 300, w.Body.String())

			w = testSrv.PATCH(membersPath(f.companyID)+"/"+users[0], map[string]any{"status": "suspended"}, h)
			assert.Equal(t, 200, w.Code, w.Body.String())
			w = testSrv.PATCH(membersPath(f.companyID)+"/"+users[0], map[string]any{"status": "active"}, h)
			if name == "service" {
				assert.Equal(t, 403, w.Code, "mengaktifkan lagi tetap terkena gate")
			} else {
				assert.Equal(t, 200, w.Code, w.Body.String())
			}
		})
	}
}

func TestGate_ServiceToken_PerLevel(t *testing.T) {
	f := newGateFixture(t)
	company := "/api/v1/companies/" + f.companyID
	branch := mustCreateBranch(t, adminHeader(), f.companyID, "B1")
	for _, level := range []string{"full", "read_only", "none"} {
		t.Run(level, func(t *testing.T) {
			f.level(t, level)
			ent := company + "/solutions/" + f.sso.ID + "/entitlements"
			for _, p := range []string{company, ent, subscriptionsPath(f.companyID), "/api/v1/subscriptions/" + f.subID, company + "/solutions/" + f.sso.ID + "/subscription"} {
				assert.Equal(t, 200, testSrv.GET(p, f.svc).Code, p)
			}
			want, byID := 200, 200
			if level == "none" {
				want, byID = 403, 404
			}
			for _, p := range []string{membersPath(f.companyID), branchesPath(f.companyID), companyRolesPath(f.companyID, f.sso.ID), company + "/summary"} {
				assert.Equal(t, want, testSrv.GET(p, f.svc).Code, p)
			}
			assert.Equal(t, byID, testSrv.GET("/api/v1/branches/"+branch, f.svc).Code)
			if level == "none" {
				assert.Equal(t, 403, testSrv.PATCH(company, map[string]any{"name": "X"}, f.svc).Code)
			}
		})
	}
}

// ── Isolasi & pemulihan ───────────────────────────────────────────────────────

// Sesi console tidak pernah terkena gate, sekalipun solution console ditandai ber-gate di DB.
func TestGate_ConsoleNeverGated(t *testing.T) {
	f := newGateFixture(t)
	f.level(t, "none")
	consoleID := mustSolutionID(t, testConsoleSolution)
	setGate(t, consoleID, "subscription")
	t.Cleanup(func() { setGate(t, consoleID, "open") })

	tok := mustLogin(t, f.email, testConsoleSolution)
	require.NotNil(t, tok.CompanyID)
	assert.Equal(t, map[string]bool{f.companyID: false}, f.selectable(t, tok))
	tok = mustSwitchCompany(t, tok.AccessToken, f.companyID)
	h := testhelper.BearerHeader(tok.AccessToken)
	assert.Equal(t, 200, testSrv.GET("/api/v1/auth/me", h).Code)
	w := testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": tok.RefreshToken})
	require.Equal(t, 200, w.Code)
	tok = decodeTokens(w.Body.Bytes())
	require.NotNil(t, tok.CompanyID)
	h = testhelper.BearerHeader(tok.AccessToken)

	// Mengelola member, role console, dan langganan.
	user := mustCreateUser(t, testhelper.UniqueEmail("c"))
	assert.Equal(t, 201, testSrv.POST(membersPath(f.companyID), map[string]any{"user_id": user}, h).Code)
	adminRole := roleIDByCode(t, consoleID, "company_admin")
	w = testSrv.POST(assignPath(f.companyID, user), map[string]any{"role_id": adminRole}, h)
	assert.Equal(t, 201, w.Code, w.Body.String())
	assert.Equal(t, 201, testSrv.POST(companyRolesPath(f.companyID, consoleID), map[string]any{"code": "c", "name": "C"}, h).Code)
	assert.Equal(t, 200, testSrv.GET("/api/v1/companies/"+f.companyID+"/solutions/"+f.sso.ID+"/subscription", h).Code)
	chk := testSrv.POST("/api/v1/authz/check", map[string]any{"permission": "member.manage"}, h)
	require.Equal(t, 200, chk.Code)
	assert.Contains(t, chk.Body.String(), `"allowed":true`)
}

func TestGate_OtherSolutionUnaffected(t *testing.T) {
	f := newGateFixture(t)
	f.level(t, "none")
	open := mustCreateSSOSolution(t)
	role := mustCreateRole(t, solutionRolesPath(open.ID), "r", adminHeader())
	assert.Equal(t, 201, testSrv.POST(assignPath(f.companyID, f.userID), map[string]any{"role_id": role}, adminHeader()).Code)
	assert.NotNil(t, mustLogin(t, f.email, open.Code).CompanyID)
	assert.Equal(t, false, f.app(t, open.ID))
	assert.Equal(t, true, f.app(t, f.sso.ID))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, open.ID, "users:read"), ""))
	assert.Equal(t, 200, testSrv.GET(membersPath(f.companyID), svc).Code)

	// Langganan company lain tidak ikut dihitung.
	other := newGateFixture(t)
	require.True(t, other.check(t))
	assert.Equal(t, 403, testSrv.GET(membersPath(f.companyID), other.svc).Code)
}

func TestGate_OffRestoresEverything(t *testing.T) {
	f := newGateFixture(t)
	f.level(t, "none")
	require.False(t, f.check(t))
	w := testSrv.PUT(gatePath(f.sso.ID, "access-mode"), map[string]any{"access_mode": "open"}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.True(t, f.check(t))
	assert.Equal(t, 1, f.holders(t))
	assert.NotNil(t, mustLogin(t, f.email, f.sso.Code).CompanyID)
	assert.Equal(t, 200, testSrv.GET(membersPath(f.companyID), f.svc).Code)
	assert.Equal(t, false, f.app(t, f.sso.ID))
}

// ── Mode akses & pratinjau ────────────────────────────────────────────────────

func gatePath(solutionID, sub string) string { return "/api/v1/solutions/" + solutionID + "/" + sub }

type gateCompany struct {
	ID             string `json:"id"`
	RoleUsers      int    `json:"role_users"`
	Sessions       int    `json:"sessions"`
	EverSubscribed bool   `json:"ever_subscribed"`
}

type gatePreview struct {
	AccessMode     string        `json:"access_mode"`
	DefaultPlanID  *string       `json:"default_plan_id"`
	CompaniesTotal int           `json:"companies_total"`
	BlockedTotal   int           `json:"blocked_total"`
	Blocked        []gateCompany `json:"blocked"`
}

func mustPreview(t *testing.T, solutionID string) gatePreview {
	t.Helper()
	w := testSrv.GET(gatePath(solutionID, "gate-preview"), adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got gatePreview
	testhelper.DecodeBody(t, w, &got)
	return got
}

func TestGateAdmin_Unauthenticated(t *testing.T) {
	id := uuid.NewString()
	assert.Equal(t, 401, testSrv.GET(gatePath(id, "gate-preview")).Code)
	assert.Equal(t, 401, testSrv.PUT(gatePath(id, "access-mode"), map[string]any{}).Code)
	assert.Equal(t, 401, testSrv.POST(gatePath(id, "enroll"), map[string]any{}).Code)
}

func TestGateAdmin_Forbidden(t *testing.T) {
	f := newGateFixture(t)
	setGate(t, f.sso.ID, "open")
	for _, h := range []map[string]string{testhelper.BearerHeader(f.console.AccessToken), f.svc} {
		assert.Equal(t, 403, testSrv.GET(gatePath(f.sso.ID, "gate-preview"), h).Code)
		assert.Equal(t, 403, testSrv.PUT(gatePath(f.sso.ID, "access-mode"), map[string]any{"access_mode": "open"}, h).Code)
		assert.Equal(t, 403, testSrv.POST(gatePath(f.sso.ID, "enroll"), map[string]any{"plan_id": f.plan}, h).Code)
	}
	w := testOnPremSrv.PUT(gatePath(f.sso.ID, "access-mode"), map[string]any{"access_mode": "open"}, adminHeader())
	assert.Contains(t, w.Body.String(), "LICENSE_MANAGED")
	w = testOnPremSrv.POST(gatePath(f.sso.ID, "enroll"), map[string]any{"plan_id": f.plan}, adminHeader())
	assert.Contains(t, w.Body.String(), "LICENSE_MANAGED")
}

func TestGateAdmin_NotFoundAndInvalid(t *testing.T) {
	f := newGateFixture(t)
	for _, id := range []string{uuid.NewString()} {
		assert.Equal(t, 404, testSrv.GET(gatePath(id, "gate-preview"), adminHeader()).Code)
		assert.Equal(t, 404, testSrv.PUT(gatePath(id, "access-mode"), map[string]any{"access_mode": "open"}, adminHeader()).Code)
		assert.Equal(t, 404, testSrv.POST(gatePath(id, "enroll"), map[string]any{"plan_id": f.plan}, adminHeader()).Code)
	}
	assert.Equal(t, 422, testSrv.GET(gatePath("x", "gate-preview"), adminHeader()).Code)
	assert.Equal(t, 422, testSrv.PUT(gatePath("x", "access-mode"), map[string]any{"access_mode": "open"}, adminHeader()).Code)
	assert.Equal(t, 422, testSrv.POST(gatePath("x", "enroll"), map[string]any{"plan_id": f.plan}, adminHeader()).Code)
	for _, body := range []map[string]any{{}, {"access_mode": "lain"}} {
		assert.Equal(t, 422, testSrv.PUT(gatePath(f.sso.ID, "access-mode"), body, adminHeader()).Code)
	}
	for _, body := range []map[string]any{{}, {"plan_id": "x"}} {
		assert.Equal(t, 422, testSrv.POST(gatePath(f.sso.ID, "enroll"), body, adminHeader()).Code)
	}
}

func TestAccessMode_Console_Rejected(t *testing.T) {
	consoleID := mustSolutionID(t, testConsoleSolution)
	w := testSrv.PUT(gatePath(consoleID, "access-mode"), map[string]any{"access_mode": "subscription", "confirm": true}, adminHeader())
	assert.Equal(t, 422, w.Code, w.Body.String())
	assertErrorKey(t, w, "DOMAIN_GATE_CONSOLE")
	w = testSrv.POST(gatePath(consoleID, "enroll"), map[string]any{"plan_id": uuid.NewString()}, adminHeader())
	assert.Equal(t, 422, w.Code, w.Body.String())
	assertErrorKey(t, w, "DOMAIN_GATE_CONSOLE")
}

func TestAccessMode_RequiresActiveDefaultPlan(t *testing.T) {
	sol := mustCreateSolution(t, testhelper.UniqueCode("gate"))
	body := map[string]any{"access_mode": "subscription", "confirm": true}
	put := func() int { return testSrv.PUT(gatePath(sol, "access-mode"), body, adminHeader()).Code }
	w := testSrv.PUT(gatePath(sol, "access-mode"), body, adminHeader())
	assert.Equal(t, 422, w.Code)
	assertErrorKey(t, w, "DOMAIN_GATE_NO_DEFAULT_PLAN")
	plan := mustCreatePlan(t, sol, "basic", nil)
	assert.Equal(t, 422, put(), "plan bukan default")
	exec(t, `UPDATE plans SET is_default = TRUE WHERE id = $1`, plan)
	assert.Equal(t, 200, put())
}

// Plan default yang dilepas bersamaan tidak lolos dari pemeriksaan.
func TestAccessMode_WaitsForCatalog(t *testing.T) {
	sol := mustCreateSolution(t, testhelper.UniqueCode("gate"))
	plan := mustCreatePlan(t, sol, "basic", map[string]any{"is_default": true})
	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`SELECT 1 FROM solutions WHERE id = $1 FOR NO KEY UPDATE`, sol)
	require.NoError(t, err)
	done := make(chan int, 1)
	go func() {
		done <- testSrv.PUT(gatePath(sol, "access-mode"), map[string]any{"access_mode": "subscription"}, adminHeader()).Code
	}()
	waitLock(t, `%solutions%NO KEY%`)
	_, err = tx.Exec(`UPDATE plans SET is_default = FALSE WHERE id = $1`, plan)
	require.NoError(t, err)
	require.NoError(t, tx.Commit())
	assert.Equal(t, 422, <-done)
}

func TestAccessMode_ConfirmPreviewAndAudit(t *testing.T) {
	f := newGateFixture(t)
	setGate(t, f.sso.ID, "open")
	mustLogin(t, f.email, f.sso.Code)
	put := func(mode string, confirm bool) int {
		return testSrv.PUT(gatePath(f.sso.ID, "access-mode"), map[string]any{"access_mode": mode, "confirm": confirm}, adminHeader()).Code
	}

	// Company yang masih punya akses tidak dilaporkan.
	for _, level := range []string{"full", "read_only"} {
		f.level(t, level)
		p := mustPreview(t, f.sso.ID)
		assert.Equal(t, 1, p.CompaniesTotal, level)
		assert.Zero(t, p.BlockedTotal, level)
	}
	f.level(t, "none")
	p := mustPreview(t, f.sso.ID)
	assert.Equal(t, "open", p.AccessMode)
	require.NotNil(t, p.DefaultPlanID)
	assert.Equal(t, f.plan, *p.DefaultPlanID)
	assert.Equal(t, 1, p.BlockedTotal)
	assert.Equal(t, []gateCompany{{f.companyID, 1, 1, true}}, p.Blocked)

	w := testSrv.PUT(gatePath(f.sso.ID, "access-mode"), map[string]any{"access_mode": "subscription"}, adminHeader())
	assert.Equal(t, 409, w.Code)
	assertErrorKey(t, w, "DOMAIN_GATE_CONFIRM_REQUIRED")
	assert.Equal(t, "open", mustPreview(t, f.sso.ID).AccessMode)
	assert.Equal(t, 0, auditCount(t, "solution.access_mode_changed", f.sso.ID))

	require.Equal(t, 200, put("subscription", true))
	assert.Equal(t, "subscription", mustPreview(t, f.sso.ID).AccessMode)
	assert.Equal(t, "subscription", oneAudit(t, "solution.access_mode_changed", f.sso.ID).Metadata["access_mode"])
	require.Equal(t, 200, put("subscription", false), "mode yang sama tidak berubah apa pun")
	assert.Equal(t, 1, auditCount(t, "solution.access_mode_changed", f.sso.ID))

	// Mengubah solution tidak mengembalikan mode akses; detail dan daftar menampilkannya.
	require.Equal(t, 200, testSrv.PATCH("/api/v1/solutions/"+f.sso.ID, map[string]any{"name": "Baru"}, adminHeader()).Code)
	assert.Contains(t, testSrv.GET("/api/v1/solutions/"+f.sso.ID, adminHeader()).Body.String(), `"access_mode":"subscription"`)
	assert.Contains(t, testSrv.GET("/api/v1/solutions?search="+f.sso.Code, adminHeader()).Body.String(), `"access_mode":"subscription"`)
	require.Equal(t, 200, put("open", false))
	assert.Equal(t, 2, auditCount(t, "solution.access_mode_changed", f.sso.ID))
}

// Hanya company aktif yang memakai solution: role yang dihapus, sesi berakhir / dicabut, dan company
// suspended tidak dihitung.
func TestGatePreview_Users(t *testing.T) {
	f := newGateFixture(t)
	setGate(t, f.sso.ID, "open")
	f.level(t, "none")
	count := func() int { return mustPreview(t, f.sso.ID).CompaniesTotal }
	require.Equal(t, 1, count())
	setCompanyStatus(t, f.companyID, "suspended")
	assert.Zero(t, count(), "company suspended")
	setCompanyStatus(t, f.companyID, "active")
	require.Equal(t, 1, count())
	exec(t, `UPDATE roles SET deleted_at = NOW() WHERE id = $1`, f.role)
	assert.Zero(t, count(), "role dihapus")
	tok := mustLogin(t, f.email, f.sso.Code)
	p := mustPreview(t, f.sso.ID)
	require.Len(t, p.Blocked, 1)
	assert.Equal(t, gateCompany{f.companyID, 0, 1, true}, p.Blocked[0])
	exec(t, `UPDATE auth_sessions SET expires_at = NOW() - INTERVAL '1 second' WHERE id = $1`, tok.SessionID)
	assert.Zero(t, count(), "sesi berakhir")
	exec(t, `UPDATE auth_sessions SET expires_at = NOW() + INTERVAL '1 day', revoked_at = NOW() WHERE id = $1`, tok.SessionID)
	assert.Zero(t, count(), "sesi dicabut")
}

// ── Pendaftaran company lama ──────────────────────────────────────────────────

type enrollResult struct {
	DryRun    bool          `json:"dry_run"`
	Enrolled  int           `json:"enrolled"`
	Companies []gateCompany `json:"companies"`
	Failed    []struct {
		CompanyID string `json:"company_id"`
		ErrorCode string `json:"error_code"`
	} `json:"failed"`
}

func mustEnroll(t *testing.T, solutionID string, body map[string]any) enrollResult {
	t.Helper()
	w := testSrv.POST(gatePath(solutionID, "enroll"), body, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got enrollResult
	testhelper.DecodeBody(t, w, &got)
	return got
}

func TestEnroll(t *testing.T) {
	f := newGateFixture(t) // company pertama sudah berlangganan
	setGate(t, f.sso.ID, "open")
	role := func() string {
		company := mustCreateCompany(t, adminHeader())
		user := mustCreateUser(t, testhelper.UniqueEmail("en"))
		require.Equal(t, 201, testSrv.POST(membersPath(company), map[string]any{"user_id": user}, adminHeader()).Code)
		require.Equal(t, 201, testSrv.POST(assignPath(company, user), map[string]any{"role_id": f.role}, adminHeader()).Code)
		return company
	}
	a, b, canceled := role(), role(), role()
	mustPostSub(t, mustSubscribe(t, canceled, f.plan), "cancel", nil)
	unused := mustCreateCompany(t, adminHeader())
	trial := mustCreatePlan(t, f.sso.ID, "trial", map[string]any{"trial_days": 14})
	subs := func(company string) (n int) {
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM subscriptions WHERE company_id = $1 AND solution_id = $2`, company, f.sso.ID).Scan(&n))
		return n
	}

	dry := mustEnroll(t, f.sso.ID, map[string]any{"plan_id": trial, "dry_run": true})
	assert.True(t, dry.DryRun)
	assert.Equal(t, 2, dry.Enrolled)
	ids := []string{}
	for _, c := range dry.Companies {
		ids = append(ids, c.ID)
	}
	assert.ElementsMatch(t, []string{a, b}, ids)
	assert.Zero(t, subs(a)+subs(b), "dry_run tidak menulis")

	got := mustEnroll(t, f.sso.ID, map[string]any{"plan_id": trial})
	assert.Equal(t, 2, got.Enrolled)
	assert.Empty(t, got.Failed)
	assert.Equal(t, []int{1, 1, 1, 0}, []int{subs(a), subs(b), subs(canceled), subs(unused)})
	var plan, status string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT plan_id, status FROM subscriptions WHERE company_id = $1`, a).Scan(&plan, &status))
	assert.Equal(t, []string{trial, "active"}, []string{plan, status}, "tanpa trial")
	assert.Equal(t, 1, auditCount2(t, "solution.companies_enrolled", f.sso.ID, a))

	again := mustEnroll(t, f.sso.ID, map[string]any{"plan_id": trial})
	assert.Zero(t, again.Enrolled, "dapat diulang")
	assert.Equal(t, 1, subs(a))
}

func TestEnroll_PlanInvalid(t *testing.T) {
	f, other := newGateFixture(t), newGateFixture(t)
	for name, plan := range map[string]string{"solution lain": other.plan, "tidak ada": uuid.NewString()} {
		w := testSrv.POST(gatePath(f.sso.ID, "enroll"), map[string]any{"plan_id": plan, "dry_run": true}, adminHeader())
		assert.Equal(t, 422, w.Code, name)
		assertErrorKey(t, w, "DOMAIN_SUBSCRIPTION_PLAN_UNAVAILABLE")
	}
	exec(t, `UPDATE plans SET is_active = FALSE, is_default = FALSE WHERE id = $1`, f.plan)
	assert.Equal(t, 422, testSrv.POST(gatePath(f.sso.ID, "enroll"), map[string]any{"plan_id": f.plan}, adminHeader()).Code)
}

// Company yang dikunci dan disuspend di tengah jalan dilaporkan gagal; yang lain tetap diproses.
func TestEnroll_PartialFailure(t *testing.T) {
	f := newGateFixture(t)
	setGate(t, f.sso.ID, "open")
	exec(t, `DELETE FROM subscription_benefit_snapshots WHERE subscription_id = $1`, f.subID)
	exec(t, `DELETE FROM subscriptions WHERE id = $1`, f.subID)
	other := mustCreateCompany(t, adminHeader())
	user := mustCreateUser(t, testhelper.UniqueEmail("en"))
	require.Equal(t, 201, testSrv.POST(membersPath(other), map[string]any{"user_id": user}, adminHeader()).Code)
	require.Equal(t, 201, testSrv.POST(assignPath(other, user), map[string]any{"role_id": f.role}, adminHeader()).Code)

	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE companies SET status = 'suspended' WHERE id = $1`, other)
	require.NoError(t, err)
	done := make(chan enrollResult, 1)
	go func() { done <- mustEnroll(t, f.sso.ID, map[string]any{"plan_id": f.plan}) }()
	waitLock(t, `%companies%`)
	require.NoError(t, tx.Commit())
	got := <-done
	assert.Equal(t, 1, got.Enrolled)
	require.Len(t, got.Failed, 1)
	assert.Equal(t, other, got.Failed[0].CompanyID)
	assert.Equal(t, "DOMAIN_SUBSCRIPTION_COMPANY_INACTIVE", got.Failed[0].ErrorCode)
}

// Dua pendaftaran bersamaan tidak membuat langganan ganda dan tidak melaporkan kegagalan.
func TestEnroll_Concurrent(t *testing.T) {
	f := newGateFixture(t)
	setGate(t, f.sso.ID, "open")
	exec(t, `DELETE FROM subscription_benefit_snapshots WHERE subscription_id = $1`, f.subID)
	exec(t, `DELETE FROM subscriptions WHERE id = $1`, f.subID)
	done := make(chan enrollResult, 4)
	for i := 0; i < 4; i++ {
		go func() { done <- mustEnroll(t, f.sso.ID, map[string]any{"plan_id": f.plan}) }()
	}
	enrolled := 0
	for i := 0; i < 4; i++ {
		r := <-done
		enrolled += r.Enrolled
		assert.Empty(t, r.Failed)
	}
	assert.Equal(t, 1, enrolled)
}

// ── Role turunan company_admin ────────────────────────────────────────────────

func TestGate_LinkedRoles_FollowWhenOpened(t *testing.T) {
	solID, svc := newRoleSyncSolution(t)
	setGate(t, solID, "subscription")
	mustSyncRoles(t, solID, svc, roleCatalog("v1", systemRole("admin", true, perm("orders.read", "company"))))
	_, _, company := mustCompanyOwner(t)
	roleID := roleIDByCode(t, solID, "admin")
	require.Zero(t, countRoleHolders(t, roleID, company))
	otherSol, otherSvc := newRoleSyncSolution(t)
	mustSyncRoles(t, otherSol, otherSvc, roleCatalog("v1", systemRole("admin", true, perm("orders.read", "company"))))
	otherRole := roleIDByCode(t, otherSol, "admin")
	exec(t, `DELETE FROM user_role_assignments WHERE role_id = $1 AND company_id = $2`, otherRole, company)
	require.Equal(t, 200, testSrv.PUT(gatePath(solID, "access-mode"), map[string]any{"access_mode": "open"}, adminHeader()).Code)
	assert.Zero(t, countRoleHolders(t, otherRole, company), "solution lain tidak disentuh")
	assert.Equal(t, 1, countRoleHolders(t, roleID, company))
}
