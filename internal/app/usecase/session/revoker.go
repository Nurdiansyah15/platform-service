// Package session berisi pencabutan sesi yang dipakai bersama usecase auth dan user.
package session

import (
	"context"
	"time"

	"platform-service/internal/app/port"
	"platform-service/internal/domain/authsession/event"
	sessionrepo "platform-service/internal/domain/authsession/repository"
)

// Revoker mencabut sesi beserta sesi turunan SSO-nya dan menulis event user.sessions_revoked.
// Semua method dipanggil di dalam transaksi.
type Revoker struct {
	sessions sessionrepo.AuthSessionRepository
	outbox   port.EventOutbox
}

func NewRevoker(sessions sessionrepo.AuthSessionRepository, outbox port.EventOutbox) *Revoker {
	return &Revoker{sessions: sessions, outbox: outbox}
}

// Session mencabut satu sesi dan turunannya.
func (r *Revoker) Session(ctx context.Context, userID, sessionID, reason string, now time.Time) error {
	ids, err := r.sessions.RevokeTree(ctx, sessionID, now)
	if err != nil {
		return err
	}
	return r.emit(ctx, userID, ids, reason, now)
}

// User mencabut semua sesi user. keepSessionID (boleh kosong) dan sesi induknya dipertahankan.
func (r *Revoker) User(ctx context.Context, userID, keepSessionID, reason string, now time.Time) error {
	ids, err := r.sessions.RevokeByUser(ctx, userID, keepSessionID, now)
	if err != nil {
		return err
	}
	return r.emit(ctx, userID, ids, reason, now)
}

func (r *Revoker) emit(ctx context.Context, userID string, ids []string, reason string, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	return r.outbox.Append(ctx, port.OutboxEvent{
		EventType:  event.TypeUserSessionsRevoked,
		Payload:    event.SessionsRevokedPayload{UserID: userID, SessionIDs: ids, Reason: reason, RevokedAt: now.UTC()},
		OccurredAt: now,
	})
}
