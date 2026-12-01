package port

import (
	"context"
	"time"

	"platform-service/internal/app/dto"
)

// AuditEntry adalah satu catatan audit; pelaku dan asal request diambil dari context (package
// audit). Metadata TIDAK BOLEH memuat password, token, secret, maupun nilai identifier.
type AuditEntry struct {
	Action                string
	CompanyID, SolutionID *string
	TargetType, TargetID  string
	Metadata              map[string]any
}

type AuditLog interface {
	// Record menulis di transaksi pemanggil, dan WAJIB dipanggil di dalam Transactor.WithTx.
	Record(ctx context.Context, e AuditEntry) error
	// RecordDetached menulis di luar transaksi untuk kegagalan / penolakan. Tidak pernah
	// menggagalkan pemanggil. Jangan dipanggil di dalam transaksi.
	RecordDetached(ctx context.Context, e AuditEntry)
}

// AuditLogReadQuery — CompanyID terisi = sudut pandang company: pelaku platform admin disamarkan.
type AuditLogReadQuery struct {
	dto.PaginationParams
	CompanyID  *string
	MaskAdmin  bool
	SolutionID *string
	ActorType  *string
	ActorID    *string
	Action     *string
	TargetType *string
	TargetID   *string
	From, To   *time.Time
}

type AuditLogQueryReadModel interface {
	List(ctx context.Context, q AuditLogReadQuery) ([]dto.AuditLogResponse, dto.Meta, error)
}

// Cleaner menghapus catatan yang melewati masa simpan (dipanggil worker); mengembalikan jumlahnya.
type Cleaner interface {
	Clean(ctx context.Context, now time.Time) (int64, error)
}
