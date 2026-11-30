package valueobject

import (
	"regexp"
	"strings"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
)

// Phone — nomor telepon E.164 (mis. +6281234567890). Nilai nol = tidak diisi.
type Phone struct {
	value string
}

var (
	phonePattern   = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
	phoneSeparator = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "", "\u00a0", "")
)

// NewPhone menormalkan nomor ke E.164. callingCode = kode negara default tanpa "+" (mis. "62"):
// 0812…, 62812…, +62812…, +62 0812…, dan 0062812… menghasilkan nomor yang sama.
func NewPhone(raw, callingCode string) (Phone, error) {
	v := phoneSeparator.Replace(strings.TrimSpace(raw))
	switch {
	case strings.HasPrefix(v, "+"):
	case strings.HasPrefix(v, "00"):
		v = "+" + v[2:]
	case strings.HasPrefix(v, "0"):
		v = "+" + callingCode + v[1:]
	case strings.HasPrefix(v, callingCode):
		v = "+" + v
	default:
		return Phone{}, domainerr.New(constant.CodeUserPhoneInvalid)
	}
	// Awalan 0 domestik sering ikut tertulis setelah kode negara.
	if local, ok := strings.CutPrefix(v, "+"+callingCode); ok {
		v = "+" + callingCode + strings.TrimPrefix(local, "0")
	}
	return PhoneFromE164(v)
}

// PhoneFromE164 menerima nomor yang sudah berbentuk E.164 (mis. dari database).
func PhoneFromE164(v string) (Phone, error) {
	if !phonePattern.MatchString(v) {
		return Phone{}, domainerr.New(constant.CodeUserPhoneInvalid)
	}
	return Phone{value: v}, nil
}

func (p Phone) Value() string { return p.value }

// Ptr — nil bila tidak diisi.
func (p Phone) Ptr() *string { return optional(p.value) }
