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
	// CurrentPeriodEnd — akhir periode yang sedang berjalan (impor). Tidak berlaku untuk trialing.
	CurrentPeriodEnd *time.Time `json:"current_period_end"`
	// TrialEndsAt — default current_period_start + trial_days plan. Pada status active: trial yang sudah terpakai (impor).
	TrialEndsAt *time.Time `json:"trial_ends_at"`
	// ConvertAfterTrial — trial berakhir menjadi active di plan ini. Tanpa ini: plan default, lalu expired.
	ConvertAfterTrial bool `json:"convert_after_trial"`
	// AutoRenew — default true. false = kontrak bertanggal.
	AutoRenew *bool `json:"auto_renew"`
	// CustomPrice — menggantikan harga siklus selama plan ini dipakai.
	CustomPrice json.RawMessage `json:"custom_price" swaggertype:"string" example:"125000.00"`
	// Note — catatan internal, hanya terlihat platform admin.
	Note *string `json:"note" binding:"omitempty,max=2000"`
}

// UpdateSubscriptionRequest — field kosong tidak diubah.
type UpdateSubscriptionRequest struct {
	AutoRenew *bool `json:"auto_renew"`
	// CurrentPeriodEnd — akhir periode baru (di masa depan); mengaktifkan lagi past_due. Tidak berlaku saat trial.
	CurrentPeriodEnd *time.Time `json:"current_period_end"`
	// TrialEndsAt — hanya saat trial.
	TrialEndsAt *time.Time `json:"trial_ends_at"`
	// CustomPrice — null melepas harga khusus.
	CustomPrice json.RawMessage `json:"custom_price" swaggertype:"string" example:"125000.00"`
	Note        *string         `json:"note" binding:"omitempty,max=2000"`
}

type CancelSubscriptionRequest struct {
	// AtPeriodEnd — berhenti di akhir periode (atau trial) berjalan. Default seketika.
	AtPeriodEnd bool `json:"at_period_end"`
}

type UpdateSubscriptionAddonRequest struct {
	Quantity int `json:"quantity" binding:"required,min=1,max=1000000"`
}

type SubscriptionAddonIDParam struct {
	SubscriptionID      string `uri:"subscriptionId" binding:"required,uuid"`
	SubscriptionAddonID string `uri:"subscriptionAddonId" binding:"required,uuid"`
}

const (
	EffectiveNow       = "now"
	EffectivePeriodEnd = "period_end"
)

// UsageExceedsDetail — isi errors saat pemakaian tidak muat di plan tujuan.
type UsageExceedsDetail struct {
	Reason   string             `json:"reason"`
	Benefits []UsageExceedsItem `json:"benefits"`
}

type UsageExceedsItem struct {
	Benefit string `json:"benefit"`
	Used    string `json:"used"`
	Limit   string `json:"limit"`
}

type ScheduledChangeResponse struct {
	PlanID       string    `json:"plan_id"`
	PlanCode     string    `json:"plan_code"`
	PlanName     string    `json:"plan_name"`
	BillingCycle string    `json:"billing_cycle"`
	EffectiveAt  time.Time `json:"effective_at"`
}

type ListSubscriptionQuery struct {
	Status *string `form:"status" binding:"omitempty,oneof=trialing active past_due canceled expired"`
	PaginationParams
}

// ListAllSubscriptionQuery — lintas company (platform admin).
type ListAllSubscriptionQuery struct {
	Status     *string `form:"status" binding:"omitempty,oneof=trialing active past_due canceled expired"`
	CompanyID  *string `form:"company_id" binding:"omitempty,uuid"`
	SolutionID *string `form:"solution_id" binding:"omitempty,uuid"`
	PlanID     *string `form:"plan_id" binding:"omitempty,uuid"`
	Search     *string `form:"search"`
	PaginationParams
}

type SubscriptionIDParam struct {
	SubscriptionID string `uri:"subscriptionId" binding:"required,uuid"`
}

type ChangePlanRequest struct {
	PlanID string `json:"plan_id" binding:"required,uuid"`
	// Cycle — kode siklus plan tujuan. Kosong = siklus aktif terpendek. Plan yang sama dengan siklus lain diperbolehkan.
	Cycle string `json:"cycle" binding:"omitempty,max=30" example:"yearly"`
	// Effective — now atau period_end. Kosong: now bila tidak ada hak yang berkurang, selain itu period_end. Saat trial selalu now.
	Effective string `json:"effective" binding:"omitempty,oneof=now period_end"`
	// Force melewati pemeriksaan pemakaian.
	Force bool `json:"force"`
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
	SolutionName       string     `json:"solution_name"`
	CompanyName        string     `json:"company_name"`
	PlanID             string     `json:"plan_id"`
	PlanCode           string     `json:"plan_code"`
	PlanName           string     `json:"plan_name"`
	Status             string     `json:"status"`
	BillingCycle       string     `json:"billing_cycle"` // kode siklus plan
	CurrentPeriodStart *time.Time `json:"current_period_start"`
	CurrentPeriodEnd   *time.Time `json:"current_period_end"`
	PriceAtPurchase    string     `json:"price_at_purchase" example:"150000.00"`
	Currency           string     `json:"currency"`
	TrialEndsAt        *time.Time `json:"trial_ends_at"`
	ConvertAfterTrial  bool       `json:"convert_after_trial"`
	AutoRenew          bool       `json:"auto_renew"`
	CancelAtPeriodEnd  bool       `json:"cancel_at_period_end"`
	CanceledAt         *time.Time `json:"canceled_at"`
	// PausedAt — masa berjalan dihentikan selama company suspended.
	PausedAt    *time.Time `json:"paused_at"`
	CustomPrice *string    `json:"custom_price"`
	// ScheduledChange — perubahan plan di akhir periode; null bila tidak ada.
	ScheduledChange *ScheduledChangeResponse `json:"scheduled_change"`
	// Note hanya terisi untuk platform admin.
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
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
