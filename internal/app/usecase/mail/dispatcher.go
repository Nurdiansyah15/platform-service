// Package mail berisi pengiriman antrean email oleh worker.
package mail

import (
	"context"
	"log/slog"
	"time"

	"platform-service/internal/app/port"
)

const (
	maxAttempts  = 6
	firstBackoff = 30 * time.Second
	batchSize    = 20
)

// AccountProcessor memproses permintaan lupa password & pendaftaran (usecase recovery).
type AccountProcessor interface {
	ProcessForgot(ctx context.Context, job port.MailJob) error
	ProcessRegister(ctx context.Context, job port.MailJob) error
}

type Deps struct {
	Outbox   port.MailOutbox
	Renderer port.MailRenderer
	Mailer   port.Mailer
	Accounts AccountProcessor
	Logger   *slog.Logger
	// Lease harus lebih lama dari waktu mengirim satu batch.
	Lease time.Duration
}

type Dispatcher struct {
	deps Deps
	now  func() time.Time
}

func NewDispatcher(deps Deps) *Dispatcher { return &Dispatcher{deps: deps, now: time.Now} }

// SetClock mengganti sumber waktu (test).
func (d *Dispatcher) SetClock(now func() time.Time) { d.now = now }

// RunOnce memproses pekerjaan jatuh tempo sampai habis. Kegagalan satu pekerjaan tidak menahan
// yang lain. Alamat dan isi email tidak pernah di-log.
func (d *Dispatcher) RunOnce(ctx context.Context) (int, error) {
	total := 0
	for {
		due, err := d.deps.Outbox.ClaimDue(ctx, d.now(), d.deps.Lease, batchSize)
		if err != nil {
			return total, err
		}
		for _, q := range due {
			if err := d.handle(ctx, q); err != nil {
				return total, err
			}
			total++
		}
		// Diulang sampai kosong: lupa password menghasilkan pekerjaan baru yang bisa langsung dikirim.
		if len(due) == 0 {
			return total, nil
		}
		if ctx.Err() != nil {
			return total, ctx.Err()
		}
	}
}

func (d *Dispatcher) handle(ctx context.Context, q port.QueuedMail) error {
	now := d.now()
	if !now.Before(q.ExpiresAt) {
		return d.deps.Outbox.MarkFailed(ctx, q.ID, "expired", nil, now)
	}
	if err := d.process(ctx, q.Job); err != nil {
		attempt := q.AttemptCount + 1
		d.deps.Logger.Warn("pengiriman email gagal", slog.String("id", q.ID), slog.Int("attempt", attempt), slog.Any("error", err))
		var next *time.Time
		if attempt < maxAttempts {
			t := now.Add(firstBackoff << (attempt - 1))
			next = &t
		}
		return d.deps.Outbox.MarkFailed(ctx, q.ID, err.Error(), next, now)
	}
	return d.deps.Outbox.MarkSent(ctx, q.ID, now)
}

func (d *Dispatcher) process(ctx context.Context, job port.MailJob) error {
	switch job.Kind {
	case port.MailJobForgot:
		return d.deps.Accounts.ProcessForgot(ctx, job)
	case port.MailJobRegister:
		return d.deps.Accounts.ProcessRegister(ctx, job)
	}
	msg, err := d.deps.Renderer.Render(job)
	if err != nil {
		return err
	}
	return d.deps.Mailer.Send(ctx, msg)
}
