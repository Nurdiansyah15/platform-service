package dto

import "time"

type CreateRoleRequest struct {
	Code        string  `json:"code" binding:"required,max=100"`
	Name        string  `json:"name" binding:"required,max=255"`
	Description *string `json:"description"`
}

type ListRoleQuery struct {
	Search *string `form:"search"`
	// Kind — global (termasuk sistem) | custom (milik company). Kosong = semua.
	Kind *string `form:"kind" binding:"omitempty,oneof=global custom"`
	PaginationParams
}

type RoleIDParam struct {
	RoleID string `uri:"roleId" binding:"required,uuid"`
}

type CompanyRoleParam struct {
	CompanyID string `uri:"companyId" binding:"required,uuid"`
	RoleID    string `uri:"roleId" binding:"required,uuid"`
}

// ReplaceRolePermissionsRequest — replace-all: daftar ini menjadi seluruh permission role.
type ReplaceRolePermissionsRequest struct {
	// Permissions — seluruh permission role (replace-all). Kirim [] untuk mengosongkan.
	Permissions []RolePermissionInput `json:"permissions" binding:"required,dive"`
}

// RolePermissionInput — permission pada role beserta scope tempat ia berlaku.
type RolePermissionInput struct {
	Code string `json:"code" binding:"required,max=150"`
	// ScopeType — company (default, seluruh company) | branch | scope type custom solution.
	ScopeType string `json:"scope_type" binding:"omitempty,max=30"`
}

type RoleResponse struct {
	ID          string  `json:"id"`
	SolutionID  string  `json:"solution_id"`
	CompanyID   *string `json:"company_id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Description *string `json:"description"`
	IsSystem    bool    `json:"is_system"`
	// Scope — "system" | "global" | "company".
	Scope string `json:"scope"`
	// GrantToCompanyAdmin — role sistem yang otomatis diberikan ke pemegang company_admin.
	GrantToCompanyAdmin bool      `json:"grant_to_company_admin"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
	// PermissionCount & MemberCount — jumlah permission dan user pemegang role. Dalam konteks
	// company, MemberCount hanya menghitung pemegang di company tersebut.
	PermissionCount int `json:"permission_count"`
	MemberCount     int `json:"member_count"`
}

// UpdateRoleRequest — field nil tidak diubah; description "" = dikosongkan.
type UpdateRoleRequest struct {
	Name        *string `json:"name" binding:"omitempty,max=255"`
	Description *string `json:"description" binding:"omitempty,max=1000"`
}

// RoleHolderResponse — satu assignment role pada user di company.
type RoleHolderResponse struct {
	AssignmentID string            `json:"assignment_id"`
	UserID       string            `json:"user_id"`
	Name         string            `json:"name"`
	Email        *string           `json:"email"`
	Phone        *string           `json:"phone"`
	Username     *string           `json:"username"`
	ScopeValues  map[string]string `json:"scope_values"`
	ScopeLabels  map[string]string `json:"scope_labels"`
	Scopes       []AssignmentScope `json:"scopes"`
	CreatedAt    time.Time         `json:"created_at"`
}

type RolePermissionResponse struct {
	ID          string              `json:"id"`
	Code        string              `json:"code"`
	Name        string              `json:"name"`
	Description *string             `json:"description"`
	Status      string              `json:"status"`
	Group       *PermissionGroupRef `json:"group"`
	// ScopeType — scope tempat permission berlaku untuk role ini.
	ScopeType string `json:"scope_type"`
}

// SyncRolesRequest — seluruh role sistem solution (replace-all).
type SyncRolesRequest struct {
	// Version — versi katalog role; sama dengan versi tersimpan → tidak ada perubahan.
	Version string                 `json:"version" binding:"required,max=50"`
	Roles   []SystemRoleDefinition `json:"roles" binding:"required,max=200,dive"`
}

type SystemRoleDefinition struct {
	Code        string  `json:"code" binding:"required,max=100"`
	Name        string  `json:"name" binding:"required,max=255"`
	Description *string `json:"description" binding:"omitempty,max=1000"`
	// GrantToCompanyAdmin — role otomatis diberikan ke pemegang company_admin (maks. satu role,
	// hanya permission ber-scope company).
	GrantToCompanyAdmin bool                  `json:"grant_to_company_admin"`
	Permissions         []RolePermissionInput `json:"permissions" binding:"required,dive"`
}

type SyncRolesResponse struct {
	Version string `json:"version"`
	// Changed — false bila versi sama dengan versi tersimpan (sync dilewati).
	Changed   bool `json:"changed"`
	Created   int  `json:"created"`
	Updated   int  `json:"updated"`
	Removed   int  `json:"removed"`
	Unchanged int  `json:"unchanged"`
	// GrantedToCompanyAdmins — jumlah pemegang company_admin yang diberi role bertanda
	// grant_to_company_admin (hanya saat role pertama kali ditandai).
	GrantedToCompanyAdmins int `json:"granted_to_company_admins"`
}
