package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"platform-service/internal/domain/role/entity"
	"platform-service/internal/domain/role/service"
)

func TestAddedScopeTypes(t *testing.T) {
	grants := func(scopes ...string) []entity.PermissionGrant {
		out := make([]entity.PermissionGrant, 0, len(scopes))
		for _, s := range scopes {
			out = append(out, entity.PermissionGrant{ScopeType: s})
		}
		return out
	}
	assert.Empty(t, service.AddedScopeTypes(nil, grants("company")), "company tidak butuh nilai")
	assert.Empty(t, service.AddedScopeTypes(map[string]string{"p": "branch"}, grants("branch", "company")))
	assert.Equal(t, []string{"branch", "self"},
		service.AddedScopeTypes(map[string]string{"p": "company"}, grants("self", "branch", "self")))
	assert.Empty(t, service.AddedScopeTypes(map[string]string{"p": "branch"}, nil))
}
