package port

import (
	"context"
	"time"
)

// OutboxEvent adalah satu baris tabel events (spec §2.9).
type OutboxEvent struct {
	ID         string // kosong → di-generate
	EventType  string
	CompanyID  *string
	SolutionID *string
	Payload    any // di-marshal ke JSONB
	OccurredAt time.Time
}

// EventOutbox menulis event ke outbox. Append WAJIB dipanggil di dalam
// Transactor.WithTx agar event tersimpan atomik bersama perubahan datanya.
type EventOutbox interface {
	Append(ctx context.Context, events ...OutboxEvent) error
}

// EventOrigin — asal perubahan selain jalur biasa (mis. impor). Payload setiap event yang ditulis
// dengan context ini diberi field "origin" dan "import_id" (K12 impor), tanpa mengubah struct payload.
type EventOrigin struct {
	Origin   string
	ImportID string
}

// EventOriginImport — event hasil impor solution.
const EventOriginImport = "import"

type eventOriginKey struct{}

// WithEventOrigin menandai event yang ditulis dengan ctx ini.
func WithEventOrigin(ctx context.Context, o EventOrigin) context.Context {
	return context.WithValue(ctx, eventOriginKey{}, o)
}

// EventOriginFrom — asal event di ctx, bila ada.
func EventOriginFrom(ctx context.Context) (EventOrigin, bool) {
	o, ok := ctx.Value(eventOriginKey{}).(EventOrigin)
	return o, ok && o.Origin != ""
}
