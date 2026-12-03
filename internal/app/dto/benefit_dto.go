package dto

import "time"

type CreateBenefitRequest struct {
	Code                string  `json:"code" binding:"required,max=100"`
	Name                string  `json:"name" binding:"required,max=255"`
	Description         *string `json:"description"`
	ValueType           string  `json:"value_type" binding:"required,oneof=boolean integer decimal string json"`
	AggregationStrategy string  `json:"aggregation_strategy" binding:"required,oneof=sum max min override any_true"`
	Unit                *string `json:"unit" binding:"omitempty,max=50"`
	Metering            string  `json:"metering" binding:"omitempty,oneof=none counter gauge"`
	UsageReset          string  `json:"usage_reset" binding:"omitempty,oneof=never billing_period monthly"`
	// UsageSource — reported (default), platform.members, atau platform.branches (hanya integer gauge).
	UsageSource string `json:"usage_source" binding:"omitempty,oneof=reported platform.members platform.branches"`
	// Enforcement — report (default) atau hard (hanya platform.branches: cabang aktif per solution dibatasi).
	Enforcement string `json:"enforcement" binding:"omitempty,oneof=report hard"`
	// GroupName & SortOrder hanya untuk tampilan.
	GroupName *string `json:"group_name" binding:"omitempty,max=100"`
	SortOrder int     `json:"sort_order" binding:"min=-1000000,max=1000000"`
}

// UpdateBenefitRequest — field kosong tidak diubah; code, value_type, metering, dan usage_source tidak dapat diubah.
// description, unit, dan group_name "" mengosongkan.
type UpdateBenefitRequest struct {
	Name                *string `json:"name" binding:"omitempty,max=255"`
	Description         *string `json:"description"`
	AggregationStrategy *string `json:"aggregation_strategy" binding:"omitempty,oneof=sum max min override any_true"`
	Unit                *string `json:"unit" binding:"omitempty,max=50"`
	UsageReset          *string `json:"usage_reset" binding:"omitempty,oneof=never billing_period monthly"`
	GroupName           *string `json:"group_name" binding:"omitempty,max=100"`
	SortOrder           *int    `json:"sort_order" binding:"omitempty,min=-1000000,max=1000000"`
	Status              *string `json:"status" binding:"omitempty,oneof=active deprecated"`
	Enforcement         *string `json:"enforcement" binding:"omitempty,oneof=report hard"`
}

// SyncBenefitsRequest — katalog lengkap benefit solution. Urutan array menjadi sort_order.
type SyncBenefitsRequest struct {
	// Version — versi katalog; sama dengan versi tersimpan → tidak ada perubahan.
	Version  string              `json:"version" binding:"required,max=50"`
	Benefits []BenefitDefinition `json:"benefits" binding:"required,max=1000,dive"`
}

type BenefitDefinition struct {
	Code                string  `json:"code" binding:"required,max=100" example:"report.export"`
	Name                string  `json:"name" binding:"required,max=255"`
	Description         *string `json:"description"`
	ValueType           string  `json:"value_type" binding:"required,oneof=boolean integer decimal string json"`
	AggregationStrategy string  `json:"aggregation_strategy" binding:"required,oneof=sum max min override any_true"`
	Unit                *string `json:"unit" binding:"omitempty,max=50"`
	Metering            string  `json:"metering" binding:"omitempty,oneof=none counter gauge"`
	UsageReset          string  `json:"usage_reset" binding:"omitempty,oneof=never billing_period monthly"`
	// UsageSource — reported (default), platform.members, atau platform.branches (hanya integer gauge).
	UsageSource string `json:"usage_source" binding:"omitempty,oneof=reported platform.members platform.branches"`
	// Enforcement — report (default) atau hard (hanya platform.branches).
	Enforcement string  `json:"enforcement" binding:"omitempty,oneof=report hard"`
	Group       *string `json:"group" binding:"omitempty,max=100"`
}

type SyncBenefitsResponse struct {
	Version string `json:"version"`
	// Changed — false bila versi sama dengan versi tersimpan (sync dilewati).
	Changed bool `json:"changed"`
	SyncCounts
}

type ListBenefitQuery struct {
	ValueType *string `form:"value_type" binding:"omitempty,oneof=boolean integer decimal string json"`
	Metering  *string `form:"metering" binding:"omitempty,oneof=none counter gauge"`
	Status    *string `form:"status" binding:"omitempty,oneof=active deprecated"`
	Source    *string `form:"source" binding:"omitempty,oneof=sync manual"`
	Search    *string `form:"search"`
	PaginationParams
}

type BenefitIDParam struct {
	BenefitID string `uri:"benefitId" binding:"required,uuid"`
}

type BenefitResponse struct {
	ID                  string    `json:"id"`
	SolutionID          string    `json:"solution_id"`
	Code                string    `json:"code"`
	Name                string    `json:"name"`
	Description         *string   `json:"description"`
	ValueType           string    `json:"value_type"`
	AggregationStrategy string    `json:"aggregation_strategy"`
	Unit                *string   `json:"unit"`
	Metering            string    `json:"metering"`
	UsageReset          string    `json:"usage_reset"`
	UsageSource         string    `json:"usage_source"`
	Enforcement         string    `json:"enforcement"`
	Source              string    `json:"source"`
	Status              string    `json:"status"`
	GroupName           *string   `json:"group_name"`
	SortOrder           int       `json:"sort_order"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}
