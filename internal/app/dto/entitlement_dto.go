package dto

import (
	"encoding/json"
	"time"
)

type EntitlementBenefitParam struct {
	CompanyID   string `uri:"companyId" binding:"required,uuid"`
	SolutionID  string `uri:"solutionId" binding:"required,uuid"`
	BenefitCode string `uri:"benefitCode" binding:"required,max=100"`
}

// EntitlementsResponse — hak efektif company atas seluruh benefit solution.
type EntitlementsResponse struct {
	CompanyID  string `json:"company_id"`
	SolutionID string `json:"solution_id"`
	// AccessMode — full; read_only (benefit tetap dilaporkan, solution menolak operasi tulis);
	// none (semua benefit granted=false).
	AccessMode string `json:"access_mode"`
	// GraceEndsAt — akhir masa tenggang; null bila tidak berlaku.
	GraceEndsAt *time.Time `json:"grace_ends_at"`
	TrialEndsAt *time.Time `json:"trial_ends_at"`
	// NextChangeAt — saat hak berubah berikutnya karena waktu; null bila tidak ada.
	NextChangeAt *time.Time `json:"next_change_at"`
	// Revision berubah setiap kali hak berubah. Pemakaian tidak memengaruhinya.
	Revision string `json:"revision"`
	// Subscription — null bila company tidak berlangganan.
	Subscription *EntitlementSubscription `json:"subscription"`
	Entitlements []EntitlementResponse    `json:"entitlements"`
}

type EntitlementSubscription struct {
	ID               string     `json:"id"`
	Status           string     `json:"status"`
	PlanID           string     `json:"plan_id"`
	CurrentPeriodEnd *time.Time `json:"current_period_end"`
}

type EntitlementResponse struct {
	BenefitCode         string  `json:"benefit_code"`
	Name                string  `json:"name"`
	ValueType           string  `json:"value_type"`
	AggregationStrategy string  `json:"aggregation_strategy"`
	Unit                *string `json:"unit"`
	Metering            string  `json:"metering"`
	// Granted — benefit diberikan plan / add-on aktif.
	Granted bool `json:"granted"`
	// Overridden — nilainya dari penyesuaian khusus company.
	Overridden bool `json:"overridden"`
	// Value — nilai efektif; -1 = unlimited; null bila tidak granted.
	Value     json.RawMessage `json:"value" swaggertype:"object"`
	Unlimited bool            `json:"unlimited"`
	// Limit / Used / Remaining hanya untuk benefit angka yang di-meter (counter / gauge).
	Limit        *string    `json:"limit"`
	Used         *string    `json:"used"`
	Remaining    *string    `json:"remaining"`
	LimitReached bool       `json:"limit_reached"`
	PeriodStart  *time.Time `json:"period_start"`
	PeriodEnd    *time.Time `json:"period_end"`
}

// Alasan ditolak pada CheckEntitlementResult.
const (
	CheckReasonNoSubscription = "no_subscription"
	CheckReasonReadOnly       = "read_only"
	CheckReasonNotIncluded    = "not_included"
	CheckReasonLimitExceeded  = "limit_exceeded"
)

type CheckEntitlementsRequest struct {
	Items []CheckEntitlementItem `json:"items" binding:"required,min=1,max=100,dive"`
}

type CheckEntitlementItem struct {
	Benefit string `json:"benefit" binding:"required,max=100" example:"max_users"`
	// Adding — jumlah yang akan ditambah (default 1). Diabaikan untuk benefit bukan angka.
	Adding json.RawMessage `json:"adding" swaggertype:"string" example:"1"`
	// Current — jumlah saat ini menurut solution. Kosong = pemakaian terakhir. Diabaikan untuk sumber platform.
	Current json.RawMessage `json:"current" swaggertype:"string" example:"42"`
}

type CheckEntitlementsResponse struct {
	AccessMode string                   `json:"access_mode"`
	Revision   string                   `json:"revision"`
	Results    []CheckEntitlementResult `json:"results"`
}

// CheckEntitlementResult — urut sesuai permintaan.
type CheckEntitlementResult struct {
	Benefit   string  `json:"benefit"`
	Allowed   bool    `json:"allowed"`
	Unlimited bool    `json:"unlimited"`
	Limit     *string `json:"limit"`
	WouldBe   *string `json:"would_be"`
	// Reason — no_subscription, read_only, not_included, atau limit_exceeded; null bila diizinkan.
	Reason *string `json:"reason"`
}

type UsageItemResponse struct {
	BenefitCode string  `json:"benefit_code"`
	Name        string  `json:"name"`
	Unit        *string `json:"unit"`
	Metering    string  `json:"metering"`
	UsageSource string  `json:"usage_source"`
	// Enforcement — hard: batas ditegakkan platform (cabang aktif solution, lihat .../branches).
	Enforcement  string     `json:"enforcement"`
	Granted      bool       `json:"granted"`
	Unlimited    bool       `json:"unlimited"`
	Limit        *string    `json:"limit"`
	Used         string     `json:"used"`
	Remaining    *string    `json:"remaining"`
	LimitReached bool       `json:"limit_reached"`
	PeriodStart  time.Time  `json:"period_start"`
	PeriodEnd    *time.Time `json:"period_end"`
}

type SetOverrideRequest struct {
	Value  json.RawMessage `json:"value" binding:"required" swaggertype:"object"`
	Reason string          `json:"reason" binding:"required,max=500"`
	// ExpiresAt — kosong = tanpa batas waktu.
	ExpiresAt *time.Time `json:"expires_at"`
}

type OverrideResponse struct {
	BenefitID   string          `json:"benefit_id"`
	BenefitCode string          `json:"benefit_code"`
	Name        string          `json:"name"`
	Value       json.RawMessage `json:"value" swaggertype:"object"`
	Reason      string          `json:"reason"`
	ExpiresAt   *time.Time      `json:"expires_at"`
	// Active — false bila sudah berakhir.
	Active    bool      `json:"active"`
	CreatedBy *string   `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
