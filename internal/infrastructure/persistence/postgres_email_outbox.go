package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"platform-service/internal/app/port"
)

const mailErrorMax = 300

// PostgresEmailOutbox implements port.MailQueue dan port.MailOutbox.
type PostgresEmailOutbox struct {
	db      *sql.DB
	cipher  port.SecretCipher
	enabled bool
}

func NewPostgresEmailOutbox(db *sql.DB, cipher port.SecretCipher, enabled bool) *PostgresEmailOutbox {
	return &PostgresEmailOutbox{db: db, cipher: cipher, enabled: enabled}
}

func (r *PostgresEmailOutbox) Enabled() bool { return r.enabled }

func (r *PostgresEmailOutbox) Enqueue(ctx context.Context, job port.MailJob, expiresAt time.Time) error {
	raw, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("email outbox: marshal: %w", err)
	}
	payload, err := r.cipher.Encrypt(string(raw))
	if err != nil {
		return fmt.Errorf("email outbox: enkripsi: %w", err)
	}
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO email_outbox (id, payload_encrypted, next_attempt_at, expires_at) VALUES ($1, $2, NOW(), $3)`,
		uuid.NewString(), payload, expiresAt.UTC()); err != nil {
		return fmt.Errorf("email outbox: simpan: %w", err)
	}
	return nil
}

func (r *PostgresEmailOutbox) ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]port.QueuedMail, error) {
	rows, err := r.db.QueryContext(ctx, `
		UPDATE email_outbox SET next_attempt_at = $2
		WHERE id IN (
			SELECT id FROM email_outbox WHERE status = 'pending' AND next_attempt_at <= $1
			ORDER BY next_attempt_at LIMIT $3 FOR UPDATE SKIP LOCKED)
		RETURNING id, payload_encrypted, attempt_count, expires_at`, now.UTC(), now.UTC().Add(lease), limit)
	if err != nil {
		return nil, fmt.Errorf("email outbox: klaim: %w", err)
	}
	defer rows.Close()
	var (
		out []port.QueuedMail
		bad []string
	)
	for rows.Next() {
		var (
			q       port.QueuedMail
			payload string
		)
		if err := rows.Scan(&q.ID, &payload, &q.AttemptCount, &q.ExpiresAt); err != nil {
			return nil, fmt.Errorf("email outbox: klaim: %w", err)
		}
		raw, err := r.cipher.Decrypt(payload)
		if err == nil {
			err = json.Unmarshal([]byte(raw), &q.Job)
		}
		if err != nil {
			bad = append(bad, q.ID)
			continue
		}
		out = append(out, q)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("email outbox: klaim: %w", err)
	}
	for _, id := range bad {
		if err := r.MarkFailed(ctx, id, "payload tidak bisa didekripsi", nil, now); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *PostgresEmailOutbox) MarkSent(ctx context.Context, id string, now time.Time) error {
	return r.exec(ctx, `
		UPDATE email_outbox SET status = 'sent', payload_encrypted = NULL, attempt_count = attempt_count + 1,
			last_error = NULL, finished_at = $2
		WHERE id = $1 AND status = 'pending'`, id, now.UTC())
}

func (r *PostgresEmailOutbox) MarkFailed(ctx context.Context, id, reason string, nextAttempt *time.Time, now time.Time) error {
	if len(reason) > mailErrorMax {
		reason = string([]rune(reason)[:min(mailErrorMax, len([]rune(reason)))])
	}
	if nextAttempt == nil {
		return r.exec(ctx, `
			UPDATE email_outbox SET status = 'dead', payload_encrypted = NULL, attempt_count = attempt_count + 1,
				last_error = $2, finished_at = $3
			WHERE id = $1 AND status = 'pending'`, id, reason, now.UTC())
	}
	return r.exec(ctx, `
		UPDATE email_outbox SET attempt_count = attempt_count + 1, last_error = $2, next_attempt_at = $3
		WHERE id = $1 AND status = 'pending'`, id, reason, nextAttempt.UTC())
}

func (r *PostgresEmailOutbox) exec(ctx context.Context, q string, args ...any) error {
	if _, err := r.db.ExecContext(ctx, q, args...); err != nil {
		return fmt.Errorf("email outbox: simpan hasil: %w", err)
	}
	return nil
}
