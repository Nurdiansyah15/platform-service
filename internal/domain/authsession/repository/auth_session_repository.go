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
	// SaveRotation juga menyimpan previousHash ke riwayat untuk deteksi pemakaian ulang.
	// FindRotatedToken mencari hash di riwayat itu; nil bila tidak ada.
	FindRotatedToken(ctx context.Context, hash string) (*entity.RotatedToken, error)
	// FindByIDForShare mengunci baris sesi sampai transaksi selesai, agar pencabutan menunggu.
	FindByIDForShare(ctx context.Context, id string) (*entity.AuthSession, error)
	// RevokeTree mencabut sesi dan semua turunan SSO-nya; mengembalikan ID yang dicabut.
	RevokeTree(ctx context.Context, sessionID string, now time.Time) ([]string, error)
	// RevokeByUser mencabut semua sesi user kecuali keepSessionID (boleh kosong) dan induknya.
	RevokeByUser(ctx context.Context, userID, keepSessionID string, now time.Time) ([]string, error)
}
