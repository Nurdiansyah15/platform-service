package dto

import "time"

type SubscribeRequest struct {
	PlanID string `json:"plan_id" binding:"required,uuid"`
	// Cycle — kode siklus plan. Kosong = siklus aktif terpendek.
	Cycle string `json:"cycle" binding:"omitempty,max=30" example:"monthly"`
}

type CompanyChangePlanRequest struct {
	PlanID string `json:"plan_id" binding:"required,uuid"`
	Cycle  string `json:"cycle" binding:"omitempty,max=30" example:"yearly"`
	// Effective — now atau period_end. Kosong: now bila tidak ada hak yang berkurang, selain itu period_end.
	Effective string `json:"effective" binding:"omitempty,oneof=now period_end"`
}

// CompanySubscriptionResponse — keadaan langganan company pada satu solution.
type CompanySubscriptionResponse struct {
	// Subscription — yang sedang berjalan; null bila tidak berlangganan.
	Subscription *SubscriptionResponse `json:"subscription"`
	// TrialAvailable — company belum pernah memakai trial solution ini.
	TrialAvailable bool `json:"trial_available"`
	// PendingRequest — pengajuan plan yang menunggu; null bila tidak ada.
	PendingRequest *PlanRequestResponse `json:"pending_request"`
}

// Cara company mendapatkan sebuah plan.
const (
	PlanActionCurrent     = "current"     // sedang dipakai
	PlanActionSubscribe   = "subscribe"   // langsung berlangganan
	PlanActionChange      = "change"      // ganti plan
	PlanActionRequest     = "request"     // ajukan ke platform admin
	PlanActionUnavailable = "unavailable" // pemakaian tidak muat
)

type CompanyPlanResponse struct {
	PlanResponse
	Benefits []AssignedBenefitResponse `json:"benefits"`
	// Action — current, subscribe, change, request, atau unavailable.
	Action string `json:"action"`
	// Effective — saat perubahan berlaku bila dipilih (now / period_end); hanya untuk action change.
	Effective *string `json:"effective"`
	// TrialAvailable — memilih plan ini memulai trial.
	TrialAvailable bool `json:"trial_available"`
	// Exceeds — pemakaian yang melebihi batas plan ini.
	Exceeds []UsageExceedsItem `json:"exceeds"`
}

type CreatePlanRequestRequest struct {
	PlanID string  `json:"plan_id" binding:"required,uuid"`
	Cycle  string  `json:"cycle" binding:"omitempty,max=30"`
	Note   *string `json:"note" binding:"omitempty,max=1000"`
}

type ListPlanRequestQuery struct {
	Status     *string `form:"status" binding:"omitempty,oneof=pending approved rejected canceled"`
	CompanyID  *string `form:"company_id" binding:"omitempty,uuid"`
	SolutionID *string `form:"solution_id" binding:"omitempty,uuid"`
	Search     *string `form:"search"`
	PaginationParams
}

type PlanRequestIDParam struct {
	PlanRequestID string `uri:"planRequestId" binding:"required,uuid"`
}

type ApprovePlanRequestRequest struct {
	Note *string `json:"note" binding:"omitempty,max=1000"`
	// Effective & Force — lihat change-plan; hanya bila company sudah berlangganan.
	Effective string `json:"effective" binding:"omitempty,oneof=now period_end"`
	Force     bool   `json:"force"`
}

type RejectPlanRequestRequest struct {
	Reason string `json:"reason" binding:"required,max=1000"`
}

type PlanRequestResponse struct {
	ID              string     `json:"id"`
	CompanyID       string     `json:"company_id"`
	CompanyName     string     `json:"company_name"`
	SolutionID      string     `json:"solution_id"`
	SolutionName    string     `json:"solution_name"`
	PlanID          string     `json:"plan_id"`
	PlanName        string     `json:"plan_name"`
	Cycle           string     `json:"cycle"`
	Months          int        `json:"months"`
	Price           string     `json:"price"`
	Currency        string     `json:"currency"`
	Status          string     `json:"status"`
	Note            *string    `json:"note"`
	RequestedByName string     `json:"requested_by_name"`
	DecisionNote    *string    `json:"decision_note"`
	DecidedAt       *time.Time `json:"decided_at"`
	CreatedAt       time.Time  `json:"created_at"`
}
