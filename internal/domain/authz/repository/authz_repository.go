package repository

import (
	"context"

	"platform-service/internal/domain/authz/entity"
)

type RoleAssignmentRepository interface {
	// Create menyimpan assignment. Kombinasi user+role+company+scope_values sudah ada → CodeAssignmentDuplicate.
	Create(ctx context.Context, a *entity.RoleAssignment) error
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
