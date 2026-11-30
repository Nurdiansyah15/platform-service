package api_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

// takeoverFixture — staff pemegang member.manage saja dan target dengan hak solution. Mengambil
// alih akun target setara dengan memberi hak target ke diri sendiri.
type takeoverFixture struct {
	grantFixture
	usersSvc map[string]string
}

func newTakeoverFixture(t *testing.T) takeoverFixture {
	t.Helper()
	f := takeoverFixture{grantFixture: newGrantFixture(t)}
	f.console(t, "hrd", "company", "", "member.manage")
	f.usersSvc = testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "users:write"), ""))
	return f
}

func (f takeoverFixture) giveTarget(t *testing.T, body map[string]any) {
	t.Helper()
	w := f.give(f.ownerH, body)
	require.Equal(t, 201, w.Code, w.Body.String())
}

func (f takeoverFixture) reset(h map[string]string) int {
	return companyReset(f.companyID, f.targetID, "link", h)
}

func (f takeoverFixture) exec(t *testing.T, q string, args ...any) {
	t.Helper()
	_, err := testSrv.DB.ExecContext(context.Background(), q, args...)
	require.NoError(t, err)
}

func TestTakeover_Link_MustHoldTargetGrants(t *testing.T) {
	f := newTakeoverFixture(t)
	assert.Equal(t, 200, f.reset(f.staffH), "target tanpa hak")

	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	assert.Equal(t, 403, f.reset(f.staffH), "target memegang hak lebih")
	markVerified(t, f.targetID)
	assert.Equal(t, 200, companyReset(f.companyID, f.targetID, "email", f.staffH), "email hanya sampai ke pemilik")
	assert.Equal(t, 200, f.reset(f.ownerH), "company_admin")
	assert.Equal(t, 200, f.reset(adminHeader()), "platform admin")
	assert.Equal(t, 200, f.reset(f.usersSvc), "service pemilik solution")

	reader := f.customRole(t, "reader", rolePerm("employee.read", "company"))
	f.assign(t, reader, "", "")
	assert.Equal(t, 403, f.reset(f.staffH), "baru memegang sebagian")
	f.assign(t, f.hrAdmin, "", "")
	assert.Equal(t, 200, f.reset(f.staffH), "memegang semua hak target")
}

func TestTakeover_Link_ScopeMatters(t *testing.T) {
	f := newTakeoverFixture(t)
	f.giveTarget(t, assignBody(f.kacab, "branch", f.b1))
	f.assign(t, f.kacab, "branch", f.b2)
	assert.Equal(t, 403, f.reset(f.staffH), "cabang lain")
	f.assign(t, f.kacab, "branch", f.b1)
	assert.Equal(t, 200, f.reset(f.staffH))
	f.giveTarget(t, assignBody(f.kadep, "department", "D1"))
	assert.Equal(t, 403, f.reset(f.staffH), "scope custom")
}

// Service hanya dianggap memegang hak solution-nya sendiri.
func TestTakeover_Link_ServiceOtherSolution(t *testing.T) {
	f := newTakeoverFixture(t)
	other := mustCreateSolution(t, testhelper.UniqueCode("tk"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, other, "users:write"), ""))
	assert.Equal(t, 200, f.reset(svc), "target tanpa hak")
	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	assert.Equal(t, 403, f.reset(svc))

	// Hak di dua solution: pemilik salah satunya pun tidak cukup.
	mustSync(t, other, adminHeader(), catalog("v1", [2]string{"x.read", "X"}))
	role := mustCreateRole(t, solutionRolesPath(other), "x", adminHeader())
	require.Equal(t, 200, testSrv.PUT(rolePermissionsPath(role), permsBody([]string{"x.read"}), adminHeader()).Code)
	f.giveTarget(t, map[string]any{"role_id": role})
	assert.Equal(t, 403, f.reset(svc))
	assert.Equal(t, 403, f.reset(f.usersSvc))
}

// Hak company suspended kembali saat diaktifkan, jadi tetap melindungi akun.
func TestTakeover_Link_SuspendedCompany(t *testing.T) {
	f := newTakeoverFixture(t)
	other := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, mustCreateSolution(t, testhelper.UniqueCode("tk")), "users:write"), ""))
	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	f.exec(t, `UPDATE companies SET status = 'suspended' WHERE id = $1`, f.companyID)
	assert.Equal(t, 403, f.reset(other))
}

func TestTakeover_Link_RecheckedOnUse(t *testing.T) {
	f := newTakeoverFixture(t)
	link := func(h map[string]string) string { return mustResetLink(t, f.companyID, f.targetID, h) }
	other := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, mustCreateSolution(t, testhelper.UniqueCode("tk")), "users:write"), ""))

	// Target mendapat hak setelah link terbit.
	byStaff := link(f.staffH)
	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	assert.Equal(t, 400, reset(byStaff, newTestPassword), "penerbit tidak memegang hak baru target")

	assert.Equal(t, 200, reset(link(f.usersSvc), "PasswordServis-11"), "service pemilik solution")
	assert.Equal(t, 200, reset(link(f.ownerH), "PasswordOwner-22"), "company_admin")

	// Penerbit kehilangan hak, atau tidak lagi aktif, setelah link terbit.
	f.assign(t, f.hrAdmin, "", "")
	assert.Equal(t, 200, reset(link(f.staffH), "PasswordStaff-33"))
	byStaff = link(f.staffH)
	f.exec(t, `UPDATE company_members SET status = 'suspended' WHERE company_id = $1 AND user_id = $2`, f.companyID, f.staffID)
	assert.Equal(t, 400, reset(byStaff, "PasswordStaff-44"), "penerbit suspended")
	f.exec(t, `UPDATE company_members SET status = 'active' WHERE company_id = $1 AND user_id = $2`, f.companyID, f.staffID)
	byStaff = link(f.staffH)
	f.exec(t, `DELETE FROM user_role_assignments WHERE user_id = $1 AND role_id = $2`, f.staffID, f.hrAdmin)
	assert.Equal(t, 400, reset(byStaff, "PasswordStaff-55"), "penerbit kehilangan hak")

	f.exec(t, `DELETE FROM user_role_assignments WHERE user_id = $1`, f.targetID)
	byOther := link(other)
	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	assert.Equal(t, 400, reset(byOther, "PasswordLain-66"), "service solution lain")
}

// Penerbit yang bukan member company itu lagi.
func TestTakeover_Link_IssuerRemoved(t *testing.T) {
	f := newTakeoverFixture(t)
	f.assign(t, f.hrAdmin, "", "")
	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	token := mustResetLink(t, f.companyID, f.targetID, f.staffH)
	require.Less(t, testSrv.DELETE("/api/v1/companies/"+f.companyID+"/members/"+f.staffID, f.ownerH).Code, 300)
	assert.Equal(t, 400, reset(token, newTestPassword))
}

func TestTakeover_Identifiers(t *testing.T) {
	f := newTakeoverFixture(t)
	patch := func(h map[string]string) int {
		return testSrv.PATCH(identifiersPath(f.companyID, f.targetID), map[string]any{"email": testhelper.UniqueEmail("ambil")}, h).Code
	}
	assert.Equal(t, 200, patch(f.staffH), "target tanpa hak")
	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	assert.Equal(t, 403, patch(f.staffH))
	assert.Equal(t, 200, patch(f.usersSvc))
	assert.Equal(t, 200, patch(f.ownerH))
}

func TestTakeover_Activation(t *testing.T) {
	f := newTakeoverFixture(t)
	created := mustCreateNoPassword(t, f.companyID, map[string]any{"username": uniqueUsername()}, f.staffH)
	f.targetID = created.UserID
	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	assert.Equal(t, 400, reset(tokenIn(t, *created.Activation.Link), newTestPassword), "link lama milik staff")

	resend := func(h map[string]string) int {
		return testSrv.POST(resendPath(f.companyID, f.targetID), map[string]any{"delivery": "link"}, h).Code
	}
	assert.Equal(t, 403, resend(f.staffH))
	assert.Equal(t, 200, resend(f.usersSvc))
	assert.Equal(t, 200, resend(f.ownerH))

	// Alur lazim solution: buat akun, beri role, lalu pemilik mengaktifkan.
	bySvc := mustCreateNoPassword(t, f.companyID, map[string]any{"username": uniqueUsername()}, f.usersSvc)
	f.targetID = bySvc.UserID
	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	assert.Equal(t, 200, reset(tokenIn(t, *bySvc.Activation.Link), newTestPassword))

	// Staff yang memegang hak yang sama boleh menyerahkan tautannya.
	f.assign(t, f.hrAdmin, "", "")
	byStaff := mustCreateNoPassword(t, f.companyID, map[string]any{"username": uniqueUsername()}, f.staffH)
	f.targetID = byStaff.UserID
	f.giveTarget(t, map[string]any{"role_id": f.hrAdmin})
	assert.Equal(t, 200, reset(tokenIn(t, *byStaff.Activation.Link), newTestPassword))
}

// Role console hanya boleh diambil alih pemegang seluruh permission platform, walau pelaku
// memegang permission yang sama dengan target.
func TestTakeover_ConsoleRole_SamePermissionNotEnough(t *testing.T) {
	f := newTakeoverFixture(t)
	role := mustCreateRole(t, companyRolesPath(f.companyID, mustSolutionID(t, testConsoleSolution)), "hrd_lain", f.ownerH)
	require.Equal(t, 200, testSrv.PUT(companyRolePermissionsPath(f.companyID, role), permsBody([]string{"member.manage"}), f.ownerH).Code)
	f.giveTarget(t, map[string]any{"role_id": role})
	assert.Equal(t, 403, f.reset(f.staffH))
	assert.Equal(t, 200, f.reset(f.ownerH))
}
