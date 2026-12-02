package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"platform-service/internal/domain/authsession/constant"
	"platform-service/internal/domain/authsession/entity"
	domainerr "platform-service/internal/domain/errors"
)

// PostgresAuthSessionRepository implements repository.AuthSessionRepository.
type PostgresAuthSessionRepository struct {
	db *sql.DB
}

func NewPostgresAuthSessionRepository(db *sql.DB) *PostgresAuthSessionRepository {
	return &PostgresAuthSessionRepository{db: db}
}

const authSessionColumns = `id, user_id, solution_id, company_id, branch_id, parent_session_id, refresh_token_hash, user_agent,
	host(ip_address), expires_at, last_used_at, revoked_at, created_at`

func (r *PostgresAuthSessionRepository) Create(ctx context.Context, s *entity.AuthSession) error {
	// NULLIF: c.ClientIP() bisa "" (mis. httptest) dan ''::inet akan error.
	const q = `
		INSERT INTO auth_sessions (id, user_id, solution_id, company_id, parent_session_id, refresh_token_hash,
			user_agent, ip_address, expires_at, last_used_at, revoked_at, created_at, branch_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, '')::inet, $9, $10, $11, $12, $13)`

	var ip string
	if s.IPAddress != nil {
		ip = *s.IPAddress
	}
	_, err := execFromContext(ctx, r.db).ExecContext(ctx, q,
		s.ID, s.UserID, s.SolutionID, s.CompanyID, s.ParentSessionID, s.RefreshTokenHash, s.UserAgent,
		ip, s.ExpiresAt, s.LastUsedAt, s.RevokedAt, s.CreatedAt, s.BranchID)
	if err != nil {
		if isForeignKeyViolation(err) && constraintName(err) == "fk_auth_sessions_branch_company" {
			return domainerr.New(constant.CodeBranchNotSelectable)
		}
		return domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresAuthSessionRepository) FindByID(ctx context.Context, id string) (*entity.AuthSession, error) {
	return r.findOne(ctx, `SELECT `+authSessionColumns+` FROM auth_sessions WHERE id = $1`, id)
}

func (r *PostgresAuthSessionRepository) FindByRefreshTokenHash(ctx context.Context, hash string) (*entity.AuthSession, error) {
	return r.findOne(ctx, `SELECT `+authSessionColumns+` FROM auth_sessions WHERE refresh_token_hash = $1`, hash)
}

func (r *PostgresAuthSessionRepository) SaveRotation(ctx context.Context, s *entity.AuthSession, previousHash string, previousCompanyID *string) error {
	const q = `
		WITH rotated AS (
			UPDATE auth_sessions
			SET refresh_token_hash = $2, expires_at = $3, last_used_at = $4, company_id = $6, branch_id = $8
			WHERE id = $1 AND refresh_token_hash = $5 AND company_id IS NOT DISTINCT FROM $7::uuid AND revoked_at IS NULL
			RETURNING id, last_used_at
		)
		INSERT INTO auth_refresh_token_history (token_hash, session_id, rotated_at)
		SELECT $5, id, last_used_at FROM rotated`

	res, err := execFromContext(ctx, r.db).ExecContext(ctx, q, s.ID, s.RefreshTokenHash, s.ExpiresAt, s.LastUsedAt, previousHash, s.CompanyID, previousCompanyID, s.BranchID)
	if err != nil {
		if isForeignKeyViolation(err) && constraintName(err) == "fk_auth_sessions_branch_company" {
			return domainerr.New(constant.CodeBranchNotSelectable)
		}
		return domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
	}
	if n == 0 {
		return domainerr.New(constant.CodeSessionRotationConflict)
	}
	return nil
}

func (r *PostgresAuthSessionRepository) DetachCompany(ctx context.Context, companyID string, userID *string) error {
	const q = `
		UPDATE auth_sessions SET company_id = NULL, branch_id = NULL
		WHERE company_id = $1 AND ($2::uuid IS NULL OR user_id = $2::uuid) AND revoked_at IS NULL`
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx, q, companyID, userID); err != nil {
		return domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresAuthSessionRepository) FindRotatedToken(ctx context.Context, hash string) (*entity.RotatedToken, error) {
	var t entity.RotatedToken
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT h.session_id, s.user_id, h.rotated_at
		FROM auth_refresh_token_history h JOIN auth_sessions s ON s.id = h.session_id
		WHERE h.token_hash = $1`, hash).Scan(&t.SessionID, &t.UserID, &t.RotatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
	}
	return &t, nil
}

func (r *PostgresAuthSessionRepository) FindByIDForShare(ctx context.Context, id string) (*entity.AuthSession, error) {
	return r.findOne(ctx, `SELECT `+authSessionColumns+` FROM auth_sessions WHERE id = $1 FOR SHARE`, id)
}

func (r *PostgresAuthSessionRepository) RevokeTree(ctx context.Context, sessionID string, now time.Time) ([]string, error) {
	// Dua statement: pencabutan induk menunggu tukar kode SSO yang sedang berjalan (kunci baris
	// induk), lalu statement kedua melihat turunan yang baru dibuatnya.
	ids, err := r.revoke(ctx, `UPDATE auth_sessions SET revoked_at = $2 WHERE id = $1 AND revoked_at IS NULL RETURNING id`, sessionID, now.UTC())
	if err != nil {
		return nil, err
	}
	children, err := r.revoke(ctx, `UPDATE auth_sessions SET revoked_at = $2 WHERE parent_session_id = $1 AND revoked_at IS NULL RETURNING id`, sessionID, now.UTC())
	if err != nil {
		return nil, err
	}
	return append(ids, children...), nil
}

func (r *PostgresAuthSessionRepository) RevokeByUser(ctx context.Context, userID, keepSessionID string, now time.Time) ([]string, error) {
	const q = `
		UPDATE auth_sessions SET revoked_at = $2
		WHERE user_id = $1 AND revoked_at IS NULL AND id::text <> $3
		  AND id IS DISTINCT FROM (SELECT k.parent_session_id FROM auth_sessions k WHERE k.id::text = $3)
		RETURNING id`
	var ids []string
	// Diulang dengan alasan yang sama seperti RevokeTree.
	for range 2 {
		got, err := r.revoke(ctx, q, userID, now.UTC(), keepSessionID)
		if err != nil {
			return nil, err
		}
		ids = append(ids, got...)
	}
	return ids, nil
}

func (r *PostgresAuthSessionRepository) revoke(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeSessionPersistenceFailed, err)
	}
	return ids, nil
}

func (r *PostgresAuthSessionRepository) findOne(ctx context.Context, q string, args ...any) (*entity.AuthSession, error) {
	var s entity.AuthSession
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q, args...).Scan(
		&s.ID, &s.UserID, &s.SolutionID, &s.CompanyID, &s.BranchID, &s.ParentSessionID, &s.RefreshTokenHash, &s.UserAgent,
		&s.IPAddress, &s.ExpiresAt, &s.LastUsedAt, &s.RevokedAt, &s.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeSessionNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
	}
	return &s, nil
}
