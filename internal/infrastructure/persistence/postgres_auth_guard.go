package persistence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"platform-service/internal/domain/authsession/constant"
	domainerr "platform-service/internal/domain/errors"
)

// Adapter di file ini sengaja memakai r.db langsung, bukan execFromContext: penghitung harus
// tersimpan walau transaksi pemanggil dibatalkan.

func guardKeyHash(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// PostgresRateLimiter implements port.RateLimiter.
type PostgresRateLimiter struct {
	db  *sql.DB
	now func() time.Time
}

func NewPostgresRateLimiter(db *sql.DB) *PostgresRateLimiter {
	return &PostgresRateLimiter{db: db, now: time.Now}
}

func (r *PostgresRateLimiter) Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error) {
	now := r.now().UTC()
	start := now.Truncate(window)
	end := start.Add(window)
	var count int
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO rate_limit_counters AS c (key_hash, window_start, count, expires_at)
		VALUES ($1, $2, 1, $3)
		ON CONFLICT (key_hash, window_start) DO UPDATE SET count = c.count + 1
		RETURNING count`, guardKeyHash(key), start, end).Scan(&count)
	if err != nil {
		return false, 0, domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
	}
	if count > limit {
		return false, end.Sub(now), nil
	}
	return true, 0, nil
}

// PostgresLoginGuard implements port.LoginGuard.
type PostgresLoginGuard struct {
	db      *sql.DB
	max     int
	lockFor time.Duration
	now     func() time.Time
}

// NewPostgresLoginGuard — setelah max percobaan tanpa keberhasilan, kunci berlaku selama
// lockFor. Kegagalan yang lebih lama dari lockFor tidak dihitung lagi.
func NewPostgresLoginGuard(db *sql.DB, maxAttempts int, lockFor time.Duration) *PostgresLoginGuard {
	return &PostgresLoginGuard{db: db, max: maxAttempts, lockFor: lockFor, now: time.Now}
}

func (g *PostgresLoginGuard) Reserve(ctx context.Context, key string) (bool, error) {
	now := g.now().UTC()
	// Tanpa baris hasil = masih terkunci; baris tidak disentuh sehingga kunci tidak diperpanjang.
	var count int
	err := g.db.QueryRowContext(ctx, `
		INSERT INTO login_guards AS g (key_hash, failed_count, locked_until, updated_at)
		VALUES ($1, 1, CASE WHEN $2::int <= 1 THEN $4::timestamptz END, $3)
		ON CONFLICT (key_hash) DO UPDATE SET
			failed_count = CASE WHEN g.updated_at <= $5 THEN 1 ELSE g.failed_count + 1 END,
			locked_until = CASE WHEN (CASE WHEN g.updated_at <= $5 THEN 1 ELSE g.failed_count + 1 END) >= $2::int
				THEN $4::timestamptz END,
			updated_at = $3
		WHERE g.locked_until IS NULL OR g.locked_until <= $3
		RETURNING failed_count`,
		guardKeyHash(key), g.max, now, now.Add(g.lockFor), now.Add(-g.lockFor)).Scan(&count)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
	}
	return true, nil
}

func (g *PostgresLoginGuard) Clear(ctx context.Context, key string) error {
	if _, err := g.db.ExecContext(ctx, `DELETE FROM login_guards WHERE key_hash = $1`, guardKeyHash(key)); err != nil {
		return domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
	}
	return nil
}

// PostgresAuthDataCleaner implements port.AuthDataCleaner.
type PostgresAuthDataCleaner struct {
	db         *sql.DB
	lockFor    time.Duration
	refreshTTL time.Duration
}

func NewPostgresAuthDataCleaner(db *sql.DB, lockFor, refreshTTL time.Duration) *PostgresAuthDataCleaner {
	return &PostgresAuthDataCleaner{db: db, lockFor: lockFor, refreshTTL: refreshTTL}
}

// Clean menghapus penghitung kedaluwarsa, catatan lockout basi, dan riwayat refresh token milik
// sesi yang berakhir atau lebih tua dari umur refresh token (token itu sudah pasti kedaluwarsa).
func (c *PostgresAuthDataCleaner) Clean(ctx context.Context, now time.Time) (int64, error) {
	now = now.UTC()
	var total int64
	for _, s := range []struct {
		q    string
		args []any
	}{
		{`DELETE FROM rate_limit_counters WHERE expires_at < $1`, []any{now}},
		{`DELETE FROM login_guards WHERE updated_at < $1 AND (locked_until IS NULL OR locked_until < $2)`, []any{now.Add(-c.lockFor), now}},
		{`DELETE FROM user_tokens WHERE expires_at < $1`, []any{now.Add(-7 * 24 * time.Hour)}},
		{`DELETE FROM email_registrations WHERE expires_at < $1`, []any{now}},
		{`DELETE FROM email_outbox WHERE status <> 'pending' AND finished_at < $1`, []any{now.Add(-30 * 24 * time.Hour)}},
		{`DELETE FROM auth_refresh_token_history h USING auth_sessions s
		  WHERE s.id = h.session_id AND (s.revoked_at IS NOT NULL OR s.expires_at < $1 OR h.rotated_at < $2)`,
			[]any{now, now.Add(-c.refreshTTL)}},
	} {
		res, err := c.db.ExecContext(ctx, s.q, s.args...)
		if err != nil {
			return total, domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
		}
		total += n
	}
	return total, nil
}
