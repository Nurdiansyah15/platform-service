package dto

import "time"

type CreateUserRequest struct {
	// Email, Phone, Username — minimal satu.
	Email    *string `json:"email" binding:"omitempty,max=255"`
	Phone    *string `json:"phone" binding:"omitempty,max=30"`
	Username *string `json:"username" binding:"omitempty,max=50"`
	Name     string  `json:"name" binding:"required,max=255"`
	// Password opsional: user tanpa password belum bisa login (mis. menunggu undangan).
	Password        *string `json:"password" binding:"omitempty,max=72"`
	Status          string  `json:"status" binding:"omitempty,oneof=active inactive suspended"`
	IsPlatformAdmin bool    `json:"is_platform_admin"`
}

type UserResponse struct {
	ID              string    `json:"id"`
	Email           *string   `json:"email"`
	Phone           *string   `json:"phone"`
	Username        *string   `json:"username"`
	Name            string    `json:"name"`
	Status          string    `json:"status"`
	IsPlatformAdmin bool      `json:"is_platform_admin"`
	HasPassword     bool      `json:"has_password"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	// EmailVerifiedAt — null = belum terverifikasi.
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
	// Locale — bahasa pilihan user (id | en); null = mengikuti bahasa request (Accept-Language).
	Locale *string `json:"locale" enums:"id,en"`
}

type UserIDParam struct {
	UserID string `uri:"userId" binding:"required,uuid"`
}

type ListUserQuery struct {
	Status          *string `form:"status" binding:"omitempty,oneof=active inactive suspended"`
	IsPlatformAdmin *bool   `form:"is_platform_admin"`
	Search          *string `form:"search"`
	PaginationParams
}

// UpdateUserRequest — field nil tidak diubah. password = reset password oleh admin.
type UpdateUserRequest struct {
	// Email, Phone, Username — "" = dikosongkan (minimal satu tetap terisi).
	Email           *string `json:"email" binding:"omitempty,max=255"`
	Phone           *string `json:"phone" binding:"omitempty,max=30"`
	Username        *string `json:"username" binding:"omitempty,max=50"`
	Name            *string `json:"name" binding:"omitempty,max=255"`
	Password        *string `json:"password" binding:"omitempty,max=72"`
	IsPlatformAdmin *bool   `json:"is_platform_admin"`
}

type UpdateUserStatusRequest struct {
	Status string `json:"status" binding:"required,oneof=active inactive suspended"`
}

// UpdateMeRequest — user mengubah datanya sendiri. Ganti password atau email wajib menyertakan current_password.
type UpdateMeRequest struct {
	Name     *string `json:"name" binding:"omitempty,max=255"`
	Password *string `json:"password" binding:"omitempty,max=72"`
	// Email — alamat baru aktif setelah dikonfirmasi lewat tautan yang dikirim ke sana.
	Email *string `json:"email" binding:"omitempty,min=1,max=255"`
	// Phone & Username — "" = dikosongkan (minimal satu identifier tetap terisi).
	Phone           *string `json:"phone" binding:"omitempty,max=30"`
	Username        *string `json:"username" binding:"omitempty,max=50"`
	CurrentPassword *string `json:"current_password" binding:"required_with=Password Email,omitempty,max=72"`
	// Locale — bahasa console & email (id | en); "" = dihapus. Tidak memerlukan current_password.
	Locale *string `json:"locale" binding:"omitempty,oneof='' id en"`
}

// OnlyLocale — permintaan hanya mengganti bahasa pilihan.
func (r UpdateMeRequest) OnlyLocale() bool {
	return r.Locale != nil && r.Name == nil && r.Password == nil && r.Email == nil && r.Phone == nil &&
		r.Username == nil && r.CurrentPassword == nil
}

type UpdateMeResponse struct {
	UserResponse
	// PendingEmail — email baru yang menunggu konfirmasi (hanya diisi saat baru diminta).
	PendingEmail *string `json:"pending_email"`
}

// UpdateIdentifiersRequest — nil = tidak diubah, "" = dikosongkan.
type UpdateIdentifiersRequest struct {
	Email    *string `json:"email" binding:"omitempty,max=255"`
	Phone    *string `json:"phone" binding:"omitempty,max=30"`
	Username *string `json:"username" binding:"omitempty,max=50"`
}

type IdentifiersResponse struct {
	UserID          string     `json:"user_id"`
	Email           *string    `json:"email"`
	Phone           *string    `json:"phone"`
	Username        *string    `json:"username"`
	EmailVerifiedAt *time.Time `json:"email_verified_at"`
}

type UserMembershipResponse struct {
	CompanyID     string    `json:"company_id"`
	CompanyName   string    `json:"company_name"`
	CompanySlug   string    `json:"company_slug"`
	CompanyStatus string    `json:"company_status"`
	MemberStatus  string    `json:"member_status"`
	JoinedAt      time.Time `json:"joined_at"`
}

type UserDetailResponse struct {
	UserResponse
	Memberships []UserMembershipResponse `json:"memberships"`
}
