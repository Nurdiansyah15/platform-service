package repository

import (
	"context"

	"platform-service/internal/domain/benefit/entity"
)

type BenefitRepository interface {
	// Save insert/update. Code bentrok dalam solution → CodeBenefitCodeDuplicate.
	Save(ctx context.Context, b *entity.Benefit) error
	FindByID(ctx context.Context, id string) (*entity.Benefit, error)
	FindByCode(ctx context.Context, solutionID, code string) (*entity.Benefit, error)
	// ListBySolution mengembalikan semua benefit solution, urut code.
	ListBySolution(ctx context.Context, solutionID string) ([]*entity.Benefit, error)
	// FindByIDs mengembalikan benefit yang ditemukan (urutan tidak dijamin; ID tak dikenal diabaikan).
	FindByIDs(ctx context.Context, ids []string) ([]*entity.Benefit, error)
	// ListByUsageSource — benefit active solution dengan usage_source tertentu.
	ListByUsageSource(ctx context.Context, solutionID, source string) ([]*entity.Benefit, error)
	// UsedByActivePlan — benefit terpasang di plan / add-on aktif, atau menjadi unit harga plan aktif.
	UsedByActivePlan(ctx context.Context, benefitID string) (bool, error)
}
