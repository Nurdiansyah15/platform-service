// Package service berisi domain service user.
package service

import (
	"unicode"
	"unicode/utf8"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
)

// PasswordPolicy — aturan password yang berlaku untuk semua solution (satu akun dipakai bersama).
// Hanya diterapkan pada password baru.
type PasswordPolicy struct {
	MinLength int
	// History — jumlah password terakhir yang tidak boleh dipakai ulang (0 = hanya yang sekarang).
	History int
}

// DefaultPasswordPolicy dipakai bila konfigurasi tidak mengisinya (mis. seeder).
var DefaultPasswordPolicy = PasswordPolicy{MinLength: constant.PasswordMinLength, History: constant.PasswordHistory}

// Validate: panjang minimal, maksimal 72 byte (batas bcrypt), dan gabungan huruf dengan
// angka/simbol. Frasa panjang dibebaskan dari syarat gabungan.
func (p PasswordPolicy) Validate(raw string) error {
	invalid := domainerr.New(constant.CodeUserPasswordInvalid)
	length := utf8.RuneCountInString(raw)
	if length < p.MinLength || len(raw) > constant.PasswordMaxLength {
		return invalid
	}
	if length >= constant.PassphraseMinLength {
		return nil
	}
	var letter, other bool
	for _, r := range raw {
		if unicode.IsLetter(r) {
			letter = true
		} else if unicode.IsDigit(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			other = true
		}
	}
	if !letter || !other {
		return invalid
	}
	return nil
}
