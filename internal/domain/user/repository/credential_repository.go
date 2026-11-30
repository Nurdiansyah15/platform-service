package repository

import (
	"context"
	"time"

	"platform-service/internal/domain/user/entity"
)

// PasswordHistoryRepository menyimpan hash password yang pernah dipakai.
type PasswordHistoryRepository interface {
	// Add mencatat hash lalu menyisakan `keep` hash terbaru.
	Add(ctx context.Context, userID, hash string, keep int, now time.Time) error
	ListRecent(ctx context.Context, userID string, limit int) ([]string, error)
}

// UserTokenRepository menyimpan token sekali pakai (hanya hash).
type UserTokenRepository interface {
	// Create membatalkan token hidup dengan tujuan sama lalu menyimpan yang baru. Baris user harus
	// sudah dikunci pemanggil.
	Create(ctx context.Context, t *entity.UserToken) error
	// FindValid — token belum dipakai & belum kedaluwarsa; selain itu CodeUserTokenInvalid.
	FindValid(ctx context.Context, hash string, now time.Time) (*entity.UserToken, error)
	// Consume menandai terpakai secara atomik; kalah balapan / tidak valid → CodeUserTokenInvalid.
	Consume(ctx context.Context, hash string, now time.Time) (*entity.UserToken, error)
	// InvalidateAll membatalkan seluruh token hidup user.
	InvalidateAll(ctx context.Context, userID string, now time.Time) error
}
