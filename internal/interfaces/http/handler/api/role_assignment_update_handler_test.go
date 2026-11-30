package api_test

import (
	"context"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

func branchScope(id string) map[string]string { return map[string]string{"branch": id} }

type assignmentResult struct {
	ID          string            `json:"id"`
	RoleID      string            `json:"role_id"`
	UserID      string            `json:"user_id"`
	ScopeValues map[string]string `json:"scope_values"`
	ScopeLabels map[string]string `json:"scope_labels"`
}

// targetAssignment memberi role ke target oleh owner dan mengembalikan ID-nya.
func (f grantFixture) targetAssignment(t *testing.T, body map[string]any) string {
	t.Helper()
	w := f.give(f.ownerH, body)
	require.Equal(t, 201, w.Code, w.Body.String())
	var got assignmentResult
	testhelper.DecodeBody(t, w, &got)
	return got.ID
}

func patchAssignment(id string, values map[string]string, h ...map[string]string) *httptest.ResponseRecorder {
	return testSrv.PATCH(revokePath(id), map[string]any{"scope_values": values}, h...)
}

func TestAssignmentUpdate_Success(t *testing.T) {
	f := newGrantFixture(t)
	id := f.targetAssignment(t, assignBody(f.kacab, "branch", f.b1))
	created, deleted := countEvents(t, "role_assignment.created", f.companyID), countEvents(t, "role_assignment.deleted", f.companyID)

	w := patchAssignment(id, branchScope(f.b2), f.ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got assignmentResult
	testhelper.DecodeBody(t, w, &got)
	assert.NotEqual(t, id, got.ID, "ID baru")
	assert.Equal(t, branchScope(f.b2), got.ScopeValues)
	assert.Equal(t, f.kacab, got.RoleID)
	assert.Equal(t, f.targetID, got.UserID)
	assert.Equal(t, created+1, countEvents(t, "role_assignment.created", f.companyID))
	assert.Equal(t, deleted+1, countEvents(t, "role_assignment.deleted", f.companyID))

	list := listAssignments(t, assignPath(f.companyID, f.targetID), f.ownerH)
	require.Len(t, list, 1)
	assert.Equal(t, got.ID, list[0].ID)
	assert.Equal(t, 404, patchAssignment(id, branchScope(f.b1), f.ownerH).Code, "ID lama tidak berlaku")
}

func TestAssignmentUpdate_Unchanged(t *testing.T) {
	f := newGrantFixture(t)
	id := f.targetAssignment(t, assignBody(f.kacab, "branch", f.b1))
	before := countEvents(t, "role_assignment.created", f.companyID)
	for _, body := range []map[string]any{{}, {"scope_values": branchScope(" " + f.b1 + " ")}} {
		w := testSrv.PATCH(revokePath(id), body, f.ownerH)
		require.Equal(t, 200, w.Code, w.Body.String())
		var got assignmentResult
		testhelper.DecodeBody(t, w, &got)
		assert.Equal(t, id, got.ID)
	}
	assert.Equal(t, before, countEvents(t, "role_assignment.created", f.companyID))
	f.console(t, "viewer", "company", "", "audit.read")
	assert.Equal(t, 403, testSrv.PATCH(revokePath(id), map[string]any{}, f.staffH).Code, "tanpa perubahan pun butuh role.assign")
}

func TestAssignmentUpdate_Labels(t *testing.T) {
	f := newGrantFixture(t)
	id := f.targetAssignment(t, map[string]any{"role_id": f.kadep, "scope_values": map[string]string{"department": "D1"}, "scope_labels": map[string]string{"department": "Keuangan"}})
	do := func(body map[string]any) assignmentResult {
		w := testSrv.PATCH(revokePath(id), body, f.ownerH)
		require.Equal(t, 200, w.Code, w.Body.String())
		var got assignmentResult
		testhelper.DecodeBody(t, w, &got)
		id = got.ID
		return got
	}
	assert.Equal(t, map[string]string{"department": "Akuntansi"}, do(map[string]any{"scope_labels": map[string]string{"department": "Akuntansi"}}).ScopeLabels)
	got := do(map[string]any{"scope_values": map[string]string{"department": "D2"}})
	assert.Empty(t, got.ScopeLabels, "label nilai lama tidak menempel di nilai baru")
	assert.Equal(t, "D2", got.ScopeValues["department"])
	got = do(map[string]any{"scope_values": map[string]string{"department": "D3"}, "scope_labels": map[string]string{"department": "Gudang"}})
	assert.Equal(t, "Gudang", got.ScopeLabels["department"])
}

func TestAssignmentUpdate_Access(t *testing.T) {
	f := newGrantFixture(t)
	id := f.targetAssignment(t, assignBody(f.kacab, "branch", f.b1))
	assert.Equal(t, 401, patchAssignment(id, branchScope(f.b2)).Code)
	assert.Equal(t, 403, patchAssignment(id, branchScope(f.b2), f.staffH).Code, "tanpa role.assign")
	assert.Equal(t, 404, patchAssignment(uuid.NewString(), branchScope(f.b2), f.ownerH).Code)
	strangerH, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 404, patchAssignment(id, branchScope(f.b2), strangerH).Code)
	other := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, mustCreateSolution(t, testhelper.UniqueCode("oth")), "roles:write"), ""))
	assert.Equal(t, 404, patchAssignment(id, branchScope(f.b2), other).Code)
	assert.Equal(t, 200, patchAssignment(id, branchScope(f.b2), f.svc).Code, "service pemilik solution")
}

func TestAssignmentUpdate_Invalid(t *testing.T) {
	f := newGrantFixture(t)
	id := f.targetAssignment(t, assignBody(f.kacab, "branch", f.b1))
	foreign := mustCreateBranch(t, adminHeader(), mustCreateCompany(t, adminHeader()), "X1")
	for name, values := range map[string]map[string]string{
		"kosong":       {},
		"branch asing": branchScope(foreign),
		"kunci lain":   {"branch": f.b2, "department": "D1"},
	} {
		assert.Equal(t, 422, patchAssignment(id, values, f.ownerH).Code, name)
	}
	list := listAssignments(t, assignPath(f.companyID, f.targetID), f.ownerH)
	require.Len(t, list, 1)
	assert.Equal(t, id, list[0].ID, "kegagalan tidak mencabut yang lama")
}

func TestAssignmentUpdate_Duplicate(t *testing.T) {
	f := newGrantFixture(t)
	id := f.targetAssignment(t, assignBody(f.kacab, "branch", f.b1))
	f.targetAssignment(t, assignBody(f.kacab, "branch", f.b2))
	assert.Equal(t, 409, patchAssignment(id, branchScope(f.b2), f.ownerH).Code)
	assert.Len(t, listAssignments(t, assignPath(f.companyID, f.targetID), f.ownerH), 2)
}

// Hak pelaku diperiksa untuk nilai lama dan baru, termasuk anti eskalasi.
func TestAssignmentUpdate_OldAndNewScope(t *testing.T) {
	f := newGrantFixture(t)
	f.staffH["Accept-Language"] = "id"
	f.console(t, "assigner_b1", "branch", f.b1, "role.assign")
	f.assign(t, f.kacab, "branch", f.b1)
	at1 := f.targetAssignment(t, assignBody(f.kacab, "branch", f.b1))
	assert.Equal(t, 403, patchAssignment(at1, branchScope(f.b2), f.staffH).Code, "cabang tujuan di luar wewenang")
	at2 := f.targetAssignment(t, assignBody(f.kacab, "branch", f.b2))
	assert.Equal(t, 403, patchAssignment(at2, branchScope(f.b1), f.staffH).Code, "cabang asal di luar wewenang")

	f.console(t, "assigner_b2", "branch", f.b2, "role.assign")
	require.Equal(t, 200, testSrv.DELETE(revokePath(at2), f.ownerH).Code)
	assertGrantDenied(t, patchAssignment(at1, branchScope(f.b2), f.staffH), "tidak memegang hak di cabang tujuan")
	f.assign(t, f.kacab, "branch", f.b2)
	assert.Equal(t, 200, patchAssignment(at1, branchScope(f.b2), f.staffH).Code)
}

// Mencabut bersamaan dengan mengubah scope: bila pencabutan dilaporkan berhasil, role benar-benar hilang.
func TestAssignmentUpdate_ConcurrentRevoke(t *testing.T) {
	f := newGrantFixture(t)
	for i := range 12 {
		id := f.targetAssignment(t, assignBody(f.kacab, "branch", f.b1))
		bulk := i%2 == 1
		var wg sync.WaitGroup
		var patched, revoked int
		wg.Add(2)
		go func() { defer wg.Done(); patched = patchAssignment(id, branchScope(f.b2), f.ownerH).Code }()
		go func() {
			defer wg.Done()
			if bulk {
				revoked = testSrv.POST(bulkPath(f.companyID), map[string]any{"operation": "revoke", "role_id": f.kacab, "user_ids": []string{f.targetID}}, f.ownerH).Code
				return
			}
			revoked = testSrv.DELETE(revokePath(id), f.ownerH).Code
		}()
		wg.Wait()
		left := len(listAssignments(t, assignPath(f.companyID, f.targetID), f.ownerH))
		if revoked == 200 {
			assert.Zero(t, left, "patch=%d bulk=%v", patched, bulk)
		} else {
			assert.Equal(t, 404, revoked)
			assert.Equal(t, 200, patched)
			assert.Equal(t, 1, left)
		}
		_, err := testSrv.DB.ExecContext(context.Background(), `DELETE FROM user_role_assignments WHERE user_id = $1`, f.targetID)
		require.NoError(t, err)
	}
}

// ── Permission role dalam company ────────────────────────────────────────────

func TestCompanyRolePermissions_List(t *testing.T) {
	f := newGrantFixture(t)
	role := f.customRole(t, "kustom", rolePerm("items.read", "branch"))
	path := companyRolePermissionsPath(f.companyID, role)
	assert.Equal(t, 401, testSrv.GET(path).Code)
	strangerH, _, strangerCompany := mustCompanyOwner(t)
	assert.Equal(t, 403, testSrv.GET(path, strangerH).Code)
	assert.Equal(t, 404, testSrv.GET(companyRolePermissionsPath(strangerCompany, role), strangerH).Code, "custom role company lain")
	assert.Equal(t, 404, testSrv.GET(companyRolePermissionsPath(f.companyID, uuid.NewString()), f.ownerH).Code)
	other := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, mustCreateSolution(t, testhelper.UniqueCode("oth")), "roles:write"), ""))
	assert.Equal(t, 404, testSrv.GET(path, other).Code)

	for _, h := range []map[string]string{f.ownerH, f.staffH, f.svc} {
		w := testSrv.GET(path, h)
		require.Equal(t, 200, w.Code, w.Body.String())
		assert.Equal(t, []string{"items.read"}, permissionCodesOf(t, w.Body.Bytes()))
	}
	w := testSrv.GET(companyRolePermissionsPath(f.companyID, f.hrAdmin), f.ownerH)
	assert.ElementsMatch(t, []string{"employee.read", "employee.write"}, permissionCodesOf(t, w.Body.Bytes()), "role global")
}

// ── Versi katalog ────────────────────────────────────────────────────────────

func TestCatalogVersion(t *testing.T) {
	sol := mustCreateSolution(t, testhelper.UniqueCode("cv"))
	path := "/api/v1/solutions/" + sol + "/catalog-version"
	get := func() (got struct {
		Permission *string `json:"permission_catalog_version"`
		Role       *string `json:"role_catalog_version"`
	}) {
		w := testSrv.GET(path, userHeader())
		require.Equal(t, 200, w.Code, w.Body.String())
		testhelper.DecodeBody(t, w, &got)
		return got
	}
	assert.Equal(t, 401, testSrv.GET(path).Code)
	assert.Equal(t, 404, testSrv.GET("/api/v1/solutions/"+uuid.NewString()+"/catalog-version", userHeader()).Code)
	got := get()
	assert.Nil(t, got.Permission)
	assert.Nil(t, got.Role)
	mustSync(t, sol, adminHeader(), catalog("p-1", [2]string{"a.read", "A"}))
	require.Equal(t, 200, testSrv.PUT("/api/v1/solutions/"+sol+"/roles/sync", map[string]any{"version": "r-1", "roles": []any{}}, adminHeader()).Code)
	got = get()
	assert.Equal(t, "p-1", *got.Permission)
	assert.Equal(t, "r-1", *got.Role)

	require.Equal(t, 200, testSrv.PATCH("/api/v1/solutions/"+sol, map[string]any{"status": "inactive"}, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.GET(path, userHeader()).Code)
	assert.Equal(t, 200, testSrv.GET(path, adminHeader()).Code)
}
