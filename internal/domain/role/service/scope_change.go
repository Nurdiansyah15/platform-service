package service

import (
	"slices"

	"platform-service/internal/domain/role/entity"
)

// Escalations mengembalikan permission yang hak aksesnya bertambah dibanding permission role saat
// ini (current: permission ID → scope_type): permission baru, atau yang scope_type-nya berubah
// selain menyempit dari level company.
func Escalations(current map[string]string, grants []entity.PermissionGrant) []entity.PermissionGrant {
	var out []entity.PermissionGrant
	for _, g := range grants {
		prev, attached := current[g.PermissionID]
		if attached && (prev == g.ScopeType || prev == entity.ScopeCompany) {
			continue
		}
		out = append(out, g)
	}
	return out
}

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
