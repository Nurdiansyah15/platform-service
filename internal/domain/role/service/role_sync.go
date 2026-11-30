package service

import (
	"slices"
	"strings"
	"time"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/role/constant"
	"platform-service/internal/domain/role/entity"
)

// SyncedRole — satu role sistem hasil perencanaan sync beserta definisinya.
type SyncedRole struct {
	Role       *entity.Role
	Definition entity.SystemRoleDefinition
	IsNew      bool
	// Changed — atribut role berubah (permission dibandingkan terpisah).
	Changed bool
}

// RoleSyncPlan adalah rencana sync role sistem satu solution.
type RoleSyncPlan struct {
	// Roles terurut agar role yang melepas grant_to_company_admin disimpan lebih dulu (hanya
	// satu role per solution yang boleh memilikinya).
	Roles []SyncedRole
	// Removed — role sistem yang tidak ada lagi di katalog.
	Removed []*entity.Role
}

// PlanRoleSync membandingkan role global solution dengan katalog role sistem. Role global
// manual tidak disentuh; code yang bentrok dengannya → CodeRoleSourceConflict.
func PlanRoleSync(solutionID string, existing []*entity.Role, catalog []entity.SystemRoleDefinition, now time.Time) (*RoleSyncPlan, error) {
	byCode := make(map[string]*entity.Role, len(existing))
	for _, r := range existing {
		byCode[r.Code.Value()] = r
	}

	plan := &RoleSyncPlan{}
	seen := map[string]bool{}
	granted := false
	for _, d := range catalog {
		code := strings.TrimSpace(d.Code)
		if seen[code] {
			return nil, domainerr.New(constant.CodeRoleCodeRepeated)
		}
		seen[code] = true
		if d.GrantToCompanyAdmin {
			if granted {
				return nil, domainerr.New(constant.CodeRoleCompanyAdminGrantInvalid)
			}
			granted = true
		}

		r, ok := byCode[code]
		if !ok {
			created, err := entity.NewSystemRole(solutionID, d, now)
			if err != nil {
				return nil, err
			}
			plan.Roles = append(plan.Roles, SyncedRole{Role: created, Definition: d, IsNew: true, Changed: true})
			continue
		}
		if !r.IsSystem {
			return nil, domainerr.New(constant.CodeRoleSourceConflict)
		}
		changed, err := r.ApplySync(d, now)
		if err != nil {
			return nil, err
		}
		plan.Roles = append(plan.Roles, SyncedRole{Role: r, Definition: d, Changed: changed})
	}
	for _, r := range existing {
		if r.IsSystem && !seen[r.Code.Value()] {
			plan.Removed = append(plan.Removed, r)
		}
	}
	slices.SortStableFunc(plan.Roles, func(a, b SyncedRole) int {
		switch {
		case a.Role.GrantToCompanyAdmin == b.Role.GrantToCompanyAdmin:
			return 0
		case b.Role.GrantToCompanyAdmin:
			return -1
		default:
			return 1
		}
	})
	return plan, nil
}

// SamePermissions — grants identik dengan permission role saat ini.
func SamePermissions(current map[string]string, grants []entity.PermissionGrant) bool {
	if len(current) != len(grants) {
		return false
	}
	for _, g := range grants {
		if st, ok := current[g.PermissionID]; !ok || st != g.ScopeType {
			return false
		}
	}
	return true
}

// EnsureCompanyAdminGrantable — role yang otomatis diberikan ke company_admin hanya boleh berisi
// permission ber-scope company, karena pemberian otomatis tidak punya nilai scope lain.
func EnsureCompanyAdminGrantable(grants []entity.PermissionGrant) error {
	for _, g := range grants {
		if g.ScopeType != entity.ScopeCompany {
			return domainerr.New(constant.CodeRoleCompanyAdminGrantInvalid)
		}
	}
	return nil
}
