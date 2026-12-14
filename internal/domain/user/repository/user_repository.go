package repository

import (
	"context"

	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/valueobject"
)

type UserRepository interface {
	// Save insert/update. Identifier bentrok → CodeUserEmailDuplicate / PhoneDuplicate / UsernameDuplicate.
	Save(ctx context.Context, u *entity.User) error
	FindByID(ctx context.Context, id string) (*entity.User, error)
	// FindByIDForShare mengunci baris user sampai transaksi selesai, agar perubahan password menunggu.
	FindByIDForShare(ctx context.Context, id string) (*entity.User, error)
	// FindByIDForUpdate mengunci baris user (termasuk dari FK baru, mis. membership) sampai transaksi selesai.
	FindByIDForUpdate(ctx context.Context, id string) (*entity.User, error)
	FindByPhone(ctx context.Context, phone valueobject.Phone) (*entity.User, error)
	FindByUsername(ctx context.Context, username valueobject.Username) (*entity.User, error)
	FindByEmail(ctx context.Context, email string) (*entity.User, error)
	// FindByIdentifiers — semua user yang email, telepon, atau username-nya ada di daftar (satu
	// query; dipakai impor massal). Nilai harus sudah dinormalisasi value object (email huruf kecil,
	// telepon E.164, username huruf kecil). Urutan hasil tidak ditentukan.
	FindByIdentifiers(ctx context.Context, emails, phones, usernames []string) ([]*entity.User, error)
	// SetLastCompany mencatat company yang terakhir dipilih; LastCompany nil bila belum pernah.
	SetLastCompany(ctx context.Context, userID, companyID string) error
	LastCompany(ctx context.Context, userID string) (*string, error)
}
