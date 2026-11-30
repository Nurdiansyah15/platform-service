package entity

import (
	"time"

	"github.com/google/uuid"

	"platform-service/internal/domain/user/valueobject"
)

// EmailRegistration — pendaftaran mandiri yang menunggu konfirmasi email. Token mentah tidak disimpan.
type EmailRegistration struct {
	ID         string
	Email      valueobject.Email
	TokenHash  string
	SolutionID *string // tombol kembali setelah selesai
	ExpiresAt  time.Time
	CreatedAt  time.Time
}

func NewEmailRegistration(email valueobject.Email, hash string, solutionID *string, ttl time.Duration, now time.Time) *EmailRegistration {
	now = now.UTC()
	return &EmailRegistration{ID: uuid.NewString(), Email: email, TokenHash: hash, SolutionID: solutionID, ExpiresAt: now.Add(ttl), CreatedAt: now}
}
