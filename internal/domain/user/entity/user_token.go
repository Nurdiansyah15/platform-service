package entity

import (
	"time"

	"github.com/google/uuid"
)

type TokenPurpose string

const (
	PurposePasswordReset     TokenPurpose = "password_reset"
	PurposeActivation        TokenPurpose = "activation"
	PurposeEmailVerification TokenPurpose = "email_verification"
	// PurposeEmailChange — email baru (kolom email) menggantikan email akun setelah dikonfirmasi.
	PurposeEmailChange TokenPurpose = "email_change"
)

type TokenDelivery string

const (
	DeliveryEmail TokenDelivery = "email"
	DeliveryLink  TokenDelivery = "link"
)

// UserToken — token sekali pakai milik user. Token mentah tidak disimpan.
type UserToken struct {
	ID           string
	UserID       string
	Purpose      TokenPurpose
	TokenHash    string
	DeliveredVia TokenDelivery
	Email        *string // alamat tujuan (delivery email)
	CompanyID    *string // company penerbit link
	SolutionID   *string // tombol kembali setelah selesai
	// IssuedByUserID — user penerbit link; nil = token service milik SolutionID.
	IssuedByUserID *string
	// AllowPrivileged — penerbit link boleh me-reset pemegang hak apa pun, termasuk role console.
	AllowPrivileged bool
	ExpiresAt       time.Time
	CreatedAt       time.Time
}

func NewUserToken(userID string, purpose TokenPurpose, hash string, ttl time.Duration, now time.Time) *UserToken {
	now = now.UTC()
	return &UserToken{ID: uuid.NewString(), UserID: userID, Purpose: purpose, TokenHash: hash, ExpiresAt: now.Add(ttl), CreatedAt: now}
}
