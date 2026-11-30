package persistence

import (
	"context"
	"database/sql"
	"fmt"

	"platform-service/internal/app/dto"
	"platform-service/internal/app/port"
	"platform-service/internal/domain/authsession/constant"
	domainerr "platform-service/internal/domain/errors"
)

// PostgresSessionQuery implements port.SessionQueryReadModel.
type PostgresSessionQuery struct {
	db *sql.DB
}

func NewPostgresSessionQuery(db *sql.DB) *PostgresSessionQuery {
	return &PostgresSessionQuery{db: db}
}

func (r *PostgresSessionQuery) ListActive(ctx context.Context, q port.SessionListReadQuery) ([]dto.ActiveSessionResponse, dto.Meta, error) {
	limit, offset, page, _, _ := resolvePaginationParams(q.PaginationParams, 20, 100, nil, "s.created_at", "desc")
	const from = `FROM auth_sessions s JOIN solutions sol ON sol.id = s.solution_id
		WHERE s.user_id = $1 AND s.revoked_at IS NULL AND s.expires_at > NOW()`

	exec := execFromContext(ctx, r.db)
	var total int64
	if err := exec.QueryRowContext(ctx, `SELECT COUNT(*) `+from, q.UserID).Scan(&total); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
	}
	rows, err := exec.QueryContext(ctx, fmt.Sprintf(`
		SELECT s.id, sol.id, sol.code, sol.name, s.company_id, s.parent_session_id, s.user_agent, host(s.ip_address),
			s.created_at, s.last_used_at, s.expires_at
		%s ORDER BY COALESCE(s.last_used_at, s.created_at) DESC, s.id LIMIT %d OFFSET %d`, from, limit, offset), q.UserID)
	if err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
	}
	defer rows.Close()

	items := make([]dto.ActiveSessionResponse, 0, limit)
	for rows.Next() {
		var it dto.ActiveSessionResponse
		if err := rows.Scan(&it.ID, &it.Solution.ID, &it.Solution.Code, &it.Solution.Name, &it.CompanyID, &it.ParentSessionID,
			&it.UserAgent, &it.IPAddress, &it.CreatedAt, &it.LastUsedAt, &it.ExpiresAt); err != nil {
			return nil, dto.Meta{}, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return nil, dto.Meta{}, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
	}
	return items, dto.NewMeta(page, limit, total), nil
}
