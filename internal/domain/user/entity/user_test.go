package entity_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/valueobject"
	"platform-service/internal/testhelper"
)

func withEmail(t *testing.T, raw string) entity.Identifiers {
	t.Helper()
	e, err := valueobject.NewEmail(raw)
	require.NoError(t, err)
	return entity.Identifiers{Email: e}
}

func TestNewEmail_Invalid(t *testing.T) {
	for _, raw := range []string{"", "budi.example.com", "Budi <budi@example.com>", "budi@localhost"} {
		_, err := valueobject.NewEmail(raw)
		testhelper.AssertDomainError(t, err, constant.CodeUserEmailInvalid)
	}
}

func TestNewUser_Valid(t *testing.T) {
	u, err := entity.NewUser(entity.NewUserParams{Identifiers: withEmail(t, "  Budi@Example.COM "), Name: " Budi "}, time.Now())

	require.NoError(t, err)
	assert.Equal(t, "budi@example.com", u.Email.Value())
	assert.Equal(t, "Budi", u.Name)
	assert.True(t, u.IsActive())
	assert.False(t, u.HasPassword())
	assert.False(t, u.IsPlatformAdmin)
}

func TestNewUser_Invalid(t *testing.T) {
	tests := []struct {
		name   string
		params entity.NewUserParams
		want   domainerr.Code
	}{
		{"tanpa identifier", entity.NewUserParams{Name: "X"}, constant.CodeUserIdentifierRequired},
		{"name kosong", entity.NewUserParams{Identifiers: withEmail(t, "budi@example.com"), Name: " "}, constant.CodeUserNameInvalid},
		{"status tidak dikenal", entity.NewUserParams{Identifiers: withEmail(t, "budi@example.com"), Name: "X", Status: "banned"}, constant.CodeUserStatusInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := entity.NewUser(tt.params, time.Now())
			testhelper.AssertDomainError(t, err, tt.want)
		})
	}
}
