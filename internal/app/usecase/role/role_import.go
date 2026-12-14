package role

import (
	"context"

	"platform-service/internal/domain/role/constant"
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

// LoadCompanyRoleForImport mengunci role lalu memuatnya beserta permission saat ini ({code: scope_type})
// (per code permission) untuk jalan ulang impor. Role terhapus → CodeRoleNotFound.
func (uc *RoleUseCase) LoadCompanyRoleForImport(ctx context.Context, roleID string) (*entity.Role, map[string]string, error) {
	if err := uc.deps.Roles.Lock(ctx, roleID); err != nil {
		return nil, nil, err
	}
	r, err := uc.deps.Roles.FindByID(ctx, roleID)
	if err != nil {
		return nil, nil, err
	}
	current, err := uc.deps.RolePermissions.Current(ctx, roleID)
	if err != nil {
		return nil, nil, err
	}
	catalog, err := uc.deps.Permissions.ListBySolution(ctx, r.SolutionID)
	if err != nil {
		return nil, nil, err
	}
	codes := make(map[string]string, len(catalog))
	for _, p := range catalog {
		codes[p.ID] = p.Code.Value()
	}
	byCode := make(map[string]string, len(current))
	for id, scope := range current {
		byCode[codes[id]] = scope
	}
	return r, byCode, nil
}

// UpdateCompanyRoleForImport menerapkan perubahan role hasil impor (role sudah dikunci
// LoadCompanyRoleForImport): nama / deskripsi yang tidak nil (deskripsi "" = dikosongkan), permission bila perms
// tidak nil. Event sama dengan jalur biasa.
func (uc *RoleUseCase) UpdateCompanyRoleForImport(ctx context.Context, r *entity.Role, name, description *string, perms []entity.PermissionInput) error {
	if name != nil || description != nil {
		if err := r.Update(name, description, uc.now()); err != nil {
			return err
		}
		if err := uc.deps.Roles.Save(ctx, r); err != nil {
			return err
		}
		if err := uc.deps.Outbox.Append(ctx, roleEvent(event.TypeRoleUpdated, r, nil)); err != nil {
			return err
		}
	}
	if perms == nil {
		return nil
	}
	if err := r.EnsureEditable(); err != nil {
		return err
	}
	grants, current, err := uc.resolvePermissions(ctx, r, perms)
	if err != nil {
		return err
	}
	return uc.applyPermissions(ctx, r, grants, current)
}

// DeleteCompanyRoleForImport menghapus custom role hasil impor yang dibatalkan (revert) seperti jalur
// biasa: soft delete, assignment role ikut dihapus, event role.deleted. Role dikunci lebih dulu; sudah
// terhapus = false.
func (uc *RoleUseCase) DeleteCompanyRoleForImport(ctx context.Context, roleID string) (bool, error) {
	if err := uc.deps.Roles.Lock(ctx, roleID); err != nil {
		if isDomainCode(err, constant.CodeRoleNotFound) {
			return false, nil
		}
		return false, err
	}
	r, err := uc.deps.Roles.FindByID(ctx, roleID)
	switch {
	case isDomainCode(err, constant.CodeRoleNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	if err := r.Delete(uc.now()); err != nil {
		return false, err
	}
	if err := uc.deps.Roles.Save(ctx, r); err != nil {
		return false, err
	}
	if err := uc.deps.Assignments.DeleteByRole(ctx, r.ID); err != nil {
		return false, err
	}
	return true, uc.deps.Outbox.Append(ctx, roleEvent(event.TypeRoleDeleted, r, nil))
}
