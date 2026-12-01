package dto

import (
	"encoding/json"
	"time"
)

type PlanCycleInput struct {
	Code   string `json:"code" binding:"required,max=30" example:"monthly"`
	Months int    `json:"months" binding:"required,min=1,max=120" example:"1"`
	// Price — angka JSON atau string angka, maks 2 desimal (mis. 150000 atau "150000.50"). Kosong = 0.
	Price    json.RawMessage `json:"price" swaggertype:"string" example:"150000.00"`
	IsActive *bool           `json:"is_active"`
}

type CreatePlanRequest struct {
	Code        string  `json:"code" binding:"required,max=100"`
	Name        string  `json:"name" binding:"required,max=255"`
	Description *string `json:"description"`
	Currency    string  `json:"currency" binding:"omitempty,len=3"`
	// Cycles — pilihan masa langganan. Kosong = satu siklus monthly seharga 0.
	Cycles     []PlanCycleInput `json:"cycles" binding:"omitempty,max=20,dive"`
	PriceModel string           `json:"price_model" binding:"omitempty,oneof=flat per_unit custom"`
	// UnitBenefitID — benefit angka; wajib untuk per_unit dan terlarang untuk lainnya.
	UnitBenefitID *string `json:"unit_benefit_id" binding:"omitempty,uuid"`
	TrialDays     int     `json:"trial_days" binding:"min=0,max=365"`
	IsActive      *bool   `json:"is_active"`
	IsPublic      *bool   `json:"is_public"`
	SelfService   bool    `json:"self_service"`
	// IsDefault — memindahkan tanda default dari plan lain di solution yang sama.
	IsDefault  bool `json:"is_default"`
	IsFeatured bool `json:"is_featured"`
	SortOrder  int  `json:"sort_order" binding:"min=-1000000,max=1000000"`
}

// UpdatePlanRequest — field kosong tidak diubah; code tidak dapat diubah.
type UpdatePlanRequest struct {
	Name        *string `json:"name" binding:"omitempty,max=255"`
	Description *string `json:"description"`
	Currency    *string `json:"currency" binding:"omitempty,len=3"`
	// Cycles — daftar lengkap; siklus yang tidak disebut dinonaktifkan. months siklus yang ada tidak dapat diubah.
	Cycles        []PlanCycleInput `json:"cycles" binding:"omitempty,max=20,dive"`
	PriceModel    *string          `json:"price_model" binding:"omitempty,oneof=flat per_unit custom"`
	UnitBenefitID *string          `json:"unit_benefit_id" binding:"omitempty,uuid"`
	TrialDays     *int             `json:"trial_days" binding:"omitempty,min=0,max=365"`
	IsActive      *bool            `json:"is_active"`
	IsPublic      *bool            `json:"is_public"`
	SelfService   *bool            `json:"self_service"`
	IsDefault     *bool            `json:"is_default"`
	IsFeatured    *bool            `json:"is_featured"`
	SortOrder     *int             `json:"sort_order" binding:"omitempty,min=-1000000,max=1000000"`
}

type ListPlanQuery struct {
	// IsActive hanya berlaku untuk platform admin; pemanggil lain selalu melihat plan aktif.
	IsActive *bool   `form:"is_active"`
	Search   *string `form:"search"`
	PaginationParams
}

type PlanIDParam struct {
	PlanID string `uri:"planId" binding:"required,uuid"`
}

type PlanBenefitParam struct {
	PlanID    string `uri:"planId" binding:"required,uuid"`
	BenefitID string `uri:"benefitId" binding:"required,uuid"`
}

type PlanCycleResponse struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Months   int    `json:"months"`
	Price    string `json:"price" example:"150000.00"`
	IsActive bool   `json:"is_active"`
}

type PlanResponse struct {
	ID            string  `json:"id"`
	SolutionID    string  `json:"solution_id"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	Description   *string `json:"description"`
	Currency      string  `json:"currency"`
	PriceModel    string  `json:"price_model"`
	UnitBenefitID *string `json:"unit_benefit_id"`
	TrialDays     int     `json:"trial_days"`
	IsActive      bool    `json:"is_active"`
	IsPublic      bool    `json:"is_public"`
	SelfService   bool    `json:"self_service"`
	IsDefault     bool    `json:"is_default"`
	IsFeatured    bool    `json:"is_featured"`
	SortOrder     int     `json:"sort_order"`
	// Cycles urut dari yang terpendek. Siklus nonaktif hanya terlihat oleh platform admin.
	Cycles    []PlanCycleResponse `json:"cycles"`
	CreatedAt time.Time           `json:"created_at"`
	UpdatedAt time.Time           `json:"updated_at"`
}

// SetBenefitValueRequest — nilai satu benefit pada plan / add-on.
type SetBenefitValueRequest struct {
	Value json.RawMessage `json:"value" binding:"required" swaggertype:"object"`
}

// ReplaceBenefitsRequest — replace-all: daftar ini menjadi seluruh benefit plan / add-on.
// Array kosong menghapus semua benefit.
type ReplaceBenefitsRequest struct {
	Benefits []BenefitValueInput `json:"benefits" binding:"required,dive"`
}

type BenefitValueInput struct {
	BenefitID string          `json:"benefit_id" binding:"required,uuid"`
	Value     json.RawMessage `json:"value" binding:"required" swaggertype:"object"`
}

type AssignedBenefitResponse struct {
	BenefitID           string          `json:"benefit_id"`
	Code                string          `json:"code"`
	Name                string          `json:"name"`
	ValueType           string          `json:"value_type"`
	AggregationStrategy string          `json:"aggregation_strategy"`
	Unit                *string         `json:"unit"`
	Metering            string          `json:"metering"`
	Value               json.RawMessage `json:"value" swaggertype:"object"`
}
