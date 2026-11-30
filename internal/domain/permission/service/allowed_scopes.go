package service

import (
	"slices"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/permission/constant"
	"platform-service/internal/domain/permission/entity"
	"platform-service/internal/domain/permission/valueobject"
)

// ValidateSyncAllowedScopes memastikan allowed_scopes katalog hanya merujuk company, branch, atau
// scope type solution setelah sync. Scope type manual boleh walau deprecated: perubahan admin
// platform tidak boleh menggagalkan deploy solution.
func ValidateSyncAllowedScopes(catalog []entity.Definition, scopeTypes []*entity.ScopeType) error {
	for _, d := range catalog {
		if err := validateAllowedScopes(d.AllowedScopes, scopeTypes, func(s *entity.ScopeType) bool {
			return s.IsActive() || s.IsManual()
		}); err != nil {
			return err
		}
	}
	return nil
}

// ValidateManualAllowedScopes — seperti ValidateSyncAllowedScopes untuk permission manual: scope
// type deprecated hanya boleh bila sudah ada di daftar sebelumnya (current).
func ValidateManualAllowedScopes(allowed []string, scopeTypes []*entity.ScopeType, current []string) error {
	return validateAllowedScopes(allowed, scopeTypes, func(s *entity.ScopeType) bool {
		return s.IsActive() || slices.Contains(current, s.Code.Value())
	})
}

func validateAllowedScopes(allowed []string, scopeTypes []*entity.ScopeType, usable func(*entity.ScopeType) bool) error {
	for _, code := range allowed {
		if valueobject.IsBuiltinScopeType(code) {
			continue
		}
		if !slices.ContainsFunc(scopeTypes, func(s *entity.ScopeType) bool { return s.Code.Value() == code && usable(s) }) {
			return domainerr.New(constant.CodePermissionScopeUnknown)
		}
	}
	return nil
}
