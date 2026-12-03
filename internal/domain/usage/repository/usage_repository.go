package repository

import (
	"time"

	"context"

	"platform-service/internal/domain/usage/entity"
)

type UsageRecordRepository interface {
	// Insert menyimpan laporan. Key idempotensi sudah dipakai → CodeUsageDuplicateKey.
	Insert(ctx context.Context, r *entity.UsageRecord) error
	FindByIdempotencyKey(ctx context.Context, solutionID, key string) (*entity.UsageRecord, error)
}

type CompanyUsageRepository interface {
	// AddDelta menambah used secara atomik (upsert) dan mengembalikan hasilnya.
	AddDelta(ctx context.Context, r *entity.UsageRecord, period entity.Period) (*entity.CompanyUsage, error)
	// SetAbsolute menimpa used, kecuali laporan lebih lama dari last_occurred_at.
	SetAbsolute(ctx context.Context, r *entity.UsageRecord, period entity.Period) (*entity.CompanyUsage, error)
	// Get mengembalikan (nil, nil) bila belum ada pemakaian pada periode tersebut.
	Get(ctx context.Context, companyID, benefitID string, periodStart time.Time) (*entity.CompanyUsage, error)
}

// PlatformUsageRepository menghitung pemakaian yang datanya milik platform.
type PlatformUsageRepository interface {
	// Members — member company (termasuk undangan) yang memegang minimal satu role solution.
	Members(ctx context.Context, companyID, solutionID string) (int64, error)
	// Branches — cabang company yang belum dihapus.
	Branches(ctx context.Context, companyID string) (int64, error)
	// IsCounted — user sudah termasuk Members.
	IsCounted(ctx context.Context, companyID, solutionID, userID string) (bool, error)
	// LockSeats menyerialkan perhitungan kursi company + solution sampai transaksi selesai.
	LockSeats(ctx context.Context, companyID, solutionID string) error
	// SeatsEnforced — solution menegakkan batas langganan.
	SeatsEnforced(ctx context.Context, solutionID string) (bool, error)
	// SolutionBranches — cabang company yang aktif di solution: baris solution_branches bila solution
	// menegakkan batas langganan, selain itu seluruh cabang (sama dengan Branches).
	SolutionBranches(ctx context.Context, companyID, solutionID string) (int64, error)
	// LockBranches menyerialkan aktivasi cabang company + solution sampai transaksi selesai.
	LockBranches(ctx context.Context, companyID, solutionID string) error
	// BranchesLimited — solution menegakkan batas langganan dan punya benefit platform.branches hard yang active.
	BranchesLimited(ctx context.Context, solutionID string) (bool, error)
}
