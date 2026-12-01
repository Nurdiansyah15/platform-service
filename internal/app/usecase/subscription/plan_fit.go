package subscription

import (
	"context"
	"math/big"
	"time"

	"platform-service/internal/app/apperror"
	"platform-service/internal/app/dto"
	benefitvo "platform-service/internal/domain/benefit/valueobject"
	ententity "platform-service/internal/domain/entitlement/entity"
	entservice "platform-service/internal/domain/entitlement/service"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
)

// reduction adalah hak yang berkurang bila subscription pindah ke plan lain (termasuk add-on).
type reduction struct{ before, after ententity.Entitlement }

func (uc *SubscriptionUseCase) planReductions(ctx context.Context, s *entity.Subscription, planID string, now time.Time) ([]reduction, error) {
	target := *s
	target.PlanID = planID
	benefits, err := uc.deps.Benefits.ListBySolution(ctx, s.SolutionID)
	if err != nil {
		return nil, err
	}
	impact, err := uc.planImpact(ctx, &target, benefits, now)
	if err != nil {
		return nil, err
	}
	return impact.reductions, nil
}

// ensureUsageFits menolak bila pemakaian benefit yang berkurang melebihi batas barunya. Perubahan oleh
// sistem (akhir trial, perpanjangan) tidak melewati pemeriksaan ini: data tidak pernah dihapus, hanya
// penambahan yang tertahan.
func (uc *SubscriptionUseCase) ensureUsageFits(ctx context.Context, s *entity.Subscription, reductions []reduction, scheduled bool, now time.Time) error {
	exceeded, err := uc.usageExceeds(ctx, s, reductions, scheduled, now)
	if err != nil || len(exceeded) == 0 {
		return err
	}
	return apperror.New(apperror.CodeConflict, string(constant.CodeSubscriptionUsageExceeds), dto.UsageExceedsDetail{
		Reason: string(constant.CodeSubscriptionUsageExceeds), Benefits: exceeded,
	})
}

// usageExceeds — benefit yang pemakaiannya melebihi batas baru. Pemakaian yang diulang dari nol saat
// perubahan berlaku tidak diperiksa.
func (uc *SubscriptionUseCase) usageExceeds(ctx context.Context, s *entity.Subscription, reductions []reduction, scheduled bool, now time.Time) ([]dto.UsageExceedsItem, error) {
	var exceeded []dto.UsageExceedsItem
	for _, r := range reductions {
		b := r.before.Benefit
		if !b.IsMetered() || r.after.Unlimited {
			continue
		}
		switch b.UsageReset {
		case benefitvo.UsageResetBillingPeriod:
			if !s.IsTrialing() {
				continue // periode baru mulai dari nol
			}
		case benefitvo.UsageResetMonthly:
			if scheduled {
				continue
			}
		}
		used, _, err := uc.deps.Usage.Used(ctx, b, s.CompanyID, s.CurrentPeriodStart, s.CurrentPeriodEnd, now)
		if err != nil {
			return nil, err
		}
		limit := new(big.Rat)
		if r.after.Limit != nil {
			limit = r.after.Limit
		}
		if used.Cmp(limit) > 0 {
			exceeded = append(exceeded, dto.UsageExceedsItem{Benefit: b.Code.Value(), Used: entservice.FormatRat(used), Limit: entservice.FormatRat(limit)})
		}
	}
	return exceeded, nil
}
