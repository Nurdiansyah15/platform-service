package api_test

import (
	"context"
	"net/url"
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

const invitationsPath = "/api/v1/auth/invitations"

func resendPath(companyID, userID string) string {
	return memberPath(companyID, userID) + "/invitation/resend"
}

type invitationData struct {
	Company struct {
		ID string `json:"id"`
	} `json:"company"`
	InvitedBy *string `json:"invited_by"`
	ExpiresAt *string `json:"expires_at"`
	Expired   bool    `json:"expired"`
}

type activationData struct {
	UserID      string  `json:"user_id"`
	Status      string  `json:"status"`
	HasPassword bool    `json:"has_password"`
	Email       *string `json:"email"`
	Activation  *struct {
		Delivery string  `json:"delivery"`
		Link     *string `json:"link"`
	} `json:"activation"`
}

// invitee: user nyata ber-email terverifikasi yang login ke console tanpa company.
type invitee struct {
	loginUser
	tok tokenPair
	h   map[string]string
}

func newInvitee(t *testing.T) invitee {
	t.Helper()
	u := newLoginUser(t)
	u.code = testConsoleSolution
	markVerified(t, u.id)
	tok := mustLogin(t, u.email, u.code)
	return invitee{loginUser: u, tok: tok, h: testhelper.BearerHeader(tok.AccessToken)}
}

func mustInvite(t *testing.T, companyID, userID string, h map[string]string) {
	t.Helper()
	w := testSrv.POST(membersPath(companyID), map[string]any{"user_id": userID}, h)
	require.Equal(t, 201, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"status":"invited"`)
}

func invitations(t *testing.T, h map[string]string) []invitationData {
	t.Helper()
	w := testSrv.GET(invitationsPath, h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got []invitationData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func accept(companyID string, h map[string]string) int {
	return testSrv.POST(invitationsPath+"/"+companyID+"/accept", nil, h).Code
}

func decline(companyID string, h map[string]string) int {
	return testSrv.POST(invitationsPath+"/"+companyID+"/decline", nil, h).Code
}

func memberStatus(t *testing.T, companyID, userID string) (s string) {
	t.Helper()
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT status FROM company_members WHERE company_id = $1 AND user_id = $2`, companyID, userID).Scan(&s))
	return s
}

func setMember(companyID, userID, status string, h map[string]string) int {
	return testSrv.PATCH(memberPath(companyID, userID), map[string]any{"status": status}, h).Code
}

func companyAdminRole(t *testing.T) string {
	t.Helper()
	return roleIDByCode(t, mustSolutionID(t, testConsoleSolution), "company_admin")
}

// ── Mengundang ───────────────────────────────────────────────────────────────

// Hanya platform admin yang boleh langsung mengaktifkan akun yang sudah ada.
func TestInvite_ExistingAccountNeedsConsent(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	solID := mustCreateSolution(t, testhelper.UniqueCode("iv"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:write"), ""))
	for name, h := range map[string]map[string]string{"owner": ownerH, "service": svc} {
		u := newInvitee(t)
		w := testSrv.POST(membersPath(companyID), map[string]any{"user_id": u.id, "status": "active"}, h)
		require.Equal(t, 201, w.Code)
		assert.Contains(t, w.Body.String(), `"status":"invited"`, name)
		assert.Equal(t, 403, testSrv.GET("/api/v1/companies/"+companyID, companyToken(u.id, companyID)).Code)
		assert.Empty(t, selectable(t, u.h), "belum bisa dipilih")
		// Pengelola tidak bisa mengaktifkannya sendiri.
		assert.Equal(t, 422, setMember(companyID, u.id, "active", h), name)
		assert.Equal(t, 422, setMember(companyID, u.id, "suspended", h), name)
		assert.Equal(t, 409, testSrv.POST(membersPath(companyID), map[string]any{"user_id": u.id}, h).Code, "sudah diundang")
	}
	u := newInvitee(t)
	w := testSrv.POST(membersPath(companyID), map[string]any{"user_id": u.id}, adminHeader())
	assert.Contains(t, w.Body.String(), `"status":"active"`)
}

func selectable(t *testing.T, h map[string]string) []map[string]any {
	t.Helper()
	w := testSrv.GET("/api/v1/auth/companies", h)
	require.Equal(t, 200, w.Code)
	var got []map[string]any
	testhelper.DecodeBody(t, w, &got)
	return got
}

// Undangan yang belum diterima tidak memberi company kuasa apa pun atas akun orang.
func TestInvite_DoesNotGrantControlOverAccount(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newInvitee(t)
	mustInvite(t, companyID, u.id, ownerH)
	for _, h := range []map[string]string{ownerH, adminHeader()} {
		assert.Equal(t, 403, companyReset(companyID, u.id, "link", h))
		assert.Equal(t, 403, companyReset(companyID, u.id, "email", h))
		assert.Equal(t, 403, testSrv.PATCH(identifiersPath(companyID, u.id), map[string]any{"email": testhelper.UniqueEmail("x")}, h).Code)
	}
	// Akun tanpa password yang dibuat pihak lain juga tidak bisa diaktivasi lewat undangan.
	w := testSrv.POST("/api/v1/users", map[string]any{"name": "X", "email": testhelper.UniqueEmail("np")}, adminHeader())
	var np userData
	testhelper.DecodeBody(t, w, &np)
	mustInvite(t, companyID, np.ID, ownerH)
	w = testSrv.POST(resendPath(companyID, np.ID), map[string]any{"delivery": "link"}, ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"activation":null`)

	// Setelah diterima, company boleh me-reset (akun hanya di company ini).
	require.Equal(t, 200, accept(companyID, u.h))
	assert.Equal(t, 200, companyReset(companyID, u.id, "link", ownerH))
}

func TestInvite_ListAndAccept(t *testing.T) {
	ownerH, ownerID, companyID := mustCompanyOwner(t)
	u := newInvitee(t)
	assert.Empty(t, invitations(t, u.h))
	mustInvite(t, companyID, u.id, ownerH)
	list := invitations(t, u.h)
	require.Len(t, list, 1)
	assert.Equal(t, companyID, list[0].Company.ID)
	assert.NotNil(t, list[0].InvitedBy)
	assert.NotNil(t, list[0].ExpiresAt)
	assert.False(t, list[0].Expired)
	var by string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT invited_by FROM company_members WHERE company_id = $1 AND user_id = $2`, companyID, u.id).Scan(&by))
	assert.Equal(t, ownerID, by)
	assert.Len(t, runMail(t, u.email), 1)

	require.Equal(t, 200, accept(companyID, u.h))
	assert.Equal(t, 404, accept(companyID, u.h), "sudah dijawab")
	assert.Empty(t, invitations(t, u.h))
	assert.Len(t, selectable(t, u.h), 1)
	sw := mustSwitchCompany(t, u.tok.AccessToken, companyID)
	assert.Equal(t, 200, testSrv.GET("/api/v1/companies/"+companyID, testhelper.BearerHeader(sw.AccessToken)).Code)
	assert.Equal(t, 1, countEvents(t, "company_member.updated", companyID))
}

func TestInvite_Decline(t *testing.T) {
	f := newAuthzFixture(t)
	u := newInvitee(t)
	mustInvite(t, f.companyID, u.id, f.ownerH)
	require.Equal(t, 201, testSrv.POST(assignPath(f.companyID, u.id), map[string]any{"role_id": f.hrAdmin}, f.ownerH).Code)
	require.Equal(t, 200, decline(f.companyID, u.h))
	assert.Equal(t, "inactive", memberStatus(t, f.companyID, u.id))
	assert.Equal(t, 0, countRoleHolders(t, f.hrAdmin, f.companyID), "role yang disiapkan ikut dihapus")
	assert.Equal(t, 1, countEvents(t, "company_member.removed", f.companyID))
	assert.Equal(t, 404, decline(f.companyID, u.h))
	assert.Equal(t, 404, accept(f.companyID, u.h))
	mustInvite(t, f.companyID, u.id, f.ownerH)
	assert.Equal(t, 200, accept(f.companyID, u.h), "diundang lagi")
}

func TestInvite_AnswerAccess(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u, other := newInvitee(t), newInvitee(t)
	mustInvite(t, companyID, u.id, ownerH)
	assert.Equal(t, 401, testSrv.GET(invitationsPath).Code)
	assert.Equal(t, 401, accept(companyID, nil))
	assert.Equal(t, 401, decline(companyID, nil))
	assert.Equal(t, 404, accept(companyID, other.h), "bukan yang diundang")
	assert.Equal(t, 404, decline(companyID, other.h))
	assert.Equal(t, 404, accept(uuid.NewString(), u.h))
	assert.Equal(t, 422, accept("x", u.h))
	solID := mustCreateSolution(t, testhelper.UniqueCode("iv"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:write"), ""))
	assert.Equal(t, 403, accept(companyID, svc))
	assert.Equal(t, 403, testSrv.GET(invitationsPath, svc).Code)
	assert.Equal(t, "invited", memberStatus(t, companyID, u.id))
}

// Pihak yang membuat akun memakai email orang lain tidak bisa menerima undangan atas namanya.
func TestInvite_AcceptRequiresVerifiedEmail(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newLoginUser(t) // email belum terverifikasi
	h := testhelper.BearerHeader(mustLogin(t, u.email, u.code).AccessToken)
	mustInvite(t, companyID, u.id, ownerH)
	assert.Equal(t, 422, accept(companyID, h))
	assert.Equal(t, "invited", memberStatus(t, companyID, u.id))
	assert.Equal(t, 200, testSrv.MustDerive(testhelper.WithMailDisabled()).POST(invitationsPath+"/"+companyID+"/accept", nil, h).Code,
		"instalasi tanpa email tidak bisa memverifikasi")

	// Akun tanpa email tidak punya yang perlu diverifikasi.
	home := mustCreateCompany(t, adminHeader())
	username := uniqueUsername()
	nm := mustCreateMemberWith(t, home, map[string]any{"username": username})
	mustInvite(t, companyID, nm.UserID, ownerH)
	w := testSrv.POST("/api/v1/auth/login", map[string]any{"identifier": username, "password": testPassword, "solution": testConsoleSolution})
	assert.Equal(t, 200, accept(companyID, testhelper.BearerHeader(decodeTokens(w.Body.Bytes()).AccessToken)))
}

func TestInvite_ExpiredAndResend(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newInvitee(t)
	mustInvite(t, companyID, u.id, ownerH)
	_, err := testSrv.DB.ExecContext(context.Background(),
		`UPDATE company_members SET invitation_expires_at = NOW() - interval '1 minute' WHERE company_id = $1 AND user_id = $2`, companyID, u.id)
	require.NoError(t, err)
	assert.True(t, invitations(t, u.h)[0].Expired)
	assert.Equal(t, 422, accept(companyID, u.h))
	runMail(t, "")

	assert.Equal(t, 401, testSrv.POST(resendPath(companyID, u.id), nil).Code)
	strangerH, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 403, testSrv.POST(resendPath(companyID, u.id), nil, strangerH).Code)
	assert.Equal(t, 404, testSrv.POST(resendPath(companyID, uuid.NewString()), nil, ownerH).Code)
	assert.Equal(t, 422, testSrv.POST(resendPath(companyID, u.id), map[string]any{"delivery": "sms"}, ownerH).Code)
	require.Equal(t, 200, testSrv.POST(resendPath(companyID, u.id), nil, ownerH).Code)
	assert.Len(t, runMail(t, u.email), 1)
	require.Equal(t, 200, accept(companyID, u.h))
	assert.Equal(t, 404, testSrv.POST(resendPath(companyID, u.id), nil, ownerH).Code, "tidak ada undangan lagi")
}

func TestInvite_CompanySuspended(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newInvitee(t)
	mustInvite(t, companyID, u.id, ownerH)
	require.Equal(t, 200, testSrv.PATCH(companyPath(companyID), map[string]any{"status": "suspended"}, adminHeader()).Code)
	assert.Empty(t, invitations(t, u.h))
	assert.Equal(t, 403, accept(companyID, u.h))
	assert.Equal(t, 200, decline(companyID, u.h), "menolak tetap boleh")
}

func TestInvite_CanceledByCompany(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newInvitee(t)
	mustInvite(t, companyID, u.id, ownerH)
	require.Equal(t, 200, testSrv.DELETE(memberPath(companyID, u.id), ownerH).Code)
	assert.Empty(t, invitations(t, u.h))
	assert.Equal(t, 404, accept(companyID, u.h))
}

// Undangan tidak bisa dipakai membanjiri kotak masuk; penambahan member tetap berhasil.
func TestInvite_EmailLimitedButNotBlocking(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, RecoveryPerIdentifier: 2}))
	u := newInvitee(t)
	for range 4 {
		ownerH, _, companyID := mustCompanyOwner(t)
		require.Equal(t, 201, srv.POST(membersPath(companyID), map[string]any{"user_id": u.id}, ownerH).Code)
	}
	assert.Len(t, runMail(t, u.email), 2)
	assert.Len(t, invitations(t, u.h), 4)
}

// Undangan kedaluwarsa dari company lain tidak selamanya menghalangi pengelolaan akun.
func TestInvite_ExpiredInvitationDoesNotBlockHomeCompany(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	member := mustAddMember(t, companyID)
	otherH, _, other := mustCompanyOwner(t)
	mustInvite(t, other, member, otherH)
	assert.Equal(t, 403, companyReset(companyID, member, "link", ownerH), "undangan hidup")
	_, err := testSrv.DB.ExecContext(context.Background(),
		`UPDATE company_members SET invitation_expires_at = NOW() - interval '1 minute' WHERE company_id = $1 AND user_id = $2`, other, member)
	require.NoError(t, err)
	assert.Equal(t, 200, companyReset(companyID, member, "link", ownerH))
}

func TestInvite_ConcurrentAcceptAndCancel(t *testing.T) {
	for range 10 {
		ownerH, _, companyID := mustCompanyOwner(t)
		u := newInvitee(t)
		mustInvite(t, companyID, u.id, ownerH)
		var (
			wg        sync.WaitGroup
			acc, canc int
		)
		wg.Add(2)
		go func() { defer wg.Done(); acc = accept(companyID, u.h) }()
		go func() { defer wg.Done(); canc = testSrv.DELETE(memberPath(companyID, u.id), ownerH).Code }()
		wg.Wait()
		assert.Equal(t, 200, canc)
		assert.Contains(t, []int{200, 404}, acc)
		assert.Equal(t, "inactive", memberStatus(t, companyID, u.id), "pembatalan tidak tertimpa")
	}
}

// ── Aktivasi akun baru ───────────────────────────────────────────────────────

func mustCreateNoPassword(t *testing.T, companyID string, body map[string]any, h map[string]string) activationData {
	t.Helper()
	body["name"] = "Baru"
	w := testSrv.POST(usersPath(companyID), body, h)
	require.Equal(t, 201, w.Code, w.Body.String())
	assert.Equal(t, "no-store", w.Header().Get("Cache-Control"))
	var got activationData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func TestActivation_ByLink(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	username := uniqueUsername()
	got := mustCreateNoPassword(t, companyID, map[string]any{"username": username}, ownerH)
	assert.Equal(t, "active", got.Status)
	assert.False(t, got.HasPassword)
	require.NotNil(t, got.Activation)
	token := tokenIn(t, *got.Activation.Link)
	assert.Equal(t, 401, loginAs("identifier", username, testPassword))
	assert.Equal(t, 422, reset(token, "pendek"))
	require.Equal(t, 200, reset(token, newTestPassword))
	assert.Equal(t, 200, loginAs("identifier", username, newTestPassword))
	assert.Equal(t, 400, reset(token, "PasswordLain-99"), "sekali pakai")
	assert.Equal(t, 404, testSrv.POST(resendPath(companyID, got.UserID), nil, ownerH).Code, "sudah aktif")
}

func TestActivation_ByEmail(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	email := testhelper.UniqueEmail("aktif")
	got := mustCreateNoPassword(t, companyID, map[string]any{"email": email, "activation_delivery": "email"}, ownerH)
	require.NotNil(t, got.Activation)
	assert.Nil(t, got.Activation.Link, "link tidak ditampilkan ke admin")
	msgs := runMail(t, email)
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0].Text, "7 days")
	require.Equal(t, 200, reset(tokenIn(t, msgs[0].Text), newTestPassword))
	assert.True(t, emailVerified(t, got.UserID))
}

func TestActivation_Invalid(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	post := func(srv *testhelper.TestServer, body map[string]any) int {
		body["name"] = "X"
		return srv.POST(usersPath(companyID), body, ownerH).Code
	}
	username := uniqueUsername()
	assert.Equal(t, 422, post(testSrv, map[string]any{"username": username, "activation_delivery": "email"}), "tidak punya email")
	assert.Equal(t, 422, post(testSrv, map[string]any{"username": username, "activation_delivery": "sms"}))
	assert.Equal(t, 422, post(testSrv.MustDerive(testhelper.WithMailDisabled()),
		map[string]any{"email": testhelper.UniqueEmail("x"), "activation_delivery": "email"}), "email mati")
	// Gagal aktivasi → akun tidak tersimpan sebagian.
	assert.Equal(t, 201, post(testSrv, map[string]any{"username": username}))
}

func TestActivation_Resend(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	solID := mustCreateSolution(t, testhelper.UniqueCode("ac"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:write"), ""))
	email := testhelper.UniqueEmail("ulang")
	created := mustCreateNoPassword(t, companyID, map[string]any{"email": email}, svc)
	old := tokenIn(t, *created.Activation.Link)
	resend := func(delivery string, h map[string]string) activationData {
		w := testSrv.POST(resendPath(companyID, created.UserID), map[string]any{"delivery": delivery}, h)
		require.Equal(t, 200, w.Code, w.Body.String())
		var got activationData
		testhelper.DecodeBody(t, w, &got)
		return got
	}
	link := tokenIn(t, *resend("link", svc).Activation.Link)
	assert.Equal(t, 400, reset(old, newTestPassword), "tautan lama dibatalkan")
	assert.Nil(t, resend("email", ownerH).Activation.Link)
	assert.Equal(t, 400, reset(link, newTestPassword))
	require.Equal(t, 200, reset(tokenIn(t, runMail(t, email)[0].Text), newTestPassword))
}

// Link aktivasi tidak bisa dipakai setelah akun lepas dari company pembuatnya.
func TestActivation_LinkInvalidAfterRemoval(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	got := mustCreateNoPassword(t, companyID, map[string]any{"username": uniqueUsername()}, ownerH)
	require.Equal(t, 200, testSrv.DELETE(memberPath(companyID, got.UserID), ownerH).Code)
	assert.Equal(t, 400, reset(tokenIn(t, *got.Activation.Link), newTestPassword))
	// Diundang ulang pun, company tidak lagi bisa mengaktivasinya.
	mustInvite(t, companyID, got.UserID, ownerH)
	w := testSrv.POST(resendPath(companyID, got.UserID), nil, ownerH)
	require.Equal(t, 200, w.Code)
	assert.Contains(t, w.Body.String(), `"activation":null`)
}

func TestActivation_InvitedNewAccount(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	username := uniqueUsername()
	got := mustCreateNoPassword(t, companyID, map[string]any{"username": username, "status": "invited"}, ownerH)
	assert.Equal(t, "invited", got.Status)
	require.Equal(t, 200, reset(tokenIn(t, *got.Activation.Link), newTestPassword), "akun dibuat company ini")
	w := testSrv.POST("/api/v1/auth/login", map[string]any{"identifier": username, "password": newTestPassword, "solution": testConsoleSolution})
	assert.Equal(t, 200, accept(companyID, testhelper.BearerHeader(decodeTokens(w.Body.Bytes()).AccessToken)))
}

// ── Suspend ──────────────────────────────────────────────────────────────────

func TestSuspend_KeepsRolesAndDetachesSession(t *testing.T) {
	f := newAuthzFixture(t)
	f.assign(t, f.hrAdmin, "", "")
	tok := mustLogin(t, f.staffEmail, f.solutionCode)
	require.NotNil(t, tok.CompanyID)
	require.True(t, f.serviceCheck(t, "employee.read", "", "").Allowed)

	require.Equal(t, 200, setMember(f.companyID, f.staffID, "suspended", f.ownerH))
	assert.False(t, f.serviceCheck(t, "employee.read", "", "").Allowed)
	assertDetached(t, tok)
	assert.Empty(t, listHolders(t, holdersPath(f.companyID, "permission", "employee.read"), f.svc))
	assert.Equal(t, 1, countRoleHolders(t, f.hrAdmin, f.companyID), "role dipertahankan")
	assert.Equal(t, 409, testSrv.POST(membersPath(f.companyID), map[string]any{"user_id": f.staffID}, f.ownerH).Code, "tidak bisa dilewati lewat tambah member")
	assert.Equal(t, 404, accept(f.companyID, testhelper.BearerHeader(mustLogin(t, f.staffEmail, testConsoleSolution).AccessToken)), "maupun lewat undangan")
	assert.Contains(t, testSrv.GET(membersPath(f.companyID)+"?status=suspended", f.ownerH).Body.String(), f.staffID)
	assert.Contains(t, testSrv.GET(companyPath(f.companyID)+"/summary", f.ownerH).Body.String(), `"suspended":1`)

	require.Equal(t, 200, setMember(f.companyID, f.staffID, "active", f.ownerH))
	assert.True(t, f.serviceCheck(t, "employee.read", "", "").Allowed, "role langsung berlaku lagi")
	assert.Equal(t, 401, meCode(tok), "token lama tidak hidup lagi")
}

func TestRoles_PreparedForInvitedMember(t *testing.T) {
	f := newAuthzFixture(t)
	u := newInvitee(t)
	mustInvite(t, f.companyID, u.id, f.ownerH)
	require.Equal(t, 201, testSrv.POST(assignPath(f.companyID, u.id), map[string]any{"role_id": f.hrAdmin}, f.ownerH).Code)
	check := func() bool {
		return f.check(t, f.svc, map[string]any{"company_id": f.companyID, "user_id": u.id, "permission": "employee.read"}).Allowed
	}
	assert.False(t, check(), "belum berlaku")
	require.Equal(t, 200, accept(f.companyID, u.h))
	assert.True(t, check())
	require.Equal(t, 200, testSrv.DELETE(memberPath(f.companyID, u.id), f.ownerH).Code)
	assert.Equal(t, 422, testSrv.POST(assignPath(f.companyID, u.id), map[string]any{"role_id": f.hrAdmin}, f.ownerH).Code, "sudah dikeluarkan")
}

// ── Diri sendiri & admin terakhir ────────────────────────────────────────────

func TestMember_CannotSuspendOrRemoveSelf(t *testing.T) {
	ownerH, ownerID, companyID := mustCompanyOwner(t)
	second := mustAddMember(t, companyID)
	require.Equal(t, 201, testSrv.POST(assignPath(companyID, second), map[string]any{"role_id": companyAdminRole(t)}, ownerH).Code)
	assert.Equal(t, 403, setMember(companyID, ownerID, "suspended", ownerH))
	assert.Equal(t, 403, setMember(companyID, ownerID, "inactive", ownerH))
	assert.Equal(t, 403, testSrv.DELETE(memberPath(companyID, ownerID), ownerH).Code)
	assert.Equal(t, 200, testSrv.DELETE(memberPath(companyID, ownerID), companyToken(second, companyID)).Code, "oleh admin lain")
}

func TestMember_LastCompanyAdminProtected(t *testing.T) {
	_, ownerID, companyID := mustCompanyOwner(t)
	solID := mustCreateSolution(t, testhelper.UniqueCode("la"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:write"), ""))
	assert.Equal(t, 409, setMember(companyID, ownerID, "suspended", svc))
	assert.Equal(t, 409, testSrv.DELETE(memberPath(companyID, ownerID), svc).Code)

	// Admin yang diundang, di-suspend, atau akunnya nonaktif tidak dihitung.
	role := companyAdminRole(t)
	pending := newInvitee(t)
	mustInvite(t, companyID, pending.id, svc)
	suspended, inactive := mustAddMember(t, companyID), mustAddMember(t, companyID)
	for _, id := range []string{pending.id, suspended, inactive} {
		require.Equal(t, 201, testSrv.POST(assignPath(companyID, id), map[string]any{"role_id": role}, adminHeader()).Code)
	}
	require.Equal(t, 200, setMember(companyID, suspended, "suspended", svc))
	testhelper.SetUserStatus(t, testSrv.DB, inactive, "suspended")
	assert.Equal(t, 409, testSrv.DELETE(memberPath(companyID, ownerID), svc).Code)

	require.Equal(t, 200, accept(companyID, pending.h))
	assert.Equal(t, 200, testSrv.DELETE(memberPath(companyID, ownerID), svc).Code, "sudah ada admin lain")
	assert.Equal(t, 200, testSrv.DELETE(memberPath(companyID, pending.id), adminHeader()).Code, "platform admin dikecualikan")
}

func TestRevoke_LastCompanyAdminProtected(t *testing.T) {
	ownerH, ownerID, companyID := mustCompanyOwner(t)
	role := companyAdminRole(t)
	console := mustSolutionID(t, testConsoleSolution)
	var assignment string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT id FROM user_role_assignments WHERE company_id = $1 AND user_id = $2 AND role_id = $3`, companyID, ownerID, role).Scan(&assignment))
	revoke := func(h map[string]string) int {
		return testSrv.DELETE("/api/v1/role-assignments/"+assignment, h).Code
	}
	assert.Equal(t, 409, revoke(ownerH))
	got := mustBulk(t, companyID, ownerH, map[string]any{"operation": "revoke", "role_id": role, "user_ids": []string{ownerID}})
	assert.Equal(t, 1, got.Failed)
	assert.Equal(t, "DOMAIN_AUTHZ_LAST_COMPANY_ADMIN", *got.Results[0].ErrorCode)
	assert.Equal(t, 409, testSrv.PUT(assignPath(companyID, ownerID)+"?solution_id="+console, map[string]any{"assignments": []any{}}, ownerH).Code)

	second := mustAddMember(t, companyID)
	require.Equal(t, 201, testSrv.POST(assignPath(companyID, second), map[string]any{"role_id": role}, ownerH).Code)
	assert.Equal(t, 200, revoke(ownerH))
	assert.Equal(t, 1, countRoleHolders(t, role, companyID))
}

// Dua admin saling mengeluarkan / mencabut bersamaan: satu selalu tersisa.
func TestLastCompanyAdmin_Concurrent(t *testing.T) {
	role := companyAdminRole(t)
	for i := range 20 {
		_, a, companyID := mustCompanyOwner(t)
		b := mustAddMember(t, companyID)
		require.Equal(t, 201, testSrv.POST(assignPath(companyID, b), map[string]any{"role_id": role}, adminHeader()).Code)
		ids := map[string]string{}
		for _, u := range []string{a, b} {
			var id string
			require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
				`SELECT id FROM user_role_assignments WHERE company_id = $1 AND user_id = $2 AND role_id = $3`, companyID, u, role).Scan(&id))
			ids[u] = id
		}
		act := func(actor, target string, revoke bool) int {
			h := companyToken(actor, companyID)
			if revoke {
				return testSrv.DELETE("/api/v1/role-assignments/"+ids[target], h).Code
			}
			return testSrv.DELETE(memberPath(companyID, target), h).Code
		}
		var (
			wg     sync.WaitGroup
			c1, c2 int
		)
		wg.Add(2)
		go func() { defer wg.Done(); c1 = act(a, b, i%2 == 0) }()
		go func() { defer wg.Done(); c2 = act(b, a, i%3 == 0) }()
		wg.Wait()
		assert.NotEqual(t, []int{500, 500}, []int{c1, c2})
		assert.NotContains(t, []int{c1, c2}, 500)
		var n int
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `
			SELECT COUNT(*) FROM user_role_assignments ura JOIN company_members m ON m.company_id = ura.company_id AND m.user_id = ura.user_id
			WHERE ura.company_id = $1 AND ura.role_id = $2 AND m.status = 'active'`, companyID, role).Scan(&n))
		assert.Equal(t, 1, n, "c1=%d c2=%d", c1, c2)
	}
}

// ── Kriteria selesai fase B ──────────────────────────────────────────────────

func TestPhaseB_AccountWithoutEmail_EndToEnd(t *testing.T) {
	f := newAuthzFixture(t)
	username := uniqueUsername()
	got := mustCreateNoPassword(t, f.companyID, map[string]any{"username": username}, f.ownerH)
	require.Equal(t, 201, testSrv.POST(assignPath(f.companyID, got.UserID), map[string]any{"role_id": f.hrAdmin}, f.ownerH).Code)
	require.Equal(t, 200, reset(tokenIn(t, *got.Activation.Link), testPassword))
	login := func(pw string) int { return loginAs("identifier", strings.ToUpper(username), pw) }
	require.Equal(t, 200, login(testPassword))

	require.Equal(t, 200, reset(mustResetLink(t, f.companyID, got.UserID, f.ownerH), newTestPassword))
	require.Equal(t, 200, login(newTestPassword))
	for range 5 {
		login("salah")
	}
	require.Equal(t, 401, login(newTestPassword), "terkunci")
	require.Equal(t, 200, reset(mustResetLink(t, f.companyID, got.UserID, f.ownerH), "PasswordKetiga-3"))
	require.Equal(t, 200, login("PasswordKetiga-3"))

	check := func() bool {
		return f.check(t, f.svc, map[string]any{"company_id": f.companyID, "user_id": got.UserID, "permission": "employee.read"}).Allowed
	}
	require.True(t, check())
	require.Equal(t, 200, setMember(f.companyID, got.UserID, "suspended", f.ownerH))
	require.False(t, check())
	require.Equal(t, 200, setMember(f.companyID, got.UserID, "active", f.ownerH))
	assert.True(t, check(), "dipulihkan dengan role yang sama")
}

// ── Batas kuasa atas akun ────────────────────────────────────────────────────

// Link lama tidak hidup lagi hanya karena akun diundang ulang tanpa persetujuan.
func TestInvite_OldResetLinkStaysInvalidWhenReinvited(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	member := mustAddMember(t, companyID)
	link := mustResetLink(t, companyID, member, ownerH)
	require.Equal(t, 200, testSrv.DELETE(memberPath(companyID, member), ownerH).Code)
	mustInvite(t, companyID, member, ownerH)
	assert.Equal(t, 400, reset(link, newTestPassword))
}

// Akun yang dipakai company lain, atau pemegang role console, mengikuti kebijakan link reset.
func TestActivation_FollowsLinkPolicy(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	solID := mustCreateSolution(t, testhelper.UniqueCode("ap"))
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "users:write"), ""))
	otherH, _, other := mustCompanyOwner(t)
	link := map[string]any{"delivery": "link"}

	shared := mustCreateNoPassword(t, companyID, map[string]any{"username": uniqueUsername()}, ownerH)
	mustInvite(t, other, shared.UserID, otherH)
	assert.Equal(t, 403, testSrv.POST(resendPath(companyID, shared.UserID), link, ownerH).Code)

	admin := mustCreateNoPassword(t, companyID, map[string]any{"username": uniqueUsername()}, ownerH)
	require.Equal(t, 201, testSrv.POST(assignPath(companyID, admin.UserID), map[string]any{"role_id": companyAdminRole(t)}, ownerH).Code)
	assert.Equal(t, 403, testSrv.POST(resendPath(companyID, admin.UserID), link, svc).Code)
	assert.Equal(t, 200, testSrv.POST(resendPath(companyID, admin.UserID), link, ownerH).Code)
}

func TestActivation_EmailRateLimited(t *testing.T) {
	srv := testSrv.MustDerive(testhelper.WithRateLimit(config.RateLimitConfig{Window: time.Hour, RecoveryPerIdentifier: 2}))
	ownerH, _, companyID := mustCompanyOwner(t)
	u := mustCreateNoPassword(t, companyID, map[string]any{"email": testhelper.UniqueEmail("rl")}, ownerH)
	send := func(delivery string) int {
		return srv.POST(resendPath(companyID, u.UserID), map[string]any{"delivery": delivery}, ownerH).Code
	}
	assert.Equal(t, 200, send("email"))
	assert.Equal(t, 200, send("email"))
	assert.Equal(t, 429, send("email"))
	assert.Equal(t, 200, send("link"), "link tidak mengirim apa pun")
}

func TestSuspend_NotACandidate(t *testing.T) {
	ownerH, _, companyID := mustCompanyOwner(t)
	u := newInvitee(t)
	find := func() string {
		return testSrv.GET("/api/v1/companies/"+companyID+"/member-candidates?search="+url.QueryEscape(u.email), ownerH).Body.String()
	}
	assert.Contains(t, find(), u.id)
	require.Equal(t, 201, testSrv.POST(membersPath(companyID), map[string]any{"user_id": u.id}, adminHeader()).Code)
	require.Equal(t, 200, setMember(companyID, u.id, "suspended", ownerH))
	assert.NotContains(t, find(), u.id)
}
