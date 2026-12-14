// Package entity berisi aggregate impor company dari solution standalone.
package entity

import (
	"time"

	"github.com/google/uuid"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/solutionimport/constant"
	vo "platform-service/internal/domain/solutionimport/valueobject"
)

// Status impor.
type Status string

const (
	StatusApplied   Status = "applied"
	StatusCompleted Status = "completed"
	StatusReverted  Status = "reverted"
)

// Actor — pelaku: client solution (token service) atau user (platform admin), tepat satu.
type Actor struct {
	ClientID *string
	UserID   *string
}

// Import — satu impor per kunci (solution, source_instance, company_ref). Jalan ulang menambah Run,
// bukan Import baru, selama status applied.
type Import struct {
	ID             string
	SolutionID     string
	SourceSystem   string
	SourceInstance string
	CompanyRef     string
	CompanyID      string
	Mode           vo.Mode
	Status         Status
	LastBundleHash string
	LastExportedAt time.Time
	Actor          Actor
	CreatedAt      time.Time
	UpdatedAt      time.Time
	CompletedAt    *time.Time
	RevertedAt     *time.Time
}

type NewImportParams struct {
	SolutionID string
	CompanyID  string
	Bundle     vo.Bundle
	BundleHash string
	Actor      Actor
}

// NewImport — impor baru berstatus applied, dari bundle yang sudah lolos validasi.
func NewImport(p NewImportParams, now time.Time) (*Import, error) {
	if (p.Actor.ClientID == nil) == (p.Actor.UserID == nil) || p.SolutionID == "" || p.CompanyID == "" || p.BundleHash == "" {
		return nil, domainerr.New(constant.CodeImportStatusInvalid)
	}
	now = now.UTC()
	b := p.Bundle
	return &Import{
		ID:             uuid.NewString(),
		SolutionID:     p.SolutionID,
		SourceSystem:   b.Source.System,
		SourceInstance: b.Source.Instance,
		CompanyRef:     b.Company.Ref,
		CompanyID:      p.CompanyID,
		Mode:           b.Mode,
		Status:         StatusApplied,
		LastBundleHash: p.BundleHash,
		LastExportedAt: b.Source.ExportedAt.UTC(),
		Actor:          p.Actor,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

// IsReplay — bundle sama persis dengan run terakhir: tidak ada yang ditulis.
func (i *Import) IsReplay(bundleHash string) bool { return i.LastBundleHash == bundleHash }

// EnsureCanRun memeriksa bundle (bukan replay) boleh dijalankan: impor masih applied dan
// exported_at tidak mundur (bundle basi, R8).
func (i *Import) EnsureCanRun(exportedAt time.Time) error {
	switch i.Status {
	case StatusCompleted:
		return domainerr.New(constant.CodeImportAlreadyCompleted)
	case StatusReverted:
		return domainerr.New(constant.CodeImportStatusInvalid)
	}
	if exportedAt.Before(i.LastExportedAt) {
		return domainerr.New(constant.CodeImportStale)
	}
	return nil
}

// RecordRun mencatat run baru yang sudah diterapkan.
func (i *Import) RecordRun(bundleHash string, exportedAt, now time.Time) error {
	if err := i.EnsureCanRun(exportedAt); err != nil {
		return err
	}
	i.LastBundleHash = bundleHash
	i.LastExportedAt = exportedAt.UTC()
	i.UpdatedAt = now.UTC()
	return nil
}

// Complete — applied → completed. Sudah completed = tidak berubah (false), idempotent.
func (i *Import) Complete(now time.Time) (bool, error) {
	switch i.Status {
	case StatusCompleted:
		return false, nil
	case StatusApplied:
		now = now.UTC()
		i.Status, i.CompletedAt, i.UpdatedAt = StatusCompleted, &now, now
		return true, nil
	default:
		return false, domainerr.New(constant.CodeImportStatusInvalid)
	}
}

// Revert — applied → reverted. Sudah reverted = tidak berubah (false), idempotent.
func (i *Import) Revert(now time.Time) (bool, error) {
	switch i.Status {
	case StatusReverted:
		return false, nil
	case StatusApplied:
		now = now.UTC()
		i.Status, i.RevertedAt, i.UpdatedAt = StatusReverted, &now, now
		return true, nil
	case StatusCompleted:
		return false, domainerr.New(constant.CodeImportAlreadyCompleted)
	default:
		return false, domainerr.New(constant.CodeImportStatusInvalid)
	}
}

// Run — satu jalan impor yang menulis.
type Run struct {
	ImportID      string
	Run           int
	BundleHash    string
	SchemaVersion string
	ExportedAt    time.Time
	// Counts — jumlah per jenis entitas lalu aksi, mis. {"branches": {"created": 2}}.
	Counts    map[string]map[string]int
	Warnings  vo.FieldErrors
	Actor     Actor
	CreatedAt time.Time
}

// EntityType — jenis entitas yang dipetakan ref.
type EntityType string

const (
	EntityCompany    EntityType = "company"
	EntityBranch     EntityType = "branch"
	EntityRole       EntityType = "role"
	EntityUser       EntityType = "user"
	EntityAssignment EntityType = "assignment"
)

// Origin — asal entitas platform yang dipetakan.
type Origin string

const (
	OriginCreated Origin = "created" // dibuat impor
	OriginMatched Origin = "matched" // sudah ada di platform, ditautkan (mode merge)
)

// ExternalRef — pemetaan ref lokal solution ke entitas platform.
type ExternalRef struct {
	SolutionID     string
	SourceInstance string
	EntityType     EntityType
	ExternalRef    string
	PlatformID     string
	Origin         Origin
	// IdentityHash — SHA-256 identitas (code, identifier ternormalisasi); lihat valueobject.IdentityHash.
	IdentityHash string
	// AppliedHashes — hash per field dari nilai yang terakhir ditulis impor.
	AppliedHashes map[string]string
	ImportID      string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
