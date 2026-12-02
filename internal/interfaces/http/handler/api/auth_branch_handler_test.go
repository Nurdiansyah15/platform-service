package api_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

// ── Cabang aktif sesi (claim bid) ────────────────────────────────────────────

type sessionBranches struct {
	AllBranches    bool    `json:"all_branches"`
	ActiveBranchID *string `json:"active_branch_id"`
	Branches       []struct {
		ID   string `json:"id"`
		Code string `json:"code"`
		Name string `json:"name"`
	} `json:"branches"`
}

func mustBranches(t *testing.T, h map[string]string) sessionBranches {
	t.Helper()
	w := testSrv.GET("/api/v1/auth/branches", h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got sessionBranches
	testhelper.DecodeBody(t, w, &got)
	return got
}

func branchIDs(b sessionBranches) []string {
	out := []string{}
	for _, x := range b.Branches {
		out = append(out, x.ID)
	}
	return out
}

func switchBranch(token string, branchID any) (int, tokenPair, []byte) {
	w := testSrv.POST("/api/v1/auth/switch-branch", map[string]any{"branch_id": branchID}, testhelper.BearerHeader(token))
	body := w.Body.Bytes()
	if w.Code != 200 {
		return w.Code, tokenPair{}, body
	}
	return w.Code, decodeTokens(body), body
}

func meBranch(t *testing.T, token string) *string {
	t.Helper()
	w := testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(token))
	require.Equal(t, 200, w.Code, w.Body.String())
	var me struct {
		Session struct {
			BranchID *string `json:"branch_id"`
		} `json:"session"`
	}
	testhelper.DecodeBody(t, w, &me)
	return me.Session.BranchID
}

// branchFixture: pemilik company (company_admin) dengan dua cabang, dan staff yang memegang
// role ber-scope cabang di b1 saja. Keduanya login ke solution company itu.
type branchFixture struct {
	authzFixture
	b2         string
	ownerToken tokenPair
	staffToken tokenPair
}

func newBranchFixture(t *testing.T) branchFixture {
	t.Helper()
	f := branchFixture{authzFixture: newAuthzFixture(t)}
	f.b2 = mustCreateBranch(t, f.ownerH, f.companyID, "B2")
	f.assign(t, f.supervisor, "branch", f.b1)

	var ownerEmail string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT email FROM users WHERE id = $1`, f.ownerID).Scan(&ownerEmail))
	f.ownerToken = mustSwitchCompany(t, mustLogin(t, ownerEmail, f.solutionCode).AccessToken, f.companyID)
	f.staffToken = mustSwitchCompany(t, mustLogin(t, f.staffEmail, f.solutionCode).AccessToken, f.companyID)
	return f
}

func TestAuth_Branches_Unauthenticated(t *testing.T) {
	assert.Equal(t, 401, testSrv.GET("/api/v1/auth/branches").Code)
	assert.Equal(t, 401, testSrv.POST("/api/v1/auth/switch-branch", map[string]any{"branch_id": nil}).Code)
}

func TestAuth_Branches_WithoutCompany_Empty(t *testing.T) {
	tok, _, _ := mustLoginNewUser(t)
	got := mustBranches(t, testhelper.BearerHeader(tok.AccessToken))
	assert.False(t, got.AllBranches)
	assert.Empty(t, got.Branches)
}

func TestAuth_Branches_CompanyAdminVsBranchRole(t *testing.T) {
	f := newBranchFixture(t)

	owner := mustBranches(t, testhelper.BearerHeader(f.ownerToken.AccessToken))
	assert.True(t, owner.AllBranches, "company_admin memilih cabang mana pun")
	assert.ElementsMatch(t, []string{f.b1, f.b2}, branchIDs(owner))
	assert.Nil(t, owner.ActiveBranchID)

	staff := mustBranches(t, testhelper.BearerHeader(f.staffToken.AccessToken))
	assert.False(t, staff.AllBranches)
	assert.Equal(t, []string{f.b1}, branchIDs(staff), "role ber-scope cabang hanya cabangnya")
}

func TestAuth_SwitchBranch_WithoutCompany_Forbidden(t *testing.T) {
	f := newBranchFixture(t)
	tok, _, _ := mustLoginNewUser(t)
	code, _, _ := switchBranch(tok.AccessToken, f.b1)
	assert.Equal(t, 403, code)
}

func TestAuth_SwitchBranch_InvalidPayload(t *testing.T) {
	f := newBranchFixture(t)
	code, _, _ := switchBranch(f.ownerToken.AccessToken, "bukan-uuid")
	assert.True(t, code == 400 || code == 422, "status %d", code)
}

func TestAuth_SwitchBranch_NotSelectable_Forbidden(t *testing.T) {
	f := newBranchFixture(t)

	code, _, body := switchBranch(f.staffToken.AccessToken, f.b2)
	require.Equal(t, 403, code, string(body))
	var e struct {
		ErrorCode string `json:"error_code"`
	}
	require.NoError(t, json.Unmarshal(body, &e))
	assert.Equal(t, "ERR_FORBIDDEN", e.ErrorCode)

	// Cabang company lain.
	other := newBranchFixture(t)
	code, _, _ = switchBranch(f.ownerToken.AccessToken, other.b1)
	assert.Equal(t, 403, code)
}

func TestAuth_SwitchBranch_Success_LocksAndUnlocks(t *testing.T) {
	f := newBranchFixture(t)

	code, tok, body := switchBranch(f.ownerToken.AccessToken, f.b2)
	require.Equal(t, 200, code, string(body))
	assert.Equal(t, f.b2, jwtClaims(t, tok.AccessToken)["bid"], "token membawa bid")
	assert.Equal(t, f.ownerToken.SessionID, tok.SessionID, "sesi yang sama")
	require.NotNil(t, meBranch(t, tok.AccessToken))
	assert.Equal(t, f.b2, *meBranch(t, tok.AccessToken))
	active := mustBranches(t, testhelper.BearerHeader(tok.AccessToken)).ActiveBranchID
	require.NotNil(t, active)
	assert.Equal(t, f.b2, *active)

	// Token lama (tanpa bid) tidak lagi cocok dengan sesi; refresh token lama tidak berlaku.
	assert.Equal(t, 401, testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(f.ownerToken.AccessToken)).Code)
	assert.Equal(t, 401, testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": f.ownerToken.RefreshToken}).Code)

	// Refresh mempertahankan cabang.
	w := testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": tok.RefreshToken})
	require.Equal(t, 200, w.Code, w.Body.String())
	refreshed := decodeTokens(w.Body.Bytes())
	assert.Equal(t, f.b2, jwtClaims(t, refreshed.AccessToken)["bid"])

	// Kembali ke seluruh company.
	code, all, body := switchBranch(refreshed.AccessToken, nil)
	require.Equal(t, 200, code, string(body))
	_, has := jwtClaims(t, all.AccessToken)["bid"]
	assert.False(t, has, "tanpa bid = seluruh company")
	assert.Nil(t, meBranch(t, all.AccessToken))

	// Admin cabang memilih cabangnya sendiri.
	code, _, body = switchBranch(f.staffToken.AccessToken, f.b1)
	assert.Equal(t, 200, code, string(body))
}

func TestAuth_SwitchCompany_ClearsBranch(t *testing.T) {
	f := newBranchFixture(t)
	_, tok, _ := switchBranch(f.ownerToken.AccessToken, f.b1)
	other := mustCreateCompany(t, testhelper.BearerHeader(tok.AccessToken))
	mustSubscribe(t, other, mustCreatePlan(t, f.solutionID, testhelper.UniqueCode("p"), nil))
	switched := mustSwitchCompany(t, tok.AccessToken, other)
	_, has := jwtClaims(t, switched.AccessToken)["bid"]
	assert.False(t, has)
	assert.Nil(t, meBranch(t, switched.AccessToken))
}

func TestAuth_SwitchBranch_BranchDeleted_TokenRejectedRefreshDetaches(t *testing.T) {
	f := newBranchFixture(t)
	_, tok, _ := switchBranch(f.ownerToken.AccessToken, f.b2)
	require.Equal(t, 200, testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(tok.AccessToken)).Code)

	del := testSrv.DELETE("/api/v1/branches/"+f.b2, f.ownerH)
	require.Contains(t, []int{200, 204}, del.Code, del.Body.String())
	assert.Equal(t, 401, testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(tok.AccessToken)).Code, "cabang dihapus: token ditolak")

	w := testSrv.POST("/api/v1/auth/refresh", map[string]any{"refresh_token": tok.RefreshToken})
	require.Equal(t, 200, w.Code, w.Body.String())
	refreshed := decodeTokens(w.Body.Bytes())
	_, has := jwtClaims(t, refreshed.AccessToken)["bid"]
	assert.False(t, has, "refresh melepas cabang")
	assert.Nil(t, meBranch(t, refreshed.AccessToken))
}

func TestAuth_SwitchBranch_RoleRevoked_TokenRejected(t *testing.T) {
	f := newBranchFixture(t)
	_, tok, body := switchBranch(f.staffToken.AccessToken, f.b1)
	require.NotEmpty(t, tok.AccessToken, string(body))

	var assignmentID string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT id FROM user_role_assignments WHERE user_id = $1 AND company_id = $2`, f.staffID, f.companyID).Scan(&assignmentID))
	del := testSrv.DELETE("/api/v1/role-assignments/"+assignmentID, f.ownerH)
	require.Contains(t, []int{200, 204}, del.Code, del.Body.String())
	assert.Equal(t, 401, testSrv.GET("/api/v1/auth/me", testhelper.BearerHeader(tok.AccessToken)).Code)
}

// ── SSO meneruskan cabang aktif console ──────────────────────────────────────

func TestAuth_TokenExchange_CarriesConsoleBranch(t *testing.T) {
	s := mustCreateSSOSolution(t)
	consoleTok, _, companyID := mustConsoleMember(t)
	b1 := mustCreateBranch(t, testhelper.BearerHeader(consoleTok.AccessToken), companyID, "SB1")
	_, branched, body := switchBranch(consoleTok.AccessToken, b1)
	require.NotEmpty(t, branched.AccessToken, string(body))

	verifier, challenge := pkcePair(t)
	code := mustAuthorize(t, branched.AccessToken, authorizeBody(s, challenge)).Code
	w := testSrv.POST("/api/v1/auth/token-exchange", exchangeBody(code, verifier, s.RedirectURI))
	require.Equal(t, 200, w.Code, w.Body.String())
	tok := decodeTokens(w.Body.Bytes())
	assert.Equal(t, b1, jwtClaims(t, tok.AccessToken)["bid"], "company_admin: cabang console diteruskan")
}
