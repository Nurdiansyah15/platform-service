package api_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

func solutionBranchesPath(companyID, solutionID string) string {
	return "/api/v1/companies/" + companyID + "/solutions/" + solutionID + "/branches"
}

// branchLimitFixture — company berlangganan plan dengan benefit cabang ber-enforcement hard (solution masih open).
type branchLimitFixture struct {
	ownerH                          map[string]string
	ownerID, companyID, solutionID  string
	planID, benefitID, subscription string
	b1, b2, b3                      string
}

func newBranchLimitFixture(t *testing.T, limit any) branchLimitFixture {
	t.Helper()
	var f branchLimitFixture
	f.ownerH, f.ownerID, f.companyID = mustCompanyOwner(t)
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT id, solution_id, plan_id FROM subscriptions WHERE company_id = $1`, f.companyID).Scan(&f.subscription, &f.solutionID, &f.planID))
	f.benefitID = mustCreateBenefit(t, f.solutionID, "max_branches", "integer", "sum",
		map[string]any{"metering": "gauge", "usage_source": "platform.branches", "enforcement": "hard"})
	mustReplacePlanBenefits(t, f.planID, map[string]any{f.benefitID: limit})
	mustApply(t, f.planID, false)
	exec(t, `UPDATE plans SET is_default = TRUE WHERE id = $1`, f.planID)
	f.b1 = mustCreateBranch(t, f.ownerH, f.companyID, "B1")
	f.b2 = mustCreateBranch(t, f.ownerH, f.companyID, "B2")
	f.b3 = mustCreateBranch(t, f.ownerH, f.companyID, "B3")
	return f
}

// gate menyalakan access_mode subscription lewat API (cabang tertua langsung diaktifkan sampai batas).
func (f branchLimitFixture) gate(t *testing.T) {
	t.Helper()
	w := testSrv.PUT(gatePath(f.solutionID, "access-mode"), map[string]any{"access_mode": "subscription", "confirm": true}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
}

func (f branchLimitFixture) path(branchID string) string {
	return solutionBranchesPath(f.companyID, f.solutionID) + "/" + branchID
}

type solutionBranchItem struct {
	BranchID    string  `json:"branch_id"`
	Code        string  `json:"code"`
	Active      bool    `json:"active"`
	Limited     bool    `json:"limited"`
	ActivatedAt *string `json:"activated_at"`
	ActivatedBy *string `json:"activated_by"`
}

// activeCodes — code cabang yang aktif di solution, urut code.
func (f branchLimitFixture) activeCodes(t *testing.T, h map[string]string) []string {
	t.Helper()
	w := testSrv.GET(solutionBranchesPath(f.companyID, f.solutionID)+"?active=true", h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var items []solutionBranchItem
	testhelper.DecodeBody(t, w, &items)
	out := []string{}
	for _, it := range items {
		out = append(out, it.Code)
	}
	return out
}

func (f branchLimitFixture) used(t *testing.T) string {
	t.Helper()
	w := testSrv.GET(usagePath(f.companyID, f.solutionID)+"/max_branches", adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got struct {
		Used        string `json:"used"`
		Enforcement string `json:"enforcement"`
	}
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "hard", got.Enforcement)
	return got.Used
}

// ── Benefit enforcement ──────────────────────────────────────────────────────

func TestBenefit_Enforcement_InvalidPayload(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("enf"))
	for name, extra := range map[string]map[string]any{
		"members":  {"metering": "gauge", "usage_source": "platform.members", "enforcement": "hard"},
		"reported": {"metering": "gauge", "enforcement": "hard"},
		"unknown":  {"metering": "gauge", "usage_source": "platform.branches", "enforcement": "strict"},
	} {
		body := map[string]any{"code": "x", "name": "X", "value_type": "integer", "aggregation_strategy": "sum"}
		for k, v := range extra {
			body[k] = v
		}
		w := testSrv.POST("/api/v1/solutions/"+solID+"/benefits", body, adminHeader())
		assert.Equal(t, 422, w.Code, name)
	}
	src := map[string]any{"metering": "gauge", "usage_source": "platform.branches", "enforcement": "hard"}
	mustSyncBenefits(t, solID, adminHeader(), benefitCatalog("1", benefitDef("max_branches", src)))
	assert.Contains(t, testSrv.GET(benefitsPath(solID), adminHeader()).Body.String(), `"enforcement":"hard"`)
	mustSyncBenefits(t, solID, adminHeader(), benefitCatalog("2", benefitDef("max_branches", map[string]any{"metering": "gauge", "usage_source": "platform.branches"})))
	assert.Contains(t, testSrv.GET(benefitsPath(solID), adminHeader()).Body.String(), `"enforcement":"report"`, "sync boleh mengubah enforcement")
}

// ── Solution branches ────────────────────────────────────────────────────────

func TestSolutionBranch_Unauthenticated(t *testing.T) {
	base := solutionBranchesPath(uuid.NewString(), uuid.NewString())
	assert.Equal(t, 401, testSrv.GET(base).Code)
	assert.Equal(t, 401, testSrv.PUT(base+"/"+uuid.NewString(), nil).Code)
	assert.Equal(t, 401, testSrv.DELETE(base+"/"+uuid.NewString()).Code)
}

func TestSolutionBranch_InvalidPayload(t *testing.T) {
	assert.Equal(t, 422, testSrv.GET(solutionBranchesPath("x", uuid.NewString()), adminHeader()).Code)
	assert.Equal(t, 422, testSrv.PUT(solutionBranchesPath(uuid.NewString(), uuid.NewString())+"/x", nil, adminHeader()).Code)
}

func TestSolutionBranch_NotLimited(t *testing.T) {
	f := newBranchLimitFixture(t, 1)
	// Solution open: semua cabang aktif, aktivasi tidak berlaku.
	w := testSrv.GET(solutionBranchesPath(f.companyID, f.solutionID), f.ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	var resp struct {
		Data []solutionBranchItem `json:"data"`
		Meta struct {
			Total int64 `json:"total"`
		} `json:"meta"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Len(t, resp.Data, 3)
	assert.EqualValues(t, 3, resp.Meta.Total)
	for _, it := range resp.Data {
		assert.True(t, it.Active)
		assert.False(t, it.Limited)
		assert.Nil(t, it.ActivatedAt)
	}
	w = testSrv.PUT(f.path(f.b1), nil, f.ownerH)
	assert.Equal(t, 409, w.Code)
	assertErrorKey(t, w, "DOMAIN_SOLUTION_BRANCHES_NOT_LIMITED")
	assert.Equal(t, 409, testSrv.DELETE(f.path(f.b1), f.ownerH).Code)
}

func TestSolutionBranch_GateFillsOldestUpToLimit(t *testing.T) {
	f := newBranchLimitFixture(t, 2)
	assert.Equal(t, "3", f.used(t), "solution open: semua cabang dihitung")
	f.gate(t)
	assert.Equal(t, []string{"B1", "B2"}, f.activeCodes(t, f.ownerH))
	assert.Equal(t, "2", f.used(t))
	assert.Equal(t, 2, countEventsBySolution(t, "solution_branch.activated", f.solutionID))

	w := testSrv.GET(solutionBranchesPath(f.companyID, f.solutionID)+"?active=false", f.ownerH)
	require.Equal(t, 200, w.Code)
	var inactive []solutionBranchItem
	testhelper.DecodeBody(t, w, &inactive)
	require.Len(t, inactive, 1)
	assert.Equal(t, "B3", inactive[0].Code)
	assert.True(t, inactive[0].Limited)
	assert.Nil(t, inactive[0].ActivatedBy)
}

func TestSolutionBranch_Activate_Conflict(t *testing.T) {
	f := newBranchLimitFixture(t, 2)
	f.gate(t)
	w := testSrv.PUT(f.path(f.b3), nil, f.ownerH)
	require.Equal(t, 409, w.Code)
	assertErrorKey(t, w, "DOMAIN_BRANCH_LIMIT_REACHED")
	assert.Equal(t, "BRANCH_LIMIT_REACHED", testhelper.DecodeError(t, testSrv.PUT(f.path(f.b3), nil, f.ownerH)).ErrorCode,
		"kode tersendiri agar solution dapat membedakannya")
}

func TestSolutionBranch_Activate_Success(t *testing.T) {
	f := newBranchLimitFixture(t, 2)
	f.gate(t)
	require.Equal(t, 200, testSrv.DELETE(f.path(f.b2), f.ownerH).Code)
	assert.Equal(t, 1, countEventsBySolution(t, "solution_branch.deactivated", f.solutionID))
	require.Equal(t, 200, testSrv.DELETE(f.path(f.b2), f.ownerH).Code, "belum aktif: tanpa perubahan")
	assert.Equal(t, 1, countEventsBySolution(t, "solution_branch.deactivated", f.solutionID))

	w := testSrv.PUT(f.path(f.b3), nil, f.ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Equal(t, []string{"B1", "B3"}, f.activeCodes(t, f.ownerH))
	require.Equal(t, 200, testSrv.PUT(f.path(f.b3), nil, f.ownerH).Code, "sudah aktif: tanpa perubahan")
	assert.Equal(t, 3, countEventsBySolution(t, "solution_branch.activated", f.solutionID))

	var by string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT activated_by FROM solution_branches WHERE solution_id = $1 AND branch_id = $2`, f.solutionID, f.b3).Scan(&by))
	assert.Equal(t, f.ownerID, by)
	var audits int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM audit_logs WHERE action = 'solution_branch.activated' AND target_id = $1`, f.b3).Scan(&audits))
	assert.Equal(t, 1, audits)

	// Token service milik solution (org:write).
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "org:read", "org:write"), ""))
	require.Equal(t, 200, testSrv.DELETE(f.path(f.b1), svc).Code)
	require.Equal(t, 200, testSrv.PUT(f.path(f.b2), nil, svc).Code)
	assert.Equal(t, []string{"B2", "B3"}, f.activeCodes(t, svc))
}

func TestSolutionBranch_Activate_InactiveBranch(t *testing.T) {
	f := newBranchLimitFixture(t, 5)
	f.gate(t)
	require.Equal(t, 200, testSrv.DELETE(f.path(f.b3), f.ownerH).Code)
	require.Equal(t, 200, testSrv.PATCH("/api/v1/branches/"+f.b3, map[string]any{"status": "inactive"}, f.ownerH).Code)
	w := testSrv.PUT(f.path(f.b3), nil, f.ownerH)
	assert.Equal(t, 422, w.Code)
	assertErrorKey(t, w, "DOMAIN_BRANCH_INACTIVE")
}

func TestSolutionBranch_Forbidden(t *testing.T) {
	f := newBranchLimitFixture(t, 2)
	f.gate(t)
	member := mustAddMember(t, f.companyID)
	memberH := companyToken(member, f.companyID)
	assert.Equal(t, 200, testSrv.GET(solutionBranchesPath(f.companyID, f.solutionID), memberH).Code, "baca terbuka untuk member")
	assert.Equal(t, 403, testSrv.PUT(f.path(f.b3), nil, memberH).Code, "butuh branch.manage")
	assert.Equal(t, 403, testSrv.DELETE(f.path(f.b1), memberH).Code)

	strangerH, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 403, testSrv.GET(solutionBranchesPath(f.companyID, f.solutionID), strangerH).Code)

	readOnly := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "org:read"), ""))
	assert.Equal(t, 403, testSrv.PUT(f.path(f.b3), nil, readOnly).Code)
	other := mustCreateSolution(t, testhelper.UniqueCode("oth"))
	otherSvc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, other, "org:read", "org:write"), ""))
	assert.Equal(t, 403, testSrv.GET(solutionBranchesPath(f.companyID, f.solutionID), otherSvc).Code, "solution lain")
}

func TestSolutionBranch_NotFound(t *testing.T) {
	f := newBranchLimitFixture(t, 2)
	f.gate(t)
	otherH, _, otherCompany := mustCompanyOwner(t)
	foreign := mustCreateBranch(t, otherH, otherCompany, "X1")
	assert.Equal(t, 404, testSrv.PUT(f.path(foreign), nil, f.ownerH).Code, "cabang company lain")
	assert.Equal(t, 404, testSrv.PUT(f.path(uuid.NewString()), nil, f.ownerH).Code)
	assert.Equal(t, 404, testSrv.GET(solutionBranchesPath(f.companyID, uuid.NewString()), adminHeader()).Code)
}

func TestSolutionBranch_BranchLifecycle(t *testing.T) {
	f := newBranchLimitFixture(t, 4)
	f.gate(t)
	assert.Equal(t, []string{"B1", "B2", "B3"}, f.activeCodes(t, f.ownerH))
	mustCreateBranch(t, f.ownerH, f.companyID, "B4")
	assert.Equal(t, []string{"B1", "B2", "B3", "B4"}, f.activeCodes(t, f.ownerH), "cabang baru aktif selama ada ruang")
	mustCreateBranch(t, f.ownerH, f.companyID, "B5")
	assert.Equal(t, []string{"B1", "B2", "B3", "B4"}, f.activeCodes(t, f.ownerH), "penuh: cabang baru tidak aktif")

	require.Equal(t, 200, testSrv.DELETE("/api/v1/branches/"+f.b1, f.ownerH).Code)
	var rows int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM solution_branches WHERE branch_id = $1`, f.b1).Scan(&rows))
	assert.Zero(t, rows, "cabang dihapus dilepas dari solution")
	assert.Equal(t, "3", f.used(t))
}

func TestSolutionBranch_DowngradeKeepsExcess(t *testing.T) {
	f := newBranchLimitFixture(t, 3)
	f.gate(t)
	mustReplacePlanBenefits(t, f.planID, map[string]any{f.benefitID: 1})
	mustApply(t, f.planID, false)
	assert.Equal(t, []string{"B1", "B2", "B3"}, f.activeCodes(t, f.ownerH), "cabang lebih tetap jalan")
	require.Equal(t, 200, testSrv.DELETE(f.path(f.b3), f.ownerH).Code)
	assert.Equal(t, 409, testSrv.PUT(f.path(f.b3), nil, f.ownerH).Code, "aktivasi ditolak sampai di bawah batas")
}

func TestSolutionBranch_FillOnSubscribeAndHardBenefit(t *testing.T) {
	f := newBranchLimitFixture(t, 2)
	f.gate(t)

	// Company baru berlangganan solution yang sudah dibatasi.
	tok, _, _ := mustLoginNewUser(t)
	companyID := mustCreateCompany(t, testhelper.BearerHeader(tok.AccessToken))
	for _, code := range []string{"N1", "N2", "N3"} {
		mustCreateBranch(t, adminHeader(), companyID, code)
	}
	mustSubscribe(t, companyID, f.planID)
	g := branchLimitFixture{companyID: companyID, solutionID: f.solutionID}
	assert.Equal(t, []string{"N1", "N2"}, g.activeCodes(t, adminHeader()))

	// Solution ber-gate yang baru mendapat benefit hard (enforcement diubah).
	h := newBranchLimitFixture(t, 1)
	require.Equal(t, 200, testSrv.PATCH("/api/v1/benefits/"+h.benefitID, map[string]any{"enforcement": "report"}, adminHeader()).Code)
	h.gate(t)
	assert.Equal(t, []string{"B1", "B2", "B3"}, h.activeCodes(t, h.ownerH), "report: tidak dibatasi")
	require.Equal(t, 200, testSrv.PATCH("/api/v1/benefits/"+h.benefitID, map[string]any{"enforcement": "hard"}, adminHeader()).Code)
	assert.Equal(t, []string{"B1"}, h.activeCodes(t, h.ownerH))
}

// limitBranches memasang benefit cabang hard (batas limit) pada plan company lalu menyalakan gate solution.
func limitBranches(t *testing.T, companyID, solutionID string, limit any) {
	t.Helper()
	var plan string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT plan_id FROM subscriptions WHERE company_id = $1 AND solution_id = $2`, companyID, solutionID).Scan(&plan))
	benefit := mustCreateBenefit(t, solutionID, "max_branches", "integer", "sum",
		map[string]any{"metering": "gauge", "usage_source": "platform.branches", "enforcement": "hard"})
	mustReplacePlanBenefits(t, plan, map[string]any{benefit: limit})
	mustApply(t, plan, false)
	exec(t, `UPDATE plans SET is_default = TRUE WHERE id = $1`, plan)
	f := branchLimitFixture{solutionID: solutionID}
	f.gate(t)
}

func TestSolutionBranch_SessionOnlyActiveBranches(t *testing.T) {
	f := newBranchFixture(t)
	limitBranches(t, f.companyID, f.solutionID, 1)

	owner := mustBranches(t, testhelper.BearerHeader(f.ownerToken.AccessToken))
	assert.True(t, owner.AllBranches)
	assert.Equal(t, []string{f.b1}, branchIDs(owner), "hanya cabang aktif di solution")
	code, _, _ := switchBranch(f.ownerToken.AccessToken, f.b2)
	assert.Equal(t, 403, code, "cabang tidak aktif di solution")

	code, tok, body := switchBranch(f.ownerToken.AccessToken, f.b1)
	require.Equal(t, 200, code, string(body))
	require.Equal(t, 200, testSrv.DELETE(solutionBranchesPath(f.companyID, f.solutionID)+"/"+f.b1, f.ownerH).Code)
	assert.Equal(t, 401, testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(tok.AccessToken)).Code, "cabang dinonaktifkan: token ditolak")
	w := testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": tok.RefreshToken})
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Nil(t, meBranch(t, decodeTokens(w.Body.Bytes()).AccessToken), "refresh melepas cabang")
}

func TestSolutionBranch_AssignmentOnlyActiveBranches(t *testing.T) {
	f := newBranchFixture(t)
	limitBranches(t, f.companyID, f.solutionID, 1)
	other := mustAddMember(t, f.companyID)

	w := testSrv.POST(assignPath(f.companyID, other), assignBody(f.supervisor, "branch", f.b2), f.ownerH)
	assert.Equal(t, 422, w.Code)
	assertErrorKey(t, w, "DOMAIN_BRANCH_NOT_ACTIVE_FOR_SOLUTION")
	w = testSrv.POST(assignPath(f.companyID, other), assignBody(f.supervisor, "branch", f.b1), f.ownerH)
	assert.Equal(t, 201, w.Code, w.Body.String())
}
