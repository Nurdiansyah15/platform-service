package api_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

func roleSyncPath(solutionID string) string {
	return "/api/v1/solutions/" + solutionID + "/roles/sync"
}

type roleSyncResult struct {
	Changed                bool `json:"changed"`
	Created                int  `json:"created"`
	Updated                int  `json:"updated"`
	Removed                int  `json:"removed"`
	Unchanged              int  `json:"unchanged"`
	GrantedToCompanyAdmins int  `json:"granted_to_company_admins"`
}

func systemRole(code string, grant bool, perms ...map[string]any) map[string]any {
	items := []any{}
	for _, p := range perms {
		items = append(items, p)
	}
	return map[string]any{"code": code, "name": "Role " + code, "grant_to_company_admin": grant, "permissions": items}
}

func perm(code, scope string) map[string]any {
	return map[string]any{"code": code, "scope_type": scope}
}

func roleCatalog(version string, roles ...map[string]any) map[string]any {
	items := []any{}
	for _, r := range roles {
		items = append(items, r)
	}
	return map[string]any{"version": version, "roles": items}
}

func mustSyncRoles(t *testing.T, solutionID string, h map[string]string, body map[string]any) roleSyncResult {
	t.Helper()
	w := testSrv.PUT(roleSyncPath(solutionID), body, h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got roleSyncResult
	testhelper.DecodeBody(t, w, &got)
	return got
}

// newRoleSyncSolution membuat solution dengan katalog orders.read / orders.write. Solution
// dinonaktifkan di akhir test agar role-nya tidak ikut diberikan ke company milik test lain.
func newRoleSyncSolution(t *testing.T) (solutionID string, svc map[string]string) {
	t.Helper()
	solutionID = mustCreateSolution(t, testhelper.UniqueCode("rs"))
	t.Cleanup(func() {
		_, _ = testSrv.DB.ExecContext(context.Background(), `UPDATE solutions SET status = 'inactive' WHERE id = $1`, solutionID)
	})
	svc = testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solutionID, "catalog:sync", "authz:check", "roles:write"), ""))
	mustSync(t, solutionID, svc, catalog("v1", [2]string{"orders.read", "R"}, [2]string{"orders.write", "W"}))
	return solutionID, svc
}

func roleIDByCode(t *testing.T, solutionID, code string) string {
	t.Helper()
	var id string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT id FROM roles WHERE solution_id = $1 AND code = $2 AND deleted_at IS NULL`, solutionID, code).Scan(&id))
	return id
}

func countRoleHolders(t *testing.T, roleID, companyID string) int {
	t.Helper()
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM user_role_assignments WHERE role_id = $1 AND company_id = $2`, roleID, companyID).Scan(&n))
	return n
}

// ── Akses & validasi ─────────────────────────────────────────────────────────

func TestRoleSync_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.PUT(roleSyncPath(uuid.NewString()), roleCatalog("v1")).Code)
}

func TestRoleSync_Forbidden(t *testing.T) {
	solID, _ := newRoleSyncSolution(t)
	_, foreign := newRoleSyncSolution(t)
	assert.Equal(t, 403, testSrv.PUT(roleSyncPath(solID), roleCatalog("v1"), foreign).Code, "client solution lain")

	noScope := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "roles:write"), ""))
	assert.Equal(t, 403, testSrv.PUT(roleSyncPath(solID), roleCatalog("v1"), noScope).Code, "tanpa catalog:sync")

	tok, _, _ := mustLoginNewUser(t)
	assert.Equal(t, 403, testSrv.PUT(roleSyncPath(solID), roleCatalog("v1"), testhelper.BearerHeader(tok.AccessToken)).Code, "user biasa")

	console := mustSolutionID(t, testConsoleSolution)
	assert.Equal(t, 403, testSrv.PUT(roleSyncPath(console), roleCatalog("v1"), adminHeader()).Code, "solution console")
}

func TestRoleSync_NotFound(t *testing.T) {
	assert.Equal(t, 404, testSrv.PUT(roleSyncPath(uuid.NewString()), roleCatalog("v1"), adminHeader()).Code)
}

func TestRoleSync_InvalidPayload(t *testing.T) {
	solID, svc := newRoleSyncSolution(t)
	read := perm("orders.read", "company")
	tests := map[string]map[string]any{
		"tanpa version":             {"roles": []any{}},
		"tanpa roles":               {"version": "v1"},
		"permission tidak dikenal":  roleCatalog("v1", systemRole("a", false, perm("x.read", "company"))),
		"scope tidak dikenal":       roleCatalog("v1", systemRole("a", false, perm("orders.read", "region"))),
		"code dobel":                roleCatalog("v1", systemRole("a", false, read), systemRole("a", false, read)),
		"code tidak valid":          roleCatalog("v1", systemRole("A B", false, read)),
		"dua role company_admin":    roleCatalog("v1", systemRole("a", true, read), systemRole("b", true, read)),
		"company_admin scope lain":  roleCatalog("v1", systemRole("a", true, perm("orders.read", "branch"))),
		"satu salah, semua ditolak": roleCatalog("v1", systemRole("ok", false, read), systemRole("b", false, perm("x", "company"))),
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			w := testSrv.PUT(roleSyncPath(solID), body, svc)
			assert.Equal(t, 422, w.Code, w.Body.String())
		})
	}
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM roles WHERE solution_id = $1`, solID).Scan(&n))
	assert.Zero(t, n, "tidak ada role tersimpan sebagian")
}

func TestRoleSync_Conflict(t *testing.T) {
	solID, svc := newRoleSyncSolution(t)
	mustCreateRole(t, solutionRolesPath(solID), "manual", adminHeader())
	w := testSrv.PUT(roleSyncPath(solID), roleCatalog("v1", systemRole("manual", false)), svc)
	assert.Equal(t, 409, w.Code, "bentrok role global manual")

	mustSyncRoles(t, solID, svc, roleCatalog("v1", systemRole("cashier", false, perm("orders.read", "company"))))
	_, userID, companyID := mustCompanyOwner(t)
	roleID := roleIDByCode(t, solID, "cashier")
	require.Equal(t, 201, testSrv.POST(assignPath(companyID, userID), map[string]any{"role_id": roleID}, adminHeader()).Code)

	assert.Equal(t, 409, testSrv.PUT(roleSyncPath(solID), roleCatalog("v2"), svc).Code, "role dihapus tetapi masih dipakai")
	assert.Equal(t, 409, testSrv.PUT(roleSyncPath(solID),
		roleCatalog("v2", systemRole("cashier", false, perm("orders.read", "branch"))), svc).Code, "scope baru pada role terpakai")
}

// ── Sukses ───────────────────────────────────────────────────────────────────

func TestRoleSync_Lifecycle(t *testing.T) {
	solID, svc := newRoleSyncSolution(t)
	custom := mustCreateRole(t, solutionRolesPath(solID), "manual", adminHeader())

	v1 := roleCatalog("v1", systemRole("cashier", false, perm("orders.read", "branch")), systemRole("auditor", false))
	assert.Equal(t, roleSyncResult{Changed: true, Created: 2}, mustSyncRoles(t, solID, svc, v1))
	assert.Equal(t, roleSyncResult{}, mustSyncRoles(t, solID, svc, v1), "versi sama dilewati")

	got := mustSyncRoles(t, solID, svc, roleCatalog("v2",
		systemRole("cashier", false, perm("orders.read", "branch")),
		systemRole("auditor", false, perm("orders.read", "company"))))
	assert.Equal(t, roleSyncResult{Changed: true, Updated: 1, Unchanged: 1}, got)

	cashier := roleIDByCode(t, solID, "cashier")
	assert.Equal(t, 403, testSrv.PATCH("/api/v1/roles/"+cashier, map[string]any{"name": "X"}, adminHeader()).Code, "role sistem read-only")

	got = mustSyncRoles(t, solID, svc, roleCatalog("v3", systemRole("auditor", false, perm("orders.read", "company"))))
	assert.Equal(t, roleSyncResult{Changed: true, Removed: 1, Unchanged: 1}, got)
	assert.Equal(t, 404, testSrv.GET("/api/v1/roles/"+cashier, adminHeader()).Code)
	assert.Equal(t, 200, testSrv.GET("/api/v1/roles/"+custom, adminHeader()).Code, "role manual tidak disentuh")

	assert.Equal(t, 2, countEventsBySolution(t, "role.created", solID)-1, "2 role sistem + 1 manual")
	assert.Equal(t, 1, countEventsBySolution(t, "role.deleted", solID))

	var version string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT role_catalog_version FROM solutions WHERE id = $1`, solID).Scan(&version))
	assert.Equal(t, "v3", version)
}

func TestRoleSync_GrantToCompanyAdmin(t *testing.T) {
	_, existingOwner, existing := mustCompanyOwner(t)
	solID, svc := newRoleSyncSolution(t)
	plainSol, plainSvc := newRoleSyncSolution(t)
	read := perm("orders.read", "company")
	mustSyncRoles(t, plainSol, plainSvc, roleCatalog("v1", systemRole("admin", false, read)))

	got := mustSyncRoles(t, solID, svc, roleCatalog("v1", systemRole("admin", true, read)))
	assert.Positive(t, got.GrantedToCompanyAdmins)
	roleID, plainRole := roleIDByCode(t, solID, "admin"), roleIDByCode(t, plainSol, "admin")
	assert.Equal(t, 1, countRoleHolders(t, roleID, existing), "pemegang company_admin yang ada")

	_, _, created := mustCompanyOwner(t)
	assert.Equal(t, 1, countRoleHolders(t, roleID, created), "company baru")
	assert.Zero(t, countRoleHolders(t, plainRole, created), "solution yang tidak menandai role")

	// company_admin yang diberikan manual ikut mendapat role turunan.
	member := mustCreateUser(t, testhelper.UniqueEmail("ca"))
	require.Equal(t, 201, testSrv.POST(membersPath(created), map[string]any{"user_id": member}, adminHeader()).Code)
	admin := roleIDByCode(t, mustSolutionID(t, testConsoleSolution), "company_admin")
	require.Equal(t, 201, testSrv.POST(assignPath(created, member), map[string]any{"role_id": admin}, adminHeader()).Code)
	assert.Equal(t, 2, countRoleHolders(t, roleID, created))

	// Pencabutan manual tidak dibatalkan sync berikutnya, walau tanda dilepas lalu dipasang lagi.
	_, err := testSrv.DB.ExecContext(context.Background(),
		`DELETE FROM user_role_assignments WHERE role_id = $1 AND company_id = $2 AND user_id = $3`, roleID, existing, existingOwner)
	require.NoError(t, err)
	mustSyncRoles(t, solID, svc, roleCatalog("v2", systemRole("admin", false, read)))
	got = mustSyncRoles(t, solID, svc, roleCatalog("v3", systemRole("admin", true, read)))
	assert.Zero(t, got.GrantedToCompanyAdmins)
	assert.Zero(t, countRoleHolders(t, roleID, existing))

	// Tanda dapat berpindah role dalam satu sync.
	mustSyncRoles(t, solID, svc, roleCatalog("v4", systemRole("boss", true, read), systemRole("admin", false, read)))
	assert.Equal(t, 1, countRoleHolders(t, roleIDByCode(t, solID, "boss"), existing))

	// Solution nonaktif tidak ikut memberi role.
	_, err = testSrv.DB.ExecContext(context.Background(), `UPDATE solutions SET status = 'inactive' WHERE id = $1`, solID)
	require.NoError(t, err)
	_, _, after := mustCompanyOwner(t)
	assert.Zero(t, countRoleHolders(t, roleIDByCode(t, solID, "boss"), after))
}

// Company dibuat bersamaan dengan role baru ditandai: pembuatnya tidak boleh terlewat.
func TestRoleSync_ConcurrentWithCompanyCreate(t *testing.T) {
	for range 10 {
		solID, svc := newRoleSyncSolution(t)
		tok, _, _ := mustLoginNewUser(t)
		slug := testhelper.UniqueCode("race")
		var (
			wg           sync.WaitGroup
			sync, create int
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			sync = testSrv.PUT(roleSyncPath(solID), roleCatalog("v1", systemRole("admin", true, perm("orders.read", "company"))), svc).Code
		}()
		go func() {
			defer wg.Done()
			create = testSrv.POST("/api/v1/companies", map[string]any{"name": slug, "slug": slug}, testhelper.BearerHeader(tok.AccessToken)).Code
		}()
		wg.Wait()
		require.Equal(t, []int{200, 201}, []int{sync, create})

		var companyID string
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT id FROM companies WHERE slug = $1`, slug).Scan(&companyID))
		assert.Equal(t, 1, countRoleHolders(t, roleIDByCode(t, solID, "admin"), companyID))
	}
}

// GATE-SUBSCRIPTION (nonaktif sementara): role turunan company_admin hanya untuk company yang
// berlangganan, dan menyusul saat company berlangganan.
// func TestRoleSync_GrantToCompanyAdmin_RequiresSubscription(t *testing.T) {
// 	_, _, company := mustCompanyOwner(t)
// 	solID, svc := newRoleSyncSolution(t)
// 	mustSyncRoles(t, solID, svc, roleCatalog("v1", systemRole("admin", true, perm("orders.read", "company"))))
// 	roleID := roleIDByCode(t, solID, "admin")
// 	assert.Zero(t, countRoleHolders(t, roleID, company), "backfill tanpa subscription")
// 	_, _, later := mustCompanyOwner(t)
// 	assert.Zero(t, countRoleHolders(t, roleID, later), "company baru tanpa subscription")
//
// 	mustSubscribe(t, company, mustCreatePlan(t, solID, "basic", nil))
// 	assert.Equal(t, 1, countRoleHolders(t, roleID, company), "menyusul saat berlangganan")
// 	assert.Empty(t, listHolders(t, holdersPath(later, "permission", "orders.read"), svc))
// 	assert.Len(t, listHolders(t, holdersPath(company, "permission", "orders.read"), svc), 1)
// }
