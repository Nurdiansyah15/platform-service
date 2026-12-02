package service

import (
	"context"

	"platform-service/internal/domain/authz/constant"
	"platform-service/internal/domain/authz/entity"
	"platform-service/internal/domain/authz/valueobject"
	domainerr "platform-service/internal/domain/errors"
	orgservice "platform-service/internal/domain/organization/service"
)

// PermissionAt — satu permission yang akan diberikan beserta scope berlakunya.
type PermissionAt struct {
	Code  string
	Scope entity.CheckScope
}

// AssignmentScope — scope tempat permission ber-scopeType berlaku bila role diberikan dengan
// nilai values. Induk cabang scope custom tidak diketahui, sehingga hanya tercakup grant level
// company atau grant dengan nilai yang sama.
func AssignmentScope(companyID, scopeType string, values map[string]string) entity.CheckScope {
	st := valueobject.ScopeType(scopeType)
	if st == valueobject.ScopeCompany {
		return CompanyScope(companyID)
	}
	return entity.CheckScope{Scope: valueobject.Scope{Type: st, ID: values[scopeType]}, CompanyID: companyID}
}

// EnsureCanGrant mencegah eskalasi hak: token user hanya boleh memberikan permission solution
// yang juga ia pegang pada scope yang mencakup. Dikecualikan: platform admin, token service,
// dan pemegang seluruh permission platform pada adminScope — kecuali permission platform
// AdminOnly, yang tetap wajib dipegang pemberi. Melanggar → CodeGrantNotHeld.
func (p *CompanyAdminPolicy) EnsureCanGrant(ctx context.Context, a orgservice.Accessor, companyID, solutionID string,
	adminScope entity.CheckScope, perms []PermissionAt) error {
	if a.IsPlatformAdmin || a.ServiceSolutionID != "" || len(perms) == 0 {
		return nil
	}
	consoleID, err := p.console.ConsoleSolutionID(ctx)
	if err != nil {
		return err
	}
	full, err := p.holdsAllPlatformPermissions(ctx, a.UserID, companyID, consoleID, adminScope)
	if err != nil {
		return err
	}
	if full {
		if solutionID != consoleID {
			return nil
		}
		var adminOnly []PermissionAt
		for _, need := range perms {
			if constant.IsAdminOnlyPlatformPermission(need.Code) {
				adminOnly = append(adminOnly, need)
			}
		}
		if perms = adminOnly; len(perms) == 0 {
			return nil
		}
	}
	grants, err := p.grants.Grants(ctx, companyID, a.UserID, solutionID)
	if err != nil {
		return err
	}
	for _, need := range perms {
		if ok, _ := Evaluate(grants, need.Code, need.Scope); !ok {
			return domainerr.New(constant.CodeGrantNotHeld)
		}
	}
	return nil
}

// CoversGrants — user memegang setiap grant (hak user lain di company yang sama) pada scope yang
// mencakup. Company yang tidak active membuat user tidak memegang hak apa pun.
func (p *CompanyAdminPolicy) CoversGrants(ctx context.Context, userID, companyID string, held []entity.SolutionGrant) (bool, error) {
	own := map[string][]entity.Grant{}
	for _, h := range held {
		grants, loaded := own[h.SolutionID]
		if !loaded {
			var err error
			if grants, err = p.grants.Grants(ctx, companyID, userID, h.SolutionID); err != nil {
				return false, err
			}
			own[h.SolutionID] = grants
		}
		scope := entity.CheckScope{Scope: h.Grant.Scope, CompanyID: companyID}
		if ok, _ := Evaluate(grants, h.Grant.PermissionCode, scope); !ok {
			return false, nil
		}
	}
	return true, nil
}

func (p *CompanyAdminPolicy) holdsAllPlatformPermissions(ctx context.Context, userID, companyID, consoleID string, scope entity.CheckScope) (bool, error) {
	grants, err := p.grants.Grants(ctx, companyID, userID, consoleID)
	if err != nil {
		return false, err
	}
	for _, perm := range constant.PlatformPermissions {
		if perm.AdminOnly {
			continue
		}
		if ok, _ := Evaluate(grants, perm.Code, scope); !ok {
			return false, nil
		}
	}
	return true, nil
}
