package service

import (
	"time"

	"platform-service/internal/domain/benefit/constant"
	"platform-service/internal/domain/benefit/entity"
	"platform-service/internal/domain/benefit/valueobject"
	domainerr "platform-service/internal/domain/errors"
)

// SyncPlan adalah hasil perencanaan sync katalog benefit.
type SyncPlan struct {
	// Changed berisi benefit yang harus disimpan (baru, berubah, diaktifkan ulang, di-deprecate).
	Changed                                              []*entity.Benefit
	Created, Updated, Reactivated, Deprecated, Unchanged int
}

// PlanCatalogSync membandingkan benefit tersimpan dengan katalog solution. catalog adalah benefit hasil
// NewBenefit dari definisi sync. Aturannya sama dengan sync permission: benefit manual tidak disentuh dan
// code yang sama ditolak (CodeBenefitSourceConflict); yang hilang dari katalog menjadi deprecated.
func PlanCatalogSync(existing, catalog []*entity.Benefit, now time.Time) (*SyncPlan, error) {
	stored := make(map[string]*entity.Benefit, len(existing))
	for _, b := range existing {
		stored[b.Code.Value()] = b
	}
	plan := &SyncPlan{}
	seen := make(map[string]bool, len(catalog))
	for _, d := range catalog {
		code := d.Code.Value()
		if seen[code] {
			return nil, domainerr.New(constant.CodeBenefitDefinitionDuplicate)
		}
		seen[code] = true
		b, ok := stored[code]
		if !ok {
			d.Source = valueobject.SourceSync
			plan.Created++
			plan.Changed = append(plan.Changed, d)
			continue
		}
		if b.Source == valueobject.SourceManual {
			return nil, domainerr.New(constant.CodeBenefitSourceConflict)
		}
		changed, reactivated, err := b.Apply(d, now)
		if err != nil {
			return nil, err
		}
		switch {
		case reactivated:
			plan.Reactivated++
		case changed:
			plan.Updated++
		default:
			plan.Unchanged++
		}
		if changed {
			plan.Changed = append(plan.Changed, b)
		}
	}
	for _, b := range existing {
		if b.Source == valueobject.SourceManual || seen[b.Code.Value()] {
			continue
		}
		if b.Deprecate(now) {
			plan.Deprecated++
			plan.Changed = append(plan.Changed, b)
		} else {
			plan.Unchanged++
		}
	}
	return plan, nil
}
