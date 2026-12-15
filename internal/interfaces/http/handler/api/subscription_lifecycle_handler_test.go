package api_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

type lifecycleData struct {
	ID                 string    `json:"id"`
	PlanID             string    `json:"plan_id"`
	Status             string    `json:"status"`
	BillingCycle       string    `json:"billing_cycle"`
	PriceAtPurchase    string    `json:"price_at_purchase"`
	CurrentPeriodStart time.Time `json:"current_period_start"`
	CurrentPeriodEnd   time.Time `json:"current_period_end"`

	TrialEndsAt       *time.Time `json:"trial_ends_at"`
	ConvertAfterTrial bool       `json:"convert_after_trial"`
	AutoRenew         bool       `json:"auto_renew"`
	CancelAtPeriodEnd bool       `json:"cancel_at_period_end"`
	CanceledAt        *time.Time `json:"canceled_at"`
	PausedAt          *time.Time `json:"paused_at"`
	CustomPrice       *string    `json:"custom_price"`
	Note              *string    `json:"note"`
	ScheduledChange   *struct {
		PlanID       string    `json:"plan_id"`
		PlanCode     string    `json:"plan_code"`
		BillingCycle string    `json:"billing_cycle"`
		EffectiveAt  time.Time `json:"effective_at"`
	} `json:"scheduled_change"`
}

func subPath(id string) string { return "/api/v1/subscriptions/" + id }

func mustGetSub(t *testing.T, id string) lifecycleData {
	t.Helper()
	w := testSrv.GET(subPath(id), adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got lifecycleData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func mustCreateSub(t *testing.T, companyID string, body map[string]any) lifecycleData {
	t.Helper()
	w := testSrv.POST(subscriptionsPath(companyID), body, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var got lifecycleData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func mustPostSub(t *testing.T, id, action string, body any) lifecycleData {
	t.Helper()
	w := testSrv.POST(subscriptionPath(id, action), body, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got lifecycleData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func exec(t *testing.T, q string, args ...any) {
	t.Helper()
	_, err := testSrv.DB.ExecContext(context.Background(), q, args...)
	require.NoError(t, err)
}

// endPeriod memundurkan periode berjalan sehingga berakhir `ago` yang lalu.
func endPeriod(t *testing.T, id string, ago time.Duration) {
	t.Helper()
	end := time.Now().Add(-ago).UTC().Truncate(time.Second)
	exec(t, `UPDATE subscriptions SET current_period_start = $2::timestamptz - INTERVAL '1 month', current_period_end = $2,
		trial_ends_at = CASE WHEN status = 'trialing' THEN $2 ELSE trial_ends_at END, anchor_day = $3 WHERE id = $1`, id, end, end.Day())
}

func runDue(t *testing.T) {
	t.Helper()
	_, err := testSrv.NewLifecycle().RunDue(context.Background(), time.Now())
	require.NoError(t, err)
}

func setCompanyStatus(t *testing.T, companyID, status string) {
	t.Helper()
	w := testSrv.PATCH("/api/v1/companies/"+companyID, map[string]any{"status": status}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
}

func accessMode(t *testing.T, f subFixture) string {
	t.Helper()
	w := testSrv.GET("/api/v1/companies/"+f.companyID+"/solutions/"+f.solutionID+"/entitlements", adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got struct {
		AccessMode string `json:"access_mode"`
	}
	testhelper.DecodeBody(t, w, &got)
	return got.AccessMode
}

const hour = time.Hour

// ── Guard ────────────────────────────────────────────────────────────────────

func TestSubscriptionLifecycle_Guards(t *testing.T) {
	f := newSubFixture(t)
	subID := mustSubscribe(t, f.companyID, f.basicPlan)
	addon := uuid.NewString()
	call := func(s *testhelper.TestServer, id string, h ...map[string]string) []int {
		return []int{
			s.PATCH(subPath(id), map[string]any{"auto_renew": false}, h...).Code,
			s.POST(subscriptionPath(id, "reactivate"), nil, h...).Code,
			s.POST(subscriptionPath(id, "scheduled-change/cancel"), nil, h...).Code,
			s.PATCH(subscriptionPath(id, "addons/"+addon), map[string]any{"quantity": 1}, h...).Code,
			s.DELETE(subscriptionPath(id, "addons/"+addon), h...).Code,
		}
	}
	assert.Equal(t, []int{401, 401, 401, 401, 401}, call(testSrv, subID))
	assert.Equal(t, []int{403, 403, 403, 403, 403}, call(testSrv, subID, userHeader()))
	assert.Equal(t, []int{403, 403, 403, 403, 403}, call(testOnPremSrv, subID, adminHeader()))
	assert.Equal(t, []int{404, 404, 404, 404, 404}, call(testSrv, uuid.NewString(), adminHeader()))
	assert.True(t, mustGetSub(t, subID).AutoRenew)
	assert.Equal(t, 401, testSrv.GET(subPath(subID)).Code)
	assert.Equal(t, 404, testSrv.GET(subPath(uuid.NewString()), adminHeader()).Code)
	assert.Equal(t, 422, testSrv.GET(subPath("x"), adminHeader()).Code)
	assert.Equal(t, 422, testSrv.POST(subscriptionPath(subID, "change-plan"), map[string]any{"plan_id": f.proPlan, "effective": "later"}, adminHeader()).Code)
	assert.Equal(t, 422, testSrv.PATCH(subPath(subID), map[string]any{"custom_price": "-1"}, adminHeader()).Code)
	assert.Equal(t, 422, testSrv.PATCH(subscriptionPath(subID, "addons/"+addon), map[string]any{"quantity": 0}, adminHeader()).Code)
}

func TestSubscription_Get_Visibility(t *testing.T) {
	h, _, companyID := mustCompanyOwner(t)
	var subID, solID string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT id, solution_id FROM subscriptions WHERE company_id = $1`, companyID).Scan(&subID, &solID))
	require.Equal(t, 200, testSrv.PATCH(subPath(subID), map[string]any{"note": "rahasia internal"}, adminHeader()).Code)
	assert.Equal(t, "rahasia internal", *mustGetSub(t, subID).Note)

	own := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, solID, "entitlements:read"), ""))
	for _, hd := range []map[string]string{h, own} {
		w := testSrv.GET(subPath(subID), hd)
		require.Equal(t, 200, w.Code)
		assert.NotContains(t, w.Body.String(), "rahasia")
		assert.NotContains(t, testSrv.GET(subscriptionsPath(companyID), hd).Body.String(), "rahasia")
	}
	stranger, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 404, testSrv.GET(subPath(subID), stranger).Code)
	other := mustCreateSolution(t, testhelper.UniqueCode("x"))
	otherTok := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, other, "entitlements:read"), ""))
	assert.Equal(t, 404, testSrv.GET(subPath(subID), otherTok).Code)

	var leaked int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT (SELECT COUNT(*) FROM audit_logs a WHERE a::text LIKE '%rahasia internal%') + (SELECT COUNT(*) FROM events e WHERE e::text LIKE '%rahasia internal%')`).Scan(&leaked))
	assert.Zero(t, leaked, "catatan internal tidak masuk event maupun audit")
}

// ── Impor & ketentuan ────────────────────────────────────────────────────────

func TestSubscription_Import(t *testing.T) {
	f := newSubFixture(t)
	now := time.Now().UTC().Truncate(time.Second)
	start, end, trial := now.AddDate(0, 0, -10), now.AddDate(0, 0, 9), now.AddDate(0, 0, -20)
	got := mustCreateSub(t, f.companyID, map[string]any{
		"plan_id": f.basicPlan, "current_period_start": start, "current_period_end": end, "trial_ends_at": trial,
		"auto_renew": false, "custom_price": "80000", "note": " pindahan ",
	})
	assert.Equal(t, "active", got.Status)
	assert.True(t, end.Equal(got.CurrentPeriodEnd))
	assert.True(t, trial.Equal(*got.TrialEndsAt))
	assert.False(t, got.AutoRenew)
	assert.Equal(t, "80000.00", got.PriceAtPurchase)
	assert.Equal(t, "80000.00", *got.CustomPrice)
	assert.Equal(t, "pindahan", *got.Note)

	// Trial impor dihitung terpakai.
	mustPostSub(t, got.ID, "cancel", nil)
	w := testSrv.POST(subscriptionsPath(f.companyID), map[string]any{"plan_id": f.basicPlan, "status": "trialing", "trial_ends_at": now.AddDate(0, 0, 5)}, adminHeader())
	require.Equal(t, 409, w.Code)
	assertErrorKey(t, w, "DOMAIN_SUBSCRIPTION_TRIAL_USED")

	other := mustCreateCompany(t, adminHeader())
	for name, body := range map[string]map[string]any{
		"akhir sebelum awal":     {"current_period_start": start, "current_period_end": start},
		"trial tanpa tanggal":    {"status": "trialing"},
		"trial dengan akhir":     {"status": "trialing", "trial_ends_at": end, "current_period_end": end},
		"trial sebelum awal":     {"status": "trialing", "trial_ends_at": now.AddDate(0, 0, -1)},
		"harga khusus tak valid": {"custom_price": "abc"},
	} {
		body["plan_id"] = f.basicPlan
		w := testSrv.POST(subscriptionsPath(other), body, adminHeader())
		assert.Equal(t, 422, w.Code, name)
	}
}

func TestSubscription_Update(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	patch := func(body map[string]any) int { return testSrv.PATCH(subPath(id), body, adminHeader()).Code }
	end := time.Now().UTC().AddDate(0, 2, 0).Truncate(time.Second)
	require.Equal(t, 200, patch(map[string]any{"auto_renew": false, "current_period_end": end, "custom_price": 5000}))
	got := mustGetSub(t, id)
	assert.True(t, end.Equal(got.CurrentPeriodEnd))
	assert.False(t, got.AutoRenew)
	assert.Equal(t, "5000.00", got.PriceAtPurchase)
	require.Equal(t, 200, patch(map[string]any{"note": "x"}))
	assert.Equal(t, "5000.00", *mustGetSub(t, id).CustomPrice, "tidak dikirim → tetap")
	require.Equal(t, 200, patch(map[string]any{"custom_price": nil, "note": ""}))
	got = mustGetSub(t, id)
	assert.Nil(t, got.CustomPrice)
	assert.Nil(t, got.Note)
	assert.Equal(t, "100000.00", got.PriceAtPurchase)
	assert.Equal(t, 3, countEvents(t, "subscription.updated", f.companyID))
	assert.Equal(t, 3, auditCount(t, "subscription.updated", id))

	assert.Equal(t, 422, patch(map[string]any{"current_period_end": time.Now().Add(-hour)}))
	assert.Equal(t, 422, patch(map[string]any{"trial_ends_at": end}))
	mustPostSub(t, id, "cancel", nil)
	assert.Equal(t, 409, patch(map[string]any{"auto_renew": true}))
}

// ── Trial ────────────────────────────────────────────────────────────────────

func TestTrial_StartsFromPlan_OncePerCompany(t *testing.T) {
	f := newSubFixture(t)
	require.Equal(t, 200, testSrv.PATCH(planPath(f.basicPlan), map[string]any{"trial_days": 14}, adminHeader()).Code)
	got := mustCreateSub(t, f.companyID, map[string]any{"plan_id": f.basicPlan, "status": "trialing"})
	assert.Equal(t, "trialing", got.Status)
	assert.WithinDuration(t, time.Now().AddDate(0, 0, 14), *got.TrialEndsAt, time.Minute)
	assert.Equal(t, *got.TrialEndsAt, got.CurrentPeriodEnd)
	assert.False(t, got.ConvertAfterTrial)

	mustPostSub(t, got.ID, "cancel", nil)
	// Dua permintaan bersamaan setelah batal: trial tetap tidak terulang.
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.Equal(t, 409, testSrv.POST(subscriptionsPath(f.companyID), map[string]any{"plan_id": f.proPlan, "status": "trialing", "trial_ends_at": time.Now().AddDate(0, 0, 3)}, adminHeader()).Code)
		}()
	}
	wg.Wait()
	mustSubscribe(t, f.companyID, f.basicPlan)
	// Solution lain punya jatah trial sendiri.
	g := newSubFixture(t)
	mustCreateSub(t, f.companyID, map[string]any{"plan_id": g.basicPlan, "status": "trialing", "trial_ends_at": time.Now().AddDate(0, 0, 3)})
}

func startTrial(t *testing.T, f subFixture, extra map[string]any) lifecycleData {
	t.Helper()
	body := map[string]any{"plan_id": f.proPlan, "status": "trialing", "trial_ends_at": time.Now().AddDate(0, 0, 5).UTC().Truncate(time.Second)}
	for k, v := range extra {
		body[k] = v
	}
	return mustCreateSub(t, f.companyID, body)
}

func TestTrial_ChoosingPlanKeepsEndDate(t *testing.T) {
	f := newSubFixture(t)
	trial := startTrial(t, f, nil)
	w := testSrv.POST(subscriptionPath(trial.ID, "change-plan"), map[string]any{"plan_id": f.basicPlan, "effective": "period_end"}, adminHeader())
	assert.Equal(t, 409, w.Code, "pilihan saat trial langsung berlaku")

	got := mustPostSub(t, trial.ID, "change-plan", map[string]any{"plan_id": f.basicPlan})
	assert.Equal(t, "trialing", got.Status)
	assert.Equal(t, f.basicPlan, got.PlanID)
	assert.True(t, got.ConvertAfterTrial)
	assert.Equal(t, trial.CurrentPeriodEnd, got.CurrentPeriodEnd)
	assert.Equal(t, trial.CurrentPeriodStart, got.CurrentPeriodStart)
	assert.Equal(t, map[string]string{f.maxEmp: "10"}, snapshotValues(t, trial.ID, false))
	assert.Equal(t, 422, testSrv.POST(subscriptionPath(trial.ID, "change-plan"), map[string]any{"plan_id": f.basicPlan}, adminHeader()).Code)

	endPeriod(t, trial.ID, hour)
	ended := mustGetSub(t, trial.ID).CurrentPeriodEnd
	runDue(t)
	got = mustGetSub(t, trial.ID)
	assert.Equal(t, "active", got.Status)
	assert.Equal(t, f.basicPlan, got.PlanID)
	assert.Equal(t, ended, got.CurrentPeriodStart, "menyambung dari akhir trial")
	assert.NotNil(t, got.TrialEndsAt)
}

func TestTrial_AcceptSamePlan(t *testing.T) {
	f := newSubFixture(t)
	trial := startTrial(t, f, map[string]any{"auto_renew": false})
	assert.True(t, mustPostSub(t, trial.ID, "change-plan", map[string]any{"plan_id": f.proPlan}).ConvertAfterTrial)
	endPeriod(t, trial.ID, hour)
	runDue(t)
	got := mustGetSub(t, trial.ID)
	assert.Equal(t, f.proPlan, got.PlanID)
	assert.Equal(t, "active", got.Status, "trial menjadi satu periode penuh walau auto_renew mati")
}

func TestTrial_EndsToDefaultPlan(t *testing.T) {
	f := newSubFixture(t)
	require.Equal(t, 200, testSrv.PATCH(planPath(f.basicPlan), map[string]any{"is_default": true}, adminHeader()).Code)
	trial := startTrial(t, f, map[string]any{"auto_renew": false})
	// Pemakaian melebihi batas plan default tidak menahan akhir trial.
	exec(t, `INSERT INTO company_usage (company_id, benefit_id, solution_id, period_start, used) VALUES ($1, $2, $3, '1970-01-01', 99)`, f.companyID, f.maxEmp, f.solutionID)
	endPeriod(t, trial.ID, hour)
	assert.Equal(t, "read_only", accessMode(t, f), "worker belum jalan")
	runDue(t)
	got := mustGetSub(t, trial.ID)
	assert.Equal(t, "active", got.Status)
	assert.Equal(t, f.basicPlan, got.PlanID)
	assert.Equal(t, "monthly", got.BillingCycle)
	assert.Equal(t, "100000.00", got.PriceAtPurchase)
	assert.Equal(t, map[string]string{f.maxEmp: "10"}, snapshotValues(t, trial.ID, false))
	assert.Equal(t, "full", accessMode(t, f))
	assert.Equal(t, 1, countEvents(t, "subscription.plan_changed", f.companyID))
	assert.Equal(t, 1, countEvents(t, "subscription.status_changed", f.companyID))

	var actor string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT actor_type FROM audit_logs WHERE action = 'subscription.status_changed' AND target_id = $1`, trial.ID).Scan(&actor))
	assert.Equal(t, "system", actor)
}

func TestTrial_EndsWithoutDefault_Expires(t *testing.T) {
	f := newSubFixture(t)
	trial := startTrial(t, f, nil)
	endPeriod(t, trial.ID, hour)
	ended := mustGetSub(t, trial.ID).CurrentPeriodEnd
	runDue(t)
	got := mustGetSub(t, trial.ID)
	assert.Equal(t, "expired", got.Status)
	assert.Equal(t, ended, *got.CanceledAt)
	assert.Equal(t, "none", accessMode(t, f))
	assert.Equal(t, 409, testSrv.POST(subscriptionPath(trial.ID, "reactivate"), nil, adminHeader()).Code)
	mustSubscribe(t, f.companyID, f.basicPlan)
}

// ── Perpanjangan ─────────────────────────────────────────────────────────────

func TestRenewal_ContinuesWithoutGap_AndRefreshesSnapshots(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	addon := addonFixture(t, f)
	require.Equal(t, 201, testSrv.POST(subscriptionPath(id, "addons"), map[string]any{"addon_id": addon, "quantity": 2}, adminHeader()).Code)
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{f.maxEmp: 20})
	require.Equal(t, 200, testSrv.PUT(addonBenefitsPath(addon)+"/"+f.maxEmp, map[string]any{"value": 60}, adminHeader()).Code)
	require.Equal(t, 200, testSrv.PATCH(planPath(f.basicPlan), map[string]any{"cycles": []any{map[string]any{"code": "monthly", "months": 1, "price": "110000"}}}, adminHeader()).Code)

	runDue(t)
	assert.Equal(t, "10", snapshotValues(t, id, false)[f.maxEmp], "belum jatuh tempo")

	endPeriod(t, id, hour)
	before := mustGetSub(t, id)
	assert.Equal(t, "full", accessMode(t, f), "menunggu worker tidak memutus akses")
	runDue(t)
	got := mustGetSub(t, id)
	assert.Equal(t, "active", got.Status)
	assert.Equal(t, before.CurrentPeriodEnd, got.CurrentPeriodStart)
	assert.Equal(t, "110000.00", got.PriceAtPurchase)
	assert.Equal(t, "20", snapshotValues(t, id, false)[f.maxEmp])
	assert.Equal(t, "60", snapshotValues(t, id, true)[f.maxEmp], "add-on dibawa dan disegarkan")
	assert.Equal(t, 1, countEvents(t, "subscription.renewed", f.companyID))
	assert.Equal(t, 0, countEvents(t, "subscription.status_changed", f.companyID))
	runDue(t)
	assert.Equal(t, got.CurrentPeriodEnd, mustGetSub(t, id).CurrentPeriodEnd)
}

func TestRenewal_CatchesUpMissedPeriods(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	exec(t, `UPDATE subscriptions SET current_period_start = date_trunc('month', NOW()) - INTERVAL '4 months',
		current_period_end = date_trunc('month', NOW()) - INTERVAL '3 months', anchor_day = 1 WHERE id = $1`, id)
	runDue(t)
	var ok bool
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT current_period_start = date_trunc('month', NOW())
		AND current_period_end = date_trunc('month', NOW()) + INTERVAL '1 month' FROM subscriptions WHERE id = $1`, id).Scan(&ok))
	assert.True(t, ok, "%+v", mustGetSub(t, id))
	assert.Equal(t, 1, countEvents(t, "subscription.renewed", f.companyID), "satu event untuk hasil akhirnya")
}

func TestRenewal_ConcurrentWorkers(t *testing.T) {
	f := newSubFixture(t)
	ids := []string{mustSubscribe(t, f.companyID, f.basicPlan)}
	companies := []string{f.companyID}
	for i := 0; i < 9; i++ {
		c := mustCreateCompany(t, adminHeader())
		companies, ids = append(companies, c), append(ids, mustSubscribe(t, c, f.basicPlan))
	}
	ends := map[string]time.Time{}
	for _, id := range ids {
		endPeriod(t, id, hour)
		ends[id] = mustGetSub(t, id).CurrentPeriodEnd
	}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := testSrv.NewLifecycle().RunDue(context.Background(), time.Now())
			assert.NoError(t, err)
		}()
	}
	wg.Wait()
	for i, id := range ids {
		assert.Equal(t, ends[id], mustGetSub(t, id).CurrentPeriodStart)
		assert.Equal(t, 1, countEvents(t, "subscription.renewed", companies[i]))
	}
}

// Subscription yang gagal diproses tidak menahan yang lain, dan dicoba lagi di siklus berikutnya.
func TestRenewal_FailureIsolated(t *testing.T) {
	f, g := newSubFixture(t), newSubFixture(t)
	bad, good := mustSubscribe(t, f.companyID, f.basicPlan), mustSubscribe(t, g.companyID, g.basicPlan)
	endPeriod(t, bad, 2*hour)
	endPeriod(t, good, hour)
	exec(t, `UPDATE plans SET deleted_at = NOW(), is_active = FALSE WHERE id = $1`, f.basicPlan)
	_, err := testSrv.NewLifecycle().RunDue(context.Background(), time.Now())
	assert.Error(t, err)
	assert.Equal(t, 1, countEvents(t, "subscription.renewed", g.companyID))
	assert.Equal(t, 0, countEvents(t, "subscription.renewed", f.companyID))
	exec(t, `UPDATE plans SET deleted_at = NULL, is_active = TRUE WHERE id = $1`, f.basicPlan)
	runDue(t)
	assert.Equal(t, 1, countEvents(t, "subscription.renewed", f.companyID))
}

func TestRenewal_InactivePlanAndCycleStillRenew(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	require.Equal(t, 200, testSrv.PATCH(planPath(f.basicPlan), map[string]any{"is_active": false,
		"cycles": []any{map[string]any{"code": "yearly", "months": 12}}}, adminHeader()).Code)
	endPeriod(t, id, hour)
	runDue(t)
	got := mustGetSub(t, id)
	assert.Equal(t, "active", got.Status)
	assert.Equal(t, "monthly", got.BillingCycle)
}

func TestContract_NoAutoRenew(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	require.Equal(t, 200, testSrv.PATCH(subPath(id), map[string]any{"auto_renew": false}, adminHeader()).Code)
	day := 24 * hour
	endPeriod(t, id, hour)
	runDue(t)
	assert.Equal(t, "past_due", mustGetSub(t, id).Status)
	assert.Equal(t, "full", accessMode(t, f))
	endPeriod(t, id, 8*day)
	runDue(t)
	assert.Equal(t, "past_due", mustGetSub(t, id).Status)
	assert.Equal(t, "read_only", accessMode(t, f))

	// Diaktifkan lagi: periode disambung sampai melewati sekarang.
	before := mustGetSub(t, id).CurrentPeriodEnd
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{f.maxEmp: 12})
	got := mustPostSub(t, id, "reactivate", nil)
	assert.Equal(t, "12", snapshotValues(t, id, false)[f.maxEmp], "periode baru memakai benefit terkini")
	assert.Equal(t, "active", got.Status)
	assert.Equal(t, before, got.CurrentPeriodStart)
	assert.True(t, got.CurrentPeriodEnd.After(time.Now()))
	assert.Equal(t, "full", accessMode(t, f))
	assert.Equal(t, 409, testSrv.POST(subscriptionPath(id, "reactivate"), nil, adminHeader()).Code)

	// Worker lama mati: langsung melewati past_due menjadi expired.
	endPeriod(t, id, 31*day)
	assert.Equal(t, "none", accessMode(t, f), "akses tidak menunggu worker")
	ended := mustGetSub(t, id).CurrentPeriodEnd
	runDue(t)
	got = mustGetSub(t, id)
	assert.Equal(t, "expired", got.Status)
	assert.Equal(t, ended.Add(30*day), *got.CanceledAt)
}

func TestContract_PastDueExpires(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	require.Equal(t, 200, testSrv.PATCH(subPath(id), map[string]any{"auto_renew": false}, adminHeader()).Code)
	endPeriod(t, id, hour)
	runDue(t)
	endPeriod(t, id, 30*24*hour+time.Minute)
	runDue(t)
	assert.Equal(t, "expired", mustGetSub(t, id).Status)
	assert.Equal(t, 2, countEvents(t, "subscription.status_changed", f.companyID))
}

// ── Ganti plan ───────────────────────────────────────────────────────────────

func TestChangePlan_EffectiveFollowsBenefits(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	got := mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.proPlan})
	assert.Equal(t, f.proPlan, got.PlanID, "hak bertambah → langsung")
	assert.Nil(t, got.ScheduledChange)

	got = mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.basicPlan})
	assert.Equal(t, f.proPlan, got.PlanID, "hak berkurang → akhir periode")
	require.NotNil(t, got.ScheduledChange)
	assert.Equal(t, "basic", got.ScheduledChange.PlanCode)
	assert.Equal(t, "monthly", got.ScheduledChange.BillingCycle)
	assert.Equal(t, got.CurrentPeriodEnd, got.ScheduledChange.EffectiveAt)
	assert.Equal(t, "100", snapshotValues(t, id, false)[f.maxEmp])
	assert.Equal(t, 1, countEvents(t, "subscription.plan_changed", f.companyID))

	w := testSrv.DELETE(planPath(f.basicPlan), adminHeader())
	require.Equal(t, 409, w.Code, "plan yang dijadwalkan tidak dapat diarsipkan")

	got = mustPostSub(t, id, "scheduled-change/cancel", nil)
	assert.Nil(t, got.ScheduledChange)
	assert.Equal(t, 409, testSrv.POST(subscriptionPath(id, "scheduled-change/cancel"), nil, adminHeader()).Code)

	// Dipaksa sekarang.
	got = mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.basicPlan, "effective": "now"})
	assert.Equal(t, f.basicPlan, got.PlanID)
	// Dijadwalkan walau haknya bertambah.
	got = mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.proPlan, "effective": "period_end"})
	assert.Equal(t, f.basicPlan, got.PlanID)
	require.NotNil(t, got.ScheduledChange)

	require.Equal(t, 200, testSrv.PATCH(subPath(id), map[string]any{"auto_renew": false, "custom_price": 1}, adminHeader()).Code)
	endPeriod(t, id, hour)
	end := mustGetSub(t, id).CurrentPeriodEnd
	runDue(t)
	got = mustGetSub(t, id)
	assert.Equal(t, f.proPlan, got.PlanID, "plan terjadwal berlaku walau auto_renew mati")
	assert.Equal(t, "active", got.Status)
	assert.Equal(t, "yearly", got.BillingCycle)
	assert.Equal(t, end, got.CurrentPeriodStart)
	assert.Nil(t, got.ScheduledChange)
	assert.Nil(t, got.CustomPrice, "harga khusus milik plan lama")
	assert.Equal(t, "300000.00", got.PriceAtPurchase)
	assert.Equal(t, map[string]string{f.maxEmp: "100", f.payroll: "true"}, snapshotValues(t, id, false))
	assert.Equal(t, 3, countEvents(t, "subscription.plan_changed", f.companyID))
	assert.Equal(t, 0, countEvents(t, "subscription.renewed", f.companyID))
}

// Add-on ikut dihitung saat menentukan apakah hak berkurang.
func TestChangePlan_NowClearsSchedule(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.proPlan)
	mustPostSub(t, id, "cancel", map[string]any{"at_period_end": true})
	got := mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.basicPlan})
	assert.False(t, got.CancelAtPeriodEnd, "menjadwalkan plan mencabut pembatalan")
	got = mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.basicPlan, "effective": "now"})
	assert.Nil(t, got.ScheduledChange)
	assert.WithinDuration(t, time.Now(), got.CurrentPeriodStart, time.Minute)
}

func TestChangePlan_UsageMustFit(t *testing.T) {
	f := newSubFixture(t)
	seats := mustCreateBenefit(t, f.solutionID, "seats", "integer", "sum", map[string]any{"metering": "gauge"})
	calls := mustCreateBenefit(t, f.solutionID, "calls", "integer", "sum", map[string]any{"metering": "counter", "usage_reset": "billing_period"})
	month := mustCreateBenefit(t, f.solutionID, "month_calls", "integer", "sum", map[string]any{"metering": "counter", "usage_reset": "monthly"})
	total := mustCreateBenefit(t, f.solutionID, "total_calls", "integer", "sum", map[string]any{"metering": "counter"})
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{seats: 5, calls: 5, month: 5})
	mustReplacePlanBenefits(t, f.proPlan, map[string]any{seats: 50, calls: 50, month: 50, total: 50})
	id := mustSubscribe(t, f.companyID, f.proPlan)
	use := func(benefit, start string, used int) {
		exec(t, `INSERT INTO company_usage (company_id, benefit_id, solution_id, period_start, used) VALUES ($1, $2, $3, `+start+`, $4)
			ON CONFLICT (company_id, benefit_id, period_start) DO UPDATE SET used = EXCLUDED.used`, f.companyID, benefit, f.solutionID, used)
	}
	const epoch, thisMonth = `'1970-01-01'`, `date_trunc('month', NOW() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`
	use(seats, epoch, 8)
	use(calls, `(SELECT current_period_start FROM subscriptions WHERE id = '`+id+`')`, 40)
	use(month, thisMonth, 30)
	use(total, epoch, 1)

	change := func(effective string, force bool) (int, map[string][2]string) {
		w := testSrv.POST(subscriptionPath(id, "change-plan"), map[string]any{"plan_id": f.basicPlan, "effective": effective, "force": force}, adminHeader())
		var body struct {
			Errors struct {
				Reason   string `json:"reason"`
				Benefits []struct {
					Benefit, Used, Limit string
				} `json:"benefits"`
			} `json:"errors"`
		}
		out := map[string][2]string{}
		if w.Code == 409 {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body), w.Body.String())
			assert.Equal(t, "DOMAIN_SUBSCRIPTION_USAGE_EXCEEDS", body.Errors.Reason)
			for _, b := range body.Errors.Benefits {
				out[b.Benefit] = [2]string{b.Used, b.Limit}
			}
		}
		return w.Code, out
	}
	code, got := change("now", false)
	assert.Equal(t, 409, code)
	assert.Equal(t, map[string][2]string{"seats": {"8", "5"}, "month_calls": {"30", "5"}, "total_calls": {"1", "0"}}, got,
		"billing_period mulai dari nol di periode baru; benefit yang hilang berbatas 0")
	code, got = change("period_end", false)
	assert.Equal(t, 409, code)
	assert.Equal(t, map[string][2]string{"seats": {"8", "5"}, "total_calls": {"1", "0"}}, got, "pemakaian bulanan tidak terbawa")

	use(total, epoch, 0)
	use(seats, epoch, 5)
	code, _ = change("period_end", false)
	assert.Equal(t, 200, code, "tepat di batas boleh")
	use(seats, epoch, 9)
	code, _ = change("now", true)
	assert.Equal(t, 200, code, "force")

	// Pindah ke plan yang lebih longgar tidak pernah ditolak, walau pemakaian sudah melebihi.
	use(seats, epoch, 500)
	mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.proPlan, "effective": "now"})
}

// Saat trial periode tidak dimulai ulang, jadi pemakaian billing_period ikut diperiksa.
func TestChangePlan_UsageMustFit_Trial(t *testing.T) {
	f := newSubFixture(t)
	calls := mustCreateBenefit(t, f.solutionID, "calls", "integer", "sum", map[string]any{"metering": "counter", "usage_reset": "billing_period"})
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{calls: 5})
	mustReplacePlanBenefits(t, f.proPlan, map[string]any{calls: 50})
	trial := startTrial(t, f, nil)
	exec(t, `INSERT INTO company_usage (company_id, benefit_id, solution_id, period_start, used)
		SELECT company_id, $2, solution_id, current_period_start, 40 FROM subscriptions WHERE id = $1`, trial.ID, calls)
	assert.Equal(t, 409, testSrv.POST(subscriptionPath(trial.ID, "change-plan"), map[string]any{"plan_id": f.basicPlan}, adminHeader()).Code)
}

func TestChangePlan_PastDueStartsNow(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.proPlan)
	require.Equal(t, 200, testSrv.PATCH(subPath(id), map[string]any{"auto_renew": false}, adminHeader()).Code)
	endPeriod(t, id, hour)
	runDue(t)
	assert.Equal(t, 409, testSrv.POST(subscriptionPath(id, "change-plan"), map[string]any{"plan_id": f.basicPlan, "effective": "period_end"}, adminHeader()).Code)
	assert.Equal(t, 409, testSrv.POST(subscriptionPath(id, "cancel"), map[string]any{"at_period_end": true}, adminHeader()).Code)
	got := mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.basicPlan})
	assert.Equal(t, "active", got.Status)
	assert.Equal(t, f.basicPlan, got.PlanID)
}

// ── Batal & aktifkan lagi ────────────────────────────────────────────────────

func TestCancel_AtPeriodEnd(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.proPlan)
	mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.basicPlan})
	got := mustPostSub(t, id, "cancel", map[string]any{"at_period_end": true})
	assert.Equal(t, "active", got.Status)
	assert.True(t, got.CancelAtPeriodEnd)
	assert.Nil(t, got.ScheduledChange)
	assert.Equal(t, "full", accessMode(t, f))
	assert.Equal(t, 409, testSrv.POST(subscriptionPath(id, "cancel"), map[string]any{"at_period_end": true}, adminHeader()).Code)
	assert.Equal(t, 0, countEvents(t, "subscription.status_changed", f.companyID))

	assert.False(t, mustPostSub(t, id, "reactivate", nil).CancelAtPeriodEnd)
	mustPostSub(t, id, "cancel", map[string]any{"at_period_end": true})
	endPeriod(t, id, hour)
	assert.Equal(t, "none", accessMode(t, f), "akses tidak menunggu worker")
	ended := mustGetSub(t, id).CurrentPeriodEnd
	runDue(t)
	got = mustGetSub(t, id)
	assert.Equal(t, "canceled", got.Status)
	assert.Equal(t, ended, *got.CanceledAt)
	assert.Equal(t, 1, countEvents(t, "subscription.status_changed", f.companyID))
	assert.Equal(t, "100", snapshotValues(t, id, false)[f.maxEmp], "histori tetap")
}

func TestCancel_TrialAtEnd(t *testing.T) {
	f := newSubFixture(t)
	require.Equal(t, 200, testSrv.PATCH(planPath(f.basicPlan), map[string]any{"is_default": true}, adminHeader()).Code)
	trial := startTrial(t, f, nil)
	mustPostSub(t, trial.ID, "cancel", map[string]any{"at_period_end": true})
	endPeriod(t, trial.ID, hour)
	runDue(t)
	assert.Equal(t, "canceled", mustGetSub(t, trial.ID).Status, "tidak jatuh ke plan default")
}

// ── Add-on ───────────────────────────────────────────────────────────────────

func TestSubscriptionAddon_UpdateAndRemove(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	addon := addonFixture(t, f)
	add := func() string {
		w := testSrv.POST(subscriptionPath(id, "addons"), map[string]any{"addon_id": addon}, adminHeader())
		require.Equal(t, 201, w.Code, w.Body.String())
		var got struct {
			ID string `json:"id"`
		}
		testhelper.DecodeBody(t, w, &got)
		return got.ID
	}
	sa := add()
	require.Equal(t, 200, testSrv.PUT(addonBenefitsPath(addon)+"/"+f.maxEmp, map[string]any{"value": 30}, adminHeader()).Code)
	w := testSrv.PATCH(subscriptionPath(id, "addons/"+sa), map[string]any{"quantity": 3}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got struct {
		Quantity int    `json:"quantity"`
		Price    string `json:"unit_price_at_purchase"`
		Status   string `json:"status"`
	}
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, 3, got.Quantity)
	assert.Equal(t, "25000.00", got.Price)
	assert.Equal(t, "30", snapshotValues(t, id, true)[f.maxEmp])
	_, ent := getEntitlements(t, f.companyID, f.solutionID, adminHeader())
	assert.JSONEq(t, `100`, string(ent["max_employees"].Value), "10 + 30 × 3")

	// Add-on milik subscription lain.
	g := newSubFixture(t)
	otherSub := mustSubscribe(t, g.companyID, g.basicPlan)
	assert.Equal(t, 404, testSrv.PATCH(subscriptionPath(otherSub, "addons/"+sa), map[string]any{"quantity": 2}, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.DELETE(subscriptionPath(otherSub, "addons/"+sa), adminHeader()).Code)

	w = testSrv.DELETE(subscriptionPath(id, "addons/"+sa), adminHeader())
	require.Equal(t, 200, w.Code)
	testhelper.DecodeBody(t, w, &got)
	assert.Equal(t, "canceled", got.Status)
	assert.Empty(t, snapshotValues(t, id, true))
	assert.Equal(t, 404, testSrv.DELETE(subscriptionPath(id, "addons/"+sa), adminHeader()).Code)
	assert.Equal(t, 404, testSrv.PATCH(subscriptionPath(id, "addons/"+sa), map[string]any{"quantity": 2}, adminHeader()).Code)
	assert.Equal(t, 1, countEvents(t, "subscription_addon.updated", f.companyID))
	assert.Equal(t, 1, countEvents(t, "subscription_addon.removed", f.companyID))
	assert.Equal(t, 1, auditCount(t, "subscription_addon.removed", id))

	assert.Equal(t, sa, add(), "dapat dipasang lagi")
	// Add-on yang dilepas tidak dihidupkan oleh perpanjangan.
	require.Equal(t, 200, testSrv.DELETE(subscriptionPath(id, "addons/"+sa), adminHeader()).Code)
	endPeriod(t, id, hour)
	runDue(t)
	assert.Empty(t, snapshotValues(t, id, true))
	mustPostSub(t, id, "cancel", nil)
	assert.Equal(t, 409, testSrv.PATCH(subscriptionPath(id, "addons/"+sa), map[string]any{"quantity": 2}, adminHeader()).Code)
}

// ── Status company ───────────────────────────────────────────────────────────

func TestCompanySuspend_PausesAndResumes(t *testing.T) {
	f, g := newSubFixture(t), newSubFixture(t)
	id, other := mustSubscribe(t, f.companyID, f.basicPlan), mustSubscribe(t, f.companyID, g.basicPlan)
	untouched := mustSubscribe(t, g.companyID, g.basicPlan)
	setCompanyStatus(t, f.companyID, "suspended")
	require.NotNil(t, mustGetSub(t, id).PausedAt)
	require.NotNil(t, mustGetSub(t, other).PausedAt)
	assert.Nil(t, mustGetSub(t, untouched).PausedAt)
	assert.Equal(t, "read_only", accessMode(t, f))

	// Dijeda 10 hari lalu, saat sisa periode 5 hari: worker tidak memprosesnya.
	exec(t, `UPDATE subscriptions SET paused_at = NOW() - INTERVAL '10 days', current_period_end = NOW() - INTERVAL '5 days' WHERE id = $1`, id)
	runDue(t)
	assert.Equal(t, 0, countEvents(t, "subscription.renewed", f.companyID))
	// Perubahan lain pada company tidak memulai ulang jeda.
	require.Equal(t, 200, testSrv.PATCH("/api/v1/companies/"+f.companyID, map[string]any{"name": "Baru", "status": "suspended"}, adminHeader()).Code)

	setCompanyStatus(t, f.companyID, "active")
	got := mustGetSub(t, id)
	assert.Nil(t, got.PausedAt)
	assert.WithinDuration(t, time.Now().AddDate(0, 0, 5), got.CurrentPeriodEnd, 2*hour)
	assert.Equal(t, "full", accessMode(t, f))
	runDue(t)
	assert.Equal(t, 0, countEvents(t, "subscription.renewed", f.companyID), "sisa periode utuh")
}

func TestCompanyClose_CancelsSubscriptions(t *testing.T) {
	f, g := newSubFixture(t), newSubFixture(t)
	id, other := mustSubscribe(t, f.companyID, f.basicPlan), mustSubscribe(t, f.companyID, g.proPlan)
	old := mustSubscribe(t, g.companyID, g.basicPlan)
	setCompanyStatus(t, f.companyID, "suspended")
	setCompanyStatus(t, f.companyID, "closed")
	for _, s := range []string{id, other} {
		got := mustGetSub(t, s)
		assert.Equal(t, "canceled", got.Status)
		assert.NotNil(t, got.CanceledAt)
		assert.Nil(t, got.PausedAt)
	}
	assert.Equal(t, 2, countEvents(t, "subscription.status_changed", f.companyID))
	assert.Equal(t, "active", mustGetSub(t, old).Status)
	setCompanyStatus(t, f.companyID, "active")
	assert.Equal(t, "canceled", mustGetSub(t, id).Status, "dibuka lagi tidak menghidupkan langganan")
}

// Solution tetap menerima company.updated saat penutupan company ikut menghentikan langganannya.
func TestCompanyClose_EventStillRouted(t *testing.T) {
	f := newSubFixture(t)
	never := newSubFixture(t)
	c := mustCreateClient(t, f.solutionID, "events:read")
	old := mustCreateClient(t, never.solutionID, "events:read")
	mustSubscribe(t, f.companyID, f.basicPlan)
	// Langganan ke solution lain sudah berhenti jauh sebelumnya.
	gone := mustSubscribe(t, f.companyID, never.basicPlan)
	mustPostSub(t, gone, "cancel", nil)
	exec(t, `UPDATE subscriptions SET canceled_at = NOW() - INTERVAL '1 hour' WHERE id = $1`, gone)
	setCompanyStatus(t, f.companyID, "closed")
	assert.Contains(t, testSrv.GET("/api/v1/events?limit=200", testhelper.BearerHeader(mustServiceToken(t, c, ""))).Body.String(), `"company.updated"`)
	assert.NotContains(t, testSrv.GET("/api/v1/events?limit=200", testhelper.BearerHeader(mustServiceToken(t, old, ""))).Body.String(), `"company.updated"`)
}

// Menutup company bersamaan dengan worker: hasil akhirnya selalu batal.
func TestCompanyClose_ConcurrentRenewal(t *testing.T) {
	for i := 0; i < 15; i++ {
		f := newSubFixture(t)
		id := mustSubscribe(t, f.companyID, f.basicPlan)
		endPeriod(t, id, hour)
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); setCompanyStatus(t, f.companyID, "closed") }()
		go func() { defer wg.Done(); runDue(t) }()
		wg.Wait()
		assert.Equal(t, "canceled", mustGetSub(t, id).Status)
	}
}

// ── Pemberitahuan trial ──────────────────────────────────────────────────────

func TestTrialReminder(t *testing.T) {
	_, owner, companyID := mustCompanyOwner(t)
	f := newSubFixture(t)
	f.companyID = companyID
	exec(t, `UPDATE users SET email_verified_at = NOW() WHERE id = $1`, owner)
	var email string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT email FROM users WHERE id = $1`, owner).Scan(&email))
	trial := startTrial(t, f, map[string]any{"trial_ends_at": time.Now().AddDate(0, 0, 10).UTC()})
	l := testSrv.NewLifecycle()
	remind := func() int {
		_, err := l.RemindTrials(context.Background(), time.Now())
		require.NoError(t, err)
		return len(runMail(t, email))
	}
	move := func(left time.Duration) {
		exec(t, `UPDATE subscriptions SET trial_ends_at = $2, current_period_end = $2 WHERE id = $1`, trial.ID, time.Now().Add(left).UTC().Truncate(time.Second))
	}
	day := 24 * hour
	runMail(t, email)
	assert.Equal(t, 0, remind(), "masih 10 hari")
	move(7*day - time.Minute)
	assert.Equal(t, 1, remind())
	assert.Equal(t, 0, remind(), "sekali per tanggal akhir")

	move(3 * day)
	assert.Equal(t, 1, remind(), "tanggal akhir berubah")
	// Tanggal akhir yang sama, sisa satu hari: pemberitahuan kedua.
	end := mustGetSub(t, trial.ID).TrialEndsAt.Add(-day + time.Minute)
	_, err := l.RemindTrials(context.Background(), end)
	require.NoError(t, err)
	mails := runMail(t, email)
	require.Len(t, mails, 1)
	assert.Contains(t, mails[0].Text, "1 hari")
	_, err = l.RemindTrials(context.Background(), end)
	require.NoError(t, err)
	assert.Empty(t, runMail(t, email))

	move(hour)
	assert.Equal(t, 1, remind(), "kedua batas lewat sekaligus: satu email")

	// Pemegang lewat dua role tetap menerima satu email.
	var role, perm string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT r.solution_id, p.id FROM roles r JOIN permissions p ON p.solution_id = r.solution_id
		WHERE r.code = 'company_admin' AND p.code = 'company.manage'`).Scan(&role, &perm))
	solution := role
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `INSERT INTO roles (solution_id, company_id, code, name) VALUES ($1, $2, 'extra', 'Extra') RETURNING id`, solution, companyID).Scan(&role))
	exec(t, `INSERT INTO role_permissions (role_id, permission_id, solution_id, scope_type) VALUES ($1, $2, $3, 'company')`, role, perm, solution)
	exec(t, `INSERT INTO user_role_assignments (company_id, user_id, role_id) VALUES ($1, $2, $3)`, companyID, owner, role)
	move(90 * time.Minute)
	assert.Equal(t, 1, remind())

	// Yang tidak diberi tahu.
	move(2 * hour)
	exec(t, `UPDATE subscriptions SET cancel_at_period_end = TRUE WHERE id = $1`, trial.ID)
	assert.Equal(t, 0, remind(), "akan batal")
	exec(t, `UPDATE subscriptions SET cancel_at_period_end = FALSE, paused_at = NOW() WHERE id = $1`, trial.ID)
	assert.Equal(t, 0, remind(), "dijeda")
	exec(t, `UPDATE subscriptions SET paused_at = NULL WHERE id = $1`, trial.ID)
	exec(t, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, owner)
	assert.Equal(t, 0, remind(), "email belum terbukti")
}

// Bahasa email worker bawaan "id"; penerima yang memilih "en" menerima email berbahasa Inggris.
func TestTrialReminder_UsesRecipientLocale(t *testing.T) {
	_, owner, companyID := mustCompanyOwner(t)
	f := newSubFixture(t)
	f.companyID = companyID
	exec(t, `UPDATE users SET email_verified_at = NOW(), locale = 'en' WHERE id = $1`, owner)
	var email string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT email FROM users WHERE id = $1`, owner).Scan(&email))
	startTrial(t, f, nil)
	runMail(t, email)

	_, err := testSrv.NewLifecycle().RemindTrials(context.Background(), time.Now())
	require.NoError(t, err)
	mails := runMail(t, email)
	require.Len(t, mails, 1)
	assert.Contains(t, mails[0].Subject, "trial is ending soon")
}

func TestTrialReminder_ConcurrentWorkers_AndMemberWithoutPermission(t *testing.T) {
	_, owner, companyID := mustCompanyOwner(t)
	f := newSubFixture(t)
	f.companyID = companyID
	exec(t, `UPDATE users SET email_verified_at = NOW() WHERE id = $1`, owner)
	tok, memberID, memberEmail := mustLoginNewUser(t)
	_ = tok
	exec(t, `UPDATE users SET email_verified_at = NOW() WHERE id = $1`, memberID)
	exec(t, `INSERT INTO company_members (company_id, user_id, status) VALUES ($1, $2, 'active')`, companyID, memberID)
	var email string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT email FROM users WHERE id = $1`, owner).Scan(&email))
	startTrial(t, f, nil)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := testSrv.NewLifecycle().RemindTrials(context.Background(), time.Now())
			assert.NoError(t, err)
		}()
	}
	wg.Wait()
	m, d := newMailRunner(t)
	for {
		n, err := d.RunOnce(context.Background())
		require.NoError(t, err)
		if n == 0 {
			break
		}
	}
	assert.Len(t, m.sent[email], 1)
	assert.Empty(t, m.sent[memberEmail])
}

// waitLock menunggu ada query yang tertahan kunci baris tabel.
func waitLock(t *testing.T, like string) {
	t.Helper()
	require.Eventually(t, func() bool {
		var n int
		_ = testSrv.DB.QueryRowContext(context.Background(),
			`SELECT COUNT(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query LIKE $1 AND pid <> pg_backend_pid()`, like).Scan(&n)
		return n > 0
	}, 10*time.Second, 10*time.Millisecond)
}

// Perubahan company yang bersamaan tidak saling menimpa.
func TestCompanyStatus_DoesNotOverwriteConcurrentChange(t *testing.T) {
	f := newSubFixture(t)
	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE companies SET name = 'Nama Baru' WHERE id = $1`, f.companyID)
	require.NoError(t, err)
	done := make(chan struct{})
	go func() { defer close(done); setCompanyStatus(t, f.companyID, "suspended") }()
	waitLock(t, `%companies%`)
	require.NoError(t, tx.Commit())
	<-done
	var name, status string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT name, status FROM companies WHERE id = $1`, f.companyID).Scan(&name, &status))
	assert.Equal(t, "Nama Baru", name)
	assert.Equal(t, "suspended", status)
}

// Penutupan company yang menunggu perpanjangan memakai keadaan sesudahnya.
func TestCompanyClose_ReadsLockedSubscription(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE subscriptions SET price_at_purchase = 777 WHERE id = $1`, id)
	require.NoError(t, err)
	done := make(chan struct{})
	go func() { defer close(done); setCompanyStatus(t, f.companyID, "closed") }()
	waitLock(t, `%subscriptions%`)
	require.NoError(t, tx.Commit())
	<-done
	got := mustGetSub(t, id)
	assert.Equal(t, "canceled", got.Status)
	assert.Equal(t, "777.00", got.PriceAtPurchase)
}
