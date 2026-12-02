package api_test

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"platform-service/internal/testhelper"
)

func overridesPath(companyID, solutionID string) string {
	return "/api/v1/companies/" + companyID + "/solutions/" + solutionID + "/overrides"
}

type entitlementMeta struct {
	AccessMode   string     `json:"access_mode"`
	GraceEndsAt  *time.Time `json:"grace_ends_at"`
	TrialEndsAt  *time.Time `json:"trial_ends_at"`
	NextChangeAt *time.Time `json:"next_change_at"`
	Revision     string     `json:"revision"`
	Entitlements []struct {
		BenefitCode string          `json:"benefit_code"`
		Overridden  bool            `json:"overridden"`
		Value       json.RawMessage `json:"value"`
	} `json:"entitlements"`
}

func (m entitlementMeta) value(code string) string {
	for _, e := range m.Entitlements {
		if e.BenefitCode == code {
			return string(e.Value)
		}
	}
	return ""
}

func entMeta(t *testing.T, f subFixture) entitlementMeta {
	t.Helper()
	w := testSrv.GET(entitlementsPath(f.companyID, f.solutionID), adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got entitlementMeta
	testhelper.DecodeBody(t, w, &got)
	return got
}

func mustOverride(t *testing.T, f subFixture, code string, value any, expires *time.Time) {
	t.Helper()
	w := testSrv.PUT(overridesPath(f.companyID, f.solutionID)+"/"+code, map[string]any{"value": value, "reason": "kesepakatan", "expires_at": expires}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
}

// lastEntitlementEvent — payload entitlement.changed terakhir company.
func lastEntitlementEvent(t *testing.T, companyID string) (reason, mode, revision string) {
	t.Helper()
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT payload->>'reason', payload->>'access_mode', payload->>'revision'
		FROM events WHERE company_id = $1 AND event_type = 'entitlement.changed' ORDER BY occurred_at DESC LIMIT 1`, companyID).Scan(&reason, &mode, &revision))
	return
}

// ── Revision & ETag ──────────────────────────────────────────────────────────

func TestEntitlement_ETag(t *testing.T) {
	f := newSubFixture(t)
	seats := mustCreateBenefit(t, f.solutionID, "seats", "integer", "sum", map[string]any{"metering": "gauge"})
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{f.maxEmp: 10, seats: 5})
	mustSubscribe(t, f.companyID, f.basicPlan)
	get := func(match string) (int, string, int) {
		h := adminHeader()
		h["If-None-Match"] = match
		w := testSrv.GET(entitlementsPath(f.companyID, f.solutionID), h)
		return w.Code, w.Header().Get("ETag"), w.Body.Len()
	}
	code, etag, _ := get("")
	require.Equal(t, 200, code)
	require.NotEmpty(t, etag)
	code, again, n := get(etag)
	assert.Equal(t, 304, code)
	assert.Equal(t, etag, again)
	assert.Zero(t, n)
	for _, m := range []string{"W/" + etag, `"x", ` + etag, "*"} {
		code, _, _ = get(m)
		assert.Equal(t, 304, code, m)
	}
	// Pemakaian mengubah ETag, tetapi bukan revision.
	rev := entMeta(t, f).Revision
	exec(t, `INSERT INTO company_usage (company_id, benefit_id, solution_id, period_start, used) VALUES ($1, $2, $3, '1970-01-01', 3)`, f.companyID, seats, f.solutionID)
	code, _, _ = get(etag)
	assert.Equal(t, 200, code)
	assert.Equal(t, rev, entMeta(t, f).Revision)
}

func TestEntitlement_RevisionFollowsRights(t *testing.T) {
	f := newSubFixture(t)
	seen := map[string]string{}
	step := func(name string) {
		rev := entMeta(t, f).Revision
		prev, dup := seen[rev]
		assert.False(t, dup, "%s sama dengan %s", name, prev)
		seen[rev] = name
		assert.Equal(t, rev, entMeta(t, f).Revision, "stabil tanpa perubahan: "+name)
	}
	event := func(name, reason string) {
		r, mode, rev := lastEntitlementEvent(t, f.companyID)
		m := entMeta(t, f)
		assert.Equal(t, reason, r, name)
		assert.Equal(t, m.AccessMode, mode, name)
		assert.Equal(t, m.Revision, rev, "revisi event = respons: "+name)
	}
	step("tanpa langganan")
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	step("berlangganan")
	event("berlangganan", "subscription_created")
	addon := addonFixture(t, f)
	w := testSrv.POST(subscriptionPath(id, "addons"), map[string]any{"addon_id": addon}, adminHeader())
	require.Equal(t, 201, w.Code)
	var sa struct {
		ID string `json:"id"`
	}
	testhelper.DecodeBody(t, w, &sa)
	step("add-on")
	event("add-on", "addon_added")
	require.Equal(t, 200, testSrv.PATCH(subscriptionPath(id, "addons/"+sa.ID), map[string]any{"quantity": 2}, adminHeader()).Code)
	step("jumlah add-on")
	event("jumlah add-on", "addon_updated")
	require.Equal(t, 200, testSrv.DELETE(subscriptionPath(id, "addons/"+sa.ID), adminHeader()).Code)
	event("add-on dilepas", "addon_removed")
	mustOverride(t, f, "max_employees", 77, nil)
	step("override")
	event("override", "override_changed")
	require.Equal(t, 200, testSrv.DELETE(overridesPath(f.companyID, f.solutionID)+"/max_employees", adminHeader()).Code)
	event("override dilepas", "override_changed")
	mustPostSub(t, id, "change-plan", map[string]any{"plan_id": f.proPlan})
	step("ganti plan")
	event("ganti plan", "plan_changed")
	mustPostSub(t, id, "cancel", map[string]any{"at_period_end": true})
	step("akan batal")
	mustReplacePlanBenefits(t, f.proPlan, map[string]any{f.maxEmp: 200})
	mustApply(t, f.proPlan, false)
	step("apply")
	event("apply", "plan_applied")
	setCompanyStatus(t, f.companyID, "suspended")
	step("suspended")
	event("suspended", "company_status_changed")
}

func TestEntitlement_Dates(t *testing.T) {
	f := newSubFixture(t)
	trial := startTrial(t, f, nil)
	m := entMeta(t, f)
	assert.Equal(t, trial.TrialEndsAt.UTC(), *m.TrialEndsAt)
	assert.Equal(t, trial.TrialEndsAt.UTC(), *m.NextChangeAt)
	assert.Nil(t, m.GraceEndsAt)

	soon := time.Now().Add(hour).UTC().Truncate(time.Second)
	mustOverride(t, f, "max_employees", 1, &soon)
	assert.Equal(t, soon, *entMeta(t, f).NextChangeAt, "override berakhir lebih dulu")
	later := time.Now().AddDate(1, 0, 0).UTC().Truncate(time.Second)
	mustOverride(t, f, "max_employees", 1, &later)
	assert.Equal(t, trial.TrialEndsAt.UTC(), *entMeta(t, f).NextChangeAt)

	mustPostSub(t, trial.ID, "cancel", nil)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	require.Equal(t, 200, testSrv.PATCH(subPath(id), map[string]any{"auto_renew": false}, adminHeader()).Code)
	m = entMeta(t, f)
	assert.Nil(t, m.TrialEndsAt)
	assert.Equal(t, mustGetSub(t, id).CurrentPeriodEnd.Add(7*24*hour).UTC(), *m.GraceEndsAt)
}

// ── Override ─────────────────────────────────────────────────────────────────

func TestOverride_Guards(t *testing.T) {
	f := newSubFixture(t)
	p := overridesPath(f.companyID, f.solutionID)
	body := map[string]any{"value": 5, "reason": "x"}
	assert.Equal(t, 401, testSrv.GET(p).Code)
	assert.Equal(t, 401, testSrv.PUT(p+"/max_employees", body).Code)
	assert.Equal(t, 401, testSrv.DELETE(p+"/max_employees").Code)
	owner, _, _ := mustCompanyOwner(t)
	svc := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "entitlements:read"), ""))
	for _, h := range []map[string]string{owner, svc} {
		assert.Equal(t, 403, testSrv.GET(p, h).Code)
		assert.Equal(t, 403, testSrv.PUT(p+"/max_employees", body, h).Code)
		assert.Equal(t, 403, testSrv.DELETE(p+"/max_employees", h).Code)
	}
	assert.Equal(t, 403, testOnPremSrv.PUT(p+"/max_employees", body, adminHeader()).Code)
	assert.Equal(t, 403, testOnPremSrv.DELETE(p+"/max_employees", adminHeader()).Code)
	assert.Equal(t, 404, testSrv.PUT(p+"/nope", body, adminHeader()).Code)
	assert.Equal(t, 404, testSrv.DELETE(p+"/max_employees", adminHeader()).Code)
	assert.Equal(t, 404, testSrv.GET(overridesPath(uuid.NewString(), f.solutionID), adminHeader()).Code)
	assert.Equal(t, 404, testSrv.GET(overridesPath(f.companyID, uuid.NewString()), adminHeader()).Code)
	for name, b := range map[string]map[string]any{
		"tanpa alasan": {"value": 5}, "alasan spasi": {"value": 5, "reason": "  "}, "salah tipe": {"value": true, "reason": "x"},
		"null": {"value": nil, "reason": "x"}, "negatif": {"value": -2, "reason": "x"},
		"sudah lewat": {"value": 5, "reason": "x", "expires_at": time.Now().Add(-time.Minute)},
	} {
		assert.Equal(t, 422, testSrv.PUT(p+"/max_employees", b, adminHeader()).Code, name)
	}
	old := mustCreateBenefit(t, f.solutionID, "old", "integer", "sum", nil)
	require.Equal(t, 200, testSrv.PATCH("/api/v1/benefits/"+old, map[string]any{"status": "deprecated"}, adminHeader()).Code)
	assert.Equal(t, 422, testSrv.PUT(p+"/old", body, adminHeader()).Code)
	assert.Equal(t, 0, countEvents(t, "entitlement.changed", f.companyID))
}

func TestOverride_ReplacesResult_AndExpiresByItself(t *testing.T) {
	f := newSubFixture(t)
	mustOverride(t, f, "max_employees", 99, nil)
	assert.Equal(t, "null", entMeta(t, f).value("max_employees"), "tanpa langganan tidak memberi hak")

	id := mustSubscribe(t, f.companyID, f.basicPlan)
	require.Equal(t, 201, testSrv.POST(subscriptionPath(id, "addons"), map[string]any{"addon_id": addonFixture(t, f)}, adminHeader()).Code)
	m := entMeta(t, f)
	assert.Equal(t, "99", m.value("max_employees"), "menggantikan 10 + 50, bukan ditambah")
	for _, e := range m.Entitlements {
		assert.Equal(t, e.BenefitCode == "max_employees", e.Overridden)
	}
	mustOverride(t, f, "payroll_module", true, nil)
	assert.Equal(t, "true", entMeta(t, f).value("payroll_module"), "benefit yang tidak ada di plan")
	mustOverride(t, f, "max_employees", -1, nil)
	assert.Equal(t, "-1", entMeta(t, f).value("max_employees"))

	other := newSubFixture(t)
	mustSubscribe(t, other.companyID, f.basicPlan)
	other.solutionID = f.solutionID
	assert.Equal(t, "10", entMeta(t, other).value("max_employees"), "company lain tidak terpengaruh")
	soon := time.Now().Add(hour)
	mustOverride(t, f, "max_employees", 5, &soon)
	assert.Equal(t, "5", entMeta(t, f).value("max_employees"), "lebih kecil dari plan juga berlaku")
	w := testSrv.GET(overridesPath(f.companyID, f.solutionID), adminHeader())
	var list []struct {
		BenefitCode string          `json:"benefit_code"`
		Value       json.RawMessage `json:"value"`
		Reason      string          `json:"reason"`
		Active      bool            `json:"active"`
	}
	testhelper.DecodeBody(t, w, &list)
	require.Len(t, list, 2, "satu per benefit")
	assert.Equal(t, "kesepakatan", list[0].Reason)

	exec(t, `UPDATE company_benefit_overrides SET expires_at = NOW() - INTERVAL '1 second' WHERE company_id = $1 AND benefit_id = $2`, f.companyID, f.maxEmp)
	assert.Equal(t, "60", entMeta(t, f).value("max_employees"), "hak kembali tanpa proses apa pun")
	testhelper.DecodeBody(t, testSrv.GET(overridesPath(f.companyID, f.solutionID), adminHeader()), &list)
	for _, o := range list {
		assert.Equal(t, o.BenefitCode != "max_employees", o.Active)
	}

	assert.Equal(t, 3, auditCount2(t, "entitlement_override.set", f.maxEmp, f.companyID))
}

func auditCount2(t *testing.T, action, target, companyID string) int {
	t.Helper()
	var n int
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM audit_logs WHERE action = $1 AND target_id = $2 AND company_id = $3`, action, target, companyID).Scan(&n))
	return n
}

func TestOverride_ReadOnlyStillReported(t *testing.T) {
	f := newSubFixture(t)
	mustSubscribe(t, f.companyID, f.basicPlan)
	mustOverride(t, f, "max_employees", 42, nil)
	setCompanyStatus(t, f.companyID, "suspended")
	m := entMeta(t, f)
	assert.Equal(t, "read_only", m.AccessMode)
	assert.Equal(t, "42", m.value("max_employees"))
}

// Benefit yang di-override dilewati saat menentukan hak yang berkurang dan pemakaian yang muat.
func TestOverride_SkippedByPlanChange(t *testing.T) {
	f := newSubFixture(t)
	seats := mustCreateBenefit(t, f.solutionID, "seats", "integer", "sum", map[string]any{"metering": "gauge"})
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{seats: 5})
	mustReplacePlanBenefits(t, f.proPlan, map[string]any{seats: 50})
	id := mustSubscribe(t, f.companyID, f.proPlan)
	exec(t, `INSERT INTO company_usage (company_id, benefit_id, solution_id, period_start, used) VALUES ($1, $2, $3, '1970-01-01', 30)`, f.companyID, seats, f.solutionID)
	change := func() int {
		return testSrv.POST(subscriptionPath(id, "change-plan"), map[string]any{"plan_id": f.basicPlan}, adminHeader()).Code
	}
	require.Equal(t, 409, change())
	soon := time.Now().Add(hour)
	mustOverride(t, f, "seats", 40, &soon)
	exec(t, `UPDATE company_benefit_overrides SET expires_at = NOW() - INTERVAL '1 second' WHERE company_id = $1`, f.companyID)
	require.Equal(t, 409, change(), "override yang sudah berakhir tidak dihitung")
	mustOverride(t, f, "seats", 40, nil)
	require.Equal(t, 200, change())
	assert.Equal(t, f.basicPlan, mustGetSub(t, id).PlanID, "tidak ada hak yang berkurang → langsung")
}

// ── Pemberitahuan berbasis waktu ─────────────────────────────────────────────

func notifyTimed(t *testing.T) {
	t.Helper()
	_, err := testSrv.NewLifecycle().NotifyTimed(context.Background(), time.Now())
	require.NoError(t, err)
}

func TestNotify_OverrideExpired_Once(t *testing.T) {
	f := newSubFixture(t)
	mustSubscribe(t, f.companyID, f.basicPlan)
	soon := time.Now().Add(hour)
	mustOverride(t, f, "max_employees", 99, &soon)
	before := countEvents(t, "entitlement.changed", f.companyID)
	notifyTimed(t)
	assert.Equal(t, before, countEvents(t, "entitlement.changed", f.companyID), "belum berakhir")
	expire := func() {
		exec(t, `UPDATE company_benefit_overrides SET expires_at = NOW() - INTERVAL '1 second' WHERE company_id = $1`, f.companyID)
	}
	expire()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); notifyTimed(t) }()
	}
	wg.Wait()
	assert.Equal(t, before+1, countEvents(t, "entitlement.changed", f.companyID))
	reason, _, rev := lastEntitlementEvent(t, f.companyID)
	assert.Equal(t, "override_expired", reason)
	assert.Equal(t, entMeta(t, f).Revision, rev)

	mustOverride(t, f, "max_employees", 98, &soon)
	expire()
	notifyTimed(t)
	assert.Equal(t, before+3, countEvents(t, "entitlement.changed", f.companyID), "override baru diberitahukan lagi")
}

func TestNotify_GraceEnded_Once(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	require.Equal(t, 200, testSrv.PATCH(subPath(id), map[string]any{"auto_renew": false}, adminHeader()).Code)
	day := 24 * hour
	endPeriod(t, id, 6*day)
	runDue(t)
	before := countEvents(t, "entitlement.changed", f.companyID)
	notifyTimed(t)
	assert.Equal(t, before, countEvents(t, "entitlement.changed", f.companyID), "masih dalam tenggang")
	endPeriod(t, id, 8*day)
	notifyTimed(t)
	notifyTimed(t)
	assert.Equal(t, before+1, countEvents(t, "entitlement.changed", f.companyID))
	reason, mode, _ := lastEntitlementEvent(t, f.companyID)
	assert.Equal(t, "grace_ended", reason)
	assert.Equal(t, "read_only", mode)
	mustPostSub(t, id, "reactivate", nil)
	before = countEvents(t, "entitlement.changed", f.companyID)
	notifyTimed(t)
	assert.Equal(t, before, countEvents(t, "entitlement.changed", f.companyID))
	// Lewat tenggang lagi di periode lain.
	endPeriod(t, id, 9*day)
	runDue(t)
	before = countEvents(t, "entitlement.changed", f.companyID)
	exec(t, `UPDATE subscriptions SET paused_at = NOW() WHERE id = $1`, id)
	notifyTimed(t)
	assert.Equal(t, before, countEvents(t, "entitlement.changed", f.companyID), "dijeda")
	exec(t, `UPDATE subscriptions SET paused_at = NULL WHERE id = $1`, id)
	notifyTimed(t)
	assert.Equal(t, before+1, countEvents(t, "entitlement.changed", f.companyID))
}

// ── Check ────────────────────────────────────────────────────────────────────

type checkData struct {
	AccessMode string `json:"access_mode"`
	Revision   string `json:"revision"`
	Results    []struct {
		Benefit   string  `json:"benefit"`
		Allowed   bool    `json:"allowed"`
		Unlimited bool    `json:"unlimited"`
		Limit     *string `json:"limit"`
		WouldBe   *string `json:"would_be"`
		Reason    *string `json:"reason"`
	} `json:"results"`
}

func mustCheck(t *testing.T, f subFixture, items ...map[string]any) checkData {
	t.Helper()
	w := testSrv.POST(entitlementsPath(f.companyID, f.solutionID)+"/check", map[string]any{"items": items}, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got checkData
	testhelper.DecodeBody(t, w, &got)
	return got
}

func TestCheck_Guards(t *testing.T) {
	f := newSubFixture(t)
	p := entitlementsPath(f.companyID, f.solutionID) + "/check"
	ok := map[string]any{"items": []any{map[string]any{"benefit": "max_employees"}}}
	assert.Equal(t, 401, testSrv.POST(p, ok).Code)
	stranger, _, _ := mustCompanyOwner(t)
	assert.Equal(t, 403, testSrv.POST(p, ok, stranger).Code)
	wrong := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "usage:write"), ""))
	assert.Equal(t, 403, testSrv.POST(p, ok, wrong).Code)
	other := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, newSubFixture(t).solutionID, "entitlements:read"), ""))
	assert.Equal(t, 403, testSrv.POST(p, ok, other).Code)
	own := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "entitlements:read"), ""))
	assert.Equal(t, 200, testSrv.POST(p, ok, own).Code)
	assert.Equal(t, 404, testSrv.POST(entitlementsPath(uuid.NewString(), f.solutionID)+"/check", ok, adminHeader()).Code)
	many := []any{}
	for i := 0; i < 101; i++ {
		many = append(many, map[string]any{"benefit": "max_employees"})
	}
	for name, items := range map[string]any{
		"kosong": []any{}, "terlalu banyak": many, "tak dikenal": []any{map[string]any{"benefit": "nope"}},
		"adding negatif":  []any{map[string]any{"benefit": "max_employees", "adding": -1}},
		"adding teks":     []any{map[string]any{"benefit": "max_employees", "adding": "dua"}},
		"current negatif": []any{map[string]any{"benefit": "max_employees", "current": "-3"}},
	} {
		assert.Equal(t, 422, testSrv.POST(p, map[string]any{"items": items}, adminHeader()).Code, name)
	}
	assert.Equal(t, 401, testSrv.GET(usagePath(f.companyID, f.solutionID)).Code)
	assert.Equal(t, 403, testSrv.GET(usagePath(f.companyID, f.solutionID), stranger).Code)
	assert.Equal(t, 403, testSrv.GET(usagePath(f.companyID, f.solutionID), wrong).Code)
	assert.Equal(t, 404, testSrv.GET(usagePath(f.companyID, f.solutionID)+"/nope", adminHeader()).Code)
	assert.Equal(t, 404, testSrv.GET(usagePath(f.companyID, f.solutionID)+"/max_employees", adminHeader()).Code, "tidak di-meter")
}

func TestCheck_Decisions(t *testing.T) {
	f := newSubFixture(t)
	seats := mustCreateBenefit(t, f.solutionID, "seats", "integer", "sum", map[string]any{"metering": "gauge"})
	gb := mustCreateBenefit(t, f.solutionID, "gb", "decimal", "sum", nil)
	label := mustCreateBenefit(t, f.solutionID, "label", "string", "override", nil)
	free := mustCreateBenefit(t, f.solutionID, "free", "integer", "sum", map[string]any{"metering": "gauge"})
	off := mustCreateBenefit(t, f.solutionID, "off", "boolean", "any_true", nil)
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{seats: 5, gb: 1.5, label: "a", free: -1, off: false})
	exec(t, `INSERT INTO company_usage (company_id, benefit_id, solution_id, period_start, used) VALUES ($1, $2, $3, '1970-01-01', 4), ($1, $4, $3, '1970-01-01', 900)`,
		f.companyID, seats, f.solutionID, free)
	cases := []struct {
		item    map[string]any
		reason  string
		wouldBe string
	}{
		{map[string]any{"benefit": "seats"}, "", "5"},
		{map[string]any{"benefit": "seats", "adding": 2}, "limit_exceeded", "6"},
		{map[string]any{"benefit": "seats", "adding": 0}, "", "4"},
		{map[string]any{"benefit": "seats", "adding": 1, "current": 5}, "limit_exceeded", "6"},
		{map[string]any{"benefit": "seats", "adding": "3", "current": "2"}, "", "5"},
		{map[string]any{"benefit": "seats", "adding": 0, "current": 9}, "limit_exceeded", "9"},
		{map[string]any{"benefit": "gb", "adding": "1.5"}, "", "1.5"},
		{map[string]any{"benefit": "gb", "adding": 1, "current": 0.6}, "limit_exceeded", "1.6"},
		{map[string]any{"benefit": "free", "adding": 1000}, "", "1900"},
		{map[string]any{"benefit": "label"}, "", ""},
		{map[string]any{"benefit": "off"}, "not_included", ""},
		{map[string]any{"benefit": "payroll_module"}, "not_included", ""},
		{map[string]any{"benefit": "max_employees", "adding": 0}, "not_included", "0"},
	}
	run := func(override string) {
		items := []map[string]any{}
		for _, c := range cases {
			items = append(items, c.item)
		}
		got := mustCheck(t, f, items...)
		assert.Equal(t, entMeta(t, f).Revision, got.Revision)
		require.Len(t, got.Results, len(cases))
		for i, c := range cases {
			want, r := c.reason, got.Results[i]
			if override != "" {
				want = override
			}
			assert.Equal(t, want == "", r.Allowed, "%v", c.item)
			if want == "" {
				assert.Nil(t, r.Reason, "%v", c.item)
			} else if assert.NotNil(t, r.Reason, "%v", c.item) {
				assert.Equal(t, want, *r.Reason, "%v", c.item)
			}
			if c.wouldBe == "" {
				assert.Nil(t, r.WouldBe)
			} else {
				assert.Equal(t, c.wouldBe, *r.WouldBe, "%v", c.item)
			}
		}
	}
	run("no_subscription")
	mustSubscribe(t, f.companyID, f.basicPlan)
	run("")
	setCompanyStatus(t, f.companyID, "suspended")
	run("read_only")
}

// check = entitlements untuk semua kombinasi jenis nilai, tingkat akses, dan override.
func TestCheck_AgreesWithEntitlements(t *testing.T) {
	f := newSubFixture(t)
	values := map[string]any{f.maxEmp: 10, f.payroll: true}
	codes := []string{"max_employees", "payroll_module"}
	for i, v := range []any{0, 3, -1} {
		code := "q" + strconv.Itoa(i)
		values[mustCreateBenefit(t, f.solutionID, code, "integer", "sum", map[string]any{"metering": "gauge"})] = v
		codes = append(codes, code)
	}
	values[mustCreateBenefit(t, f.solutionID, "flag", "boolean", "any_true", nil)] = false
	mustCreateBenefit(t, f.solutionID, "absent", "integer", "sum", map[string]any{"metering": "gauge"})
	codes = append(codes, "flag", "absent")
	mustReplacePlanBenefits(t, f.basicPlan, values)
	verify := func(name string) {
		m, by := getEntitlements(t, f.companyID, f.solutionID, adminHeader())
		for _, code := range codes {
			for _, current := range []int{0, 2, 3, 9, 10} {
				for _, adding := range []int{0, 1} {
					r := mustCheck(t, f, map[string]any{"benefit": code, "current": current, "adding": adding}).Results[0]
					e := by[code]
					want := m.AccessMode == "full" && e.Granted && string(e.Value) != "false"
					if n, err := strconv.Atoi(string(e.Value)); err == nil && n >= 0 && current+adding > n {
						want = false
					}
					assert.Equal(t, want, r.Allowed, "%s %s current=%d adding=%d", name, code, current, adding)
					assert.Equal(t, e.Unlimited, r.Unlimited)
				}
			}
		}
	}
	verify("tanpa langganan")
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	verify("full")
	mustOverride(t, f, "q1", -1, nil)
	mustOverride(t, f, "absent", 2, nil)
	mustOverride(t, f, "payroll_module", false, nil)
	verify("override")
	setCompanyStatus(t, f.companyID, "suspended")
	verify("suspended")
	setCompanyStatus(t, f.companyID, "active")
	mustPostSub(t, id, "cancel", nil)
	verify("batal")
}

// ── Baca usage ───────────────────────────────────────────────────────────────

func TestUsage_Read(t *testing.T) {
	f := newSubFixture(t)
	seats := mustCreateBenefit(t, f.solutionID, "seats", "integer", "sum", map[string]any{"metering": "gauge", "unit": "orang"})
	mustCreateBenefit(t, f.solutionID, "extra", "integer", "sum", map[string]any{"metering": "counter", "usage_reset": "monthly"})
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{seats: 5})
	exec(t, `INSERT INTO company_usage (company_id, benefit_id, solution_id, period_start, used) VALUES ($1, $2, $3, '1970-01-01', 7)`, f.companyID, seats, f.solutionID)
	type item struct {
		BenefitCode  string  `json:"benefit_code"`
		Granted      bool    `json:"granted"`
		Limit        *string `json:"limit"`
		Used         string  `json:"used"`
		Remaining    *string `json:"remaining"`
		LimitReached bool    `json:"limit_reached"`
		UsageSource  string  `json:"usage_source"`
		PeriodEnd    *string `json:"period_end"`
	}
	var list []item
	w := testSrv.GET(usagePath(f.companyID, f.solutionID), adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	testhelper.DecodeBody(t, w, &list)
	require.Len(t, list, 2, "hanya yang di-meter")
	assert.Equal(t, "7", list[1].Used, "pemakaian tampil walau tidak berlangganan")
	assert.Nil(t, list[1].Limit)
	assert.NotNil(t, list[0].PeriodEnd)

	mustSubscribe(t, f.companyID, f.basicPlan)
	var one item
	testhelper.DecodeBody(t, testSrv.GET(usagePath(f.companyID, f.solutionID)+"/seats", adminHeader()), &one)
	assert.Equal(t, "5", *one.Limit)
	assert.Equal(t, "0", *one.Remaining)
	assert.True(t, one.LimitReached)
	assert.Equal(t, "reported", one.UsageSource)
	// Override mengubah batas yang dipakai laporan dan event.
	mustOverride(t, f, "seats", 8, nil)
	testhelper.DecodeBody(t, testSrv.GET(usagePath(f.companyID, f.solutionID)+"/seats", adminHeader()), &one)
	assert.Equal(t, "8", *one.Limit)
	assert.False(t, one.LimitReached)
}

// Laporan paralel: limit_reached tepat satu kali, pada laporan yang melewati batas.
func TestUsage_LimitReached_ConcurrentOnce(t *testing.T) {
	for _, mode := range []string{"delta", "absolute"} {
		t.Run(mode, func(t *testing.T) {
			f := newSubFixture(t)
			metering := map[string]string{"delta": "counter", "absolute": "gauge"}[mode]
			b := mustCreateBenefit(t, f.solutionID, "n", "integer", "sum", map[string]any{"metering": metering})
			mustReplacePlanBenefits(t, f.basicPlan, map[string]any{b: 5})
			mustSubscribe(t, f.companyID, f.basicPlan)
			auth := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "usage:write"), ""))
			at := time.Now().Add(-time.Minute).UTC()
			var wg sync.WaitGroup
			for i := 0; i < 20; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					var code int
					if mode == "delta" {
						code = testSrv.POST(usagePath(f.companyID, f.solutionID), map[string]any{"benefit_code": "n", "quantity": 1, "idempotency_key": uuid.NewString()}, auth).Code
					} else {
						code = testSrv.PUT(usagePath(f.companyID, f.solutionID)+"/n", map[string]any{"quantity": 9, "idempotency_key": uuid.NewString(), "occurred_at": at}, auth).Code
					}
					assert.Contains(t, []int{200, 201}, code)
				}()
			}
			wg.Wait()
			assert.Equal(t, 1, countEvents(t, "usage.limit_reached", f.companyID))
		})
	}
}

// ── Sumber platform & kursi ──────────────────────────────────────────────────

func TestBenefit_UsageSource(t *testing.T) {
	solID := mustCreateSolution(t, testhelper.UniqueCode("us"))
	for name, b := range map[string]map[string]any{
		"tak dikenal": {"usage_source": "platform.x", "metering": "gauge"}, "bukan gauge": {"usage_source": "platform.members"},
		"counter": {"usage_source": "platform.members", "metering": "counter"},
		"desimal": {"usage_source": "platform.members", "metering": "gauge", "value_type": "decimal"},
	} {
		body := benefitBody("seats")
		for k, v := range b {
			body[k] = v
		}
		assert.Equal(t, 422, testSrv.POST(benefitsPath(solID), body, adminHeader()).Code, name)
	}
	src := map[string]any{"metering": "gauge", "usage_source": "platform.members"}
	mustSyncBenefits(t, solID, adminHeader(), benefitCatalog("1", benefitDef("seats", src)))
	w := testSrv.PUT(benefitSyncPath(solID), benefitCatalog("2", benefitDef("seats", map[string]any{"metering": "gauge"})), adminHeader())
	assert.Equal(t, 409, w.Code, "usage_source tidak dapat diubah")
	assert.Contains(t, testSrv.GET(benefitsPath(solID), adminHeader()).Body.String(), `"usage_source":"platform.members"`)
}

// seatFixture: company berlangganan plan dengan batas kursi, role global, dan mode gate solution.
func seatFixture(t *testing.T, limit any, gated bool) authzFixture {
	t.Helper()
	f := newAuthzFixture(t)
	seats := mustCreateBenefit(t, f.solutionID, "seats", "integer", "sum", map[string]any{"metering": "gauge", "usage_source": "platform.members"})
	branches := mustCreateBenefit(t, f.solutionID, "branches", "integer", "sum", map[string]any{"metering": "gauge", "usage_source": "platform.branches"})
	var plan string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT plan_id FROM subscriptions WHERE company_id = $1`, f.companyID).Scan(&plan))
	values := map[string]any{branches: 1}
	if limit != nil {
		values[seats] = limit
	}
	mustReplacePlanBenefits(t, plan, values)
	mustApply(t, plan, false)
	if gated {
		exec(t, `UPDATE solutions SET access_mode = 'subscription' WHERE id = $1`, f.solutionID)
	}
	return f
}

func seatsUsed(t *testing.T, f authzFixture, code string) string {
	t.Helper()
	w := testSrv.GET(usagePath(f.companyID, f.solutionID)+"/"+code, adminHeader())
	require.Equal(t, 200, w.Code, w.Body.String())
	var got struct {
		Used string `json:"used"`
	}
	testhelper.DecodeBody(t, w, &got)
	return got.Used
}

func (f authzFixture) give(userID string, h map[string]string) int {
	return testSrv.POST(assignPath(f.companyID, userID), map[string]any{"role_id": f.hrAdmin}, h).Code
}

func TestSeats_CountsHolders(t *testing.T) {
	f := seatFixture(t, 5, false)
	base := seatsUsed(t, f, "seats")
	assert.Equal(t, "0", base)
	require.Equal(t, 201, f.give(f.staffID, adminHeader()))
	assert.Equal(t, "1", seatsUsed(t, f, "seats"))
	exec(t, `INSERT INTO user_role_assignments (company_id, user_id, role_id, scope_values) VALUES ($1, $2, $3, jsonb_build_object('branch', $4::text))`, f.companyID, f.staffID, f.supervisor, f.b1)
	assert.Equal(t, "1", seatsUsed(t, f, "seats"), "dua role satu kursi")
	for _, c := range [][2]string{{"invited", "1"}, {"suspended", "1"}, {"inactive", "0"}, {"active", "1"}} {
		status, want := c[0], c[1]
		exec(t, `UPDATE company_members SET status = $3 WHERE company_id = $1 AND user_id = $2`, f.companyID, f.staffID, status)
		assert.Equal(t, want, seatsUsed(t, f, "seats"), status)
	}
	assert.Equal(t, "1", seatsUsed(t, f, "branches"))
	b2 := mustCreateBranch(t, f.ownerH, f.companyID, "B2")
	assert.Equal(t, "2", seatsUsed(t, f, "branches"), "cabang hanya dilaporkan, tidak dibatasi")
	require.Equal(t, 200, testSrv.DELETE("/api/v1/branches/"+b2, f.ownerH).Code)
	assert.Equal(t, "1", seatsUsed(t, f, "branches"))

	// Laporan solution ditolak, dan current dari pemanggil diabaikan.
	auth := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "usage:write"), ""))
	assert.Equal(t, 422, testSrv.PUT(usagePath(f.companyID, f.solutionID)+"/seats", map[string]any{"quantity": 1, "idempotency_key": uuid.NewString()}, auth).Code)
	got := mustCheck(t, subFixture{companyID: f.companyID, solutionID: f.solutionID}, map[string]any{"benefit": "seats", "current": 100})
	assert.Equal(t, "2", *got.Results[0].WouldBe)
	assert.True(t, got.Results[0].Allowed)
}

func TestSeats_OpenSolutionNotEnforced(t *testing.T) {
	f := seatFixture(t, 0, false)
	assert.Equal(t, 201, f.give(f.staffID, adminHeader()))
}

func TestSeats_EnforcedOnEveryPath(t *testing.T) {
	f := seatFixture(t, 1, true)
	second := mustAddMember(t, f.companyID)
	require.Equal(t, 201, f.give(f.staffID, f.ownerH))
	w := testSrv.POST(assignPath(f.companyID, second), map[string]any{"role_id": f.hrAdmin}, adminHeader())
	require.Equal(t, 409, w.Code)
	assertErrorKey(t, w, "DOMAIN_SEAT_LIMIT_REACHED")
	assert.Equal(t, "SEAT_LIMIT_REACHED", testhelper.DecodeError(t, testSrv.POST(assignPath(f.companyID, second), map[string]any{"role_id": f.hrAdmin}, f.svc)).ErrorCode,
		"token service membedakan batas kursi dari konflik lain")
	assert.Equal(t, 409, f.give(second, f.ownerH))
	assert.Equal(t, 409, f.give(second, f.svc))
	for _, h := range []map[string]string{adminHeader(), f.svc} {
		assert.Equal(t, 409, testSrv.PUT(assignPath(f.companyID, second)+"?solution_id="+f.solutionID, map[string]any{"assignments": []any{map[string]any{"role_id": f.hrAdmin}}}, h).Code)
		w = testSrv.POST("/api/v1/companies/"+f.companyID+"/role-assignments/bulk", map[string]any{"operation": "assign", "role_id": f.hrAdmin, "user_ids": []string{f.staffID, second}}, h)
		require.Equal(t, 200, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), "DOMAIN_SEAT_LIMIT_REACHED")
	}
	assert.Equal(t, "1", seatsUsed(t, f, "seats"))

	// Yang sudah menempati kursi bebas menambah, mengganti, dan mengubah role, walau batas sudah terlampaui.
	plan := mustGetSub(t, subOf(t, f.companyID)).PlanID
	require.Equal(t, 200, testSrv.PUT(planBenefitsPath(plan)+"/"+benefitID(t, f.solutionID, "seats"), map[string]any{"value": 0}, adminHeader()).Code)
	mustApply(t, plan, false)
	w = testSrv.POST(assignPath(f.companyID, f.staffID), map[string]any{"role_id": f.supervisor, "scope_values": map[string]string{"branch": f.b1}}, adminHeader())
	require.Equal(t, 201, w.Code, w.Body.String())
	var a struct {
		ID string `json:"id"`
	}
	testhelper.DecodeBody(t, w, &a)
	require.Equal(t, 200, testSrv.PUT(assignPath(f.companyID, f.staffID)+"?solution_id="+f.solutionID, map[string]any{"assignments": []any{map[string]any{"role_id": f.supervisor, "scope_values": map[string]string{"branch": f.b1}}}}, adminHeader()).Code)
	b2 := mustCreateBranch(t, f.ownerH, f.companyID, "B2")
	w = testSrv.PATCH("/api/v1/role-assignments/"+a.ID, map[string]any{"scope_values": map[string]string{"branch": b2}}, adminHeader())
	assert.Equal(t, 200, w.Code, "satu-satunya role, diganti scope-nya: %s", w.Body.String())
	// Kursi yang dilepas dapat dipakai lagi.
	require.Equal(t, 200, testSrv.PUT(planBenefitsPath(plan)+"/"+benefitID(t, f.solutionID, "seats"), map[string]any{"value": 1}, adminHeader()).Code)
	mustApply(t, plan, false)
	assert.Equal(t, 409, f.give(second, adminHeader()))
	require.Equal(t, 200, testSrv.PUT(assignPath(f.companyID, f.staffID)+"?solution_id="+f.solutionID, map[string]any{"assignments": []any{}}, adminHeader()).Code)
	assert.Equal(t, 201, f.give(second, adminHeader()))
}

func subOf(t *testing.T, companyID string) string {
	t.Helper()
	var id string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT id FROM subscriptions WHERE company_id = $1`, companyID).Scan(&id))
	return id
}

func benefitID(t *testing.T, solutionID, code string) string {
	t.Helper()
	var id string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT id FROM benefits WHERE solution_id = $1 AND code = $2`, solutionID, code).Scan(&id))
	return id
}

func TestSeats_LimitVariants(t *testing.T) {
	f := seatFixture(t, -1, true)
	assert.Equal(t, 201, f.give(f.staffID, adminHeader()), "tak terbatas")
	g := seatFixture(t, nil, true)
	assert.Equal(t, 409, g.give(g.staffID, adminHeader()), "benefit tidak diberikan plan = nol")
	mustOverride(t, subFixture{companyID: g.companyID, solutionID: g.solutionID}, "seats", 1, nil)
	assert.Equal(t, 201, g.give(g.staffID, adminHeader()), "override berlaku untuk kursi")
}

// Dua admin memberi role saat kursi tersisa satu: tepat satu berhasil.
func TestSeats_ConcurrentLastSeat(t *testing.T) {
	f := seatFixture(t, 1, true)
	users := []string{f.staffID}
	for i := 0; i < 5; i++ {
		users = append(users, mustAddMember(t, f.companyID))
	}
	roles := []string{f.hrAdmin, mustCreateRole(t, solutionRolesPath(f.solutionID), "other", adminHeader())}
	for round := 0; round < 5; round++ {
		exec(t, `DELETE FROM user_role_assignments WHERE company_id = $1 AND role_id = ANY($2::uuid[])`, f.companyID, roles)
		codes := make([]int, len(users))
		var wg sync.WaitGroup
		for i, u := range users {
			wg.Add(1)
			go func() {
				defer wg.Done()
				codes[i] = testSrv.POST(assignPath(f.companyID, u), map[string]any{"role_id": roles[i%2]}, adminHeader()).Code
			}()
		}
		wg.Wait()
		n := 0
		for _, c := range codes {
			assert.Contains(t, []int{201, 409}, c)
			if c == 201 {
				n++
			}
		}
		assert.Equal(t, 1, n, "%v", codes)
	}
}

// Role turunan company_admin dihitung, tetapi tidak pernah ditolak.
func TestSeats_CompanyAdminNeverRejected(t *testing.T) {
	f := seatFixture(t, 0, true)
	exec(t, `UPDATE roles SET grant_to_company_admin = TRUE, is_system = TRUE WHERE id = $1`, f.hrAdmin)
	defer exec(t, `UPDATE roles SET grant_to_company_admin = FALSE WHERE id = $1`, f.hrAdmin)
	var admin string
	require.NoError(t, testSrv.DB.QueryRowContext(context.Background(), `SELECT id FROM roles WHERE code = 'company_admin'`).Scan(&admin))
	w := testSrv.POST(assignPath(f.companyID, f.staffID), map[string]any{"role_id": admin}, f.ownerH)
	require.Equal(t, 201, w.Code, w.Body.String())
	assert.Equal(t, "1", seatsUsed(t, f, "seats"))
}

func TestEntitlement_RevisionCoversModeAndPlan(t *testing.T) {
	f := newSubFixture(t)
	id := mustSubscribe(t, f.companyID, f.basicPlan)
	before := entMeta(t, f).Revision
	setCompanyStatus(t, f.companyID, "suspended")
	assert.NotEqual(t, before, entMeta(t, f).Revision, "hanya tingkat akses yang berubah")
	setCompanyStatus(t, f.companyID, "active")

	before = entMeta(t, f).Revision
	twin := mustCreatePlan(t, f.solutionID, "twin", nil)
	mustReplacePlanBenefits(t, twin, map[string]any{f.maxEmp: 10})
	mustPostSub(t, id, "change-plan", map[string]any{"plan_id": twin})
	assert.NotEqual(t, before, entMeta(t, f).Revision, "plan berbeda dengan benefit yang sama")
}

func TestEntitlement_TrialDateOnlyWhileTrialing(t *testing.T) {
	f := newSubFixture(t)
	trial := startTrial(t, f, map[string]any{"convert_after_trial": true})
	assert.NotNil(t, entMeta(t, f).TrialEndsAt)
	endPeriod(t, trial.ID, hour)
	runDue(t)
	require.NotNil(t, mustGetSub(t, trial.ID).TrialEndsAt)
	assert.Nil(t, entMeta(t, f).TrialEndsAt)
}

func TestUsage_Absolute_ReadsLockedPrevious(t *testing.T) {
	f := newSubFixture(t)
	b := mustCreateBenefit(t, f.solutionID, "n", "integer", "sum", map[string]any{"metering": "gauge"})
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{b: 5})
	mustSubscribe(t, f.companyID, f.basicPlan)
	auth := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "usage:write"), ""))
	exec(t, `INSERT INTO company_usage (company_id, benefit_id, solution_id, period_start, used) VALUES ($1, $2, $3, '1970-01-01', 1)`, f.companyID, b, f.solutionID)
	tx, err := testSrv.DB.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = tx.Exec(`UPDATE company_usage SET used = 9 WHERE company_id = $1 AND benefit_id = $2`, f.companyID, b)
	require.NoError(t, err)
	done := make(chan int, 1)
	go func() {
		done <- testSrv.PUT(usagePath(f.companyID, f.solutionID)+"/n", map[string]any{"quantity": 9, "idempotency_key": uuid.NewString()}, auth).Code
	}()
	waitLock(t, `%company_usage%`)
	require.NoError(t, tx.Commit())
	assert.Equal(t, 200, <-done)
	assert.Equal(t, 0, countEvents(t, "usage.limit_reached", f.companyID), "batas sudah terlewati oleh laporan sebelumnya")
}

func TestUsage_LimitFollowsOverride(t *testing.T) {
	f := newSubFixture(t)
	b := mustCreateBenefit(t, f.solutionID, "n", "integer", "sum", map[string]any{"metering": "counter"})
	mustReplacePlanBenefits(t, f.basicPlan, map[string]any{b: 5})
	mustSubscribe(t, f.companyID, f.basicPlan)
	mustOverride(t, f, "n", 20, nil)
	auth := testhelper.BearerHeader(mustServiceToken(t, mustCreateClient(t, f.solutionID, "usage:write"), ""))
	report := func(q int) int {
		require.Equal(t, 201, testSrv.POST(usagePath(f.companyID, f.solutionID), map[string]any{"benefit_code": "n", "quantity": q, "idempotency_key": uuid.NewString()}, auth).Code)
		return countEvents(t, "usage.limit_reached", f.companyID)
	}
	assert.Equal(t, 0, report(6), "melewati batas plan, belum melewati override")
	assert.Equal(t, 1, report(14))
}
