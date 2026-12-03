package persistence

import (
	"context"
	"database/sql"

	"platform-service/internal/app/port"
	"platform-service/internal/domain/authsession/constant"
	sessionservice "platform-service/internal/domain/authsession/service"
	domainerr "platform-service/internal/domain/errors"
)

// PostgresSessionBranchQuery mengimplementasikan port.SessionBranchReader.
type PostgresSessionBranchQuery struct {
	db *sql.DB
}

func NewPostgresSessionBranchQuery(db *sql.DB) *PostgresSessionBranchQuery {
	return &PostgresSessionBranchQuery{db: db}
}

var _ port.SessionBranchReader = (*PostgresSessionBranchQuery)(nil)

// BranchGrants: assignment tanpa nilai scope branch = level company (semua cabang);
// assignment dengan scope_values.branch = cabang itu.
func (q *PostgresSessionBranchQuery) BranchGrants(ctx context.Context, companyID, userID, solutionID, consoleSolutionCode string) (sessionservice.BranchGrants, error) {
	const stmt = `
		SELECT COALESCE(bool_or(a.scope_values->>'branch' IS NULL), false),
		       to_jsonb(COALESCE(array_agg(DISTINCT a.scope_values->>'branch') FILTER (WHERE a.scope_values->>'branch' IS NOT NULL), '{}'))
		FROM user_role_assignments a
		JOIN roles r ON r.id = a.role_id AND r.deleted_at IS NULL
		JOIN solutions s ON s.id = r.solution_id
		WHERE a.company_id = $1 AND a.user_id = $2
		  AND (r.solution_id = $3 OR (s.code = $4 AND r.code = 'company_admin'))`
	var g sessionservice.BranchGrants
	var ids []string
	if err := execFromContext(ctx, q.db).QueryRowContext(ctx, stmt, companyID, userID, solutionID, consoleSolutionCode).
		Scan(&g.AllBranches, jsonStrings{&ids}); err != nil {
		return g, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
	}
	g.BranchIDs = ids
	return g, nil
}

func (q *PostgresSessionBranchQuery) ActiveBranches(ctx context.Context, companyID, solutionID string) ([]port.SessionBranchOption, error) {
	rows, err := execFromContext(ctx, q.db).QueryContext(ctx, `
		SELECT b.id, b.code, b.name FROM branches b
		WHERE b.company_id = $1 AND b.deleted_at IS NULL AND b.status = 'active'
		  AND (NOT `+sprintf(solutionLimitsBranches, "$2")+`
			OR EXISTS (SELECT 1 FROM solution_branches sb WHERE sb.solution_id = $2 AND sb.branch_id = b.id))
		ORDER BY b.name, b.id`, companyID, solutionID)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
	}
	defer rows.Close()
	out := []port.SessionBranchOption{}
	for rows.Next() {
		var b port.SessionBranchOption
		if err := rows.Scan(&b.ID, &b.Code, &b.Name); err != nil {
			return nil, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeSessionQueryFailed, err)
	}
	return out, nil
}
