package repository

import (
	"context"
	"time"

	"platform-service/internal/domain/entitlement/entity"
)

// SnapshotReader membaca snapshot efektif subscription: snapshot plan + snapshot
// add-on yang masih active (beserta quantity & waktu pasang add-on).
type SnapshotReader interface {
	EffectiveSnapshots(ctx context.Context, subscriptionID string) ([]entity.SnapshotValue, error)
}

type OverrideRepository interface {
	// Upsert mengganti override benefit yang sama di company.
	Upsert(ctx context.Context, o *entity.Override) error
	// List — semua override company untuk solution, termasuk yang sudah lewat.
	List(ctx context.Context, companyID, solutionID string) ([]*entity.Override, error)
	// Delete — tidak ada → CodeOverrideNotFound.
	Delete(ctx context.Context, companyID, benefitID string) error
	// ClaimExpired mengunci satu override yang lewat dan menandainya sudah diberitahukan. Tidak ada → nil, nil.
	ClaimExpired(ctx context.Context, now time.Time) (*entity.Override, error)
}
