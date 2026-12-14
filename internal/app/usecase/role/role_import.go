package role

import (
	"context"

	"platform-service/internal/domain/role/entity"
	"platform-service/internal/domain/role/event"
)

// CreateCompanyRoleForImport membuat custom role company beserta permission-nya untuk impor solution
// (usecase solutionimport), dengan event yang sama dengan jalur biasa. Dipanggil di dalam transaksi
// impor setelah company dibuat; gate dan hak pelaku diperiksa pemanggil. Permission divalidasi ulang
// lewat ResolvePermissions (katalog, deprecated, allowed_scopes).
func (uc *RoleUseCase) CreateCompanyRoleForImport(ctx context.Context, p entity.NewRoleParams, perms []entity.PermissionInput) (*entity.Role, error) {
	r, err := entity.NewRole(p, uc.now())
	if err != nil {
		return nil, err
	}
	if err := uc.deps.Roles.Save(ctx, r); err != nil {
		return nil, err
	}
	if err := uc.deps.Outbox.Append(ctx, roleEvent(event.TypeRoleCreated, r, nil)); err != nil {
		return nil, err
	}
	if len(perms) == 0 {
		return r, nil
	}
	grants, current, err := uc.resolvePermissions(ctx, r, perms)
	if err != nil {
		return nil, err
	}
	return r, uc.applyPermissions(ctx, r, grants, current)
}
