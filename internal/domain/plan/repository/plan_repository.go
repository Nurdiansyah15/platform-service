package repository

import (
	"context"

	"platform-service/internal/domain/plan/entity"
)

type PlanRepository interface {
	// Save insert/update plan beserta siklusnya (panggil di dalam transaksi). Code bentrok dalam
	// solution → CodePlanCodeDuplicate; default kedua → CodePlanDefaultConflict.
	Save(ctx context.Context, p *entity.Plan) error
	// FindByID mengabaikan plan yang sudah diarsipkan.
	FindByID(ctx context.Context, id string) (*entity.Plan, error)
	// FindByIDForUpdate mengunci plan untuk perubahan (ubah, arsip).
	FindByIDForUpdate(ctx context.Context, id string) (*entity.Plan, error)
	// FindByIDForShare menahan perubahan plan selama subscription dibuat / berganti ke plan ini.
	FindByIDForShare(ctx context.Context, id string) (*entity.Plan, error)
	// FindByCodeForShare — plan aktif (belum diarsipkan) ber-code code di solution, dikunci seperti
	// FindByIDForShare. Tidak ada → CodePlanNotFound.
	FindByCodeForShare(ctx context.Context, solutionID, code string) (*entity.Plan, error)
	// FindDefaultForShare mengembalikan plan default solution; (nil, nil) bila tidak ada.
	FindDefaultForShare(ctx context.Context, solutionID string) (*entity.Plan, error)
	// ClearDefault melepas tanda default dari plan lain di solution.
	ClearDefault(ctx context.Context, solutionID, exceptPlanID string) error
	// HasLiveSubscription — plan masih dipakai (atau dijadwalkan untuk) subscription trialing / active / past_due.
	HasLiveSubscription(ctx context.Context, planID string) (bool, error)
}

type PlanBenefitRepository interface {
	// ReplaceAll mengganti seluruh benefit plan dengan items (panggil di dalam transaksi).
	ReplaceAll(ctx context.Context, planID string, items []entity.PlanBenefit) error
	// Set memasang / mengganti nilai satu benefit.
	Set(ctx context.Context, item entity.PlanBenefit) error
	// Delete melepas satu benefit; tidak terpasang → CodePlanBenefitNotFound.
	Delete(ctx context.Context, planID, benefitID string) error
	// BenefitIDs — ID benefit yang terpasang.
	BenefitIDs(ctx context.Context, planID string) (map[string]bool, error)
}
