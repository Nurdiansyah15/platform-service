package dto

import "time"

type PasswordPolicyResponse struct {
	MinLength int `json:"min_length"`
	MaxBytes  int `json:"max_bytes"`
	// PassphraseMinLength — mulai panjang ini, gabungan huruf & angka/simbol tidak diwajibkan.
	PassphraseMinLength int `json:"passphrase_min_length"`
	// History — jumlah password terakhir yang tidak boleh dipakai ulang.
	History int `json:"history"`
}

type ForgotPasswordRequest struct {
	Identifier string `json:"identifier" binding:"required,max=255"`
	// Solution — code solution asal (opsional): nama di email dan tombol kembali.
	Solution string `json:"solution" binding:"max=100"`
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
