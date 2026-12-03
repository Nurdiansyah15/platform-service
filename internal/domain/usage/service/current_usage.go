package service

import (
	"context"
	"math/big"
	"time"

	benefitentity "platform-service/internal/domain/benefit/entity"
	benefitvo "platform-service/internal/domain/benefit/valueobject"
	"platform-service/internal/domain/usage/entity"
	"platform-service/internal/domain/usage/repository"
)

// CurrentUsage membaca pemakaian terkini satu benefit, dari laporan solution atau data platform.
type CurrentUsage struct {
	reported repository.CompanyUsageRepository
	platform repository.PlatformUsageRepository
}

func NewCurrentUsage(reported repository.CompanyUsageRepository, platform repository.PlatformUsageRepository) *CurrentUsage {
	return &CurrentUsage{reported: reported, platform: platform}
}

// Used mengembalikan pemakaian beserta periodenya pada now. start / end = periode subscription.
func (c *CurrentUsage) Used(ctx context.Context, b *benefitentity.Benefit, companyID string, start, end *time.Time, now time.Time) (*big.Rat, entity.Period, error) {
	period := ResolvePeriod(b.UsageReset, now, start, end)
	var n int64
	var err error
	switch b.UsageSource {
	case benefitvo.UsageSourceMembers:
		n, err = c.platform.Members(ctx, companyID, b.SolutionID)
	case benefitvo.UsageSourceBranches:
		if b.Enforcement == benefitvo.EnforcementHard {
			// Batas cabang ditegakkan: yang dihitung hanya cabang aktif di solution.
			n, err = c.platform.SolutionBranches(ctx, companyID, b.SolutionID)
		} else {
			n, err = c.platform.Branches(ctx, companyID)
		}
	default:
		used := new(big.Rat)
		u, err := c.reported.Get(ctx, companyID, b.ID, period.Start)
		if err == nil && u != nil {
			used.SetString(u.Used)
		}
		return used, period, err
	}
	return new(big.Rat).SetInt64(n), period, err
}
