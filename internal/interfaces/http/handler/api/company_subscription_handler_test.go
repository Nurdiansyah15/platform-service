package api_test

import (
	"context"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

// companyFixture: company milik owner (token asli, company_admin), solution dengan plan free & pro
// (self-service), enterprise (perlu pengajuan), dan hidden (tidak publik).
type companyFixture struct {
	subFixture
	ownerH                               map[string]string
	ownerID                              string
	free, pro, enterprise, hidden, seats string
}

func newCompanyFixture(t *testing.T) companyFixture {
	t.Helper()
	var f companyFixture
	f.ownerH, f.ownerID, f.companyID = mustCompanyOwner(t)
	f.solutionID = mustCreateSolution(t, testhelper.UniqueCode("cs"))
	f.seats = mustCreateBenefit(t, f.solutionID, "seats", "integer", "sum", map[string]any{"metering": "gauge"})
	plan := func(code string, seats any, extra map[string]any) string {
		id := mustCreatePlan(t, f.solutionID, code, extra)
		mustReplacePlanBenefits(t, id, map[string]any{f.seats: seats})
		return id
	}
	f.free = plan("free", 5, map[string]any{"self_service": true, "sort_order": 1})
	f.pro = plan("pro", 50, map[string]any{"self_service": true, "sort_order": 2, "trial_days": 14, "cycles": []any{
		map[string]any{"code": "monthly", "months": 1, "price": "10"}, map[string]any{"code": "yearly", "months": 12, "price": "100"}}})
	f.enterprise = plan("enterprise", -1, map[string]any{"sort_order": 3})
	f.hidden = plan("hidden", 1, map[string]any{"is_public": false, "sort_order": 4})
	return f
}

func (f companyFixture) path(suffix string) string {
	return "/api/v1/companies/" + f.companyID + "/solutions/" + f.solutionID + "/" + suffix
}

func (f companyFixture) post(suffix string, body any) *httptest.ResponseRecorder {
	return testSrv.POST(f.path(suffix), body, f.ownerH)
}

func (f companyFixture) mustPost(t *testing.T, code int, suffix string, body any) lifecycleData {
	t.Helper()
	w := f.post(suffix, body)
	require.Equal(t, code, w.Code, w.Body.String())
	var got lifecycleData
	testhelper.DecodeBody(t, w, &got)
	return got
}

type companyPlanData struct {
	ID             string  `json:"id"`
	Code           string  `json:"code"`
	Action         string  `json:"action"`
	Effective      *string `json:"effective"`
	TrialAvailable bool    `json:"trial_available"`
	Exceeds        []struct {
		Benefit, Used, Limit string
	} `json:"exceeds"`
	Benefits []assignedBenefit `json:"benefits"`
}

func (f companyFixture) plans(t *testing.T) map[string]companyPlanData {
	t.Helper()
	w := testSrv.GET(f.path("plans"), f.ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	var list []companyPlanData
	testhelper.DecodeBody(t, w, &list)
	out := map[string]companyPlanData{}
	for _, p := range list {
		out[p.Code] = p
	}
	return out
}

type companyStateData struct {
	Subscription   *lifecycleData `json:"subscription"`
	TrialAvailable bool           `json:"trial_available"`
	PendingRequest *struct {
		ID     string `json:"id"`
		PlanID string `json:"plan_id"`
	} `json:"pending_request"`
}

func (f companyFixture) state(t *testing.T, h map[string]string) companyStateData {
	t.Helper()
	w := testSrv.GET(f.path("subscription"), h)
	require.Equal(t, 200, w.Code, w.Body.String())
	var got companyStateData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func (f companyFixture) use(t *testing.T, n int) {
	t.Helper()
	exec(t, `INSERT INTO company_usage (company_id, benefit_id, solution_id, period_start, used) VALUES ($1, $2, $3, '1970-01-01', $4)
		ON CONFLICT (company_id, benefit_id, period_start) DO UPDATE SET used = EXCLUDED.used`, f.companyID, f.seats, f.solutionID, n)
}

// ── Akses ────────────────────────────────────────────────────────────────────

func TestCompanySubscription_Access(t *testing.T) {
	f := newCompanyFixture(t)
	body := map[string]any{"plan_id": f.free}
	writes := []string{"subscribe", "subscription/change-plan", "subscription/cancel", "subscription/resume", "subscription/scheduled-change/cancel", "plan-requests"}
	reads := []string{"plans", "subscription", "plan-requests"}
	member := mustAddMember(t, f.companyID)
	stranger, _, _ := mustCompanyOwner(t)
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "entitlements:read", "roles:write"), ""))
	for _, p := range writes {
		assert.Equal(t, 401, testSrv.POST(f.path(p), body).Code, p)
		w := testSrv.POST(f.path(p), body, companyToken(member, f.companyID))
		assert.Equal(t, 403, w.Code, "tanpa subscription.manage: "+p)
		assert.Equal(t, 403, testSrv.POST(f.path(p), body, stranger).Code, p)
		assert.Equal(t, 403, testSrv.POST(f.path(p), body, svc).Code, "token service tidak mengubah langganan: "+p)
		assert.Equal(t, 403, testOnPremSrv.POST(f.path(p), body, f.ownerH).Code, "LICENSE_MANAGED: "+p)
		assert.Equal(t, 404, testSrv.POST("/api/v1/companies/"+f.companyID+"/solutions/"+uuid.NewString()+"/"+p, body, f.ownerH).Code, p)
	}
	for _, p := range reads {
		assert.Equal(t, 401, testSrv.GET(f.path(p)).Code, p)
		assert.Equal(t, 200, testSrv.GET(f.path(p), companyToken(member, f.companyID)).Code, "baca terbuka untuk member: "+p)
		assert.Equal(t, 403, testSrv.GET(f.path(p), stranger).Code, p)
	}
	assert.Equal(t, 200, testSrv.GET(f.path("subscription"), svc).Code)
	otherSvc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, mustCreateSolution(t, testhelper.UniqueCode("x")), "entitlements:read"), ""))
	assert.Equal(t, 404, testSrv.GET(f.path("subscription"), otherSvc).Code)
	assert.Nil(t, f.state(t, f.ownerH).Subscription)

	// Hanya permission itu, di level company.
	var perm, console string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT id, solution_id FROM permissions WHERE code = 'subscription.manage'`).Scan(&perm, &console))
	var role string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `INSERT INTO roles (solution_id, company_id, code, name) VALUES ($1, $2, 'billing', 'Billing') RETURNING id`, console, f.companyID).Scan(&role))
	exec(t, `INSERT INTO role_permissions (role_id, permission_id, solution_id, scope_type) VALUES ($1, $2, $3, 'company')`, role, perm, console)
	exec(t, `INSERT INTO user_role_assignments (company_id, user_id, role_id) VALUES ($1, $2, $3)`, f.companyID, member, role)
	assert.Equal(t, 201, testSrv.POST(f.path("subscribe"), body, companyToken(member, f.companyID)).Code)
}

func TestCompanySubscription_InactiveSolutionHidden(t *testing.T) {
	f := newCompanyFixture(t)
	require.Equal(t, 200, testSrv.PATCH("/api/v1/solutions/"+f.solutionID, map[string]any{"status": "inactive"}, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.GET(f.path("plans"), f.ownerH).Code)
	assert.Equal(t, 404, f.post("subscribe", map[string]any{"plan_id": f.free}).Code)
}

// ── Daftar plan ──────────────────────────────────────────────────────────────

func TestCompanyPlans_Actions(t *testing.T) {
	f := newCompanyFixture(t)
	p := f.plans(t)
	require.Len(t, p, 3, "plan tidak publik tidak tampil")
	assert.Equal(t, "subscribe", p["free"].Action)
	assert.False(t, p["free"].TrialAvailable)
	assert.Equal(t, "subscribe", p["pro"].Action)
	assert.True(t, p["pro"].TrialAvailable)
	assert.Equal(t, "request", p["enterprise"].Action)
	require.Len(t, p["pro"].Benefits, 1)
	assert.JSONEq(t, `50`, string(p["pro"].Benefits[0].Value))

	f.mustPost(t, 201, "subscribe", map[string]any{"plan_id": f.pro})
	p = f.plans(t)
	assert.Equal(t, "current", p["pro"].Action)
	assert.False(t, p["pro"].TrialAvailable)
	assert.Equal(t, "change", p["free"].Action)
	assert.Equal(t, "now", *p["free"].Effective, "saat trial langsung berlaku")
	assert.Equal(t, "request", p["enterprise"].Action)

	exec(t, `UPDATE subscriptions SET status = 'active' WHERE company_id = $1 AND solution_id = $2`, f.companyID, f.solutionID)
	assert.Equal(t, "period_end", *f.plans(t)["free"].Effective)
	f.use(t, 9)
	p = f.plans(t)
	assert.Equal(t, "unavailable", p["free"].Action)
	assert.Nil(t, p["free"].Effective)
	require.Len(t, p["free"].Exceeds, 1)
	assert.Equal(t, "9", p["free"].Exceeds[0].Used)
	assert.Equal(t, "5", p["free"].Exceeds[0].Limit)
	assert.Equal(t, 409, f.post("subscription/change-plan", map[string]any{"plan_id": f.free}).Code, "sejalan dengan aksi sebenarnya")
}

// ── Subscribe ────────────────────────────────────────────────────────────────

func TestSubscribe_TrialOnceThenActive(t *testing.T) {
	f := newCompanyFixture(t)
	assert.True(t, f.state(t, f.ownerH).TrialAvailable)
	got := f.mustPost(t, 201, "subscribe", map[string]any{"plan_id": f.pro, "cycle": "yearly"})
	assert.Equal(t, "trialing", got.Status)
	assert.Equal(t, "yearly", got.BillingCycle)
	assert.True(t, got.ConvertAfterTrial)
	assert.WithinDuration(t, time.Now().AddDate(0, 0, 14), *got.TrialEndsAt, time.Minute)
	st := f.state(t, f.ownerH)
	assert.Equal(t, got.ID, st.Subscription.ID)
	assert.False(t, st.TrialAvailable)

	// Idempotent untuk plan yang sama; plan atau siklus lain ditolak.
	assert.Equal(t, got.ID, f.mustPost(t, 200, "subscribe", map[string]any{"plan_id": f.pro}).ID)
	assert.Equal(t, got.ID, f.mustPost(t, 200, "subscribe", map[string]any{"plan_id": f.pro, "cycle": "yearly"}).ID)
	assert.Equal(t, 409, f.post("subscribe", map[string]any{"plan_id": f.pro, "cycle": "monthly"}).Code)
	assert.Equal(t, 409, f.post("subscribe", map[string]any{"plan_id": f.free}).Code)
	assert.Equal(t, 1, countEventsBySolution(t, "subscription.created", f.solutionID))

	mustPostSub(t, got.ID, "cancel", nil)
	assert.False(t, f.plans(t)["pro"].TrialAvailable)
	again := f.mustPost(t, 201, "subscribe", map[string]any{"plan_id": f.pro})
	assert.Equal(t, "active", again.Status, "trial tidak terulang")
	assert.Nil(t, again.TrialEndsAt)
}

func TestSubscribe_OnlySelfService(t *testing.T) {
	f := newCompanyFixture(t)
	other := newCompanyFixture(t)
	inactive := mustCreatePlan(t, f.solutionID, "old", map[string]any{"self_service": true, "is_active": false})
	for name, c := range map[string]struct{ plan, key string }{
		"perlu pengajuan": {f.enterprise, "DOMAIN_SUBSCRIPTION_PLAN_NOT_SELECTABLE"},
		"tidak publik":    {f.hidden, "DOMAIN_SUBSCRIPTION_PLAN_UNAVAILABLE"},
		"solution lain":   {other.free, "DOMAIN_SUBSCRIPTION_PLAN_UNAVAILABLE"},
		"nonaktif":        {inactive, "DOMAIN_SUBSCRIPTION_PLAN_UNAVAILABLE"},
		"tak dikenal":     {uuid.NewString(), "DOMAIN_SUBSCRIPTION_PLAN_UNAVAILABLE"},
	} {
		w := f.post("subscribe", map[string]any{"plan_id": c.plan})
		require.Equal(t, 422, w.Code, name)
		assertErrorKey(t, w, c.key)
	}
	assert.Equal(t, 422, f.post("subscribe", map[string]any{"plan_id": f.pro, "cycle": "weekly"}).Code)
	assert.Equal(t, 422, f.post("subscribe", map[string]any{}).Code)
	f.mustPost(t, 201, "subscribe", map[string]any{"plan_id": f.free})
	for _, p := range []string{f.enterprise, f.hidden, other.free, inactive} {
		assert.Equal(t, 422, f.post("subscription/change-plan", map[string]any{"plan_id": p}).Code)
	}
	assert.Equal(t, f.free, f.state(t, f.ownerH).Subscription.PlanID)
}

func TestSubscribe_Concurrent(t *testing.T) {
	f := newCompanyFixture(t)
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = f.post("subscribe", map[string]any{"plan_id": f.pro}).Code
		}()
	}
	wg.Wait()
	created := 0
	for _, c := range codes {
		assert.Contains(t, []int{200, 201}, c)
		if c == 201 {
			created++
		}
	}
	assert.Equal(t, 1, created)
	assert.Equal(t, 1, countEventsBySolution(t, "subscription.created", f.solutionID))
}

// Plan yang kehilangan tanda self_service bersamaan tidak lolos.
func TestSubscribe_RechecksPlanInsideTx(t *testing.T) {
	f := newCompanyFixture(t)
	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE plans SET self_service = FALSE WHERE id = $1`, f.free)
	require.NoError(t, err)
	done := make(chan int, 1)
	go func() { done <- f.post("subscribe", map[string]any{"plan_id": f.free}).Code }()
	waitLock(t, `%FROM plans%`)
	require.NoError(t, tx.Commit())
	assert.Equal(t, 422, <-done)
}

func TestSubscribe_GrantsLinkedRoles(t *testing.T) {
	f := newCompanyFixture(t)
	_, _, otherCompany := mustCompanyOwner(t)
	var role, otherRole string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `INSERT INTO roles (solution_id, code, name, is_system, grant_to_company_admin)
		VALUES ($1, 'boss', 'Boss', TRUE, TRUE) RETURNING id`, mustCreateSolution(t, testhelper.UniqueCode("x"))).Scan(&otherRole))
	defer exec(t, `UPDATE roles SET grant_to_company_admin = FALSE WHERE id = $1`, otherRole)
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`INSERT INTO roles (solution_id, code, name, is_system, grant_to_company_admin) VALUES ($1, 'boss', 'Boss', TRUE, TRUE) RETURNING id`, f.solutionID).Scan(&role))
	defer exec(t, `UPDATE roles SET grant_to_company_admin = FALSE WHERE id = $1`, role)
	mustAddMember(t, f.companyID)
	holders := func(company string) (n int) {
		require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM user_role_assignments WHERE role_id = $1 AND company_id = $2`, role, company).Scan(&n))
		return
	}
	assert.Equal(t, 0, holders(f.companyID))
	f.mustPost(t, 201, "subscribe", map[string]any{"plan_id": f.free})
	assert.Equal(t, 1, holders(f.companyID), "hanya pemegang company_admin")
	assert.Equal(t, 0, holders(otherCompany), "company lain tidak terpengaruh")
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM user_role_assignments WHERE role_id = $1 AND company_id = $2`, otherRole, f.companyID).Scan(&n))
	assert.Equal(t, 0, n, "role solution lain tidak ikut")
}

// ── Ganti, batal, jadwal ─────────────────────────────────────────────────────

func TestCompanySubscription_ChangeCancelResume(t *testing.T) {
	f := newCompanyFixture(t)
	for _, p := range []string{"subscription/cancel", "subscription/resume", "subscription/scheduled-change/cancel"} {
		assert.Equal(t, 404, f.post(p, nil).Code, "belum berlangganan: "+p)
	}
	assert.Equal(t, 404, f.post("subscription/change-plan", map[string]any{"plan_id": f.free}).Code)

	f.mustPost(t, 201, "subscribe", map[string]any{"plan_id": f.free})
	got := f.mustPost(t, 200, "subscription/change-plan", map[string]any{"plan_id": f.pro})
	assert.Equal(t, f.pro, got.PlanID)
	assert.Equal(t, "active", got.Status, "trial hanya lewat subscribe")
	got = f.mustPost(t, 200, "subscription/change-plan", map[string]any{"plan_id": f.free})
	require.NotNil(t, got.ScheduledChange)
	assert.Equal(t, 200, f.post("subscription/scheduled-change/cancel", nil).Code)
	assert.Equal(t, 409, f.post("subscription/scheduled-change/cancel", nil).Code)

	// Company tidak dapat melewati pemeriksaan pemakaian.
	f.use(t, 20)
	assert.Equal(t, 409, f.post("subscription/change-plan", map[string]any{"plan_id": f.free, "force": true, "effective": "now"}).Code)

	got = f.mustPost(t, 200, "subscription/cancel", map[string]any{"at_period_end": false})
	assert.Equal(t, "active", got.Status, "selalu di akhir periode")
	assert.True(t, got.CancelAtPeriodEnd)
	assert.Equal(t, 409, f.post("subscription/cancel", nil).Code)
	assert.False(t, f.mustPost(t, 200, "subscription/resume", nil).CancelAtPeriodEnd)
	assert.Equal(t, 409, f.post("subscription/resume", nil).Code)

	// Kontrak yang lewat periode hanya dilanjutkan platform admin.
	require.Equal(t, 200, testSrv.PATCH(subPath(got.ID), map[string]any{"auto_renew": false, "note": "rahasia"}, adminHeader()).Code)
	endPeriod(t, got.ID, hour)
	runDue(t)
	assert.Equal(t, 409, f.post("subscription/resume", nil).Code)
	assert.Equal(t, "past_due", mustGetSub(t, got.ID).Status)
	assert.Nil(t, f.state(t, f.ownerH).Subscription.Note, "catatan internal tidak terlihat company")
}

// ── Pengajuan ────────────────────────────────────────────────────────────────

func requestPath(id, action string) string { return "/api/v1/plan-requests/" + id + "/" + action }

func (f companyFixture) mustRequest(t *testing.T, plan string) string {
	t.Helper()
	w := f.post("plan-requests", map[string]any{"plan_id": plan, "note": " butuh segera "})
	require.Equal(t, 201, w.Code, w.Body.String())
	var got struct {
		ID     string  `json:"id"`
		Status string  `json:"status"`
		Note   *string `json:"note"`
	}
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "pending", got.Status)
	assert.Equal(t, "butuh segera", *got.Note)
	return got.ID
}

func requestStatus(t *testing.T, id string) (status string) {
	t.Helper()
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT status FROM plan_requests WHERE id = $1`, id).Scan(&status))
	return
}

func TestPlanRequest_Guards(t *testing.T) {
	f := newCompanyFixture(t)
	id := f.mustRequest(t, f.enterprise)
	stranger, _, _ := mustCompanyOwner(t)
	member := mustAddMember(t, f.companyID)
	for _, a := range []string{"approve", "reject"} {
		body := map[string]any{"reason": "x"}
		assert.Equal(t, 401, testSrv.POST(requestPath(id, a), body).Code)
		assert.Equal(t, 403, testSrv.POST(requestPath(id, a), body, f.ownerH).Code, "company tidak memutuskan sendiri")
		assert.Equal(t, 403, testOnPremSrv.POST(requestPath(id, a), body, adminHeader()).Code)
		assert.Equal(t, 404, testSrv.POST(requestPath(uuid.NewString(), a), body, adminHeader()).Code)
	}
	assert.Equal(t, 401, testSrv.POST(requestPath(id, "cancel"), nil).Code)
	assert.Equal(t, 404, testSrv.POST(requestPath(id, "cancel"), nil, stranger).Code, "milik company lain disembunyikan")
	assert.Equal(t, 403, testSrv.POST(requestPath(id, "cancel"), nil, companyToken(member, f.companyID)).Code)
	assert.Equal(t, 404, testSrv.POST(requestPath(uuid.NewString(), "cancel"), nil, f.ownerH).Code)
	assert.Equal(t, 401, testSrv.GET("/api/v1/plan-requests").Code)
	assert.Equal(t, 403, testSrv.GET("/api/v1/plan-requests", f.ownerH).Code)
	assert.Equal(t, 401, testSrv.GET("/api/v1/subscriptions").Code)
	assert.Equal(t, 403, testSrv.GET("/api/v1/subscriptions", f.ownerH).Code)
	assert.Equal(t, "pending", requestStatus(t, id))
}

func TestPlanRequest_Create_Invalid(t *testing.T) {
	f := newCompanyFixture(t)
	other := newCompanyFixture(t)
	for plan, key := range map[string]string{
		f.free: "DOMAIN_PLAN_REQUEST_NOT_NEEDED", f.hidden: "DOMAIN_SUBSCRIPTION_PLAN_UNAVAILABLE",
		other.enterprise: "DOMAIN_SUBSCRIPTION_PLAN_UNAVAILABLE", uuid.NewString(): "DOMAIN_SUBSCRIPTION_PLAN_UNAVAILABLE",
	} {
		w := f.post("plan-requests", map[string]any{"plan_id": plan})
		require.Equal(t, 422, w.Code)
		assertErrorKey(t, w, key)
	}
	mustSubscribe(t, f.companyID, f.enterprise)
	assert.Equal(t, 422, f.post("plan-requests", map[string]any{"plan_id": f.enterprise}).Code, "sudah dipakai")
}

func TestPlanRequest_OnePending_Concurrent(t *testing.T) {
	f := newCompanyFixture(t)
	var wg sync.WaitGroup
	codes := make([]int, 6)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = f.post("plan-requests", map[string]any{"plan_id": f.enterprise}).Code
		}()
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		assert.Contains(t, []int{201, 409}, c)
		if c == 201 {
			ok++
		}
	}
	assert.Equal(t, 1, ok)
	st := f.state(t, f.ownerH)
	require.NotNil(t, st.PendingRequest)
	assert.Equal(t, f.enterprise, st.PendingRequest.PlanID)
	w := testSrv.POST(requestPath(st.PendingRequest.ID, "cancel"), nil, f.ownerH)
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Nil(t, f.state(t, f.ownerH).PendingRequest)
	assert.Equal(t, 409, testSrv.POST(requestPath(st.PendingRequest.ID, "cancel"), nil, f.ownerH).Code)
	f.mustRequest(t, f.enterprise)
	var list []struct {
		Status          string `json:"status"`
		RequestedByName string `json:"requested_by_name"`
	}
	testhelper.DecodeBody(t, testSrv.GET(f.path("plan-requests"), f.ownerH), &list)
	assert.Len(t, list, 2)
	assert.Equal(t, 1, auditCount(t, "plan_request.canceled", st.PendingRequest.ID))
}

func TestPlanRequest_Approve_CreatesSubscription(t *testing.T) {
	f := newCompanyFixture(t)
	id := f.mustRequest(t, f.enterprise)
	w := testSrv.POST(requestPath(id, "approve"), map[string]any{"note": "ok"}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"status":"approved"`)
	st := f.state(t, f.ownerH)
	assert.Equal(t, f.enterprise, st.Subscription.PlanID)
	assert.Equal(t, "active", st.Subscription.Status)
	assert.Nil(t, st.PendingRequest)
	assert.Equal(t, 409, testSrv.POST(requestPath(id, "approve"), nil, adminHeader()).Code)
	assert.Equal(t, 409, testSrv.POST(requestPath(id, "reject"), map[string]any{"reason": "x"}, adminHeader()).Code)
	assert.Equal(t, 1, auditCount(t, "plan_request.created", id))
	assert.Equal(t, 1, auditCount(t, "plan_request.approved", id))
}

func TestPlanRequest_Approve_ChangesPlan(t *testing.T) {
	f := newCompanyFixture(t)
	small := mustCreatePlan(t, f.solutionID, "small", nil)
	mustReplacePlanBenefits(t, small, map[string]any{f.seats: 2})
	f.mustPost(t, 201, "subscribe", map[string]any{"plan_id": f.free})
	f.use(t, 4)
	id := f.mustRequest(t, small)
	assert.Equal(t, 409, testSrv.POST(requestPath(id, "approve"), nil, adminHeader()).Code, "pemakaian tidak muat")
	assert.Equal(t, "pending", requestStatus(t, id), "gagal dipasang → tetap menunggu")
	assert.Equal(t, f.free, f.state(t, f.ownerH).Subscription.PlanID)

	require.Equal(t, 200, testSrv.POST(requestPath(id, "approve"), map[string]any{"force": true}, adminHeader()).Code)
	st := f.state(t, f.ownerH)
	require.NotNil(t, st.Subscription.ScheduledChange, "hak berkurang → akhir periode")
	assert.Equal(t, small, st.Subscription.ScheduledChange.PlanID)

	id = f.mustRequest(t, f.enterprise)
	require.Equal(t, 200, testSrv.POST(requestPath(id, "approve"), nil, adminHeader()).Code, "body opsional")
	assert.Equal(t, f.enterprise, f.state(t, f.ownerH).Subscription.PlanID)
}

func TestPlanRequest_Approve_Unavailable(t *testing.T) {
	f := newCompanyFixture(t)
	id := f.mustRequest(t, f.enterprise)
	require.Equal(t, 200, testSrv.PATCH(planPath(f.enterprise), map[string]any{"is_active": false}, adminHeader()).Code)
	assert.Equal(t, 422, testSrv.POST(requestPath(id, "approve"), nil, adminHeader()).Code)
	require.Equal(t, 200, testSrv.DELETE(planPath(f.enterprise), adminHeader()).Code)
	assert.Equal(t, 422, testSrv.POST(requestPath(id, "approve"), nil, adminHeader()).Code)
	assert.Equal(t, "pending", requestStatus(t, id))
	assert.Equal(t, 422, testSrv.POST(requestPath(id, "reject"), map[string]any{}, adminHeader()).Code)
	assert.Equal(t, 422, testSrv.POST(requestPath(id, "reject"), map[string]any{"reason": "  "}, adminHeader()).Code)
	w := testSrv.POST(requestPath(id, "reject"), map[string]any{"reason": "plan ditutup"}, adminHeader())
	require.Equal(t, 200, w.Code)
	assert.Contains(t, testSrv.GET(f.path("plan-requests"), f.ownerH).Body.String(), "plan ditutup", "company melihat alasannya")
	assert.Equal(t, 1, auditCount(t, "plan_request.rejected", id))
}

func TestPlanRequest_Approve_CompanySuspended(t *testing.T) {
	f := newCompanyFixture(t)
	id := f.mustRequest(t, f.enterprise)
	setCompanyStatus(t, f.companyID, "suspended")
	assert.Equal(t, 422, testSrv.POST(requestPath(id, "approve"), nil, adminHeader()).Code)
	assert.Equal(t, "pending", requestStatus(t, id))
}

func TestPlanRequest_ConcurrentDecision(t *testing.T) {
	for i := 0; i < 10; i++ {
		f := newCompanyFixture(t)
		id := f.mustRequest(t, f.enterprise)
		var wg sync.WaitGroup
		var approve, cancel int
		wg.Add(2)
		go func() {
			defer wg.Done()
			approve = testSrv.POST(requestPath(id, "approve"), nil, adminHeader()).Code
		}()
		go func() {
			defer wg.Done()
			cancel = testSrv.POST(requestPath(id, "cancel"), nil, f.ownerH).Code
		}()
		wg.Wait()
		assert.Contains(t, [][2]int{{200, 409}, {409, 200}}, [2]int{approve, cancel})
		assert.Equal(t, approve == 200, f.state(t, f.ownerH).Subscription != nil)
	}
}

func TestPlanRequest_AdminList(t *testing.T) {
	f, g := newCompanyFixture(t), newCompanyFixture(t)
	id := f.mustRequest(t, f.enterprise)
	g.mustRequest(t, g.enterprise)
	list := func(q string) string {
		w := testSrv.GET("/api/v1/plan-requests"+q, adminHeader())
		require.Equal(t, 200, w.Code, w.Body.String())
		return w.Body.String()
	}
	assert.Contains(t, list("?solution_id="+f.solutionID), id)
	assert.Contains(t, list("?status=pending&company_id="+f.companyID), id)
	assert.NotContains(t, list("?company_id="+g.companyID), id)
	assert.NotContains(t, list("?status=approved&company_id="+f.companyID), id)
	assert.Equal(t, 422, testSrv.GET("/api/v1/plan-requests?status=x", adminHeader()).Code)
}

// ── Daftar lintas company ────────────────────────────────────────────────────

func TestSubscription_ListAll(t *testing.T) {
	f, g := newSubFixture(t), newSubFixture(t)
	a, b := mustSubscribe(t, f.companyID, f.basicPlan), mustSubscribe(t, g.companyID, f.proPlan)
	mustPostSub(t, b, "cancel", nil)
	ids := func(q string) []string {
		w := testSrv.GET("/api/v1/subscriptions?solution_id="+f.solutionID+q, adminHeader())
		require.Equal(t, 200, w.Code, w.Body.String())
		var list []struct {
			ID          string `json:"id"`
			CompanyName string `json:"company_name"`
		}
		testhelper.DecodeBody(t, w, &list)
		out := []string{}
		for _, it := range list {
			assert.NotEmpty(t, it.CompanyName)
			out = append(out, it.ID)
		}
		return out
	}
	assert.ElementsMatch(t, []string{a, b}, ids(""))
	assert.Equal(t, []string{a}, ids("&status=active"))
	assert.Equal(t, []string{b}, ids("&company_id="+g.companyID))
	assert.Equal(t, []string{b}, ids("&plan_id="+f.proPlan))
	var slug string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT slug FROM companies WHERE id = $1`, f.companyID).Scan(&slug))
	assert.Equal(t, []string{a}, ids("&search="+slug))
	assert.Empty(t, ids("&search=tidak-ada-sama-sekali"))
}

// ── Plan default otomatis ────────────────────────────────────────────────────

type autoFixture struct {
	companyFixture
	code, email string
	tok         tokenPair
}

func newAutoFixture(t *testing.T) autoFixture {
	t.Helper()
	f := autoFixture{companyFixture: newCompanyFixture(t)}
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT code FROM solutions WHERE id = $1`, f.solutionID).Scan(&f.code))
	require.Equal(t, 200, testSrv.PATCH(planPath(f.free), map[string]any{"is_default": true}, adminHeader()).Code)
	w := testSrv.PATCH("/api/v1/solutions/"+f.solutionID, map[string]any{"auto_subscribe": true}, adminHeader())
	require.Equal(t, 200, w.Code)
	assert.Contains(t, w.Body.String(), `"auto_subscribe":true`)
	exec(t, `UPDATE solutions SET access_mode = 'subscription' WHERE id = $1`, f.solutionID)
	email := testhelper.UniqueEmail("auto")
	user := mustCreateUser(t, email)
	f.tok, f.email = mustLogin(t, email, f.code), email // belum menjadi member, sehingga sesi tanpa company
	require.Equal(t, 201, testSrv.POST(membersPath(f.companyID), map[string]any{"user_id": user}, adminHeader()).Code)
	return f
}

func (f autoFixture) sw(t *testing.T) int {
	t.Helper()
	return testSrv.POST("/api/v1/auth/switch-company", map[string]any{"company_id": f.companyID}, testhelper.BearerHeader(f.tok.AccessToken)).Code
}

func TestAutoSubscribe_OnSwitchCompany(t *testing.T) {
	f := newAutoFixture(t)
	require.Equal(t, 200, f.sw(t))
	st := f.state(t, f.ownerH)
	require.NotNil(t, st.Subscription)
	assert.Equal(t, f.free, st.Subscription.PlanID)
	assert.Equal(t, "active", st.Subscription.Status)
	assert.True(t, st.TrialAvailable, "jatah trial tidak terpakai")

	// Yang pernah berlangganan tidak dipasang lagi.
	mustPostSub(t, st.Subscription.ID, "cancel", nil)
	f.tok = mustLogin(t, f.email, f.code)
	assert.Nil(t, f.tok.CompanyID)
	assert.Equal(t, 403, f.sw(t))
	assert.Nil(t, f.state(t, f.ownerH).Subscription)
}

func TestAutoSubscribe_Conditions(t *testing.T) {
	for name, q := range map[string]string{
		"open":               `UPDATE solutions SET access_mode = 'open' WHERE id = $1`,
		"dimatikan":          `UPDATE solutions SET auto_subscribe = FALSE WHERE id = $1`,
		"tanpa plan default": `UPDATE plans SET is_default = FALSE WHERE solution_id = $1`,
	} {
		f := newAutoFixture(t)
		exec(t, q, f.solutionID)
		want := 403
		if name == "open" {
			want = 200
		}
		assert.Equal(t, want, f.sw(t), name)
		assert.Nil(t, f.state(t, f.ownerH).Subscription, name)
	}
}

func TestAutoSubscribe_ConcurrentFirstUsers(t *testing.T) {
	f := newAutoFixture(t)
	toks := []tokenPair{f.tok}
	for i := 0; i < 5; i++ {
		email := testhelper.UniqueEmail("auto")
		user := mustCreateUser(t, email)
		toks = append(toks, mustLogin(t, email, f.code))
		require.Equal(t, 201, testSrv.POST(membersPath(f.companyID), map[string]any{"user_id": user}, adminHeader()).Code)
	}
	var wg sync.WaitGroup
	for _, tok := range toks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.Equal(t, 200, testSrv.POST("/api/v1/auth/switch-company", map[string]any{"company_id": f.companyID}, testhelper.BearerHeader(tok.AccessToken)).Code)
		}()
	}
	wg.Wait()
	assert.Equal(t, 1, countEventsBySolution(t, "subscription.created", f.solutionID))
}

func TestApps_SubscriptionRequired(t *testing.T) {
	f := newAutoFixture(t)
	exec(t, `UPDATE solutions SET auto_subscribe = FALSE, launch_url = 'https://app.test/' WHERE id = $1`, f.solutionID)
	required := func() any {
		var list []map[string]any
		testhelper.DecodeBody(t, testSrv.GET("/api/v1/auth/apps", f.ownerH), &list)
		for _, a := range list {
			if a["id"] == f.solutionID {
				return a["subscription_required"]
			}
		}
		return "tidak tampil"
	}
	assert.Equal(t, true, required())
	id := mustSubscribe(t, f.companyID, f.free)
	assert.Equal(t, false, required())
	mustPostSub(t, id, "cancel", nil)
	assert.Equal(t, true, required(), "langganan yang sudah batal tidak dihitung")
	exec(t, `UPDATE solutions SET access_mode = 'open' WHERE id = $1`, f.solutionID)
	assert.Equal(t, false, required(), "solution open tidak mewajibkan langganan")
}

func TestAutoSubscribe_OnAuthorize(t *testing.T) {
	tok, _, companyID := mustConsoleMember(t)
	s := mustCreateSSOSolution(t)
	plan := mustCreatePlan(t, s.ID, "free", map[string]any{"is_default": true})
	exec(t, `UPDATE solutions SET access_mode = 'subscription', auto_subscribe = TRUE WHERE id = $1`, s.ID)
	_, challenge := pkcePair(t)
	for i := 0; i < 2; i++ {
		mustAuthorize(t, tok.AccessToken, authorizeBody(s, challenge))
	}
	var got string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT plan_id FROM subscriptions WHERE company_id = $1 AND solution_id = $2`, companyID, s.ID).Scan(&got))
	assert.Equal(t, plan, got)
}

// Company yang ditangguhkan bersamaan tidak lolos berlangganan.
func TestSubscribe_WaitsForCompanyStatus(t *testing.T) {
	f := newCompanyFixture(t)
	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE companies SET status = 'suspended' WHERE id = $1`, f.companyID)
	require.NoError(t, err)
	done := make(chan int, 1)
	go func() {
		done <- testSrv.POST(f.path("subscribe"), map[string]any{"plan_id": f.free}, adminHeader()).Code
	}()
	waitLock(t, `%companies%`)
	require.NoError(t, tx.Commit())
	assert.Equal(t, 422, <-done)
}

func TestPlanRequest_PerSolution(t *testing.T) {
	f, g := newCompanyFixture(t), newCompanyFixture(t)
	g.companyID, g.ownerH = f.companyID, f.ownerH
	f.mustRequest(t, f.enterprise)
	assert.Nil(t, g.state(t, f.ownerH).PendingRequest, "pengajuan solution lain")
	g.mustRequest(t, g.enterprise)
	assert.Equal(t, g.enterprise, g.state(t, f.ownerH).PendingRequest.PlanID)
}
