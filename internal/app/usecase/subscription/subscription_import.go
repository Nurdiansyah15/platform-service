package subscription

import (
	"context"
	"time"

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
