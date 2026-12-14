package persistence

import (
	"context"
	"database/sql"
	"errors"

	domainerr "platform-service/internal/domain/errors"
	"platform-service/internal/domain/plan/constant"
	"platform-service/internal/domain/plan/entity"
	planvo "platform-service/internal/domain/plan/valueobject"
	pricingvo "platform-service/internal/domain/pricing/valueobject"
	subvo "platform-service/internal/domain/subscription/valueobject"
)

const (
	planDefaultIndex  = "uq_plans_default"
	planUnitBenefitFK = "fk_plans_unit_benefit"
	planColumns       = `id, solution_id, code, name, description, currency, price_model, unit_benefit_id, trial_days,
	is_active, is_public, self_service, is_default, is_featured, sort_order, created_at, updated_at, deleted_at`
)

// PostgresPlanRepository implements repository.PlanRepository.
type PostgresPlanRepository struct {
	db *sql.DB
}

func NewPostgresPlanRepository(db *sql.DB) *PostgresPlanRepository {
	return &PostgresPlanRepository{db: db}
}

func (r *PostgresPlanRepository) Save(ctx context.Context, p *entity.Plan) error {
	const q = `
		INSERT INTO plans (` + planColumns + `)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			currency = EXCLUDED.currency,
			price_model = EXCLUDED.price_model,
			unit_benefit_id = EXCLUDED.unit_benefit_id,
			trial_days = EXCLUDED.trial_days,
			is_active = EXCLUDED.is_active,
			is_public = EXCLUDED.is_public,
			self_service = EXCLUDED.self_service,
			is_default = EXCLUDED.is_default,
			is_featured = EXCLUDED.is_featured,
			sort_order = EXCLUDED.sort_order,
			deleted_at = EXCLUDED.deleted_at
		RETURNING created_at, updated_at`

	exec := execFromContext(ctx, r.db)
	err := exec.QueryRowContext(ctx, q,
		p.ID, p.SolutionID, p.Code.Value(), p.Name, p.Description, p.Currency.String(), string(p.PriceModel), p.UnitBenefitID,
		p.TrialDays, p.IsActive, p.IsPublic, p.SelfService, p.IsDefault, p.IsFeatured, p.SortOrder, p.CreatedAt, p.UpdatedAt, p.DeletedAt,
	).Scan(&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		switch {
		case isUniqueViolation(err) && constraintName(err) == planDefaultIndex:
			return domainerr.New(constant.CodePlanDefaultConflict)
		case isUniqueViolation(err):
			return domainerr.New(constant.CodePlanCodeDuplicate)
		case isForeignKeyViolation(err) && constraintName(err) == planUnitBenefitFK:
			return domainerr.New(constant.CodePlanUnitBenefitInvalid)
		}
		return domainerr.Wrap(constant.CodePlanPersistenceFailed, err)
	}
	for _, c := range p.Cycles {
		if _, err := exec.ExecContext(ctx, `
			INSERT INTO plan_cycles (id, plan_id, code, months, price, is_active)
			VALUES ($1, $2, $3, $4, $5::numeric, $6)
			ON CONFLICT (id) DO UPDATE SET price = EXCLUDED.price, is_active = EXCLUDED.is_active`,
			c.ID, p.ID, c.Code, c.Months, c.Price.String(), c.IsActive); err != nil {
			if isUniqueViolation(err) {
				return domainerr.New(constant.CodeCycleDuplicate)
			}
			return domainerr.Wrap(constant.CodePlanPersistenceFailed, err)
		}
	}
	return nil
}

func (r *PostgresPlanRepository) FindByID(ctx context.Context, id string) (*entity.Plan, error) {
	return r.find(ctx, id, "")
}

func (r *PostgresPlanRepository) FindByIDForUpdate(ctx context.Context, id string) (*entity.Plan, error) {
	return r.find(ctx, id, " FOR UPDATE")
}

func (r *PostgresPlanRepository) FindByIDForShare(ctx context.Context, id string) (*entity.Plan, error) {
	return r.find(ctx, id, " FOR SHARE")
}

func (r *PostgresPlanRepository) find(ctx context.Context, id, lock string) (*entity.Plan, error) {
	var (
		p                     entity.Plan
		code, currency, model string
	)
	err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT `+planColumns+` FROM plans WHERE id = $1 AND deleted_at IS NULL`+lock, id,
	).Scan(&p.ID, &p.SolutionID, &code, &p.Name, &p.Description, &currency, &model, &p.UnitBenefitID, &p.TrialDays,
		&p.IsActive, &p.IsPublic, &p.SelfService, &p.IsDefault, &p.IsFeatured, &p.SortOrder, &p.CreatedAt, &p.UpdatedAt, &p.DeletedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodePlanNotFound)
		}
		return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	if p.Code, err = planvo.NewPlanCode(code); err != nil {
		return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	if p.Currency, err = pricingvo.NewCurrency(currency); err != nil {
		return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	if p.PriceModel, err = planvo.NewPriceModel(model); err != nil {
		return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	if p.Cycles, err = r.cycles(ctx, p.ID); err != nil {
		return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	return &p, nil
}

// price di-cast ke TEXT agar presisi NUMERIC terjaga (tanpa float).
func (r *PostgresPlanRepository) cycles(ctx context.Context, planID string) ([]entity.Cycle, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx,
		`SELECT id, code, months, price::text, is_active FROM plan_cycles WHERE plan_id = $1 ORDER BY months, code`, planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []entity.Cycle
	for rows.Next() {
		var (
			c     entity.Cycle
			price string
		)
		if err := rows.Scan(&c.ID, &c.Code, &c.Months, &price, &c.IsActive); err != nil {
			return nil, err
		}
		if c.Price, err = pricingvo.NewPrice(price); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *PostgresPlanRepository) FindByCodeForShare(ctx context.Context, solutionID, code string) (*entity.Plan, error) {
	var id string
	err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT id FROM plans WHERE solution_id = $1 AND code = $2 AND deleted_at IS NULL FOR SHARE`, solutionID, code).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domainerr.New(constant.CodePlanNotFound)
	}
	if err != nil {
		return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	return r.find(ctx, id, "")
}

func (r *PostgresPlanRepository) FindDefaultForShare(ctx context.Context, solutionID string) (*entity.Plan, error) {
	var id string
	err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT id FROM plans WHERE solution_id = $1 AND is_default FOR SHARE`, solutionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	return r.find(ctx, id, "")
}

func (r *PostgresPlanRepository) ClearDefault(ctx context.Context, solutionID, exceptPlanID string) error {
	if _, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`UPDATE plans SET is_default = FALSE WHERE solution_id = $1 AND id <> $2 AND is_default`, solutionID, exceptPlanID); err != nil {
		return domainerr.Wrap(constant.CodePlanPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresPlanRepository) HasLiveSubscription(ctx context.Context, planID string) (bool, error) {
	var ok bool
	if err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM subscriptions WHERE $1 IN (plan_id, pending_plan_id) AND status = ANY($2::text[]))`,
		planID, subvo.LiveStatuses).Scan(&ok); err != nil {
		return false, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	return ok, nil
}

// PostgresPlanBenefitRepository implements repository.PlanBenefitRepository.
type PostgresPlanBenefitRepository struct {
	db *sql.DB
}

func NewPostgresPlanBenefitRepository(db *sql.DB) *PostgresPlanBenefitRepository {
	return &PostgresPlanBenefitRepository{db: db}
}

func (r *PostgresPlanBenefitRepository) ReplaceAll(ctx context.Context, planID string, items []entity.PlanBenefit) error {
	exec := execFromContext(ctx, r.db)
	if _, err := exec.ExecContext(ctx, `DELETE FROM plan_benefits WHERE plan_id = $1`, planID); err != nil {
		return domainerr.Wrap(constant.CodePlanPersistenceFailed, err)
	}
	for _, it := range items {
		_, err := exec.ExecContext(ctx,
			`INSERT INTO plan_benefits (plan_id, benefit_id, solution_id, value) VALUES ($1, $2, $3, $4::jsonb)`,
			it.PlanID, it.BenefitID, it.SolutionID, string(it.Value))
		if err != nil {
			if isForeignKeyViolation(err) {
				return domainerr.New(benefitSolutionMismatch)
			}
			return domainerr.Wrap(constant.CodePlanPersistenceFailed, err)
		}
	}
	return nil
}

func (r *PostgresPlanBenefitRepository) Set(ctx context.Context, it entity.PlanBenefit) error {
	_, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO plan_benefits (plan_id, benefit_id, solution_id, value) VALUES ($1, $2, $3, $4::jsonb)
		ON CONFLICT (plan_id, benefit_id) DO UPDATE SET value = EXCLUDED.value`,
		it.PlanID, it.BenefitID, it.SolutionID, string(it.Value))
	if err != nil {
		if isForeignKeyViolation(err) {
			return domainerr.New(benefitSolutionMismatch)
		}
		return domainerr.Wrap(constant.CodePlanPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresPlanBenefitRepository) Delete(ctx context.Context, planID, benefitID string) error {
	res, err := execFromContext(ctx, r.db).ExecContext(ctx, `DELETE FROM plan_benefits WHERE plan_id = $1 AND benefit_id = $2`, planID, benefitID)
	if err != nil {
		return domainerr.Wrap(constant.CodePlanPersistenceFailed, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return domainerr.New(constant.CodePlanBenefitNotFound)
	}
	return nil
}

func (r *PostgresPlanBenefitRepository) BenefitIDs(ctx context.Context, planID string) (map[string]bool, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, `SELECT benefit_id FROM plan_benefits WHERE plan_id = $1`, planID)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodePlanQueryFailed, err)
	}
	return out, nil
}
