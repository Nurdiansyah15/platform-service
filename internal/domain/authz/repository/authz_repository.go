package repository

import (
	"context"

	"platform-service/internal/domain/authz/entity"
)

type RoleAssignmentRepository interface {
	// Create menyimpan assignment. Kombinasi user+role+company+scope_values sudah ada → CodeAssignmentDuplicate.
	Create(ctx context.Context, a *entity.RoleAssignment) error
	// CreateIfAbsent seperti Create, tetapi kombinasi yang sudah ada mengembalikan false
	// tanpa membatalkan transaksi.
	CreateIfAbsent(ctx context.Context, a *entity.RoleAssignment) (bool, error)
	// ListByMember memuat assignment user di company untuk satu solution (beserta ringkasan role).
	ListByMember(ctx context.Context, companyID, userID, solutionID string) ([]*entity.RoleAssignment, error)
	// ListHolders — pasangan company & user pemegang role di semua company.
	ListHolders(ctx context.Context, roleID string) ([]entity.RoleHolder, error)
	// IsLastActiveHolder — user memegang role (member & akun active) dan tidak ada pemegang aktif lain.
	IsLastActiveHolder(ctx context.Context, roleID, companyID, userID string) (bool, error)
	// HasAny — role masih diberikan ke seseorang.
	HasAny(ctx context.Context, roleID string) (bool, error)
	// FindByID memuat assignment beserta ringkasan role-nya. Tidak ada → CodeAssignmentNotFound.
	FindByID(ctx context.Context, id string) (*entity.RoleAssignment, error)
	Delete(ctx context.Context, id string) error
	// DeleteByScope menghapus semua assignment yang nilai scope_type-nya = scopeID (mis. branch dihapus).
	DeleteByScope(ctx context.Context, scopeType, scopeID string) error
	// DeleteByRole menghapus semua assignment role tertentu (role dihapus).
	DeleteByRole(ctx context.Context, roleID string) error
	// HasMissingScope — ada assignment role yang belum punya nilai untuk salah satu scopeTypes.
	HasMissingScope(ctx context.Context, roleID string, scopeTypes []string) (bool, error)
	// DeleteByMember menghapus semua assignment user di company (member dikeluarkan).
	DeleteByMember(ctx context.Context, companyID, userID string) error
}

// GrantReader membaca seluruh permission user di company untuk satu solution
// (assignment → role yang belum dihapus → permission).
type GrantReader interface {
	Grants(ctx context.Context, companyID, userID, solutionID string) ([]entity.Grant, error)
}

// AssignedGrantReader membaca seluruh hak user di company dari semua solution, tanpa melihat
// status company (hak company yang sedang suspended kembali saat company diaktifkan).
type AssignedGrantReader interface {
	AssignedGrants(ctx context.Context, companyID, userID string) ([]entity.SolutionGrant, error)
}

// PermissionGrantReader membaca grant satu permission milik semua member active company untuk
// satu solution, urut nama & ID user. Aturannya sama dengan GrantReader.
type PermissionGrantReader interface {
	PermissionGrants(ctx context.Context, companyID, solutionID, permission string) ([]entity.UserGrant, error)
}
