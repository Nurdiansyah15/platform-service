package api_test

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	authzconstant "platform-service/internal/domain/authz/constant"
	"platform-service/internal/testhelper"
)

// grantFixture — staff pemberi role (token asli) dan target member lain.
type grantFixture struct {
	customScopeFixture
	staffH   map[string]string
	targetID string
	b2       string
}

func newGrantFixture(t *testing.T) grantFixture {
	t.Helper()
	f := grantFixture{customScopeFixture: newCustomScopeFixture(t)}
	f.staffH = testhelper.BearerHeader(mustLogin(t, f.staffEmail, testConsoleSolution).AccessToken)
	f.targetID = mustAddMember(t, f.companyID)
	f.b2 = mustCreateBranch(t, f.ownerH, f.companyID, "B2")
	return f
}

// console memberi staff custom role console berisi perms pada scope tertentu.
func (f grantFixture) console(t *testing.T, code, scope, scopeID string, perms ...string) {
	t.Helper()
	id := mustCreateRole(t, companyRolesPath(f.companyID, mustSolutionID(t, testConsoleSolution)), code, f.ownerH)
	require.Equal(t, 200, testSrv.PUT(companyRolePermissionsPath(f.companyID, id), scopedPermsBody(scope, perms...), f.ownerH).Code)
	f.assign(t, id, scope, scopeID)
}

func (f grantFixture) give(h map[string]string, body map[string]any) *httptest.ResponseRecorder {
	return testSrv.POST(assignPath(f.companyID, f.targetID), body, h)
}

func (f grantFixture) customRole(t *testing.T, code string, perms ...map[string]any) string {
	t.Helper()
	id := mustCreateRole(t, companyRolesPath(f.companyID, f.solutionID), code, f.ownerH)
	w := testSrv.PUT(companyRolePermissionsPath(f.companyID, id), map[string]any{"permissions": perms}, f.ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	return id
}

func rolePerm(code, scope string) map[string]any {
	return map[string]any{"code": code, "scope_type": scope}
}

func assertGrantDenied(t *testing.T, w *httptest.ResponseRecorder, msg string) {
	t.Helper()
	assert.Equal(t, 403, w.Code, "%s: %s", msg, w.Body.String())
	assert.Contains(t, w.Body.String(), "tidak memegang", msg)
}

// allPlatformPermissions — permission platform yang menjadikan pemegangnya admin company
// (tanpa AdminOnly seperti docs.read).
func allPlatformPermissions() []string {
	out := []string{}
	for _, p := range authzconstant.PlatformPermissions {
		if !p.AdminOnly {
			out = append(out, p.Code)
		}
	}
	return out
}

// ── Anti eskalasi: memberi role ──────────────────────────────────────────────

func TestRoleGrant_Assign_MustHoldPermissions(t *testing.T) {
	f := newGrantFixture(t)
	f.staffH["Accept-Language"] = "id"
	f.console(t, "assigner", "company", "", "role.assign")

	assertGrantDenied(t, f.give(f.staffH, map[string]any{"role_id": f.hrAdmin}), "tidak punya hak apa pun")
	assertGrantDenied(t, testSrv.POST(assignPath(f.companyID, f.staffID), map[string]any{"role_id": f.hrAdmin}, f.staffH), "diri sendiri")

	// hr_admin = employee.read + employee.write; baru memegang sebagian.
	reader := f.customRole(t, "reader", rolePerm("employee.read", "company"))
	f.assign(t, reader, "", "")
	assert.Equal(t, 201, f.give(f.staffH, map[string]any{"role_id": reader}).Code, "hak yang dipegang")
	assertGrantDenied(t, f.give(f.staffH, map[string]any{"role_id": f.hrAdmin}), "satu permission kurang")

	// Grant level company mencakup cabang mana pun; sebaliknya tidak.
	branchReader := f.customRole(t, "branch_reader", rolePerm("employee.read", "branch"))
	assert.Equal(t, 201, f.give(f.staffH, assignBody(branchReader, "branch", f.b2)).Code)
	f.assign(t, f.kacab, "branch", f.b1)
	companyApprover := f.customRole(t, "company_approver", rolePerm("leave.approve", "company"))
	assertGrantDenied(t, f.give(f.staffH, map[string]any{"role_id": companyApprover}), "pegang cabang, memberi level company")
}

func TestRoleGrant_Assign_BranchScope(t *testing.T) {
	f := newGrantFixture(t)
	f.staffH["Accept-Language"] = "id"
	f.console(t, "assigner", "branch", f.b1, "role.assign")
	assertGrantDenied(t, f.give(f.staffH, assignBody(f.kacab, "branch", f.b1)), "belum memegang")
	f.assign(t, f.kacab, "branch", f.b2)
	assertGrantDenied(t, f.give(f.staffH, assignBody(f.kacab, "branch", f.b1)), "memegang di cabang lain")
	f.assign(t, f.kacab, "branch", f.b1)
	assert.Equal(t, 201, f.give(f.staffH, assignBody(f.kacab, "branch", f.b1)).Code)
}

func TestRoleGrant_Assign_CustomScope(t *testing.T) {
	f := newGrantFixture(t)
	f.staffH["Accept-Language"] = "id"
	f.console(t, "assigner", "company", "", "role.assign")
	dept := func(v string) map[string]any { return assignBody(f.kadep, "department", v) }

	f.assign(t, f.kacab, "branch", f.b1)
	assertGrantDenied(t, f.give(f.staffH, dept("D1")), "induk cabang scope custom tidak diketahui")
	f.assign(t, f.kadep, "department", "D1")
	assert.Equal(t, 201, f.give(f.staffH, dept("D1")).Code, "nilai sama")
	assertGrantDenied(t, f.give(f.staffH, dept("D2")), "nilai lain")

	// Setiap permission diperiksa pada scope-nya sendiri.
	mixed := func(b string) map[string]any {
		return map[string]any{"role_id": f.mixed, "scope_values": map[string]string{"department": "D1", "branch": b}}
	}
	f.assign(t, f.supervisor, "branch", f.b1) // attendance.edit
	assert.Equal(t, 201, f.give(f.staffH, mixed(f.b1)).Code)
	assertGrantDenied(t, f.give(f.staffH, mixed(f.b2)), "scope branch tidak dipegang")
}

// Permission deprecated yang masih terpasang tetap memberi hak, jadi tetap diperiksa.
func TestRoleGrant_Assign_DeprecatedPermissionChecked(t *testing.T) {
	f := newGrantFixture(t)
	f.staffH["Accept-Language"] = "id"
	f.console(t, "assigner", "company", "", "role.assign")
	mustSync(t, f.solutionID, adminHeader(), catalog("v-dep", [2]string{"items.read", "I"}))
	assertGrantDenied(t, f.give(f.staffH, map[string]any{"role_id": f.hrAdmin}), "deprecated")
}

func TestRoleGrant_Assign_Exempt(t *testing.T) {
	f := newGrantFixture(t)
	body := map[string]any{"role_id": f.hrAdmin}
	assert.Equal(t, 201, f.give(f.svc, body).Code, "token service")
	assert.Equal(t, 201, f.give(adminHeader(), assignBody(f.supervisor, "branch", f.b1)).Code, "platform admin")
	assert.Equal(t, 201, f.give(f.ownerH, assignBody(f.kacab, "branch", f.b1)).Code, "company_admin")

	// Seluruh permission platform di satu cabang: bebas di cabang itu saja.
	f.staffH["Accept-Language"] = "id"
	f.console(t, "branch_admin", "branch", f.b1, allPlatformPermissions()...)
	leaveB1 := f.customRole(t, "leave_b1", rolePerm("leave.approve", "branch"))
	assert.Equal(t, 201, f.give(f.staffH, assignBody(leaveB1, "branch", f.b1)).Code)
	f.console(t, "company_assigner", "company", "", "role.assign")
	assertGrantDenied(t, f.give(f.staffH, assignBody(f.supervisor, "branch", f.b2)), "cabang lain")
	assertGrantDenied(t, f.give(f.staffH, assignBody(f.kadep, "department", "D1")), "level company")
}

// Hampir seluruh permission platform tidak cukup untuk dikecualikan.
func TestRoleGrant_Assign_AlmostAllPlatformPermissionsNotExempt(t *testing.T) {
	f := newGrantFixture(t)
	f.staffH["Accept-Language"] = "id"
	perms := allPlatformPermissions()
	f.console(t, "almost", "company", "", perms[:len(perms)-1]...)
	assertGrantDenied(t, f.give(f.staffH, map[string]any{"role_id": f.hrAdmin}), "kurang satu")
}

// docs.read (AdminOnly) tidak dimiliki company_admin, sehingga company admin tidak dapat
// memasangnya ke role; platform admin dapat.
func TestRoleGrant_SetPermissions_AdminOnlyPermission(t *testing.T) {
	f := newGrantFixture(t)
	f.ownerH["Accept-Language"] = "id"
	path := companyRolesPath(f.companyID, mustSolutionID(t, testConsoleSolution))
	id := mustCreateRole(t, path, "docs_reader", f.ownerH)

	w := testSrv.PUT(companyRolePermissionsPath(f.companyID, id), scopedPermsBody("company", authzconstant.PermDocsRead), f.ownerH)
	assertGrantDenied(t, w, "company_admin tanpa docs.read")

	w = testSrv.PUT(companyRolePermissionsPath(f.companyID, id), scopedPermsBody("company", authzconstant.PermDocsRead), adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var n int
	require.NoError(t, testSrv.DB.QueryRow(`
		SELECT COUNT(*) FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id
		WHERE rp.role_id = $1 AND p.code = $2`, id, authzconstant.PermDocsRead).Scan(&n))
	assert.Equal(t, 1, n)
}

func TestRoleGrant_Bulk(t *testing.T) {
	f := newGrantFixture(t)
	f.staffH["Accept-Language"] = "id"
	f.console(t, "assigner", "company", "", "role.assign")
	body := map[string]any{"operation": "assign", "role_id": f.hrAdmin, "user_ids": []string{f.targetID}}
	assertGrantDenied(t, testSrv.POST(bulkPath(f.companyID), body, f.staffH), "seluruh request ditolak")

	// Mencabut cukup role.assign.
	require.Equal(t, 201, f.give(f.ownerH, map[string]any{"role_id": f.hrAdmin}).Code)
	body["operation"] = "revoke"
	w := testSrv.POST(bulkPath(f.companyID), body, f.staffH)
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Empty(t, listAssignments(t, assignPath(f.companyID, f.targetID), f.ownerH))
}

func TestRoleGrant_Revoke_OnlyNeedsRoleAssign(t *testing.T) {
	f := newGrantFixture(t)
	f.console(t, "assigner", "company", "", "role.assign")
	require.Equal(t, 201, f.give(f.ownerH, map[string]any{"role_id": f.hrAdmin}).Code)
	id := listAssignments(t, assignPath(f.companyID, f.targetID), f.ownerH)[0].ID
	assert.Equal(t, 200, testSrv.DELETE(revokePath(id), f.staffH).Code)
}

func TestRoleGrant_Replace(t *testing.T) {
	f := newGrantFixture(t)
	f.staffH["Accept-Language"] = "id"
	f.console(t, "assigner", "company", "", "role.assign")
	reader := f.customRole(t, "reader", rolePerm("employee.read", "company"))
	f.assign(t, reader, "", "")
	path := assignPath(f.companyID, f.targetID) + "?solution_id=" + f.solutionID
	put := func(roles ...string) *httptest.ResponseRecorder {
		items := []any{}
		for _, r := range roles {
			items = append(items, map[string]any{"role_id": r})
		}
		return testSrv.PUT(path, map[string]any{"assignments": items}, f.staffH)
	}

	assertGrantDenied(t, put(reader, f.hrAdmin), "menambah role yang tidak dipegang")
	assert.Empty(t, listAssignments(t, assignPath(f.companyID, f.targetID), f.ownerH), "atomik")

	require.Equal(t, 201, f.give(f.ownerH, map[string]any{"role_id": f.hrAdmin}).Code)
	assert.Equal(t, 200, put(reader, f.hrAdmin).Code, "role yang sudah ada dipertahankan tanpa syarat")
	assert.Equal(t, 200, put(reader).Code, "mencabut role yang lebih kuat")
}

// ── Anti eskalasi: permission role custom ────────────────────────────────────

func TestRoleGrant_RolePermissions(t *testing.T) {
	f := newGrantFixture(t)
	f.staffH["Accept-Language"] = "id"
	f.console(t, "manager", "company", "", "role.manage")
	role := f.customRole(t, "kustom", rolePerm("employee.write", "company"), rolePerm("items.read", "branch"))
	put := func(h map[string]string, perms ...map[string]any) *httptest.ResponseRecorder {
		return testSrv.PUT(companyRolePermissionsPath(f.companyID, role), map[string]any{"permissions": perms}, h)
	}

	assertGrantDenied(t, put(f.staffH, rolePerm("employee.write", "company"), rolePerm("leave.approve", "branch")), "permission baru")
	f.assign(t, f.kacab, "branch", f.b1)
	assertGrantDenied(t, put(f.staffH, rolePerm("leave.approve", "branch")), "hanya dipegang di satu cabang")
	assertGrantDenied(t, put(f.staffH, rolePerm("items.read", "company")), "memperluas level")
	assertGrantDenied(t, put(f.staffH, rolePerm("items.read", "self")), "berpindah level")
	assert.ElementsMatch(t, []string{"employee.write", "items.read"},
		permissionCodesOf(t, testSrv.GET(rolePermissionsPath(role), f.ownerH).Body.Bytes()), "penolakan tidak mengubah role")

	assert.Equal(t, 200, put(f.staffH, rolePerm("employee.write", "company"), rolePerm("items.read", "branch")).Code, "tanpa perubahan")
	assert.Equal(t, 200, put(f.staffH, rolePerm("employee.write", "branch"), rolePerm("items.read", "branch")).Code, "menyempitkan")
	assert.Equal(t, 200, put(f.staffH, rolePerm("items.read", "branch")).Code, "mengurangi")

	approver := f.customRole(t, "approver", rolePerm("leave.approve", "company"))
	f.assign(t, approver, "", "")
	assert.Equal(t, 200, put(f.staffH, rolePerm("leave.approve", "branch")).Code, "dipegang di level company")
	assert.Equal(t, 200, put(f.svc, rolePerm("employee.write", "company")).Code, "token service")
	assert.Equal(t, 200, put(f.ownerH, rolePerm("items.read", "company")).Code, "company_admin")
}

// ── allowed_scopes ───────────────────────────────────────────────────────────

func scopedCatalog(version string, allowed ...string) map[string]any {
	return map[string]any{
		"version":     version,
		"scope_types": []any{map[string]any{"code": "register", "name": "Mesin kasir", "parent": "branch"}},
		"permissions": []any{
			map[string]any{"code": "drawer.open", "name": "Buka laci", "allowed_scopes": allowed},
			map[string]any{"code": "free.read", "name": "Bebas"},
		},
	}
}

func allowedScopesOf(t *testing.T, solutionID, code string) []string {
	t.Helper()
	w := testSrv.GET(permissionsPath(solutionID)+"?search="+code, userHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got []struct {
		AllowedScopes []string `json:"allowed_scopes"`
	}
	testhelper.DecodeBody(t, w, &got)
	require.Len(t, got, 1)
	return got[0].AllowedScopes
}

func TestAllowedScopes_Sync(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("as"))
	mustSync(t, solID, adminHeader(), scopedCatalog("v1", "register", "branch", "register"))
	assert.Equal(t, []string{"branch", "register"}, allowedScopesOf(t, solID, "drawer.open"), "tanpa duplikat, terurut")
	assert.Equal(t, []string{}, allowedScopesOf(t, solID, "free.read"), "kosong, bukan null")

	assert.Equal(t, 2, mustSync(t, solID, adminHeader(), scopedCatalog("v2", "register", "branch")).Unchanged, "urutan tidak berarti")
	assert.Equal(t, 1, mustSync(t, solID, adminHeader(), scopedCatalog("v3", "branch")).Updated)
	assert.Equal(t, []string{"branch"}, allowedScopesOf(t, solID, "drawer.open"))
	assert.Equal(t, 1, mustSync(t, solID, adminHeader(), scopedCatalog("v4")).Updated)
	assert.Equal(t, []string{}, allowedScopesOf(t, solID, "drawer.open"), "tidak dikirim = bebas")
}

func TestAllowedScopes_Sync_Invalid(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("as"))
	assert.Equal(t, 422, testSrv.PUT(syncPath(solID), scopedCatalog("v1", "region"), adminHeader()).Code, "tidak dikenal")
	assert.Equal(t, 422, testSrv.PUT(syncPath(solID), scopedCatalog("v1", ""), adminHeader()).Code, "kosong")
	assert.Empty(t, permissionStatuses(t, solID), "sync batal seluruhnya")

	// Scope type yang baru dihapus dari katalog tidak boleh dirujuk lagi.
	mustSync(t, solID, adminHeader(), scopedCatalog("v1", "register"))
	body := scopedCatalog("v2", "register")
	delete(body, "scope_types")
	assert.Equal(t, 422, testSrv.PUT(syncPath(solID), body, adminHeader()).Code)
}

func TestAllowedScopes_Sync_ManualScopeTypeSurvivesDeprecation(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("as"))
	w := testSrv.POST("/api/v1/solutions/"+solID+"/scope-types", map[string]any{"code": "zone", "name": "Zona"}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var st struct {
		ID string `json:"id"`
	}
	testhelper.DecodeBody(t, w, &st)
	mustSync(t, solID, adminHeader(), scopedCatalog("v1", "zone"))
	require.Equal(t, 200, testSrv.PATCH("/api/v1/scope-types/"+st.ID, map[string]any{"status": "deprecated"}, adminHeader()).Code)
	mustSync(t, solID, adminHeader(), scopedCatalog("v2", "zone", "branch"))
}

func TestAllowedScopes_RolePermissions(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("as"))
	mustSync(t, solID, adminHeader(), scopedCatalog("v1", "branch", "register"))
	role := mustCreateRole(t, solutionRolesPath(solID), "kasir", adminHeader())
	put := func(perms ...map[string]any) int {
		return testSrv.PUT(rolePermissionsPath(role), map[string]any{"permissions": perms}, adminHeader()).Code
	}
	assert.Equal(t, 422, put(rolePerm("drawer.open", "company")))
	assert.Equal(t, 422, put(map[string]any{"code": "drawer.open"}), "default company juga diperiksa")
	assert.Equal(t, 200, put(rolePerm("drawer.open", "register")))
	assert.Equal(t, 200, put(rolePerm("drawer.open", "branch"), rolePerm("free.read", "company")))

	// Batas menyempit: yang terpasang tidak diubah, tetapi ditolak saat disimpan lagi.
	mustSync(t, solID, adminHeader(), scopedCatalog("v2", "register"))
	assert.ElementsMatch(t, []string{"drawer.open", "free.read"},
		permissionCodesOf(t, testSrv.GET(rolePermissionsPath(role), adminHeader()).Body.Bytes()))
	assert.Equal(t, 422, put(rolePerm("drawer.open", "branch"), rolePerm("free.read", "company")))
	assert.Equal(t, 200, put(rolePerm("free.read", "company")))

	// scope_type kosong = company, diperiksa setelah default diterapkan.
	mustSync(t, solID, adminHeader(), scopedCatalog("v3", "company"))
	assert.Equal(t, 200, put(map[string]any{"code": "drawer.open"}))
	mustSync(t, solID, adminHeader(), scopedCatalog("v4", "register"))

	body := map[string]any{"version": "r1", "roles": []any{
		map[string]any{"code": "sys", "name": "Sys", "permissions": []any{rolePerm("drawer.open", "company")}},
	}}
	assert.Equal(t, 422, testSrv.PUT("/api/v1/solutions/"+solID+"/roles/sync", body, adminHeader()).Code, "role sistem")
}

func TestAllowedScopes_Manual(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("as"))
	mustSync(t, solID, adminHeader(), scopedCatalog("v1"))
	path := permissionsPath(solID)
	assert.Equal(t, 422, testSrv.POST(path, map[string]any{"code": "m.x", "name": "X", "allowed_scopes": []string{"region"}}, adminHeader()).Code)

	type perm struct {
		ID            string   `json:"id"`
		AllowedScopes []string `json:"allowed_scopes"`
	}
	w := testSrv.POST(path, map[string]any{"code": "m.read", "name": "M", "allowed_scopes": []string{"register", "branch"}}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var got perm
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, []string{"branch", "register"}, got.AllowedScopes)

	patch := func(body map[string]any) (int, []string) {
		w := testSrv.PATCH("/api/v1/permissions/"+got.ID, body, adminHeader())
		var resp struct {
			Data perm `json:"data"`
		}
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		return w.Code, resp.Data.AllowedScopes
	}
	code, scopes := patch(map[string]any{"name": "M2"})
	assert.Equal(t, 200, code)
	assert.Equal(t, []string{"branch", "register"}, scopes, "tidak dikirim = tetap")
	code, _ = patch(map[string]any{"allowed_scopes": []string{"region"}})
	assert.Equal(t, 422, code)

	// Scope type deprecated: yang sudah ada boleh tetap, tidak boleh ditambahkan lagi.
	mustSync(t, solID, adminHeader(), catalog("v2", [2]string{"free.read", "B"}))
	code, scopes = patch(map[string]any{"allowed_scopes": []string{"register"}})
	assert.Equal(t, 200, code)
	assert.Equal(t, []string{"register"}, scopes)
	assert.Equal(t, []string{"register"}, allowedScopesOf(t, solID, "m.read"), "tersimpan")
	code, scopes = patch(map[string]any{"allowed_scopes": []string{}})
	assert.Equal(t, 200, code)
	assert.Equal(t, []string{}, scopes)
	code, _ = patch(map[string]any{"allowed_scopes": []string{"register"}})
	assert.Equal(t, 422, code)
}
