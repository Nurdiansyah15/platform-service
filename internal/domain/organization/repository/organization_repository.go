package repository

import (
	"context"

	"platform-service/internal/domain/organization/entity"
)

type CompanyRepository interface {
	// Save insert/update. Slug bentrok → CodeCompanySlugDuplicate.
	Save(ctx context.Context, c *entity.Company) error
	FindByID(ctx context.Context, id string) (*entity.Company, error)
	// Lock mengunci baris company sampai transaksi selesai.
	Lock(ctx context.Context, id string) error
	// SlugsWithPrefix — slug yang sudah dipakai: sama dengan base atau berawalan base + "-".
	SlugsWithPrefix(ctx context.Context, base string) ([]string, error)
}

type CompanyMemberRepository interface {
	// Save insert/update keanggotaan (upsert per company_id + user_id).
	Save(ctx context.Context, m *entity.CompanyMember) error
	Find(ctx context.Context, companyID, userID string) (*entity.CompanyMember, error)
	// FindForUpdate seperti Find, tetapi mengunci baris sampai transaksi selesai.
	FindForUpdate(ctx context.Context, companyID, userID string) (*entity.CompanyMember, error)
	// HasOtherMembership — user member di company lain (undangan kedaluwarsa tidak dihitung).
	HasOtherMembership(ctx context.Context, userID, companyID string) (bool, error)
	// HasActiveAccess — user member active dari company yang active.
	HasActiveAccess(ctx context.Context, companyID, userID string) (bool, error)
}

type BranchRepository interface {
	// Save insert/update. Code bentrok dalam company → CodeBranchCodeDuplicate.
	Save(ctx context.Context, b *entity.Branch) error
	// FindByID mengabaikan branch yang sudah di-soft delete.
	FindByID(ctx context.Context, id string) (*entity.Branch, error)
	// FindByCodes — cabang company (tidak terhapus) dengan code yang diminta, per code.
	FindByCodes(ctx context.Context, companyID string, codes []string) (map[string]*entity.Branch, error)
}

// SolutionBranchRepository — cabang aktif per solution ber-batas cabang (tabel solution_branches).
type SolutionBranchRepository interface {
	// Activate menyimpan baris; false bila cabang sudah aktif.
	Activate(ctx context.Context, sb *entity.SolutionBranch) (bool, error)
	// Deactivate menghapus baris; false bila cabang memang tidak aktif.
	Deactivate(ctx context.Context, solutionID, branchID string) (bool, error)
	IsActive(ctx context.Context, solutionID, branchID string) (bool, error)
	// Inactive — ID cabang company (belum dihapus, status active) yang belum aktif di solution, tertua dulu.
	// limit < 0 = semua.
	Inactive(ctx context.Context, companyID, solutionID string, limit int) ([]string, error)
	// RemoveBranch menghapus seluruh baris cabang (cabang dihapus).
	RemoveBranch(ctx context.Context, branchID string) error
	// LiveCompanies — company dengan langganan live di solution.
	LiveCompanies(ctx context.Context, solutionID string) ([]string, error)
	// LimitedSolutions — solution ber-batas cabang yang dilanggan live oleh company.
	LimitedSolutions(ctx context.Context, companyID string) ([]string, error)
}
