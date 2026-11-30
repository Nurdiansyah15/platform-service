package role

import (
	"context"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/principal"
	domainerr "platform-service/internal/domain/errors"
	permvo "platform-service/internal/domain/permission/valueobject"
	"platform-service/internal/domain/role/constant"
	"platform-service/internal/domain/role/entity"
	"platform-service/internal/domain/role/event"
	roleservice "platform-service/internal/domain/role/service"
)

// Sync menyamakan role sistem solution dengan katalog yang dikirim solution saat deploy
// (setelah sync permission). Replace-all dan idempotent per version; satu kesalahan menolak
// seluruh sync. Role global manual dan custom role tidak disentuh.
//
// Required — auth: user (platform admin) atau service milik solution | scope: catalog:sync
func (uc *RoleUseCase) Sync(ctx context.Context, actor *principal.Principal, solutionID string, req dto.SyncRolesRequest) (*dto.SyncRolesResponse, error) {
	if !isPlatformAdmin(actor) && (!actor.IsService() || actor.SolutionID != solutionID) {
		return nil, mapRoleDomainError(domainerr.New(constant.CodeRoleSyncForbidden))
	}
	// Role solution console dimiliki seeder.
	consoleID, err := uc.deps.Console.ConsoleSolutionID(ctx)
	if err != nil {
		return nil, mapRoleDomainError(err)
	}
	if solutionID == consoleID {
		return nil, mapRoleDomainError(domainerr.New(constant.CodeRoleSyncForbidden))
	}
	version, err := permvo.NewCatalogVersion(req.Version)
	if err != nil {
		return nil, mapRoleDomainError(err)
	}
	catalog := make([]entity.SystemRoleDefinition, 0, len(req.Roles))
	for _, r := range req.Roles {
		d := entity.SystemRoleDefinition{Code: r.Code, Name: r.Name, Description: r.Description, GrantToCompanyAdmin: r.GrantToCompanyAdmin}
		for _, p := range r.Permissions {
			d.Permissions = append(d.Permissions, entity.PermissionInput{Code: p.Code, ScopeType: p.ScopeType})
		}
		catalog = append(catalog, d)
	}

	resp := &dto.SyncRolesResponse{Version: version.Value()}
	err = uc.deps.Tx.WithTx(ctx, func(ctx context.Context) error {
		sol, err := uc.deps.Solutions.FindByIDForUpdate(ctx, solutionID)
		if err != nil {
			return err
		}
		if sol.HasRoleCatalogVersion(version.Value()) {
			return nil
		}
		if err := uc.syncRoles(ctx, solutionID, catalog, resp); err != nil {
			return err
		}
		sol.SetRoleCatalogVersion(version.Value(), uc.now())
		resp.Changed = true
		return uc.deps.Solutions.Save(ctx, sol)
	})
	if err != nil {
		return nil, mapRoleDomainError(err)
	}
	return resp, nil
}

func (uc *RoleUseCase) syncRoles(ctx context.Context, solutionID string, catalog []entity.SystemRoleDefinition, resp *dto.SyncRolesResponse) error {
	now := uc.now()
	// Dikunci sebelum role lain, urutan yang sama dengan pemberian company_admin.
	hasAdmin, err := uc.deps.CompanyAdmin.LockCompanyAdminRole(ctx)
	if err != nil {
		return err
	}
	existing, err := uc.deps.Roles.ListGlobal(ctx, solutionID)
	if err != nil {
		return err
	}
	plan, err := roleservice.PlanRoleSync(solutionID, existing, catalog, now)
	if err != nil {
		return err
	}

	for _, r := range plan.Removed {
		if err := uc.deps.Roles.Lock(ctx, r.ID); err != nil {
			return err
		}
		inUse, err := uc.deps.Assignments.HasAny(ctx, r.ID)
		if err != nil {
			return err
		}
		if inUse {
			return domainerr.New(constant.CodeRoleInUse)
		}
		r.RemoveBySync(now)
		if err := uc.deps.Roles.Save(ctx, r); err != nil {
			return err
		}
		if err := uc.deps.Outbox.Append(ctx, roleEvent(event.TypeRoleDeleted, r, nil)); err != nil {
			return err
		}
		resp.Removed++
	}

	for _, s := range plan.Roles {
		permsChanged, err := uc.syncRole(ctx, s)
		if err != nil {
			return err
		}
		switch {
		case s.IsNew:
			resp.Created++
		case s.Changed || permsChanged:
			resp.Updated++
		default:
			resp.Unchanged++
		}
		if hasAdmin && s.Role.NeedsCompanyAdminBackfill() {
			if resp.GrantedToCompanyAdmins, err = uc.deps.CompanyAdmin.Backfill(ctx, s.Role, now); err != nil {
				return err
			}
			s.Role.MarkCompanyAdminBackfilled(now)
			if err := uc.deps.Roles.Save(ctx, s.Role); err != nil {
				return err
			}
		}
	}
	return nil
}

// syncRole menyimpan satu role sistem beserta permission-nya.
func (uc *RoleUseCase) syncRole(ctx context.Context, s roleservice.SyncedRole) (permsChanged bool, err error) {
	if !s.IsNew {
		if err := uc.deps.Roles.Lock(ctx, s.Role.ID); err != nil {
			return false, err
		}
	}
	if s.Changed {
		if err := uc.deps.Roles.Save(ctx, s.Role); err != nil {
			return false, err
		}
		eventType := event.TypeRoleUpdated
		if s.IsNew {
			eventType = event.TypeRoleCreated
		}
		if err := uc.deps.Outbox.Append(ctx, roleEvent(eventType, s.Role, nil)); err != nil {
			return false, err
		}
	}
	grants, current, err := uc.resolvePermissions(ctx, s.Role, s.Definition.Permissions)
	if err != nil {
		return false, err
	}
	if s.Role.GrantToCompanyAdmin {
		if err := roleservice.EnsureCompanyAdminGrantable(grants); err != nil {
			return false, err
		}
	}
	if roleservice.SamePermissions(current, grants) {
		return false, nil
	}
	return true, uc.applyPermissions(ctx, s.Role, grants, current)
}

// resolvePermissions memvalidasi permission role terhadap katalog solution.
func (uc *RoleUseCase) resolvePermissions(ctx context.Context, r *entity.Role, in []entity.PermissionInput) ([]entity.PermissionGrant, map[string]string, error) {
	catalog, err := uc.deps.Permissions.ListBySolution(ctx, r.SolutionID)
	if err != nil {
		return nil, nil, err
	}
	scopeTypes, err := uc.deps.ScopeTypes.ListBySolution(ctx, r.SolutionID)
	if err != nil {
		return nil, nil, err
	}
	current, err := uc.deps.RolePermissions.Current(ctx, r.ID)
	if err != nil {
		return nil, nil, err
	}
	grants, err := roleservice.ResolvePermissions(in, catalog, scopeTypes, current)
	if err != nil {
		return nil, nil, err
	}
	return grants, current, nil
}

// applyPermissions mengganti permission role. Scope type baru ditolak bila ada assignment yang
// belum punya nilainya (role sudah dikunci pemanggil).
func (uc *RoleUseCase) applyPermissions(ctx context.Context, r *entity.Role, grants []entity.PermissionGrant, current map[string]string) error {
	if added := roleservice.AddedScopeTypes(current, grants); len(added) > 0 {
		missing, err := uc.deps.Assignments.HasMissingScope(ctx, r.ID, added)
		if err != nil {
			return err
		}
		if missing {
			return domainerr.New(constant.CodeRoleScopeInUse)
		}
	}
	if err := uc.deps.RolePermissions.ReplaceAll(ctx, r.ID, r.SolutionID, grants); err != nil {
		return err
	}
	return uc.deps.Outbox.Append(ctx, roleEvent(event.TypeRolePermissionsChanged, r, grants))
}
