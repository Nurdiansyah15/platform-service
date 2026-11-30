package entity

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/permission/constant"
	"platform-service/internal/domain/permission/valueobject"
)

type Permission struct {
	ID          string
	SolutionID  string
	Code        valueobject.PermissionCode
	Name        string
	Description *string
	Status      valueobject.PermissionStatus
	// Source — sync (dikelola sync katalog, read-only di platform) atau manual.
	Source valueobject.PermissionSource
	// GroupID — permission group (nil = tanpa grup; UI mengelompokkan by prefix code).
	GroupID *string
	// AllowedScopes — level (scope_type) tempat permission boleh dipasang di role, terurut.
	// Kosong = semua level.
	AllowedScopes []string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Definition adalah satu permission dalam katalog yang dikirim solution.
type Definition struct {
	Code        valueobject.PermissionCode
	Name        string
	Description *string
	// GroupCode — code group yang dirujuk ("" = tanpa grup). GroupID diisi usecase
	// setelah group tersinkron.
	GroupCode string
	GroupID   *string
	// AllowedScopes — lihat Permission.AllowedScopes.
	AllowedScopes []string
}

func NewDefinition(code, name string, description *string) (Definition, error) {
	c, err := valueobject.NewPermissionCode(code)
	if err != nil {
		return Definition{}, err
	}
	n := strings.TrimSpace(name)
	if n == "" || utf8.RuneCountInString(n) > constant.NameMaxLength {
		return Definition{}, domainerr.New(constant.CodePermissionNameInvalid)
	}
	return Definition{Code: c, Name: n, Description: trimOptional(description)}, nil
}

// WithGroup memvalidasi format code group yang dirujuk ("" / nil = tanpa grup). Keberadaan
// group dicek terhadap katalog lewat service.ValidateCatalogRefs / ResolveManualRefs.
func (d Definition) WithGroup(groupCode *string) (Definition, error) {
	d.GroupCode = ""
	if g := trimOptional(groupCode); g != nil {
		gc, err := valueobject.NewGroupCode(*g)
		if err != nil {
			return Definition{}, err
		}
		d.GroupCode = gc.Value()
	}
	return d, nil
}

// WithAllowedScopes mengisi level yang diizinkan (tanpa duplikat, terurut). Keberadaan scope type
// dicek lewat service.ValidateSyncAllowedScopes / ValidateManualAllowedScopes.
func (d Definition) WithAllowedScopes(scopes []string) Definition {
	d.AllowedScopes = make([]string, 0, len(scopes))
	for _, s := range scopes {
		d.AllowedScopes = append(d.AllowedScopes, strings.TrimSpace(s))
	}
	slices.Sort(d.AllowedScopes)
	d.AllowedScopes = slices.Compact(d.AllowedScopes)
	return d
}

// NewPermission membuat permission hasil sync katalog.
func NewPermission(solutionID string, d Definition, now time.Time) *Permission {
	now = now.UTC()
	return &Permission{
		ID: uuid.NewString(), SolutionID: solutionID, Code: d.Code, Name: d.Name, Description: d.Description,
		Status: valueobject.StatusActive, Source: valueobject.SourceSync, GroupID: d.GroupID,
		AllowedScopes: d.AllowedScopes,
		CreatedAt:     now, UpdatedAt: now,
	}
}

// NewManualPermission membuat permission yang dikelola platform admin (tidak disentuh sync).
func NewManualPermission(solutionID string, d Definition, now time.Time) *Permission {
	p := NewPermission(solutionID, d, now)
	p.Source = valueobject.SourceManual
	return p
}

func (p *Permission) IsManual() bool { return p.Source == valueobject.SourceManual }

// EnsureManual — permission hasil sync dikelola kode solution dan read-only di platform.
func (p *Permission) EnsureManual() error {
	if !p.IsManual() {
		return domainerr.New(constant.CodePermissionSyncManaged)
	}
	return nil
}

// Edit mengubah atribut permission manual (code & status tidak berubah). Mengembalikan
// apakah ada perubahan.
func (p *Permission) Edit(d Definition, now time.Time) bool {
	if p.Name == d.Name && equalOptional(p.Description, d.Description) && equalOptional(p.GroupID, d.GroupID) &&
		slices.Equal(p.AllowedScopes, d.AllowedScopes) {
		return false
	}
	p.Name, p.Description, p.GroupID, p.AllowedScopes = d.Name, d.Description, d.GroupID, d.AllowedScopes
	p.UpdatedAt = now.UTC()
	return true
}

// SetStatus mengaktifkan / men-deprecate permission. Mengembalikan apakah status berubah.
func (p *Permission) SetStatus(s valueobject.PermissionStatus, now time.Time) bool {
	if p.Status == s {
		return false
	}
	p.Status = s
	p.UpdatedAt = now.UTC()
	return true
}

// AllowsScope — permission boleh dipasang di role pada scopeType.
func (p *Permission) AllowsScope(scopeType string) bool {
	return len(p.AllowedScopes) == 0 || slices.Contains(p.AllowedScopes, scopeType)
}

func (p *Permission) IsActive() bool { return p.Status == valueobject.StatusActive }

// Apply menyesuaikan permission dengan definisi katalog. Mengembalikan apakah ada
// perubahan dan apakah permission diaktifkan kembali dari deprecated.
func (p *Permission) Apply(d Definition, now time.Time) (changed, reactivated bool) {
	if p.Status == valueobject.StatusDeprecated {
		p.Status = valueobject.StatusActive
		changed, reactivated = true, true
	}
	if p.Name != d.Name || !equalOptional(p.Description, d.Description) || !equalOptional(p.GroupID, d.GroupID) ||
		!slices.Equal(p.AllowedScopes, d.AllowedScopes) {
		p.Name, p.Description, p.GroupID, p.AllowedScopes = d.Name, d.Description, d.GroupID, d.AllowedScopes
		changed = true
	}
	if changed {
		p.UpdatedAt = now.UTC()
	}
	return changed, reactivated
}

// Deprecate menandai permission tidak lagi ada di katalog. Mengembalikan false bila sudah deprecated.
func (p *Permission) Deprecate(now time.Time) bool {
	if p.Status == valueobject.StatusDeprecated {
		return false
	}
	p.Status = valueobject.StatusDeprecated
	p.UpdatedAt = now.UTC()
	return true
}

func trimOptional(v *string) *string {
	if v == nil {
		return nil
	}
	t := strings.TrimSpace(*v)
	if t == "" {
		return nil
	}
	return &t
}

func equalOptional(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
