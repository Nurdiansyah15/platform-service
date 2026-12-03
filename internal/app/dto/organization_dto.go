package dto

import "time"

type CreateOrgUnitRequest struct {
	Name   string `json:"name" binding:"required,max=255"`
	Code   string `json:"code" binding:"required,max=100"`
	Status string `json:"status" binding:"omitempty,oneof=active inactive"`
	// Timezone — nama IANA, mis. Asia/Jakarta. Kosong = ikut company.
	Timezone *string `json:"timezone" binding:"omitempty,max=64"`
}

type ListOrgUnitQuery struct {
	Status *string `form:"status" binding:"omitempty,oneof=active inactive"`
	Search *string `form:"search"`
	PaginationParams
}

// UpdateOrgUnitRequest — field nil tidak diubah.
type UpdateOrgUnitRequest struct {
	Name   *string `json:"name" binding:"omitempty,max=255"`
	Code   *string `json:"code" binding:"omitempty,max=100"`
	Status *string `json:"status" binding:"omitempty,oneof=active inactive"`
	// Timezone — nama IANA, mis. Asia/Jakarta. "" = ikut company.
	Timezone *string `json:"timezone" binding:"omitempty,max=64"`
}

type BranchIDParam struct {
	BranchID string `uri:"branchId" binding:"required,uuid"`
}

type CompanyIDParam struct {
	CompanyID string `uri:"companyId" binding:"required,uuid"`
}

type BranchResponse struct {
	ID        string `json:"id"`
	CompanyID string `json:"company_id"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	Status    string `json:"status"`
	// Timezone — null = ikut company.
	Timezone  *string   `json:"timezone"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CompanySolutionBranchParam struct {
	CompanyID  string `uri:"companyId" binding:"required,uuid"`
	SolutionID string `uri:"solutionId" binding:"required,uuid"`
	BranchID   string `uri:"branchId" binding:"required,uuid"`
}

type ListSolutionBranchQuery struct {
	// Active — true: hanya cabang yang aktif di solution; false: hanya yang tidak aktif.
	Active *bool   `form:"active"`
	Status *string `form:"status" binding:"omitempty,oneof=active inactive"`
	Search *string `form:"search"`
	PaginationParams
}

// SolutionBranchResponse — cabang company beserta keadaannya di solution. Solution yang tidak membatasi
// cabang: semua cabang active = true tanpa activated_at.
type SolutionBranchResponse struct {
	BranchID  string `json:"branch_id"`
	CompanyID string `json:"company_id"`
	Name      string `json:"name"`
	Code      string `json:"code"`
	// Status — status cabang di company (active / inactive).
	Status string `json:"status"`
	// Active — cabang boleh dipakai di solution.
	Active      bool       `json:"active"`
	ActivatedAt *time.Time `json:"activated_at"`
	// ActivatedBy — user yang mengaktifkan; null = sistem.
	ActivatedBy *string `json:"activated_by"`
	// Limited — solution membatasi cabang aktif (benefit platform.branches hard).
	Limited bool `json:"limited"`
}
