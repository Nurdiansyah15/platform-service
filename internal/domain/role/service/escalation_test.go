package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"platform-service/internal/domain/role/entity"
	"platform-service/internal/domain/role/service"
)

func TestEscalations(t *testing.T) {
	current := map[string]string{"p1": "company", "p2": "branch"}
	for name, tc := range map[string]struct {
		id, scope string
		want      bool
	}{
		"tetap":                   {"p2", "branch", false},
		"menyempit dari company":  {"p1", "branch", false},
		"company ke scope custom": {"p1", "unit", false},
		"melebar ke company":      {"p2", "company", true},
		"pindah scope":            {"p2", "unit", true},
		"baru":                    {"p3", "branch", true},
	} {
		got := service.Escalations(current, []entity.PermissionGrant{{PermissionID: tc.id, ScopeType: tc.scope}})
		assert.Equal(t, tc.want, len(got) == 1, name)
	}
	assert.Empty(t, service.Escalations(current, nil), "mengosongkan role")
}
