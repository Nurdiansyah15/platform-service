package repository

import (
	"context"

	"platform-service/internal/domain/addon/entity"
)

type AddonRepository interface {
	// Save insert/update. Code bentrok dalam solution → CodeAddonCodeDuplicate.
	Save(ctx context.Context, a *entity.Addon) error
	// FindByID mengabaikan add-on yang sudah di-soft delete.
	FindByID(ctx context.Context, id string) (*entity.Addon, error)
	// FindByIDForUpdate mengunci add-on untuk perubahan (ubah, arsip).
	FindByIDForUpdate(ctx context.Context, id string) (*entity.Addon, error)
	// FindByIDForShare menahan perubahan add-on selama dipasang ke subscription.
	FindByIDForShare(ctx context.Context, id string) (*entity.Addon, error)
	// HasLiveSubscription — add-on masih terpasang aktif di subscription trialing / active / past_due.
	HasLiveSubscription(ctx context.Context, addonID string) (bool, error)
}

type AddonBenefitRepository interface {
	// ReplaceAll mengganti seluruh benefit add-on dengan items (panggil di dalam transaksi).
	ReplaceAll(ctx context.Context, addonID string, items []entity.AddonBenefit) error
	// Set memasang / mengganti nilai satu benefit.
	Set(ctx context.Context, item entity.AddonBenefit) error
	// Delete melepas satu benefit; tidak terpasang → CodeAddonBenefitNotFound.
	Delete(ctx context.Context, addonID, benefitID string) error
	// BenefitIDs — ID benefit yang terpasang.
	BenefitIDs(ctx context.Context, addonID string) (map[string]bool, error)
}
