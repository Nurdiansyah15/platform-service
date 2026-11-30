package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/user/constant"
	"platform-service/internal/domain/user/entity"
)

// PostgresPasswordHistoryRepository implements repository.PasswordHistoryRepository.
type PostgresPasswordHistoryRepository struct {
	db *sql.DB
}

func NewPostgresPasswordHistoryRepository(db *sql.DB) *PostgresPasswordHistoryRepository {
	return &PostgresPasswordHistoryRepository{db: db}
}

func (r *PostgresPasswordHistoryRepository) Add(ctx context.Context, userID, hash string, keep int, now time.Time) error {
	exec := execFromContext(ctx, r.db)
	if _, err := exec.ExecContext(ctx,
		`INSERT INTO user_password_history (id, user_id, password_hash, created_at) VALUES ($1, $2, $3, $4)`,
		uuid.NewString(), userID, hash, now.UTC()); err != nil {
		return domainerr.Wrap(constant.CodeUserPersistenceFailed, err)
	}
	if _, err := exec.ExecContext(ctx, `
		DELETE FROM user_password_history WHERE user_id = $1 AND id NOT IN (
			SELECT id FROM user_password_history WHERE user_id = $1 ORDER BY created_at DESC, id LIMIT $2)`, userID, keep); err != nil {
		return domainerr.Wrap(constant.CodeUserPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresPasswordHistoryRepository) ListRecent(ctx context.Context, userID string, limit int) ([]string, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx,
		`SELECT password_hash FROM user_password_history WHERE user_id = $1 ORDER BY created_at DESC, id LIMIT $2`, userID, limit)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
	}
	return out, nil
}

// PostgresUserTokenRepository implements repository.UserTokenRepository.
type PostgresUserTokenRepository struct {
	db *sql.DB
}

func NewPostgresUserTokenRepository(db *sql.DB) *PostgresUserTokenRepository {
	return &PostgresUserTokenRepository{db: db}
}

const userTokenColumns = `id, user_id, purpose, token_hash, delivered_via, email, company_id, solution_id, issued_by_user_id, allow_privileged,
	expires_at, created_at`

func (r *PostgresUserTokenRepository) Create(ctx context.Context, t *entity.UserToken) error {
	exec := execFromContext(ctx, r.db)
	if _, err := exec.ExecContext(ctx,
		`UPDATE user_tokens SET used_at = $3 WHERE user_id = $1 AND purpose = $2 AND used_at IS NULL`,
		t.UserID, t.Purpose, t.CreatedAt); err != nil {
		return domainerr.Wrap(constant.CodeUserPersistenceFailed, err)
	}
	if _, err := exec.ExecContext(ctx, `
		INSERT INTO user_tokens (`+userTokenColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		t.ID, t.UserID, t.Purpose, t.TokenHash, t.DeliveredVia, t.Email, t.CompanyID, t.SolutionID, t.IssuedByUserID, t.AllowPrivileged,
		t.ExpiresAt, t.CreatedAt); err != nil {
		return domainerr.Wrap(constant.CodeUserPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresUserTokenRepository) FindValid(ctx context.Context, hash string, now time.Time) (*entity.UserToken, error) {
	return r.one(ctx, `SELECT `+userTokenColumns+` FROM user_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2`, hash, now.UTC())
}

func (r *PostgresUserTokenRepository) Consume(ctx context.Context, hash string, now time.Time) (*entity.UserToken, error) {
	return r.one(ctx, `UPDATE user_tokens SET used_at = $2
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2 RETURNING `+userTokenColumns, hash, now.UTC())
}

func (r *PostgresUserTokenRepository) InvalidateAll(ctx context.Context, userID string, now time.Time) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`UPDATE user_tokens SET used_at = $2 WHERE user_id = $1 AND used_at IS NULL`, userID, now.UTC()); err != nil {
		return domainerr.Wrap(constant.CodeUserPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresUserTokenRepository) one(ctx context.Context, q string, args ...any) (*entity.UserToken, error) {
	var t entity.UserToken
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q, args...).Scan(&t.ID, &t.UserID, &t.Purpose, &t.TokenHash,
		&t.DeliveredVia, &t.Email, &t.CompanyID, &t.SolutionID, &t.IssuedByUserID, &t.AllowPrivileged, &t.ExpiresAt, &t.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeUserTokenInvalid)
		}
		return nil, domainerr.Wrap(constant.CodeUserQueryFailed, err)
	}
	return &t, nil
}
