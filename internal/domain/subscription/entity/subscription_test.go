package entity_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	pricingvo "platform-service/internal/domain/pricing/valueobject"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
	"platform-service/internal/domain/subscription/valueobject"
	"platform-service/internal/testhelper"
)

func terms(t *testing.T, planID, cycle, price string) entity.PlanTerms {
	t.Helper()
	p, err := pricingvo.NewPrice(price)
	require.NoError(t, err)
	c, err := pricingvo.NewCurrency("")
	require.NoError(t, err)
	months := map[string]int{"monthly": 1, "quarterly": 3, "yearly": 12}[cycle]
	return entity.PlanTerms{PlanID: planID, SolutionID: "sol", CycleID: cycle, CycleCode: cycle, Months: months, Price: p, Currency: c}
}

func newSub(plan entity.PlanTerms, status string, start time.Time) (*entity.Subscription, error) {
	return entity.NewSubscription(entity.NewSubscriptionParams{CompanyID: "c1", Plan: plan, Status: status, PeriodStart: &start, TrialDays: 14}, start)
}

var jan31 = time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)

func TestNewSubscription_Period(t *testing.T) {
	s, err := newSub(terms(t, "basic", "monthly", "100000"), "", jan31)
	require.NoError(t, err)
	assert.Equal(t, valueobject.StatusActive, s.Status)
	assert.Equal(t, "100000.00", s.PriceAtPurchase.String())
	assert.Equal(t, time.Date(2026, 2, 28, 10, 0, 0, 0, time.UTC), *s.CurrentPeriodEnd, "31 Jan + 1 bulan dijepit ke 28 Feb")

	y, err := newSub(terms(t, "basic", "yearly", "1"), "trialing", jan31)
	require.NoError(t, err)
	assert.Equal(t, valueobject.StatusTrialing, y.Status)
	assert.Equal(t, time.Date(2026, 2, 14, 10, 0, 0, 0, time.UTC), *y.CurrentPeriodEnd, "periode trial = trial_days")
	assert.Equal(t, *y.CurrentPeriodEnd, *y.TrialEndsAt)

	leap := time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC)
	ly, err := newSub(terms(t, "basic", "yearly", "1"), "", leap)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2029, 2, 28, 0, 0, 0, 0, time.UTC), *ly.CurrentPeriodEnd, "29 Feb + 1 tahun dijepit ke 28 Feb")

	q, err := newSub(terms(t, "basic", "quarterly", "1"), "", jan31)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 4, 30, 10, 0, 0, 0, time.UTC), *q.CurrentPeriodEnd)

	mid := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	m, err := newSub(terms(t, "basic", "monthly", "1"), "", mid)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC), *m.CurrentPeriodEnd)

	_, err = newSub(terms(t, "basic", "monthly", "1"), "canceled", jan31)
	testhelper.AssertDomainError(t, err, constant.CodeSubscriptionStatusInvalid)
}

func TestSubscription_ChangePlanAndCancel(t *testing.T) {
	s, err := newSub(terms(t, "basic", "monthly", "100000"), "", jan31)
	require.NoError(t, err)

	testhelper.AssertDomainError(t, s.ChangePlan(terms(t, "basic", "monthly", "1"), jan31), constant.CodeSubscriptionSamePlan)

	later := jan31.Add(48 * time.Hour)
	require.NoError(t, s.ChangePlan(terms(t, "pro", "yearly", "1000000"), later))
	assert.Equal(t, "pro", s.PlanID)
	assert.Equal(t, "1000000.00", s.PriceAtPurchase.String())
	assert.Equal(t, later, *s.CurrentPeriodStart)

	require.NoError(t, s.Cancel(later))
	assert.Equal(t, valueobject.StatusCanceled, s.Status)
	testhelper.AssertDomainError(t, s.Cancel(later), constant.CodeSubscriptionNotLive)
	testhelper.AssertDomainError(t, s.ChangePlan(terms(t, "basic", "monthly", "1"), later), constant.CodeSubscriptionNotLive)
}

func TestSubscription_AttachAddon(t *testing.T) {
	s, err := newSub(terms(t, "basic", "monthly", "1"), "", jan31)
	require.NoError(t, err)
	price, _ := pricingvo.NewPrice("25000")
	cur, _ := pricingvo.NewCurrency("")
	addon := entity.AddonTerms{AddonID: "payroll", SolutionID: "sol", Price: price, Currency: cur}

	_, err = s.AttachAddon(addon, 0, jan31)
	testhelper.AssertDomainError(t, err, constant.CodeSubscriptionAddonQuantity)
	_, err = s.AttachAddon(entity.AddonTerms{AddonID: "x", SolutionID: "other"}, 1, jan31)
	testhelper.AssertDomainError(t, err, constant.CodeSubscriptionAddonUnavailable)

	a, err := s.AttachAddon(addon, 2, jan31)
	require.NoError(t, err)
	assert.Equal(t, 2, a.Quantity)
	assert.Equal(t, "25000.00", a.UnitPriceAtPurchase.String())

	testhelper.AssertDomainError(t, a.Reactivate(addon, 1, jan31), constant.CodeSubscriptionAddonAlreadyActive)
	a.Status = entity.AddonStatusCanceled
	require.NoError(t, a.Reactivate(addon, 3, jan31))
	assert.Equal(t, entity.AddonStatusActive, a.Status)
	assert.Equal(t, 3, a.Quantity)

	require.NoError(t, s.Cancel(jan31))
	_, err = s.AttachAddon(addon, 1, jan31)
	testhelper.AssertDomainError(t, err, constant.CodeSubscriptionNotLive)
}

func TestRenew_AnchorKeepsEndOfMonth(t *testing.T) {
	plan := terms(t, "basic", "monthly", "1")
	s, err := newSub(plan, "", jan31)
	require.NoError(t, err)
	for _, want := range []string{"2026-03-31", "2026-04-30", "2026-05-31"} {
		prev := *s.CurrentPeriodEnd
		s.Renew(plan)
		assert.Equal(t, prev, *s.CurrentPeriodStart, "menyambung tanpa celah")
		assert.Equal(t, want, s.CurrentPeriodEnd.Format("2006-01-02"))
	}
	// Siklus baru: jangkar mengikuti awal periode barunya.
	s.Renew(terms(t, "basic", "quarterly", "1"))
	assert.Equal(t, "2026-08-31", s.CurrentPeriodEnd.Format("2006-01-02"))
}

func TestImport_PeriodEnd(t *testing.T) {
	plan := terms(t, "basic", "monthly", "1")
	mk := func(end time.Time) (*entity.Subscription, error) {
		return entity.NewSubscription(entity.NewSubscriptionParams{Plan: plan, PeriodStart: &jan31, PeriodEnd: &end}, jan31)
	}
	s, err := mk(time.Date(2026, 2, 28, 10, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, 31, s.AnchorDay, "akhir yang sama dengan hitungan siklus tidak menggeser jangkar")
	s, err = mk(time.Date(2026, 2, 10, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, 10, s.AnchorDay)
	_, err = mk(jan31)
	testhelper.AssertDomainError(t, err, constant.CodeSubscriptionPeriodInvalid)
	end := jan31.AddDate(0, 1, 0)
	_, err = entity.NewSubscription(entity.NewSubscriptionParams{Plan: plan, Status: "trialing", TrialDays: 7, PeriodEnd: &end}, jan31)
	testhelper.AssertDomainError(t, err, constant.CodeSubscriptionPeriodInvalid)
	_, err = entity.NewSubscription(entity.NewSubscriptionParams{Plan: plan, Status: "trialing"}, jan31)
	testhelper.AssertDomainError(t, err, constant.CodeSubscriptionTrialUnavailable)
}

func TestPauseResume(t *testing.T) {
	const day = 24 * time.Hour
	plan := terms(t, "basic", "monthly", "1")
	s, _ := newSub(plan, "", jan31)
	end := *s.CurrentPeriodEnd
	s.Pause(jan31.Add(10 * day))
	s.Pause(jan31.Add(12 * day))
	assert.False(t, s.Due(end.Add(day)), "yang dijeda tidak jatuh tempo")
	s.Resume(jan31.Add(15 * day))
	assert.Equal(t, end.Add(5*day), *s.CurrentPeriodEnd, "digeser selama jeda pertama")
	assert.Equal(t, jan31, *s.CurrentPeriodStart)
	s.Resume(jan31.Add(20 * day))
	assert.Equal(t, end.Add(5*day), *s.CurrentPeriodEnd)

	// Periode yang sudah lewat saat dijeda tidak digeser.
	p, _ := newSub(plan, "", jan31)
	p.Status = valueobject.StatusPastDue
	p.Pause(end)
	p.Resume(end.Add(5 * day))
	assert.Equal(t, end, *p.CurrentPeriodEnd)

	// Trial ikut bergeser.
	tr, _ := newSub(plan, "trialing", jan31)
	te := *tr.TrialEndsAt
	tr.Pause(jan31.Add(day))
	tr.Resume(jan31.Add(3 * day))
	assert.Equal(t, te.Add(2*day), *tr.TrialEndsAt)
	assert.Equal(t, *tr.TrialEndsAt, *tr.CurrentPeriodEnd)

	// Plan diganti saat dijeda: hanya jeda sejak penggantian yang digeser.
	c, _ := newSub(plan, "", jan31)
	c.Pause(jan31.Add(day))
	require.NoError(t, c.ChangePlan(terms(t, "pro", "monthly", "1"), jan31.Add(5*day)))
	newEnd := *c.CurrentPeriodEnd
	c.Resume(jan31.Add(7 * day))
	assert.Equal(t, newEnd.Add(2*day), *c.CurrentPeriodEnd)
}

func TestReactivateAndEdit(t *testing.T) {
	plan := terms(t, "basic", "monthly", "100")
	s, _ := newSub(plan, "", jan31)
	_, err := s.Reactivate(1, jan31)
	testhelper.AssertDomainError(t, err, constant.CodeSubscriptionNotReactivatable)

	s.MarkPastDue()
	renewed, err := s.Reactivate(1, time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.True(t, renewed)
	assert.Equal(t, valueobject.StatusActive, s.Status)
	assert.Equal(t, "2026-03-31", s.CurrentPeriodStart.Format("2006-01-02"))
	assert.Equal(t, "2026-04-30", s.CurrentPeriodEnd.Format("2006-01-02"))

	custom, _ := pricingvo.NewPrice("75")
	require.NoError(t, s.Edit(entity.EditParams{CustomPrice: &custom}, jan31))
	s.Renew(plan)
	assert.Equal(t, "75.00", s.PriceAtPurchase.String(), "harga khusus bertahan saat perpanjangan")
	require.NoError(t, s.Edit(entity.EditParams{ClearCustomPrice: true, PlanPrice: plan.Price}, jan31))
	assert.Equal(t, "100.00", s.PriceAtPurchase.String())
	require.NoError(t, s.Edit(entity.EditParams{CustomPrice: &custom}, jan31))
	s.Renew(terms(t, "pro", "monthly", "200"))
	assert.Equal(t, "200.00", s.PriceAtPurchase.String(), "harga khusus milik plan lama")
	assert.Nil(t, s.CustomPrice)

	require.NoError(t, s.Edit(entity.EditParams{CustomPrice: &custom}, jan31))
	require.NoError(t, s.ChangePlan(terms(t, "basic", "monthly", "100"), jan31))
	assert.Equal(t, "100.00", s.PriceAtPurchase.String())
	assert.Nil(t, s.CustomPrice, "ganti plan sekarang juga melepas harga khusus")

	// Setelah awal periode, tetapi sudah lewat dari sekarang.
	justPassed := s.CurrentPeriodStart.Add(time.Hour)
	testhelper.AssertDomainError(t, s.Edit(entity.EditParams{PeriodEnd: &justPassed}, justPassed.Add(time.Hour)), constant.CodeSubscriptionPeriodInvalid)
	past := jan31.Add(-time.Hour)
	testhelper.AssertDomainError(t, s.Edit(entity.EditParams{PeriodEnd: &past}, jan31), constant.CodeSubscriptionPeriodInvalid)
	future := jan31.AddDate(1, 0, 0)
	testhelper.AssertDomainError(t, s.Edit(entity.EditParams{TrialEndsAt: &future}, jan31), constant.CodeSubscriptionPeriodInvalid)
	s.MarkPastDue()
	require.NoError(t, s.Edit(entity.EditParams{PeriodEnd: &future}, jan31))
	assert.Equal(t, valueobject.StatusActive, s.Status)

	tr, _ := newSub(plan, "trialing", jan31)
	testhelper.AssertDomainError(t, tr.Edit(entity.EditParams{PeriodEnd: &future}, jan31), constant.CodeSubscriptionPeriodInvalid)
	require.NoError(t, tr.Edit(entity.EditParams{TrialEndsAt: &future}, jan31))
	assert.Equal(t, future, *tr.CurrentPeriodEnd)
}
