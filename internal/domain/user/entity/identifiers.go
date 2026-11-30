package entity

import (
	"time"

	"platform-service/internal/domain/user/valueobject"
)

// Identifiers — identifier login; masing-masing unik di seluruh platform, minimal satu terisi.
type Identifiers struct {
	Email    valueobject.Email
	Phone    valueobject.Phone
	Username valueobject.Username
}

func (i Identifiers) IsEmpty() bool {
	return i.Email.Value() == "" && i.Phone.Value() == "" && i.Username.Value() == ""
}

// SetIdentifiers mengganti identifier. Email baru belum terverifikasi. Mengembalikan true bila
// email berubah.
func (u *User) SetIdentifiers(next Identifiers, now time.Time) (emailChanged bool) {
	emailChanged = next.Email != u.Email
	if emailChanged {
		u.EmailVerifiedAt = nil
	}
	if next != u.Identifiers {
		u.Identifiers = next
		u.UpdatedAt = now.UTC()
	}
	return emailChanged
}
