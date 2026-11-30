package repository

import (
	"context"
	"time"

	"platform-service/internal/domain/user/entity"
)

// EmailRegistrationRepository menyimpan pendaftaran mandiri yang menunggu konfirmasi.
type EmailRegistrationRepository interface {
	// Create menambah pendaftaran tanpa membatalkan tautan lama, agar orang lain tidak dapat
	// membatalkan tautan pemilik email dengan mendaftar berulang.
	Create(ctx context.Context, r *entity.EmailRegistration) error
	// FindValid — tidak ada / kedaluwarsa → CodeUserTokenInvalid.
	FindValid(ctx context.Context, hash string, now time.Time) (*entity.EmailRegistration, error)
	// Consume menghapus pendaftaran secara atomik beserta semua pendaftaran email yang sama; kalah
	// balapan / tidak valid → CodeUserTokenInvalid.
	Consume(ctx context.Context, hash string, now time.Time) (*entity.EmailRegistration, error)
}
