package entity

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	domainerr "platform-service/internal/domain/errors"
	pricingvo "platform-service/internal/domain/pricing/valueobject"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/valueobject"
)

// PlanTerms adalah data plan yang dibekukan ke subscription saat pembelian, ganti plan, atau perpanjangan.
type PlanTerms struct {
	PlanID     string
	SolutionID string
	// CycleID, CycleCode & Months — siklus plan yang dipilih.
	CycleID   string
	CycleCode string
	Months    int
	Price     pricingvo.Price
	Currency  pricingvo.Currency
}

type Subscription struct {
	ID           string
	CompanyID    string
	SolutionID   string
	PlanID       string
	CycleID      string
	Status       valueobject.SubscriptionStatus
	BillingCycle string // kode siklus plan
	// Selama trial, periode = masa trial (CurrentPeriodEnd = TrialEndsAt).
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	// AnchorDay — tanggal jatuh periode, agar 31 Jan → 28 Feb kembali ke 31 Mar.
	AnchorDay int
	// TrialEndsAt tetap terisi setelah trial selesai.
	TrialEndsAt *time.Time
	// ConvertAfterTrial — plan sudah dipilih: trial berakhir menjadi active di plan ini. false = plan default.
	ConvertAfterTrial bool
	// AutoRenew false = kontrak bertanggal: lewat periode menjadi past_due.
	AutoRenew         bool
	PendingPlanID     *string
	PendingCycleID    *string
	CancelAtPeriodEnd bool
	// CanceledAt — saat berhenti (canceled atau expired).
	CanceledAt *time.Time
	// PausedAt — company sedang suspended; masa berjalan dihentikan.
	PausedAt        *time.Time
	CustomPrice     *pricingvo.Price
	Note            *string
	PriceAtPurchase pricingvo.Price
	Currency        pricingvo.Currency
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// NewSubscriptionParams — nil / kosong memakai default.
type NewSubscriptionParams struct {
	CompanyID string
	Plan      PlanTerms
	Status    string // active (default) / trialing
	// PeriodStart default sekarang; PeriodEnd default PeriodStart + siklus (tidak berlaku untuk trialing).
	PeriodStart, PeriodEnd *time.Time
	// TrialEndsAt default PeriodStart + TrialDays. Pada status active = trial yang sudah dipakai.
	TrialEndsAt       *time.Time
	TrialDays         int
	ConvertAfterTrial bool
	AutoRenew         *bool
	CustomPrice       *pricingvo.Price
	Note              *string
}

// NewSubscription membuat subscription baru.
func NewSubscription(p NewSubscriptionParams, now time.Time) (*Subscription, error) {
	st := valueobject.StatusActive
	if p.Status != "" {
		var err error
		if st, err = valueobject.NewSubscriptionStatus(p.Status); err != nil {
			return nil, err
		}
		if !st.IsUsable() {
			return nil, domainerr.New(constant.CodeSubscriptionStatusInvalid)
		}
	}
	now = now.UTC()
	start := now
	if p.PeriodStart != nil {
		start = p.PeriodStart.UTC()
	}
	s := &Subscription{
		ID: uuid.NewString(), CompanyID: p.CompanyID, Status: st, ConvertAfterTrial: p.ConvertAfterTrial,
		AutoRenew: p.AutoRenew == nil || *p.AutoRenew, CustomPrice: p.CustomPrice, Note: trimOptional(p.Note),
		CreatedAt: now, UpdatedAt: now,
	}
	s.setPlan(p.Plan)
	s.startPeriod(start, p.Plan.Months)
	s.TrialEndsAt = utc(p.TrialEndsAt)
	if st == valueobject.StatusTrialing {
		if p.PeriodEnd != nil {
			return nil, domainerr.New(constant.CodeSubscriptionPeriodInvalid)
		}
		if s.TrialEndsAt == nil {
			if p.TrialDays < 1 {
				return nil, domainerr.New(constant.CodeSubscriptionTrialUnavailable)
			}
			end := start.AddDate(0, 0, p.TrialDays)
			s.TrialEndsAt = &end
		}
		s.setPeriodEnd(*s.TrialEndsAt)
	} else if p.PeriodEnd != nil {
		s.setPeriodEnd(p.PeriodEnd.UTC())
	}
	if !s.CurrentPeriodEnd.After(*s.CurrentPeriodStart) {
		return nil, domainerr.New(constant.CodeSubscriptionPeriodInvalid)
	}
	return s, nil
}

// EnsurePlanChangeable — subscription live dan target milik solution yang sama. Memilih plan yang sama
// hanya bermakna saat trial (menetapkan pilihan).
func (s *Subscription) EnsurePlanChangeable(plan PlanTerms) error {
	if !s.Status.IsLive() {
		return domainerr.New(constant.CodeSubscriptionNotLive)
	}
	if plan.SolutionID != s.SolutionID {
		return domainerr.New(constant.CodeSubscriptionPlanUnavailable)
	}
	accepting := s.IsTrialing() && !s.ConvertAfterTrial
	if plan.PlanID == s.PlanID && plan.CycleID == s.CycleID && !accepting {
		return domainerr.New(constant.CodeSubscriptionSamePlan)
	}
	return nil
}

// ChangePlan mengganti plan dan/atau siklus sekarang. Saat trial, tanggal akhirnya dipertahankan; selain
// itu periode baru dimulai sekarang. Perubahan dan pembatalan terjadwal gugur; harga khusus milik plan
// lama dilepas.
func (s *Subscription) ChangePlan(plan PlanTerms, now time.Time) error {
	if err := s.EnsurePlanChangeable(plan); err != nil {
		return err
	}
	now = now.UTC()
	s.clearSchedule()
	s.CustomPrice = nil
	s.setPlan(plan)
	if s.IsTrialing() {
		s.ConvertAfterTrial = true
	} else {
		s.Status = valueobject.StatusActive
		s.startPeriod(now, plan.Months)
		s.restartPause(now)
	}
	s.UpdatedAt = now
	return nil
}

// SchedulePlan menjadwalkan plan untuk akhir periode. Tidak berlaku saat trial (pilihan langsung berlaku)
// atau setelah periode berakhir.
func (s *Subscription) SchedulePlan(plan PlanTerms, now time.Time) error {
	if err := s.EnsurePlanChangeable(plan); err != nil {
		return err
	}
	if s.Status != valueobject.StatusActive {
		return domainerr.New(constant.CodeSubscriptionScheduleInvalid)
	}
	s.clearSchedule()
	s.PendingPlanID, s.PendingCycleID = &plan.PlanID, &plan.CycleID
	s.UpdatedAt = now.UTC()
	return nil
}

// CancelScheduledChange membatalkan perubahan plan terjadwal.
func (s *Subscription) CancelScheduledChange(now time.Time) error {
	if !s.Status.IsLive() {
		return domainerr.New(constant.CodeSubscriptionNotLive)
	}
	if s.PendingPlanID == nil {
		return domainerr.New(constant.CodeSubscriptionNoScheduledChange)
	}
	s.PendingPlanID, s.PendingCycleID = nil, nil
	s.UpdatedAt = now.UTC()
	return nil
}

// Cancel menghentikan subscription sekarang. Snapshot tetap disimpan sebagai histori.
func (s *Subscription) Cancel(now time.Time) error {
	if !s.Status.IsLive() {
		return domainerr.New(constant.CodeSubscriptionNotLive)
	}
	s.end(valueobject.StatusCanceled, now.UTC())
	s.UpdatedAt = now.UTC()
	return nil
}

// CancelAtEnd menghentikan subscription di akhir periode (atau akhir trial) yang sedang berjalan.
func (s *Subscription) CancelAtEnd(now time.Time) error {
	if !s.Status.IsLive() {
		return domainerr.New(constant.CodeSubscriptionNotLive)
	}
	if s.Status == valueobject.StatusPastDue || s.CancelAtPeriodEnd {
		return domainerr.New(constant.CodeSubscriptionScheduleInvalid)
	}
	s.clearSchedule()
	s.CancelAtPeriodEnd = true
	s.UpdatedAt = now.UTC()
	return nil
}

// Reactivate mencabut pembatalan terjadwal, atau melanjutkan subscription past_due: periodenya disambung
// tanpa celah sampai melewati sekarang. Mengembalikan true bila periode berubah (months = siklus saat ini).
func (s *Subscription) Reactivate(months int, now time.Time) (renewed bool, err error) {
	if !s.Status.IsLive() {
		return false, domainerr.New(constant.CodeSubscriptionNotLive)
	}
	now = now.UTC()
	switch {
	case s.CancelAtPeriodEnd:
		s.CancelAtPeriodEnd = false
	case s.Status == valueobject.StatusPastDue:
		s.Status = valueobject.StatusActive
		for s.CurrentPeriodEnd == nil || !now.Before(*s.CurrentPeriodEnd) {
			s.nextPeriod(months)
		}
		s.restartPause(now)
		renewed = true
	default:
		return false, domainerr.New(constant.CodeSubscriptionNotReactivatable)
	}
	s.UpdatedAt = now
	return renewed, nil
}

// EditParams — nil = tidak diubah. Note "" mengosongkan; ClearCustomPrice melepas harga khusus.
type EditParams struct {
	AutoRenew        *bool
	PeriodEnd        *time.Time
	TrialEndsAt      *time.Time
	CustomPrice      *pricingvo.Price
	ClearCustomPrice bool
	// PlanPrice — harga siklus, dipakai saat harga khusus dilepas.
	PlanPrice pricingvo.Price
	Note      *string
}

// Edit mengubah ketentuan subscription live. Saat trial hanya TrialEndsAt yang menentukan akhir periode.
// Akhir periode di masa depan mengaktifkan lagi subscription past_due.
func (s *Subscription) Edit(e EditParams, now time.Time) error {
	if !s.Status.IsLive() {
		return domainerr.New(constant.CodeSubscriptionNotLive)
	}
	now = now.UTC()
	if (e.TrialEndsAt != nil && !s.IsTrialing()) || (e.PeriodEnd != nil && s.IsTrialing()) {
		return domainerr.New(constant.CodeSubscriptionPeriodInvalid)
	}
	if end := utc(firstTime(e.TrialEndsAt, e.PeriodEnd)); end != nil {
		if !end.After(now) || (s.CurrentPeriodStart != nil && !end.After(*s.CurrentPeriodStart)) {
			return domainerr.New(constant.CodeSubscriptionPeriodInvalid)
		}
		s.setPeriodEnd(*end)
		if s.IsTrialing() {
			s.TrialEndsAt = end
		} else {
			s.Status = valueobject.StatusActive
		}
		s.restartPause(now)
	}
	if e.AutoRenew != nil {
		s.AutoRenew = *e.AutoRenew
	}
	if e.ClearCustomPrice {
		s.CustomPrice, s.PriceAtPurchase = nil, e.PlanPrice
	}
	if e.CustomPrice != nil {
		s.CustomPrice, s.PriceAtPurchase = e.CustomPrice, *e.CustomPrice
	}
	if e.Note != nil {
		s.Note = trimOptional(e.Note)
	}
	s.UpdatedAt = now
	return nil
}

// Pause menghentikan masa berjalan (company suspended).
func (s *Subscription) Pause(now time.Time) {
	if s.PausedAt == nil && s.Status.IsLive() {
		now = now.UTC()
		s.PausedAt, s.UpdatedAt = &now, now
	}
}

// Resume melanjutkan masa berjalan: akhir periode yang belum lewat saat dijeda digeser selama jeda.
func (s *Subscription) Resume(now time.Time) {
	if s.PausedAt == nil {
		return
	}
	now = now.UTC()
	paused := *s.PausedAt
	s.PausedAt, s.UpdatedAt = nil, now
	if s.CurrentPeriodEnd == nil || !s.CurrentPeriodEnd.After(paused) || !now.After(paused) {
		return
	}
	s.setPeriodEnd(s.CurrentPeriodEnd.Add(now.Sub(paused)))
	if s.IsTrialing() {
		end := *s.CurrentPeriodEnd
		s.TrialEndsAt = &end
	}
}

// Due — periode berakhir dan subscription tidak dijeda.
func (s *Subscription) Due(now time.Time) bool {
	return s.Status.IsLive() && s.PausedAt == nil && s.CurrentPeriodEnd != nil && !now.Before(*s.CurrentPeriodEnd)
}

// Renew memulai periode berikutnya dari akhir periode lama dengan plan. Plan yang berbeda melepas harga
// khusus. Trial yang berakhir menjadi active.
func (s *Subscription) Renew(plan PlanTerms) {
	if plan.PlanID != s.PlanID {
		s.CustomPrice = nil
	}
	cycleChanged := plan.CycleID != s.CycleID || s.IsTrialing()
	s.setPlan(plan)
	s.Status = valueobject.StatusActive
	s.PendingPlanID, s.PendingCycleID = nil, nil
	if cycleChanged {
		s.startPeriod(*s.CurrentPeriodEnd, plan.Months)
		return
	}
	s.nextPeriod(plan.Months)
}

// MarkPastDue — kontrak bertanggal lewat periode.
func (s *Subscription) MarkPastDue() {
	s.Status = valueobject.StatusPastDue
	s.clearSchedule()
}

// Expire mengakhiri subscription pada at tanpa pembatalan.
func (s *Subscription) Expire(at time.Time) { s.end(valueobject.StatusExpired, at) }

// EndAsCanceled mengakhiri subscription yang pembatalannya dijadwalkan.
func (s *Subscription) EndAsCanceled(at time.Time) { s.end(valueobject.StatusCanceled, at) }

func (s *Subscription) IsTrialing() bool { return s.Status == valueobject.StatusTrialing }

func (s *Subscription) end(status valueobject.SubscriptionStatus, at time.Time) {
	s.Status = status
	s.clearSchedule()
	s.PausedAt = nil
	s.CanceledAt = &at
}

func (s *Subscription) clearSchedule() {
	s.PendingPlanID, s.PendingCycleID, s.CancelAtPeriodEnd = nil, nil, false
}

// restartPause — periode yang ditetapkan saat dijeda hanya digeser untuk jeda sejak sekarang.
func (s *Subscription) restartPause(now time.Time) {
	if s.PausedAt != nil {
		s.PausedAt = &now
	}
}

func (s *Subscription) setPlan(plan PlanTerms) {
	s.PlanID, s.SolutionID, s.CycleID, s.BillingCycle = plan.PlanID, plan.SolutionID, plan.CycleID, plan.CycleCode
	s.Currency = plan.Currency
	s.PriceAtPurchase = plan.Price
	if s.CustomPrice != nil {
		s.PriceAtPurchase = *s.CustomPrice
	}
}

func (s *Subscription) startPeriod(start time.Time, months int) {
	s.AnchorDay = start.Day()
	end := addMonths(start, months, s.AnchorDay)
	s.CurrentPeriodStart, s.CurrentPeriodEnd = &start, &end
}

// nextPeriod menyambung dari akhir periode lama tanpa celah.
func (s *Subscription) nextPeriod(months int) {
	start := s.UpdatedAt
	if s.CurrentPeriodEnd != nil {
		start = *s.CurrentPeriodEnd
	}
	end := addMonths(start, months, s.AnchorDay)
	s.CurrentPeriodStart, s.CurrentPeriodEnd = &start, &end
}

// setPeriodEnd menetapkan akhir periode langsung; tanggalnya menjadi jangkar periode berikutnya.
func (s *Subscription) setPeriodEnd(end time.Time) {
	end = end.UTC()
	if s.CurrentPeriodEnd != nil && s.CurrentPeriodEnd.Equal(end) {
		return
	}
	s.CurrentPeriodEnd = &end
	s.AnchorDay = end.Day()
}

// addMonths menambah bulan; tanggalnya anchor, dijepit ke akhir bulan tujuan (31 Jan + 1 bulan = 28/29
// Feb). time.AddDate melimpah ke bulan berikutnya (31 Jan + 1 bulan = 3 Mar).
func addMonths(t time.Time, months, anchor int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(months), 1, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
	day := min(anchor, first.AddDate(0, 1, -1).Day())
	return time.Date(first.Year(), first.Month(), day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func firstTime(ts ...*time.Time) *time.Time {
	for _, t := range ts {
		if t != nil {
			return t
		}
	}
	return nil
}

func trimOptional(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}

// ── Subscription add-on ──────────────────────────────────────────────────────

type SubscriptionAddonStatus string

const (
	AddonStatusActive   SubscriptionAddonStatus = "active"
	AddonStatusCanceled SubscriptionAddonStatus = "canceled"
)

// AddonTerms adalah data add-on yang dibekukan saat dipasang.
type AddonTerms struct {
	AddonID    string
	SolutionID string
	Price      pricingvo.Price
	Currency   pricingvo.Currency
}

type SubscriptionAddon struct {
	ID                  string
	SubscriptionID      string
	AddonID             string
	SolutionID          string
	Quantity            int
	UnitPriceAtPurchase pricingvo.Price
	Currency            pricingvo.Currency
	Status              SubscriptionAddonStatus
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// AttachAddon memasang add-on ke subscription live.
func (s *Subscription) AttachAddon(addon AddonTerms, quantity int, now time.Time) (*SubscriptionAddon, error) {
	if !s.Status.IsLive() {
		return nil, domainerr.New(constant.CodeSubscriptionNotLive)
	}
	if addon.SolutionID != s.SolutionID {
		return nil, domainerr.New(constant.CodeSubscriptionAddonUnavailable)
	}
	if quantity < 1 {
		return nil, domainerr.New(constant.CodeSubscriptionAddonQuantity)
	}
	now = now.UTC()
	return &SubscriptionAddon{
		ID:                  uuid.NewString(),
		SubscriptionID:      s.ID,
		AddonID:             addon.AddonID,
		SolutionID:          s.SolutionID,
		Quantity:            quantity,
		UnitPriceAtPurchase: addon.Price,
		Currency:            addon.Currency,
		Status:              AddonStatusActive,
		CreatedAt:           now,
		UpdatedAt:           now,
	}, nil
}

// Reactivate memasang ulang add-on yang pernah dibatalkan dengan harga & quantity baru.
func (a *SubscriptionAddon) Reactivate(addon AddonTerms, quantity int, now time.Time) error {
	if a.Status == AddonStatusActive {
		return domainerr.New(constant.CodeSubscriptionAddonAlreadyActive)
	}
	if quantity < 1 {
		return domainerr.New(constant.CodeSubscriptionAddonQuantity)
	}
	a.Quantity = quantity
	a.UnitPriceAtPurchase = addon.Price
	a.Currency = addon.Currency
	a.Status = AddonStatusActive
	a.UpdatedAt = now.UTC()
	return nil
}

// SetQuantity mengubah jumlah add-on aktif; harga satuan saat pembelian tetap.
func (a *SubscriptionAddon) SetQuantity(quantity int, now time.Time) error {
	if a.Status != AddonStatusActive {
		return domainerr.New(constant.CodeSubscriptionAddonNotFound)
	}
	if quantity < 1 {
		return domainerr.New(constant.CodeSubscriptionAddonQuantity)
	}
	a.Quantity, a.UpdatedAt = quantity, now.UTC()
	return nil
}

// Remove melepas add-on aktif.
func (a *SubscriptionAddon) Remove(now time.Time) error {
	if a.Status != AddonStatusActive {
		return domainerr.New(constant.CodeSubscriptionAddonNotFound)
	}
	a.Status, a.UpdatedAt = AddonStatusCanceled, now.UTC()
	return nil
}

// ── Snapshot ─────────────────────────────────────────────────────────────────

// BenefitSnapshot adalah nilai benefit yang dibekukan untuk subscription.
// SubscriptionAddonID nil = berasal dari plan.
type BenefitSnapshot struct {
	ID                  string
	SubscriptionID      string
	SubscriptionAddonID *string
	BenefitID           string
	Value               json.RawMessage
	CreatedAt           time.Time
}
