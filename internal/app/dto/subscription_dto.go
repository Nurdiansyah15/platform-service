package dto

import (
	"encoding/json"
	"time"
)

type CreateSubscriptionRequest struct {
	PlanID string `json:"plan_id" binding:"required,uuid"`
	// Cycle — kode siklus plan. Kosong = siklus aktif terpendek.
	Cycle string `json:"cycle" binding:"omitempty,max=30" example:"monthly"`
	// Status awal: active (default) atau trialing.
	Status string `json:"status" binding:"omitempty,oneof=active trialing"`
	// CurrentPeriodStart — default sekarang. current_period_end dihitung dari siklus plan.
	CurrentPeriodStart *time.Time `json:"current_period_start"`
}

type ListSubscriptionQuery struct {
	Status *string `form:"status" binding:"omitempty,oneof=trialing active past_due canceled expired"`
	PaginationParams
}

type SubscriptionIDParam struct {
	SubscriptionID string `uri:"subscriptionId" binding:"required,uuid"`
}

type ChangePlanRequest struct {
	PlanID string `json:"plan_id" binding:"required,uuid"`
	// Cycle — kode siklus plan tujuan. Kosong = siklus aktif terpendek. Plan yang sama dengan siklus lain diperbolehkan.
	Cycle string `json:"cycle" binding:"omitempty,max=30" example:"yearly"`
}

type AddSubscriptionAddonRequest struct {
	AddonID string `json:"addon_id" binding:"required,uuid"`
	// Quantity — default 1.
	Quantity *int `json:"quantity" binding:"omitempty,min=1,max=1000000"`
}

type SubscriptionResponse struct {
	ID                 string     `json:"id"`
	CompanyID          string     `json:"company_id"`
	SolutionID         string     `json:"solution_id"`
	SolutionCode       string     `json:"solution_code"`
	PlanID             string     `json:"plan_id"`
	PlanCode           string     `json:"plan_code"`
	PlanName           string     `json:"plan_name"`
	Status             string     `json:"status"`
	BillingCycle       string     `json:"billing_cycle"` // kode siklus plan
	CurrentPeriodStart *time.Time `json:"current_period_start"`
	CurrentPeriodEnd   *time.Time `json:"current_period_end"`
	PriceAtPurchase    string     `json:"price_at_purchase" example:"150000.00"`
	Currency           string     `json:"currency"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type SubscriptionAddonResponse struct {
	ID                  string    `json:"id"`
	SubscriptionID      string    `json:"subscription_id"`
	AddonID             string    `json:"addon_id"`
	AddonCode           string    `json:"addon_code"`
	AddonName           string    `json:"addon_name"`
	Quantity            int       `json:"quantity"`
	UnitPriceAtPurchase string    `json:"unit_price_at_purchase" example:"25000.00"`
	Currency            string    `json:"currency"`
	Status              string    `json:"status"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type ApplyPlanRequest struct {
	// DryRun — hanya melaporkan dampak, tanpa mengubah apa pun.
	DryRun bool `json:"dry_run"`
}

// ApplyPlanResponse — dampak penyegaran snapshot plan. Pada dry_run angkanya adalah perkiraan.
type ApplyPlanResponse struct {
	DryRun bool `json:"dry_run"`
	// Subscriptions — subscription live yang memakai plan ini.
	Subscriptions int `json:"subscriptions"`
	// Changed — subscription yang snapshot-nya berbeda dari plan.
	Changed int `json:"changed"`
	// ReducedCount — subscription yang haknya berkurang; Reduced memuat paling banyak 200 di antaranya.
	ReducedCount int                        `json:"reduced_count"`
	Reduced      []ApplyPlanReducedResponse `json:"reduced"`
}

type ApplyPlanReducedResponse struct {
	SubscriptionID string                     `json:"subscription_id"`
	CompanyID      string                     `json:"company_id"`
	CompanyName    string                     `json:"company_name"`
	Benefits       []ApplyPlanBenefitResponse `json:"benefits"`
}

// ApplyPlanBenefitResponse — nilai efektif (termasuk add-on) sebelum dan sesudah; null = tidak diberikan.
type ApplyPlanBenefitResponse struct {
	Code string          `json:"code"`
	From json.RawMessage `json:"from" swaggertype:"object"`
	To   json.RawMessage `json:"to" swaggertype:"object"`
}
