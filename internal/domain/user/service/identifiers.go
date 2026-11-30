package service

import (
	"context"
	"strings"
	"time"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
	"platform-service/internal/domain/user/repository"
	"platform-service/internal/domain/user/valueobject"
)

// Identifiers menormalkan dan mencari identifier login (email, telepon, username).
type Identifiers struct {
	callingCode string
}

// DefaultCallingCode dipakai bila konfigurasi tidak mengisinya (mis. seeder).
const DefaultCallingCode = "62"

func NewIdentifiers(callingCode string) Identifiers { return Identifiers{callingCode: callingCode} }

// Change — nil = tidak diubah, "" = dikosongkan.
type Change struct {
	Email, Phone, Username *string
}

func (c Change) Empty() bool { return c.Email == nil && c.Phone == nil && c.Username == nil }

// Build menyusun identifier untuk user baru; minimal satu terisi.
func (s Identifiers) Build(c Change) (entity.Identifiers, error) {
	return s.merge(entity.Identifiers{}, c)
}

// Apply mengubah identifier user. Mengembalikan true bila email berubah.
func (s Identifiers) Apply(u *entity.User, c Change, now time.Time) (emailChanged bool, err error) {
	next, err := s.merge(u.Identifiers, c)
	if err != nil {
		return false, err
	}
	return u.SetIdentifiers(next, now), nil
}

func (s Identifiers) merge(ids entity.Identifiers, c Change) (entity.Identifiers, error) {
	var err error
	if c.Email != nil {
		ids.Email = valueobject.Email{}
		if strings.TrimSpace(*c.Email) != "" {
			if ids.Email, err = valueobject.NewEmail(*c.Email); err != nil {
				return entity.Identifiers{}, err
			}
		}
	}
	if c.Phone != nil {
		ids.Phone = valueobject.Phone{}
		if strings.TrimSpace(*c.Phone) != "" {
			if ids.Phone, err = valueobject.NewPhone(*c.Phone, s.callingCode); err != nil {
				return entity.Identifiers{}, err
			}
		}
	}
	if c.Username != nil {
		ids.Username = valueobject.Username{}
		if strings.TrimSpace(*c.Username) != "" {
			if ids.Username, err = valueobject.NewUsername(*c.Username); err != nil {
				return entity.Identifiers{}, err
			}
		}
	}
	if ids.IsEmpty() {
		return entity.Identifiers{}, domainerr.New(constant.CodeUserIdentifierRequired)
	}
	return ids, nil
}

// parse menentukan jenis identifier dari bentuknya: mengandung "@" → email; diawali "+", "(" atau
// angka → telepon; selainnya → username.
func (s Identifiers) parse(raw string) (entity.Identifiers, error) {
	v := strings.TrimSpace(raw)
	var (
		ids entity.Identifiers
		err error
	)
	switch {
	case v == "":
		err = domainerr.New(constant.CodeUserIdentifierRequired)
	case strings.Contains(v, "@"):
		ids.Email, err = valueobject.NewEmail(v)
	case strings.ContainsRune("+(0123456789", rune(v[0])):
		ids.Phone, err = valueobject.NewPhone(v, s.callingCode)
	default:
		ids.Username, err = valueobject.NewUsername(v)
	}
	return ids, err
}

// Find mencari user lewat identifier apa pun. Bentuk yang tidak valid sama dengan tidak ditemukan.
func (s Identifiers) Find(ctx context.Context, users repository.UserRepository, raw string) (*entity.User, error) {
	ids, err := s.parse(raw)
	switch {
	case err != nil:
		return nil, domainerr.New(constant.CodeUserNotFound)
	case ids.Email.Value() != "":
		return users.FindByEmail(ctx, ids.Email.Value())
	case ids.Phone.Value() != "":
		return users.FindByPhone(ctx, ids.Phone)
	default:
		return users.FindByUsername(ctx, ids.Username)
	}
}

// Key — bentuk baku identifier untuk penghitung rate limit & lockout, agar variasi penulisan
// (huruf besar, spasi, 0812 / +62812) tidak mendapat penghitung sendiri.
func (s Identifiers) Key(raw string) string {
	ids, err := s.parse(raw)
	if err != nil {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	return ids.Email.Value() + ids.Phone.Value() + ids.Username.Value()
}

// NormalizePhone — nomor E.164, atau "" bila bukan nomor yang valid.
func (s Identifiers) NormalizePhone(raw string) string {
	p, err := valueobject.NewPhone(raw, s.callingCode)
	if err != nil {
		return ""
	}
	return p.Value()
}
