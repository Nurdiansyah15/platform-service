package subscription

import (
	"context"
	"time"

	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
)

// ImportSubscriptionParams — langganan dari bundle impor; periode dibawa dari sistem asal.
type ImportSubscriptionParams struct {
	CompanyID   string
	PlanID      string
	Cycle       string
	Status      string
	PeriodStart time.Time
	PeriodEnd   *time.Time
	TrialEndsAt *time.Time
	// FillBranches — aktifkan cabang tertua sampai batas (bundle tanpa active_branches).
	FillBranches bool
}

// CreateForImport membuat langganan company hasil impor solution (usecase solutionimport) lewat
// lockForCreate lalu create, di dalam transaksi impor. Plan harus aktif (ditahan FOR SHARE) dan siklus
// aktif; company sudah punya langganan live → CodeSubscriptionAlreadyLive.
func (uc *SubscriptionUseCase) CreateForImport(ctx context.Context, p ImportSubscriptionParams, now time.Time) (*entity.Subscription, error) {
	if err := uc.lockForCreate(ctx, p.CompanyID); err != nil {
		return nil, err
	}
	plan, terms, err := uc.planTerms(ctx, p.PlanID, p.Cycle)
	if err != nil {
		return nil, err
	}
	start := p.PeriodStart
	return uc.createWith(ctx, entity.NewSubscriptionParams{
		CompanyID: p.CompanyID, Plan: terms, Status: p.Status, PeriodStart: &start, PeriodEnd: p.PeriodEnd,
		TrialEndsAt: p.TrialEndsAt, TrialDays: plan.TrialDays,
	}, now, p.FillBranches)
}

// CancelForImport membatalkan seketika langganan live company untuk solution, dipakai revert impor
// merge yang membuat langganan itu. Urutan kunci sama dengan Cancel (company sudah dikunci pemanggil →
// subscription). Tidak ada langganan live = false.
func (uc *SubscriptionUseCase) CancelForImport(ctx context.Context, companyID, solutionID string, now time.Time) (bool, error) {
	live, err := uc.deps.Subscriptions.FindLive(ctx, companyID, solutionID)
	switch {
	case isDomainCode(err, constant.CodeSubscriptionNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	s, err := uc.deps.Subscriptions.FindByIDForUpdate(ctx, live.ID)
	if err != nil {
		return false, err
	}
	previousStatus := s.Status
	if err := s.Cancel(now); err != nil {
		return false, err
	}
	if err := uc.deps.Subscriptions.Save(ctx, s); err != nil {
		return false, err
	}
	return true, uc.deps.Outbox.Append(ctx, changeEvents(s, s.PlanID, previousStatus, false, "subscription_canceled", now)...)
}
