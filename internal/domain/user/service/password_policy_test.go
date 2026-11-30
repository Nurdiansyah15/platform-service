package service_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/service"
	"platform-service/internal/testhelper"
)

func TestPasswordPolicy_Validate(t *testing.T) {
	p := service.PasswordPolicy{MinLength: 12}
	for _, ok := range []string{
		"Secret123!abc", "rahasia kuat 1", "ééééééééééé1", strings.Repeat("a", 20), "kuda baterai jepit benar", strings.Repeat("a", 72),
	} {
		assert.NoError(t, p.Validate(ok), ok)
	}
	for _, bad := range []string{
		"", "Secret123!", "hanyahurufya", "123456789012", "!!!!!!!!!!!!", strings.Repeat("a", 73), strings.Repeat("é", 37),
	} {
		testhelper.AssertDomainError(t, p.Validate(bad), constant.CodeUserPasswordInvalid)
	}
}
