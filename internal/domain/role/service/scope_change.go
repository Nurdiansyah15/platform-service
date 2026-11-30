package service

import (
	"slices"

	"platform-service/internal/domain/role/entity"
)

// AddedScopeTypes mengembalikan scope_type non-company yang dipakai grants tetapi belum dipakai
// permission role saat ini (current: permission ID → scope_type). Assignment lama belum tentu
// punya nilai untuk scope_type ini.
func AddedScopeTypes(current map[string]string, grants []entity.PermissionGrant) []string {
	seen := map[string]bool{entity.ScopeCompany: true}
	for _, st := range current {
		seen[st] = true
	}
	var out []string
	for _, g := range grants {
		if !seen[g.ScopeType] {
			seen[g.ScopeType] = true
			out = append(out, g.ScopeType)
		}
	}
	slices.Sort(out)
	return out
}
