package dto

import "time"

type CreateCompanyRequest struct {
	Name string `json:"name" binding:"required,max=255"`
	Slug string `json:"slug" binding:"required,max=100"`
	// Timezone — nama IANA, mis. Asia/Jakarta.
	Timezone *string `json:"timezone" binding:"omitempty,max=64"`
}

type ListCompanyQuery struct {
	Status *string `form:"status" binding:"omitempty,oneof=active suspended closed"`
	Search *string `form:"search"`
	PaginationParams
}

// UpdateCompanyRequest — field nil tidak diubah. status hanya boleh diubah platform admin.
type UpdateCompanyRequest struct {
	Name   *string `json:"name" binding:"omitempty,max=255"`
	Slug   *string `json:"slug" binding:"omitempty,max=100"`
	Status *string `json:"status" binding:"omitempty,oneof=active suspended closed"`
	// Timezone — nama IANA, mis. Asia/Jakarta. "" = dikosongkan.
	Timezone *string `json:"timezone" binding:"omitempty,max=64"`
}

type CompanyResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Timezone  *string   `json:"timezone"`
	// MemberCount — jumlah member active (hanya diisi di list).
	MemberCount int `json:"member_count"`
}

// AddCompanyMemberRequest — isi salah satu: user_id, email, phone, atau username (user harus sudah terdaftar).
type AddCompanyMemberRequest struct {
	UserID   *string `json:"user_id" binding:"omitempty,uuid"`
	Email    *string `json:"email" binding:"omitempty,max=255"`
	Phone    *string `json:"phone" binding:"omitempty,max=30"`
	Username *string `json:"username" binding:"omitempty,max=50"`
	// Status — hanya platform admin yang boleh langsung active; selain itu selalu invited.
	Status string `json:"status" binding:"omitempty,oneof=active invited"`
}

// CreateCompanyUserRequest — buat akun user baru sekaligus menjadikannya member company.
type CreateCompanyUserRequest struct {
	Name string `json:"name" binding:"required,max=255"`
	// Email, Phone, Username — minimal satu.
	Email    *string `json:"email" binding:"omitempty,max=255"`
	Phone    *string `json:"phone" binding:"omitempty,max=30"`
	Username *string `json:"username" binding:"omitempty,max=50"`
	// Password opsional: tanpa password, respons memuat tautan aktivasi.
	Password string `json:"password" binding:"omitempty,max=72"`
	// ActivationDelivery — link (default, diserahkan admin) | email.
	ActivationDelivery string `json:"activation_delivery" binding:"omitempty,oneof=link email"`
	// Status member: active (default) atau invited.
	Status string `json:"status" binding:"omitempty,oneof=active invited"`
}

type ListCompanyMemberQuery struct {
	Status *string `form:"status" binding:"omitempty,oneof=invited active suspended inactive"`
	Search *string `form:"search"`
	// UserIDs — diulang (user_ids=a&user_ids=b); tanpa limit, semua hasil dikembalikan sekaligus.
	UserIDs []string `form:"user_ids" binding:"omitempty,max=100,dive,uuid"`
	PaginationParams
}

type CompanyMemberResponse struct {
	CompanyID string    `json:"company_id"`
	UserID    string    `json:"user_id"`
	Email     *string   `json:"email"`
	Phone     *string   `json:"phone"`
	Username  *string   `json:"username"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	JoinedAt  time.Time `json:"joined_at"`
	// InvitationExpiresAt — batas waktu undangan (hanya saat invited).
	InvitationExpiresAt *time.Time `json:"invitation_expires_at"`
	// HasPassword — false = akun belum diaktivasi.
	HasPassword bool `json:"has_password"`
	// RoleCount — jumlah role assignment member di company (semua solution; hanya diisi di list).
	RoleCount int `json:"role_count"`
}

type CompanyMemberParam struct {
	CompanyID string `uri:"companyId" binding:"required,uuid"`
	UserID    string `uri:"userId" binding:"required,uuid"`
}

// UpdateCompanyMemberRequest — status inactive = member dikeluarkan (role assignment ikut dihapus).
type UpdateCompanyMemberRequest struct {
	Status string `json:"status" binding:"required,oneof=invited active suspended inactive"`
}

// MemberCandidateQuery — pencarian user terdaftar untuk ditambahkan sebagai member.
type MemberCandidateQuery struct {
	Search string `form:"search" binding:"required,min=3,max=100"`
}

// MemberCandidateResponse — data minimal user (tanpa status / flag admin).
type MemberCandidateResponse struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Email    *string `json:"email"`
	Username *string `json:"username"`
}

type CompanySummaryResponse struct {
	Members struct {
		Active    int `json:"active"`
		Invited   int `json:"invited"`
		Inactive  int `json:"inactive"`
		Suspended int `json:"suspended"`
	} `json:"members"`
	Branches        int `json:"branches"`
	CustomRoles     int `json:"custom_roles"`
	RoleAssignments int `json:"role_assignments"`
}

// ActivationResponse — tautan membuat password pertama. Link hanya tampil sekali (delivery link).
type ActivationResponse struct {
	Delivery  string    `json:"delivery"`
	Link      *string   `json:"link"`
	ExpiresAt time.Time `json:"expires_at"`
}

// MemberActivationResponse — activation null bila akun sudah punya password.
type MemberActivationResponse struct {
	CompanyMemberResponse
	Activation *ActivationResponse `json:"activation"`
}

type ResendInvitationRequest struct {
	// Delivery — link (default) | email; hanya untuk akun tanpa password.
	Delivery string `json:"delivery" binding:"omitempty,oneof=link email"`
}

// InvitationResponse — undangan yang menunggu jawaban user.
type InvitationResponse struct {
	Company struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Slug string `json:"slug"`
	} `json:"company"`
	InvitedBy *string    `json:"invited_by"`
	InvitedAt *time.Time `json:"invited_at"`
	ExpiresAt *time.Time `json:"expires_at"`
	// Expired — tidak bisa diterima lagi; minta pengelola company mengirim ulang.
	Expired bool `json:"expired"`
}
