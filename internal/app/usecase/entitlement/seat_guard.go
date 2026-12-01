package entitlement

import (
	"context"
	"math/big"
	"time"

	benefitrepo "platform-service/internal/domain/benefit/repository"
	benefitvo "platform-service/internal/domain/benefit/valueobject"
	"platform-service/internal/domain/entitlement/constant"
	entservice "platform-service/internal/domain/entitlement/service"
	domainerr "platform-service/internal/domain/errors"
	subservice "platform-service/internal/domain/subscription/service"
	usagerepo "platform-service/internal/domain/usage/repository"
)

// SeatGuard menegakkan batas jumlah pengguna (benefit ber-usage_source platform.members) saat role
// pertama diberikan.
type SeatGuard struct {
	benefits benefitrepo.BenefitRepository
	resolver *entservice.Resolver
	usage    usagerepo.PlatformUsageRepository
	now      func() time.Time
}

func NewSeatGuard(benefits benefitrepo.BenefitRepository, resolver *entservice.Resolver, usage usagerepo.PlatformUsageRepository) *SeatGuard {
	return &SeatGuard{benefits: benefits, resolver: resolver, usage: usage, now: time.Now}
}

// Reserve memastikan masih ada kursi untuk user. Panggil di dalam transaksi pemberian role, SEBELUM kunci
// role diambil. User yang sudah menempati kursi selalu lolos. Solution open dan akses none tidak
// diperiksa: yang pertama tidak membatasi, yang kedua urusan gate.
func (g *SeatGuard) Reserve(ctx context.Context, companyID, solutionID, userID string) error {
	enforced, err := g.usage.SeatsEnforced(ctx, solutionID)
	if err != nil || !enforced {
		return err
	}
	seats, err := g.benefits.ListByUsageSource(ctx, solutionID, string(benefitvo.UsageSourceMembers))
	if err != nil || len(seats) == 0 {
		return err
	}
	if err := g.usage.LockSeats(ctx, companyID, solutionID); err != nil {
		return err
	}
	counted, err := g.usage.IsCounted(ctx, companyID, solutionID, userID)
	if err != nil || counted {
		return err
	}
	src, err := g.resolver.Resolve(ctx, companyID, solutionID, g.now())
	if err != nil || src.Access.Mode == subservice.AccessNone {
		return err
	}
	used, err := g.usage.Members(ctx, companyID, solutionID)
	if err != nil {
		return err
	}
	next := new(big.Rat).SetInt64(used + 1)
	for _, b := range seats {
		ent := src.Entitlement(b)
		if ent.Unlimited {
			continue
		}
		// Benefit yang tidak diberikan plan berarti batas nol, sama dengan hasil check.
		if ent.Limit == nil || next.Cmp(ent.Limit) > 0 {
			return domainerr.New(constant.CodeSeatLimitReached)
		}
	}
	return nil
}
