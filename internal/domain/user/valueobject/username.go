package valueobject

import (
	"regexp"
	"strings"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
)

// Username — huruf kecil, diawali huruf, tanpa "@", sehingga tidak bisa menyerupai telepon atau
// email. Nilai nol = tidak diisi.
type Username struct {
	value string
}

var usernamePattern = regexp.MustCompile(`^[a-z][a-z0-9._-]{2,49}$`)

func NewUsername(raw string) (Username, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	if !usernamePattern.MatchString(v) {
		return Username{}, domainerr.New(constant.CodeUserUsernameInvalid)
	}
	return Username{value: v}, nil
}

func (u Username) Value() string { return u.value }

// Ptr — nil bila tidak diisi.
func (u Username) Ptr() *string { return optional(u.value) }

func optional(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
