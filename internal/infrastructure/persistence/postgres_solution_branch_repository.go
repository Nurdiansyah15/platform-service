package persistence

import (
	"context"
	"database/sql"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/organization/constant"
	"platform-service/internal/domain/organization/entity"
)

// PostgresSolutionBranchRepository implements repository.SolutionBranchRepository.
type PostgresSolutionBranchRepository struct {
	db *sql.DB
}

func NewPostgresSolutionBranchRepository(db *sql.DB) *PostgresSolutionBranchRepository {
	return &PostgresSolutionBranchRepository{db: db}
}

func (r *PostgresSolutionBranchRepository) Activate(ctx context.Context, sb *entity.SolutionBranch) (bool, error) {
	res, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO solution_branches (company_id, solution_id, branch_id, activated_at, activated_by)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING`,
		sb.CompanyID, sb.SolutionID, sb.BranchID, sb.ActivatedAt, sb.ActivatedBy)
	if err != nil {
		if isForeignKeyViolation(err) {
			return false, domainerr.New(constant.CodeBranchNotFound)
		}
		return false, domainerr.Wrap(constant.CodeOrgPersistenceFailed, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, domainerr.Wrap(constant.CodeOrgPersistenceFailed, err)
	}
	return n > 0, nil
}

func (r *PostgresSolutionBranchRepository) Deactivate(ctx context.Context, solutionID, branchID string) (bool, error) {
	res, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`DELETE FROM solution_branches WHERE solution_id = $1 AND branch_id = $2`, solutionID, branchID)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeOrgPersistenceFailed, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, domainerr.Wrap(constant.CodeOrgPersistenceFailed, err)
	}
	return n > 0, nil
}

func (r *PostgresSolutionBranchRepository) IsActive(ctx context.Context, solutionID, branchID string) (bool, error) {
	var ok bool
	if err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM solution_branches WHERE solution_id = $1 AND branch_id = $2)`, solutionID, branchID,
	).Scan(&ok); err != nil {
		return false, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
	}
	return ok, nil
}

func (r *PostgresSolutionBranchRepository) Inactive(ctx context.Context, companyID, solutionID string, limit int) ([]string, error) {
	return r.ids(ctx, `
		SELECT b.id FROM branches b
		WHERE b.company_id = $1 AND b.deleted_at IS NULL AND b.status = 'active'
		  AND NOT EXISTS (SELECT 1 FROM solution_branches sb WHERE sb.solution_id = $2 AND sb.branch_id = b.id)
		ORDER BY b.created_at, b.id
		LIMIT CASE WHEN $3::int < 0 THEN NULL ELSE $3::int END`, companyID, solutionID, limit)
}

func (r *PostgresSolutionBranchRepository) RemoveBranch(ctx context.Context, branchID string) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx, `DELETE FROM solution_branches WHERE branch_id = $1`, branchID); err != nil {
		return domainerr.Wrap(constant.CodeOrgPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresSolutionBranchRepository) LiveCompanies(ctx context.Context, solutionID string) ([]string, error) {
	return r.ids(ctx, `SELECT DISTINCT company_id FROM subscriptions WHERE solution_id = $1 AND status = ANY($2::text[])
		ORDER BY company_id`, solutionID, liveStatuses)
}

func (r *PostgresSolutionBranchRepository) LimitedSolutions(ctx context.Context, companyID string) ([]string, error) {
	return r.ids(ctx, `
		SELECT DISTINCT s.id FROM solutions s
		JOIN subscriptions sub ON sub.solution_id = s.id AND sub.company_id = $1 AND sub.status = ANY($2::text[])
		WHERE s.access_mode = 'subscription' AND EXISTS (SELECT 1 FROM benefits bf WHERE bf.solution_id = s.id
			AND bf.usage_source = 'platform.branches' AND bf.enforcement = 'hard' AND bf.status = 'active')
		ORDER BY s.id`, companyID, liveStatuses)
}

func (r *PostgresSolutionBranchRepository) ids(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeOrgQueryFailed, err)
	}
	return out, nil
}
