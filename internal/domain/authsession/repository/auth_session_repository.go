package repository

import (
	"context"
	"time"

	"platform-service/internal/domain/authsession/entity"
)

type AuthSessionRepository interface {
	Create(ctx context.Context, s *entity.AuthSession) error
	FindByID(ctx context.Context, id string) (*entity.AuthSession, error)
	FindByRefreshTokenHash(ctx context.Context, hash string) (*entity.AuthSession, error)
	// SaveRotation menyimpan hasil Rotate / SwitchCompany (hash, expiry, last_used_at,
	// company_id) hanya bila refresh_token_hash & company_id di DB masih previousHash &
	// previousCompanyID (compare-and-swap). Kalah balapan → CodeSessionRotationConflict.
	SaveRotation(ctx context.Context, s *entity.AuthSession, previousHash string, previousCompanyID *string) error
	// DetachCompany melepas sesi yang belum dicabut dari company (cid lama langsung ditolak).
	// userID nil = sesi semua user di company itu.
	DetachCompany(ctx context.Context, companyID string, userID *string) error
	SaveRevocation(ctx context.Context, s *entity.AuthSession) error
	// RevokeChildren mencabut semua sesi aktif yang dibuat lewat SSO dari sesi parentID.
	RevokeChildren(ctx context.Context, parentID string, now time.Time) error
}
