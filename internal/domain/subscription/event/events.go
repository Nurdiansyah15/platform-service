// Package event mendefinisikan event outbox subscription (spec §2.9).
package event

import "time"

const (
	TypeSubscriptionCreated       = "subscription.created"
	TypeSubscriptionPlanChanged   = "subscription.plan_changed"
	TypeSubscriptionStatusChanged = "subscription.status_changed"
	// TypeSubscriptionUpdated — ketentuan atau jadwal berubah tanpa mengubah status dan plan.
	TypeSubscriptionUpdated = "subscription.updated"
	// TypeSubscriptionRenewed — periode berikutnya dimulai dengan plan yang sama.
	TypeSubscriptionRenewed      = "subscription.renewed"
	TypeSubscriptionAddonUpdated = "subscription_addon.updated"
	TypeSubscriptionAddonRemoved = "subscription_addon.removed"
	TypeSubscriptionAddonAdded   = "subscription_addon.added"
	TypeEntitlementChanged       = "entitlement.changed"
)

type SubscriptionPayload struct {
	ID             string `json:"id"`
	CompanyID      string `json:"company_id"`
	SolutionID     string `json:"solution_id"`
	PlanID         string `json:"plan_id"`
	Status         string `json:"status"`
	PreviousPlanID string `json:"previous_plan_id,omitempty"`
	PreviousStatus string `json:"previous_status,omitempty"`
	BillingCycle   string `json:"billing_cycle"`
	// CurrentPeriodEnd dst. mengikuti keadaan setelah perubahan.
	CurrentPeriodEnd  *time.Time `json:"current_period_end"`
	TrialEndsAt       *time.Time `json:"trial_ends_at"`
	PendingPlanID     *string    `json:"pending_plan_id"`
	CancelAtPeriodEnd bool       `json:"cancel_at_period_end"`
	AutoRenew         bool       `json:"auto_renew"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type SubscriptionAddonPayload struct {
	ID             string    `json:"id"`
	SubscriptionID string    `json:"subscription_id"`
	CompanyID      string    `json:"company_id"`
	SolutionID     string    `json:"solution_id"`
	AddonID        string    `json:"addon_id"`
	Quantity       int       `json:"quantity"`
	Status         string    `json:"status"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// EntitlementChangedPayload memberi tahu solution agar memuat ulang entitlement company.
type EntitlementChangedPayload struct {
	CompanyID      string `json:"company_id"`
	SolutionID     string `json:"solution_id"`
	SubscriptionID string `json:"subscription_id"`
	Reason         string `json:"reason"`
	// AccessMode & Revision — hak setelah perubahan (Revision sama dengan respons entitlement).
	AccessMode string    `json:"access_mode"`
	Revision   string    `json:"revision"`
	OccurredAt time.Time `json:"occurred_at"`
}
