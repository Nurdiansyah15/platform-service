package entitlement

import (
	"context"

	"platform-service/internal/app/port"
	subevent "platform-service/internal/domain/subscription/event"
)

// Outbox melengkapi setiap entitlement.changed dengan access_mode dan revision, dihitung di dalam
// transaksi yang sama. Perubahan datanya harus sudah disimpan sebelum Append.
type Outbox struct {
	next      port.EventOutbox
	evaluator *Evaluator
}

func NewOutbox(next port.EventOutbox, evaluator *Evaluator) *Outbox {
	return &Outbox{next: next, evaluator: evaluator}
}

func (o *Outbox) Append(ctx context.Context, events ...port.OutboxEvent) error {
	for i, ev := range events {
		p, ok := ev.Payload.(subevent.EntitlementChangedPayload)
		if !ok {
			continue
		}
		e, err := o.evaluator.evaluate(ctx, p.CompanyID, p.SolutionID, p.OccurredAt)
		if err != nil {
			return err
		}
		p.AccessMode, p.Revision = string(e.source.Access.Mode), e.revision
		events[i].Payload = p
	}
	return o.next.Append(ctx, events...)
}
