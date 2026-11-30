package entity

import (
	"time"
)

// SystemRoleDefinition — role sistem dari katalog solution (PUT /solutions/{id}/roles/sync).
type SystemRoleDefinition struct {
	Code        string
	Name        string
	Description *string
	// GrantToCompanyAdmin — role otomatis diberikan ke pemegang company_admin.
	GrantToCompanyAdmin bool
	Permissions         []PermissionInput
}

func NewSystemRole(solutionID string, d SystemRoleDefinition, now time.Time) (*Role, error) {
	r, err := NewRole(NewRoleParams{SolutionID: solutionID, Code: d.Code, Name: d.Name, Description: d.Description}, now)
	if err != nil {
		return nil, err
	}
	r.IsSystem = true
	r.GrantToCompanyAdmin = d.GrantToCompanyAdmin
	return r, nil
}

// ApplySync menyamakan atribut role sistem dengan katalog. Mengembalikan true bila berubah.
func (r *Role) ApplySync(d SystemRoleDefinition, now time.Time) (bool, error) {
	next, err := NewSystemRole(r.SolutionID, d, now)
	if err != nil {
		return false, err
	}
	if r.Name == next.Name && equalOptional(r.Description, next.Description) && r.GrantToCompanyAdmin == next.GrantToCompanyAdmin {
		return false, nil
	}
	r.Name, r.Description, r.GrantToCompanyAdmin = next.Name, next.Description, next.GrantToCompanyAdmin
	r.UpdatedAt = now.UTC()
	return true, nil
}

// RemoveBySync menandai role sistem terhapus karena hilang dari katalog solution.
func (r *Role) RemoveBySync(now time.Time) {
	t := now.UTC()
	r.DeletedAt = &t
	r.UpdatedAt = t
}

// NeedsCompanyAdminBackfill — role ditandai, tetapi belum pernah diberikan ke pemegang
// company_admin yang sudah ada.
func (r *Role) NeedsCompanyAdminBackfill() bool {
	return r.GrantToCompanyAdmin && r.CompanyAdminGrantedAt == nil
}

func (r *Role) MarkCompanyAdminBackfilled(now time.Time) {
	t := now.UTC()
	r.CompanyAdminGrantedAt = &t
}

func equalOptional(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
