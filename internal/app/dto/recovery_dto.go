package dto

import "time"

type PasswordPolicyResponse struct {
	MinLength int `json:"min_length"`
	MaxBytes  int `json:"max_bytes"`
	// PassphraseMinLength — mulai panjang ini, gabungan huruf & angka/simbol tidak diwajibkan.
	PassphraseMinLength int `json:"passphrase_min_length"`
	// History — jumlah password terakhir yang tidak boleh dipakai ulang.
	History int `json:"history"`
	// RegistrationOpen — pendaftaran mandiri dibuka.
	RegistrationOpen bool `json:"registration_open"`
}

type ForgotPasswordRequest struct {
	Identifier string `json:"identifier" binding:"required,max=255"`
	// Solution — code solution asal (opsional): nama di email dan tombol kembali.
	Solution string `json:"solution" binding:"max=100"`
}

type RegisterRequest struct {
	Email string `json:"email" binding:"required,max=255"`
	// Solution — code solution asal (opsional): nama di email dan tombol kembali.
	Solution string `json:"solution" binding:"max=100"`
}

type CompleteRegistrationRequest struct {
	Token    string `json:"token" binding:"required,max=200"`
	Name     string `json:"name" binding:"required,max=255"`
	Password string `json:"password" binding:"required,max=72"`
}

// RegistrationResponse — return_url = launch_url solution asal pendaftaran (boleh null).
type RegistrationResponse struct {
	UserID    string  `json:"user_id"`
	Email     string  `json:"email"`
	ReturnURL *string `json:"return_url"`
}

type ResetPasswordRequest struct {
	Token       string `json:"token" binding:"required,max=200"`
	NewPassword string `json:"new_password" binding:"required,max=72"`
}

// ResetPasswordResponse — return_url = launch_url solution asal permintaan (boleh null).
type ResetPasswordResponse struct {
	ReturnURL *string `json:"return_url"`
}

type VerifyEmailRequest struct {
	Token string `json:"token" binding:"required,max=200"`
}

type CompanyPasswordResetRequest struct {
	// Delivery — link (diserahkan admin ke user) | email (butuh email terverifikasi).
	Delivery string `json:"delivery" binding:"required,oneof=link email"`
}

type CompanyPasswordResetResponse struct {
	Delivery string `json:"delivery"`
	// Link hanya tampil sekali, untuk delivery link.
	Link      *string   `json:"link"`
	ExpiresAt time.Time `json:"expires_at"`
}
