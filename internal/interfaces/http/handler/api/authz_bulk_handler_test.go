package api_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

func holdersPath(companyID string, kv ...string) string {
	q := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		q.Set(kv[i], kv[i+1])
	}
	return "/api/v1/companies/" + companyID + "/permission-holders?" + q.Encode()
}

func bulkPath(companyID string) string {
	return "/api/v1/companies/" + companyID + "/role-assignments/bulk"
}

type holderData struct {
	UserID    string   `json:"user_id"`
	Name      string   `json:"name"`
	GrantedBy []string `json:"granted_by"`
}

func listHolders(t *testing.T, path string, h map[string]string) []holderData {
	t.Helper()
	w := testSrv.GET(path, h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got []holderData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func mustAddMember(t *testing.T, companyID string) string {
	t.Helper()
	id := mustCreateUser(t, testhelper.UniqueEmail("m"))
	require.Equal(t, 201, testSrv.POST(membersPath(companyID), map[string]any{"user_id": id}, adminHeader()).Code)
	return id
}

// ── Permission holders ───────────────────────────────────────────────────────

func TestPermissionHolders_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET(holdersPath(uuid.NewString(), "permission", "x")).Code)
}

func TestPermissionHolders_Forbidden(t *testing.T) {
	f := newAuthzFixture(t)
	strangerH, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 403, testSrv.GET(holdersPath(f.companyID, "permission", "employee.read", "solution_id", f.solutionID), strangerH).Code)
	noScope := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "roles:write"), ""))
	assert.Equal(t, 403, testSrv.GET(holdersPath(f.companyID, "permission", "employee.read"), noScope).Code)
}

func TestPermissionHolders_Invalid(t *testing.T) {
	f := newAuthzFixture(t)
	for name, path := range map[string]string{
		"tanpa permission":    holdersPath(f.companyID),
		"scope type":          holdersPath(f.companyID, "permission", "p", "scope_type", "region", "scope_id", "1"),
		"branch tanpa id":     holdersPath(f.companyID, "permission", "p", "scope_type", "branch"),
		"parent bukan uuid":   holdersPath(f.companyID, "permission", "p", "parent_id", "x"),
		"company id salah":    holdersPath(f.companyID, "permission", "p", "scope_type", "company", "scope_id", uuid.NewString()),
		"branch company lain": holdersPath(f.companyID, "permission", "p", "scope_type", "branch", "scope_id", uuid.NewString()),
	} {
		assert.Equal(t, 422, testSrv.GET(path, f.svc).Code, name)
	}
	assert.Equal(t, 422, testSrv.GET(holdersPath(f.companyID, "permission", "p"), f.ownerH).Code, "token user tanpa solution_id")
	assert.Equal(t, 404, testSrv.GET(holdersPath(f.companyID, "permission", "p", "solution_id", uuid.NewString()), f.ownerH).Code)
}

// Hasil holders harus identik dengan authz/check untuk setiap member, di setiap bentuk scope.
func TestPermissionHolders_MatchesCheck(t *testing.T) {
	f := newCustomScopeFixture(t)
	b2 := mustCreateBranch(t, f.ownerH, f.companyID, "B2")
	companyLevel := mustCreateRole(t, solutionRolesPath(f.solutionID), "approver", adminHeader())
	require.Equal(t, 200, testSrv.PUT(rolePermissionsPath(companyLevel), permsBody([]string{"leave.approve"}), adminHeader()).Code)

	assign := func(role string, values map[string]string) string {
		id := mustAddMember(t, f.companyID)
		w := testSrv.POST(assignPath(f.companyID, id), map[string]any{"role_id": role, "scope_values": values}, adminHeader())
		require.Equal(t, 201, w.Code, w.Body.String())
		return id
	}
	whole := assign(companyLevel, nil)
	branch1 := assign(f.kacab, map[string]string{"branch": f.b1})
	branch2 := assign(f.kacab, map[string]string{"branch": b2})
	dept := assign(f.kadep, map[string]string{"department": "D1"})
	inactive := assign(companyLevel, nil)
	require.Less(t, testSrv.PATCH("/api/v1/companies/"+f.companyID+"/members/"+inactive, map[string]any{"status": "invited"}, adminHeader()).Code, 300)
	// Pemegang ganda hanya muncul sekali.
	require.Equal(t, 201, testSrv.POST(assignPath(f.companyID, whole), map[string]any{"role_id": f.kacab, "scope_values": map[string]string{"branch": f.b1}}, adminHeader()).Code)
	members := []string{whole, branch1, branch2, dept, inactive, f.ownerID, f.staffID}

	tests := []struct {
		name, scopeType, scopeID, parent string
		want                             []string
	}{
		{"company default", "", "", "", []string{whole}},
		{"company", "company", f.companyID, "", []string{whole}},
		{"branch 1", "branch", f.b1, "", []string{whole, branch1}},
		{"branch 2", "branch", b2, "", []string{whole, branch2}},
		{"department", "department", "D1", "", []string{whole, dept}},
		{"department + parent", "department", "D1", f.b1, []string{whole, dept, branch1}},
		{"department lain + parent", "department", "D2", b2, []string{whole, branch2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := listHolders(t, holdersPath(f.companyID, "permission", "leave.approve", "scope_type", tt.scopeType,
				"scope_id", tt.scopeID, "parent_id", tt.parent), f.svc)
			ids := []string{}
			granted := map[string][]string{}
			for _, h := range got {
				ids = append(ids, h.UserID)
				granted[h.UserID] = h.GrantedBy
			}
			assert.ElementsMatch(t, tt.want, ids)

			for _, m := range members {
				body := map[string]any{"company_id": f.companyID, "user_id": m, "permission": "leave.approve",
					"scope_type": tt.scopeType, "scope_id": tt.scopeID}
				if tt.parent != "" {
					body["parent_id"] = tt.parent
				}
				c := f.check(t, f.svc, body)
				_, held := granted[m]
				assert.Equal(t, c.Allowed, held, "user %s", m)
				if held {
					assert.Equal(t, c.GrantedBy, granted[m])
				}
			}
		})
	}

	// Token user member boleh membaca dengan solution_id.
	assert.Len(t, listHolders(t, holdersPath(f.companyID, "permission", "leave.approve", "solution_id", f.solutionID), f.ownerH), 1)
	// Company nonaktif → kosong.
	require.Equal(t, 200, testSrv.PATCH("/api/v1/companies/"+f.companyID, map[string]any{"status": "suspended"}, adminHeader()).Code)
	assert.Empty(t, listHolders(t, holdersPath(f.companyID, "permission", "leave.approve"), f.svc))
}

func TestPermissionHolders_Pagination(t *testing.T) {
	f := newAuthzFixture(t)
	for range 3 {
		id := mustAddMember(t, f.companyID)
		require.Equal(t, 201, testSrv.POST(assignPath(f.companyID, id), map[string]any{"role_id": f.hrAdmin}, f.ownerH).Code)
	}
	seen := map[string]bool{}
	for _, page := range []string{"1", "2", "3", "999999999999"} {
		for _, h := range listHolders(t, holdersPath(f.companyID, "permission", "employee.read", "limit", "2", "page", page), f.svc) {
			assert.False(t, seen[h.UserID])
			seen[h.UserID] = true
		}
	}
	assert.Len(t, seen, 3)
	w := testSrv.GET(holdersPath(f.companyID, "permission", "employee.read", "limit", "2"), f.svc)
	assert.Contains(t, w.Body.String(), `"total":3`)
}

func TestMember_List_FilterUserIDs(t *testing.T) {
	_, owner, companyID := mustCompanyOwner(t)
	a, b := mustAddMember(t, companyID), mustAddMember(t, companyID)
	w := testSrv.GET(membersPath(companyID)+"?user_ids="+a+"&user_ids="+b+"&user_ids="+uuid.NewString(), adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got []struct {
		UserID string `json:"user_id"`
	}
	testhelper.DecodeBody(t, w, &got)
	require.Len(t, got, 2)
	for _, m := range got {
		assert.NotEqual(t, owner, m.UserID)
	}
	assert.Equal(t, 422, testSrv.GET(membersPath(companyID)+"?user_ids=x", adminHeader()).Code)
	many := strings.Repeat("&user_ids="+a, 101)
	assert.Equal(t, 422, testSrv.GET(membersPath(companyID)+"?"+many[1:], adminHeader()).Code)
}

// ── Bulk assignment ──────────────────────────────────────────────────────────

type bulkData struct {
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
	Results   []struct {
		UserID    string  `json:"user_id"`
		Status    string  `json:"status"`
		ErrorCode *string `json:"error_code"`
	} `json:"results"`
}

func mustBulk(t *testing.T, companyID string, h map[string]string, body map[string]any) bulkData {
	t.Helper()
	w := testSrv.POST(bulkPath(companyID), body, h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got bulkData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func TestBulkAssign_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.POST(bulkPath(uuid.NewString()), map[string]any{}).Code)
}

func TestBulkAssign_Forbidden(t *testing.T) {
	f := newAuthzFixture(t)
	body := map[string]any{"operation": "assign", "role_id": f.hrAdmin, "user_ids": []string{f.staffID}}
	strangerH, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 403, testSrv.POST(bulkPath(f.companyID), body, strangerH).Code)
	assert.Equal(t, 403, testSrv.POST(bulkPath(f.companyID), body, companyToken(f.staffID, f.companyID)).Code, "tanpa role.assign")
}

func TestBulkAssign_InvalidRequest(t *testing.T) {
	f := newAuthzFixture(t)
	ids := []string{f.staffID}
	for name, body := range map[string]map[string]any{
		"operation":       {"operation": "x", "role_id": f.hrAdmin, "user_ids": ids},
		"tanpa user":      {"operation": "assign", "role_id": f.hrAdmin, "user_ids": []string{}},
		"user bukan uuid": {"operation": "assign", "role_id": f.hrAdmin, "user_ids": []string{"x"}},
		"role tidak ada":  {"operation": "assign", "role_id": uuid.NewString(), "user_ids": ids},
		"scope kurang":    {"operation": "assign", "role_id": f.supervisor, "user_ids": ids},
		"scope berlebih":  {"operation": "assign", "role_id": f.hrAdmin, "user_ids": ids, "scope_values": map[string]string{"branch": f.b1}},
	} {
		w := testSrv.POST(bulkPath(f.companyID), body, f.ownerH)
		assert.Equal(t, 422, w.Code, "%s: %s", name, w.Body.String())
	}
}

func TestBulkAssign_AssignAndRevoke(t *testing.T) {
	f := newAuthzFixture(t)
	other := mustAddMember(t, f.companyID)
	stranger := mustCreateUser(t, testhelper.UniqueEmail("x"))
	b2 := mustCreateBranch(t, f.ownerH, f.companyID, "B2")
	f.assign(t, f.supervisor, "branch", f.b1)

	got := mustBulk(t, f.companyID, f.ownerH, map[string]any{"operation": "assign", "role_id": f.supervisor,
		"scope_values": map[string]string{"branch": f.b1}, "user_ids": []string{f.staffID, other, stranger, other}})
	assert.Equal(t, 2, got.Succeeded)
	assert.Equal(t, 1, got.Failed)
	require.Len(t, got.Results, 3, "user dobel diproses sekali")
	assert.Equal(t, "unchanged", got.Results[0].Status)
	assert.Equal(t, "assigned", got.Results[1].Status)
	assert.Equal(t, "failed", got.Results[2].Status)
	require.NotNil(t, got.Results[2].ErrorCode)
	assert.Equal(t, "DOMAIN_AUTHZ_ASSIGNMENT_NOT_MEMBER", *got.Results[2].ErrorCode)

	f.assign(t, f.supervisor, "branch", b2)
	// Dengan scope_values: hanya assignment itu (UUID huruf besar tetap cocok).
	got = mustBulk(t, f.companyID, f.ownerH, map[string]any{"operation": "revoke", "role_id": f.supervisor,
		"scope_values": map[string]string{"branch": strings.ToUpper(f.b1)}, "user_ids": []string{f.staffID, stranger}})
	assert.Equal(t, "revoked", got.Results[0].Status)
	assert.Equal(t, "unchanged", got.Results[1].Status)
	assert.False(t, f.serviceCheck(t, "attendance.edit", "branch", f.b1).Allowed)
	assert.True(t, f.serviceCheck(t, "attendance.edit", "branch", b2).Allowed)
	// Tanpa scope_values: semua assignment role itu.
	mustBulk(t, f.companyID, f.svc, map[string]any{"operation": "revoke", "role_id": f.supervisor, "user_ids": []string{f.staffID, other}})
	assert.False(t, f.serviceCheck(t, "attendance.edit", "branch", b2).Allowed)
	assert.Equal(t, 3, countEvents(t, "role_assignment.deleted", f.companyID))
}

// ── Replace assignments ──────────────────────────────────────────────────────

func replacePath(f authzFixture) string {
	return assignPath(f.companyID, f.staffID) + "?solution_id=" + f.solutionID
}

func TestReplaceAssignments_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.PUT(assignPath(uuid.NewString(), uuid.NewString()), map[string]any{"assignments": []any{}}).Code)
}

func TestReplaceAssignments_Forbidden(t *testing.T) {
	f := newAuthzFixture(t)
	f.assign(t, f.hrAdmin, "", "")
	body := map[string]any{"assignments": []any{}}
	assert.Equal(t, 403, testSrv.PUT(replacePath(f), body, companyToken(f.staffID, f.companyID)).Code, "mencabut butuh role.assign")
	assert.True(t, f.serviceCheck(t, "employee.read", "", "").Allowed)
}

func TestReplaceAssignments_Invalid(t *testing.T) {
	f := newAuthzFixture(t)
	f.assign(t, f.hrAdmin, "", "")
	put := func(path string, items ...any) int {
		return testSrv.PUT(path, map[string]any{"assignments": items}, f.ownerH).Code
	}
	hr := map[string]any{"role_id": f.hrAdmin}
	assert.Equal(t, 422, put(assignPath(f.companyID, f.staffID), hr), "tanpa solution_id")
	assert.Equal(t, 422, testSrv.PUT(replacePath(f), map[string]any{}, f.ownerH).Code, "tanpa assignments")
	assert.Equal(t, 422, put(assignPath(f.companyID, uuid.NewString())+"?solution_id="+f.solutionID, hr), "bukan member")
	assert.Equal(t, 409, put(replacePath(f), hr, hr), "dobel")
	console := roleIDByCode(t, mustSolutionID(t, testConsoleSolution), "company_admin")
	assert.Equal(t, 422, put(replacePath(f), map[string]any{"role_id": console}), "role solution lain")
	// Satu salah → tidak ada yang berubah.
	assert.Equal(t, 422, put(replacePath(f), assignBody(f.supervisor, "branch", f.b1), map[string]any{"role_id": uuid.NewString()}))
	assert.True(t, f.serviceCheck(t, "employee.read", "", "").Allowed)
	assert.False(t, f.serviceCheck(t, "attendance.edit", "branch", f.b1).Allowed)
}

func TestReplaceAssignments_Success(t *testing.T) {
	f := newAuthzFixture(t)
	f.assign(t, f.hrAdmin, "", "")
	f.assign(t, f.supervisor, "branch", f.b1)
	b2 := mustCreateBranch(t, f.ownerH, f.companyID, "B2")
	// Role di solution lain (console) tidak boleh tersentuh.
	console := roleIDByCode(t, mustSolutionID(t, testConsoleSolution), "company_admin")
	require.Equal(t, 201, testSrv.POST(assignPath(f.companyID, f.staffID), map[string]any{"role_id": console}, adminHeader()).Code)

	type item struct {
		ID     string `json:"id"`
		RoleID string `json:"role_id"`
	}
	list := func() map[string]string {
		w := testSrv.GET(replacePath(f), f.ownerH)
		var items []item
		testhelper.DecodeBody(t, w, &items)
		out := map[string]string{}
		for _, it := range items {
			out[it.ID] = it.RoleID
		}
		return out
	}
	before := list()
	w := testSrv.PUT(replacePath(f), map[string]any{"assignments": []any{
		assignBody(f.supervisor, "branch", b2),
		assignBody(f.supervisor, "branch", strings.ToUpper(f.b1)),
	}}, f.ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	after := list()
	assert.Len(t, after, 2)
	for id, role := range before {
		if role == f.supervisor {
			assert.Contains(t, after, id, "assignment yang sama dipertahankan")
		}
	}
	assert.False(t, f.serviceCheck(t, "employee.read", "", "").Allowed)
	assert.Equal(t, 1, countRoleHolders(t, console, f.companyID)-1, "owner + staff")

	// Token service: solution dari client; [] mencabut semua.
	require.Equal(t, 200, testSrv.PUT(assignPath(f.companyID, f.staffID), map[string]any{"assignments": []any{}}, f.svc).Code)
	assert.Empty(t, list())
	assert.Equal(t, 2, countRoleHolders(t, console, f.companyID))
}

// ── Kenetralan ───────────────────────────────────────────────────────────────

// Dua solution dengan bentuk scope berbeda menjalankan alur penuh tanpa saling melihat data.
func TestNeutrality_TwoSolutions(t *testing.T) {
	_, _, companyID := mustCompanyOwner(t)
	branch := mustCreateBranch(t, adminHeader(), companyID, "N1")
	user := mustAddMember(t, companyID)

	type app struct {
		id  string
		svc map[string]string
	}
	setup := func(scopeTypes []any, permission, scopeType, value string) app {
		id, svc := newRoleSyncSolution(t)
		mustSync(t, id, svc, map[string]any{"version": "v2", "scope_types": scopeTypes,
			"permissions": []any{map[string]any{"code": permission, "name": "P"}}})
		mustSyncRoles(t, id, svc, roleCatalog("v1", systemRole("operator", false, perm(permission, scopeType))))
		w := testSrv.POST(assignPath(companyID, user), map[string]any{"role_id": roleIDByCode(t, id, "operator"),
			"scope_values": map[string]string{scopeType: value}}, svc)
		require.Equal(t, 201, w.Code, w.Body.String())
		return app{id, svc}
	}
	shop := setup([]any{}, "drawer:open", "branch", branch)
	crm := setup([]any{map[string]any{"code": "pipeline", "name": "Pipeline"}}, "deal.close", "pipeline", "42")

	assert.Len(t, listHolders(t, holdersPath(companyID, "permission", "drawer:open", "scope_type", "branch", "scope_id", branch), shop.svc), 1)
	assert.Len(t, listHolders(t, holdersPath(companyID, "permission", "deal.close", "scope_type", "pipeline", "scope_id", "42"), crm.svc), 1)
	// Tidak melihat maupun mengubah milik solution lain.
	assert.Empty(t, listHolders(t, holdersPath(companyID, "permission", "drawer:open", "scope_type", "branch", "scope_id", branch), crm.svc))
	assert.Equal(t, 422, testSrv.GET(holdersPath(companyID, "permission", "deal.close", "scope_type", "pipeline", "scope_id", "42"), shop.svc).Code)
	foreign := map[string]any{"operation": "revoke", "role_id": roleIDByCode(t, shop.id, "operator"), "user_ids": []string{user}}
	assert.Equal(t, 422, testSrv.POST(bulkPath(companyID), foreign, crm.svc).Code)
	require.Equal(t, 200, testSrv.PUT(assignPath(companyID, user), map[string]any{"assignments": []any{}}, crm.svc).Code)
	assert.Len(t, listHolders(t, holdersPath(companyID, "permission", "drawer:open", "scope_type", "branch", "scope_id", branch), shop.svc), 1)
}
