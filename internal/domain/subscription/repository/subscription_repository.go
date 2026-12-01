package repository

import (
	"context"
	"time"

	"platform-service/internal/domain/subscription/entity"
)

// SolutionUser — company yang memakai solution, beserta langganan live-nya (nil = tidak ada; hanya field
// yang dibaca AccessRules).
type SolutionUser struct {
	CompanyID, Name, Slug string
	RoleUsers, Sessions   int
	EverSubscribed        bool
	Subscription          *entity.Subscription
}

type SubscriptionRepository interface {
	// Save insert/update. Subscription live kedua untuk company+solution → CodeSubscriptionAlreadyLive.
	Save(ctx context.Context, s *entity.Subscription) error
	FindByID(ctx context.Context, id string) (*entity.Subscription, error)
	// FindByIDForUpdate seperti FindByID dengan kunci baris sampai transaksi selesai.
	FindByIDForUpdate(ctx context.Context, id string) (*entity.Subscription, error)
	// FindLive mengembalikan subscription trialing / active / past_due company untuk solution.
	FindLive(ctx context.Context, companyID, solutionID string) (*entity.Subscription, error)
	// ListLiveByCompanyForUpdate mengunci semua subscription live company.
	ListLiveByCompanyForUpdate(ctx context.Context, companyID string) ([]*entity.Subscription, error)
	// ClaimDue mengunci satu subscription yang jatuh tempo (lihat Subscription.Due; past_due setelah
	// pastDueUntil) dan tidak sedang dikunci pihak lain, di luar skip. Tidak ada → nil, nil.
	ClaimDue(ctx context.Context, now, pastDueUntil time.Time, skip []string) (*entity.Subscription, error)
	// ClaimGraceEnded mengunci satu subscription past_due yang masa tenggangnya habis dan menandainya sudah
	// diberitahukan. Tidak ada → nil, nil.
	ClaimGraceEnded(ctx context.Context, now time.Time, grace time.Duration) (*entity.Subscription, error)
	// AutoSubscribePlan — plan default yang perlu dipasang otomatis: solution ber-gate dengan auto_subscribe,
	// dan company belum pernah berlangganan. "" bila tidak perlu.
	AutoSubscribePlan(ctx context.Context, companyID, solutionID string) (string, error)
	// SolutionUsers — company aktif yang memakai solution (ada role atau sesi aktif), urut nama. companyID
	// membatasi ke satu company.
	SolutionUsers(ctx context.Context, solutionID string, companyID *string) ([]SolutionUser, error)
	// ListTrialsEnding — ID subscription trialing yang berakhir di (now, until] dan tidak dijeda / akan batal.
	ListTrialsEnding(ctx context.Context, now, until time.Time) ([]string, error)
	// ListLiveIDsByPlan — ID subscription live yang memakai plan.
	ListLiveIDsByPlan(ctx context.Context, planID string) ([]string, error)
}

// TrialRepository mencatat pemakaian trial.
type TrialRepository interface {
	// Used — company sudah pernah memakai trial solution.
	Used(ctx context.Context, companyID, solutionID string) (bool, error)
	// Record mencatat trial; sudah pernah dipakai → CodeSubscriptionTrialUsed.
	Record(ctx context.Context, companyID, solutionID, subscriptionID string) error
	// MarkReminded mencatat pemberitahuan; false bila sudah pernah dikirim untuk tanggal akhir itu.
	MarkReminded(ctx context.Context, subscriptionID string, trialEndsAt time.Time, days int) (bool, error)
}

// PlanRequestRepository menyimpan pengajuan plan.
type PlanRequestRepository interface {
	// Save insert/update. Pengajuan menunggu kedua → CodePlanRequestPending.
	Save(ctx context.Context, r *entity.PlanRequest) error
	// FindByID — tidak ada → CodePlanRequestNotFound.
	FindByID(ctx context.Context, id string) (*entity.PlanRequest, error)
	FindByIDForUpdate(ctx context.Context, id string) (*entity.PlanRequest, error)
}

type SubscriptionAddonRepository interface {
	Save(ctx context.Context, a *entity.SubscriptionAddon) error
	// Find mencari baris (subscription_id, addon_id) apa pun statusnya.
	Find(ctx context.Context, subscriptionID, addonID string) (*entity.SubscriptionAddon, error)
	// FindByID mencari baris milik subscription apa pun statusnya.
	FindByID(ctx context.Context, subscriptionID, id string) (*entity.SubscriptionAddon, error)
	// ListActive — add-on aktif subscription.
	ListActive(ctx context.Context, subscriptionID string) ([]*entity.SubscriptionAddon, error)
}

type SnapshotRepository interface {
	// ReplacePlanSnapshots mengganti snapshot asal plan (subscription_addon_id NULL).
	ReplacePlanSnapshots(ctx context.Context, subscriptionID string, rows []entity.BenefitSnapshot) error
	// ReplaceAddonSnapshots mengganti snapshot milik satu subscription add-on.
	ReplaceAddonSnapshots(ctx context.Context, subscriptionAddonID string, rows []entity.BenefitSnapshot) error
}
