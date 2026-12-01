package port

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
)

type SubscriptionListReadQuery struct {
	CompanyID  *string // nil = semua company (platform admin)
	Search     *string // nama / slug company
	PlanID     *string
	SolutionID *string // dipaksa untuk token service (hanya solution miliknya)
	Status     *string
	dto.PaginationParams
}

type SubscriptionReadItem struct {
	ID                 string
	CompanyID          string
	SolutionID         string
	SolutionCode       string
	SolutionName       string
	CompanyName        string
	PlanID             string
	PlanCode           string
	PlanName           string
	Status             string
	BillingCycle       string
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	PriceAtPurchase    string
	Currency           string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	TrialEndsAt        *time.Time
	ConvertAfterTrial  bool
	AutoRenew          bool
	CancelAtPeriodEnd  bool
	CanceledAt         *time.Time
	PausedAt           *time.Time
	CustomPrice        *string
	Note               *string
	PendingPlanID      *string
	PendingPlanCode    *string
	PendingPlanName    *string
	PendingCycle       *string
}

type SubscriptionAddonReadItem struct {
	ID                  string
	SubscriptionID      string
	AddonID             string
	AddonCode           string
	AddonName           string
	Quantity            int
	UnitPriceAtPurchase string
	Currency            string
	Status              string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// SelectableCompanyReadItem — company yang boleh dipilih user untuk solution sesi:
// user member active, company active, subscription trialing / active.
type SelectableCompanyReadItem struct {
	ID     string
	Name   string
	Slug   string
	Status string
}

type SubscriptionQueryReadModel interface {
	ListSubscriptions(ctx context.Context, q SubscriptionListReadQuery) ([]SubscriptionReadItem, dto.Meta, error)
	GetSubscription(ctx context.Context, id string) (*SubscriptionReadItem, error)
	ListSubscriptionAddons(ctx context.Context, subscriptionID string) ([]SubscriptionAddonReadItem, error)
	GetSubscriptionAddon(ctx context.Context, id string) (*SubscriptionAddonReadItem, error)
	ListSelectableCompanies(ctx context.Context, userID, solutionID string) ([]SelectableCompanyReadItem, error)
}

type PlanRequestListReadQuery struct {
	ID         *string
	CompanyID  *string
	SolutionID *string
	Status     *string
	Search     *string // nama company
	dto.PaginationParams
}

type PlanRequestQueryReadModel interface {
	ListPlanRequests(ctx context.Context, q PlanRequestListReadQuery) ([]dto.PlanRequestResponse, dto.Meta, error)
}
