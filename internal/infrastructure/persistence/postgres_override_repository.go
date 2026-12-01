package persistence

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"platform-service/internal/domain/entitlement/constant"
	"platform-service/internal/domain/entitlement/entity"
	domainerr "platform-service/internal/domain/errors"
)

// PostgresOverrideRepository implements repository.OverrideRepository.
type PostgresOverrideRepository struct {
	db *sql.DB
}

func NewPostgresOverrideRepository(db *sql.DB) *PostgresOverrideRepository {
	return &PostgresOverrideRepository{db: db}
}

const overrideColumns = `id, company_id, solution_id, benefit_id, value, reason, expires_at, created_by, created_at, updated_at`

func (r *PostgresOverrideRepository) Upsert(ctx context.Context, o *entity.Override) error {
	saved, err := scanOverride(execFromContext(ctx, r.db).QueryRowContext(ctx, `
		INSERT INTO company_benefit_overrides (`+overrideColumns+`)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7, $8, $9, $10)
		ON CONFLICT (company_id, benefit_id) DO UPDATE SET
			value = EXCLUDED.value, reason = EXCLUDED.reason, expires_at = EXCLUDED.expires_at,
			created_by = EXCLUDED.created_by, expiry_notified_at = NULL
		RETURNING `+overrideColumns,
		o.ID, o.CompanyID, o.SolutionID, o.BenefitID, string(o.Value), o.Reason, o.ExpiresAt, o.CreatedBy, o.CreatedAt, o.UpdatedAt))
	if err != nil {
		return domainerr.Wrap(constant.CodeEntitlementPersistenceFailed, err)
	}
	*o = *saved
	return nil
}

func (r *PostgresOverrideRepository) List(ctx context.Context, companyID, solutionID string) ([]*entity.Override, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx,
		`SELECT `+overrideColumns+` FROM company_benefit_overrides WHERE company_id = $1 AND solution_id = $2 ORDER BY created_at, id`, companyID, solutionID)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeEntitlementQueryFailed, err)
	}
	defer rows.Close()
	var out []*entity.Override
	for rows.Next() {
		o, err := scanOverride(rows)
		if err != nil {
			return nil, domainerr.Wrap(constant.CodeEntitlementQueryFailed, err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeEntitlementQueryFailed, err)
	}
	return out, nil
}

func (r *PostgresOverrideRepository) Delete(ctx context.Context, companyID, benefitID string) error {
	res, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`DELETE FROM company_benefit_overrides WHERE company_id = $1 AND benefit_id = $2`, companyID, benefitID)
	if err != nil {
		return domainerr.Wrap(constant.CodeEntitlementPersistenceFailed, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return domainerr.New(constant.CodeOverrideNotFound)
	}
	return nil
}

func (r *PostgresOverrideRepository) ClaimExpired(ctx context.Context, now time.Time) (*entity.Override, error) {
	o, err := scanOverride(execFromContext(ctx, r.db).QueryRowContext(ctx, `
		UPDATE company_benefit_overrides SET expiry_notified_at = $1
		WHERE id = (SELECT id FROM company_benefit_overrides
			WHERE expires_at <= $1 AND expiry_notified_at IS NULL ORDER BY expires_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+overrideColumns, now.UTC()))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeEntitlementQueryFailed, err)
	}
	return o, nil
}

func scanOverride(row interface{ Scan(dest ...any) error }) (*entity.Override, error) {
	var (
		o     entity.Override
		value []byte
	)
	if err := row.Scan(&o.ID, &o.CompanyID, &o.SolutionID, &o.BenefitID, &value, &o.Reason, &o.ExpiresAt, &o.CreatedBy, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return nil, err
	}
	o.Value = value
	if o.ExpiresAt != nil {
		e := o.ExpiresAt.UTC()
		o.ExpiresAt = &e
	}
	return &o, nil
}
