package persistence

import (
	"context"
	"database/sql"
	"time"

	domainerr "platform-service/internal/domain/errors"
	usageconstant "platform-service/internal/domain/usage/constant"
	"platform-service/internal/domain/webhook/constant"
)

const (
	eventCleanBatch = 1000
	usageCleanBatch = 5000
)

// PostgresEventCleaner menghapus event beserta riwayat delivery-nya setelah masa simpan. Implements
// port.Cleaner. Delivery tidak pernah dihapus tanpa event-nya: fan-out akan membuatnya lagi dan event
// terkirim ulang.
type PostgresEventCleaner struct {
	db        *sql.DB
	retention time.Duration
}

func NewPostgresEventCleaner(db *sql.DB, retention time.Duration) *PostgresEventCleaner {
	return &PostgresEventCleaner{db: db, retention: retention}
}

// Clean menghapus per batch. Retensi 0 = disimpan selamanya. Yang dipertahankan: event dengan delivery
// yang belum selesai, dan event yang masih menunggu fan-out (mis. worker lama mati).
func (c *PostgresEventCleaner) Clean(ctx context.Context, now time.Time) (int64, error) {
	return cleanBatches(ctx, c.retention, now, constant.CodeWebhookPersistenceFailed, func(before time.Time) (int64, bool, error) {
		return c.cleanBatch(ctx, before)
	})
}

func (c *PostgresEventCleaner) cleanBatch(ctx context.Context, before time.Time) (deleted int64, more bool, err error) {
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback() }()

	ids, err := queryIDs(ctx, tx, `
		SELECT e.id FROM events e
		WHERE e.occurred_at < $1
		  AND NOT EXISTS (SELECT 1 FROM webhook_deliveries d WHERE d.event_id = e.id AND d.status IN ('pending', 'failed'))
		  AND NOT EXISTS (SELECT 1 FROM webhook_endpoints w WHERE `+sprintf(eventAwaitingFanOut, "$2")+`)
		ORDER BY e.occurred_at LIMIT $3
		FOR UPDATE OF e SKIP LOCKED`, before.UTC(), liveStatuses, eventCleanBatch)
	if err != nil || len(ids) == 0 {
		return 0, false, err
	}
	// Delivery dikunci, lalu statusnya dibaca ulang: kirim ulang yang bersamaan mengembalikannya ke antrean.
	if _, err := tx.ExecContext(ctx,
		`SELECT 1 FROM webhook_deliveries WHERE event_id = ANY($1::uuid[]) ORDER BY id FOR UPDATE`, ids); err != nil {
		return 0, false, err
	}
	done, err := queryIDs(ctx, tx, `
		SELECT e.id FROM events e WHERE e.id = ANY($1::uuid[])
		  AND NOT EXISTS (SELECT 1 FROM webhook_deliveries d WHERE d.event_id = e.id AND d.status IN ('pending', 'failed'))`, ids)
	if err != nil {
		return 0, false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM webhook_deliveries WHERE event_id = ANY($1::uuid[])`, done); err != nil {
		return 0, false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE id = ANY($1::uuid[])`, done); err != nil {
		return 0, false, err
	}
	return int64(len(done)), len(ids) == eventCleanBatch && len(done) > 0, tx.Commit()
}

// PostgresUsageRecordCleaner menghapus catatan laporan pemakaian setelah masa simpan, dihitung sejak
// laporan diterima. Implements port.Cleaner. company_usage tidak disentuh.
type PostgresUsageRecordCleaner struct {
	db        *sql.DB
	retention time.Duration
}

func NewPostgresUsageRecordCleaner(db *sql.DB, retention time.Duration) *PostgresUsageRecordCleaner {
	return &PostgresUsageRecordCleaner{db: db, retention: retention}
}

// Clean menghapus per batch. Retensi 0 = disimpan selamanya.
func (c *PostgresUsageRecordCleaner) Clean(ctx context.Context, now time.Time) (int64, error) {
	return cleanBatches(ctx, c.retention, now, usageconstant.CodeUsagePersistenceFailed, func(before time.Time) (int64, bool, error) {
		res, err := c.db.ExecContext(ctx, `
			DELETE FROM usage_records WHERE id IN (
				SELECT id FROM usage_records WHERE created_at < $1 ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED)`,
			before.UTC(), usageCleanBatch)
		if err != nil {
			return 0, false, err
		}
		n, err := res.RowsAffected()
		return n, n == usageCleanBatch, err
	})
}

func cleanBatches(ctx context.Context, retention time.Duration, now time.Time, code domainerr.Code, batch func(before time.Time) (int64, bool, error)) (int64, error) {
	if retention <= 0 {
		return 0, nil
	}
	var total int64
	for {
		n, more, err := batch(now.Add(-retention))
		if err != nil {
			return total, domainerr.Wrap(code, err)
		}
		total += n
		if !more || ctx.Err() != nil {
			return total, nil
		}
	}
}

func queryIDs(ctx context.Context, tx *sql.Tx, q string, args ...any) ([]string, error) {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
