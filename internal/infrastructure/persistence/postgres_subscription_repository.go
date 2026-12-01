package persistence

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	domainerr "platform-service/internal/domain/errors"
	pricingvo "platform-service/internal/domain/pricing/valueobject"
	"platform-service/internal/domain/subscription/constant"
	"platform-service/internal/domain/subscription/entity"
	"platform-service/internal/domain/subscription/service"
	"platform-service/internal/domain/subscription/valueobject"
)

const (
	subscriptionLiveIndex = "uq_subscriptions_live_company_solution"

	subscriptionColumns = `id, company_id, solution_id, plan_id, plan_cycle_id, status, billing_cycle,
	current_period_start, current_period_end, anchor_day, trial_ends_at, convert_after_trial, auto_renew,
	pending_plan_id, pending_cycle_id, cancel_at_period_end, canceled_at, paused_at, custom_price, note,
	price_at_purchase, currency, created_at, updated_at`
)

// subscriptionReadColumns — harga di-cast ke TEXT agar presisi NUMERIC terjaga.
var subscriptionReadColumns = strings.NewReplacer("custom_price", "custom_price::text", "price_at_purchase", "price_at_purchase::text").Replace(subscriptionColumns)

// PostgresSubscriptionRepository implements repository.SubscriptionRepository.
type PostgresSubscriptionRepository struct {
	db *sql.DB
}

func NewPostgresSubscriptionRepository(db *sql.DB) *PostgresSubscriptionRepository {
	return &PostgresSubscriptionRepository{db: db}
}

func (r *PostgresSubscriptionRepository) Save(ctx context.Context, s *entity.Subscription) error {
	const q = `
		INSERT INTO subscriptions (` + subscriptionColumns + `)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19::numeric, $20, $21::numeric, $22, $23, $24)
		ON CONFLICT (id) DO UPDATE SET
			plan_id = EXCLUDED.plan_id,
			plan_cycle_id = EXCLUDED.plan_cycle_id,
			status = EXCLUDED.status,
			billing_cycle = EXCLUDED.billing_cycle,
			current_period_start = EXCLUDED.current_period_start,
			current_period_end = EXCLUDED.current_period_end,
			anchor_day = EXCLUDED.anchor_day,
			trial_ends_at = EXCLUDED.trial_ends_at,
			convert_after_trial = EXCLUDED.convert_after_trial,
			auto_renew = EXCLUDED.auto_renew,
			pending_plan_id = EXCLUDED.pending_plan_id,
			pending_cycle_id = EXCLUDED.pending_cycle_id,
			cancel_at_period_end = EXCLUDED.cancel_at_period_end,
			canceled_at = EXCLUDED.canceled_at,
			paused_at = EXCLUDED.paused_at,
			custom_price = EXCLUDED.custom_price,
			note = EXCLUDED.note,
			price_at_purchase = EXCLUDED.price_at_purchase,
			currency = EXCLUDED.currency
		RETURNING created_at, updated_at`

	var customPrice *string
	if s.CustomPrice != nil {
		v := s.CustomPrice.String()
		customPrice = &v
	}
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q,
		s.ID, s.CompanyID, s.SolutionID, s.PlanID, s.CycleID, s.Status.String(), s.BillingCycle,
		s.CurrentPeriodStart, s.CurrentPeriodEnd, s.AnchorDay, s.TrialEndsAt, s.ConvertAfterTrial, s.AutoRenew,
		s.PendingPlanID, s.PendingCycleID, s.CancelAtPeriodEnd, s.CanceledAt, s.PausedAt, customPrice, s.Note,
		s.PriceAtPurchase.String(), s.Currency.String(), s.CreatedAt, s.UpdatedAt,
	).Scan(&s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) && constraintName(err) == subscriptionLiveIndex {
			return domainerr.New(constant.CodeSubscriptionAlreadyLive)
		}
		if isForeignKeyViolation(err) {
			return domainerr.New(constant.CodeSubscriptionPlanUnavailable)
		}
		return domainerr.Wrap(constant.CodeSubscriptionPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresSubscriptionRepository) FindByID(ctx context.Context, id string) (*entity.Subscription, error) {
	return r.findOne(ctx, `WHERE id = $1`, id)
}

func (r *PostgresSubscriptionRepository) FindByIDForUpdate(ctx context.Context, id string) (*entity.Subscription, error) {
	return r.findOne(ctx, `WHERE id = $1 FOR UPDATE`, id)
}

func (r *PostgresSubscriptionRepository) FindLive(ctx context.Context, companyID, solutionID string) (*entity.Subscription, error) {
	return r.findOne(ctx, `WHERE company_id = $1 AND solution_id = $2 AND status = ANY($3::text[])`,
		companyID, solutionID, valueobject.LiveStatuses)
}

func (r *PostgresSubscriptionRepository) findOne(ctx context.Context, where string, args ...any) (*entity.Subscription, error) {
	s, err := scanSubscription(execFromContext(ctx, r.db).QueryRowContext(ctx, `SELECT `+subscriptionReadColumns+` FROM subscriptions `+where, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeSubscriptionNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return s, nil
}

func scanSubscription(row interface{ Scan(dest ...any) error }) (*entity.Subscription, error) {
	var (
		s                       entity.Subscription
		status, price, currency string
		customPrice             *string
	)
	err := row.Scan(&s.ID, &s.CompanyID, &s.SolutionID, &s.PlanID, &s.CycleID, &status, &s.BillingCycle,
		&s.CurrentPeriodStart, &s.CurrentPeriodEnd, &s.AnchorDay, &s.TrialEndsAt, &s.ConvertAfterTrial, &s.AutoRenew,
		&s.PendingPlanID, &s.PendingCycleID, &s.CancelAtPeriodEnd, &s.CanceledAt, &s.PausedAt, &customPrice, &s.Note,
		&price, &currency, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	// Aritmetika bulan dan tanggal jangkar selalu dalam UTC.
	for _, t := range []*time.Time{s.CurrentPeriodStart, s.CurrentPeriodEnd, s.TrialEndsAt, s.CanceledAt, s.PausedAt} {
		if t != nil {
			*t = t.UTC()
		}
	}
	if s.Status, err = valueobject.NewSubscriptionStatus(status); err != nil {
		return nil, err
	}
	if customPrice != nil {
		p, err := pricingvo.NewPrice(*customPrice)
		if err != nil {
			return nil, err
		}
		s.CustomPrice = &p
	}
	if s.PriceAtPurchase, err = pricingvo.NewPrice(price); err != nil {
		return nil, err
	}
	if s.Currency, err = pricingvo.NewCurrency(currency); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *PostgresSubscriptionRepository) ListLiveByCompanyForUpdate(ctx context.Context, companyID string) ([]*entity.Subscription, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, `SELECT `+subscriptionReadColumns+`
		FROM subscriptions WHERE company_id = $1 AND status = ANY($2::text[]) ORDER BY id FOR UPDATE`, companyID, valueobject.LiveStatuses)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	defer rows.Close()
	var out []*entity.Subscription
	for rows.Next() {
		s, err := scanSubscription(rows)
		if err != nil {
			return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return out, nil
}

func (r *PostgresSubscriptionRepository) ClaimDue(ctx context.Context, now, pastDueUntil time.Time, skip []string) (*entity.Subscription, error) {
	if skip == nil {
		skip = []string{}
	}
	s, err := scanSubscription(execFromContext(ctx, r.db).QueryRowContext(ctx, `SELECT `+subscriptionReadColumns+`
		FROM subscriptions
		WHERE status IN ('trialing', 'active', 'past_due') AND paused_at IS NULL
		  AND ((status <> 'past_due' AND current_period_end <= $1) OR (status = 'past_due' AND current_period_end <= $2))
		  AND NOT (id = ANY($3::uuid[]))
		ORDER BY current_period_end LIMIT 1
		FOR UPDATE SKIP LOCKED`, now.UTC(), pastDueUntil.UTC(), skip))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return s, nil
}

func (r *PostgresSubscriptionRepository) ClaimGraceEnded(ctx context.Context, now time.Time, grace time.Duration) (*entity.Subscription, error) {
	s, err := scanSubscription(execFromContext(ctx, r.db).QueryRowContext(ctx, `
		UPDATE subscriptions SET access_notified_until = current_period_end
		WHERE id = (SELECT id FROM subscriptions
			WHERE status = 'past_due' AND paused_at IS NULL AND current_period_end <= $1
			  AND access_notified_until IS DISTINCT FROM current_period_end
			ORDER BY current_period_end LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+subscriptionReadColumns, now.Add(-grace).UTC()))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return s, nil
}

func (r *PostgresSubscriptionRepository) ListTrialsEnding(ctx context.Context, now, until time.Time) ([]string, error) {
	return r.ids(ctx, `SELECT id FROM subscriptions
		WHERE status = 'trialing' AND paused_at IS NULL AND NOT cancel_at_period_end AND current_period_end > $1 AND current_period_end <= $2
		ORDER BY current_period_end`, now.UTC(), until.UTC())
}

func (r *PostgresSubscriptionRepository) ListLiveIDsByPlan(ctx context.Context, planID string) ([]string, error) {
	return r.ids(ctx, `SELECT id FROM subscriptions WHERE plan_id = $1 AND status = ANY($2::text[]) ORDER BY id`, planID, valueobject.LiveStatuses)
}

func (r *PostgresSubscriptionRepository) ids(ctx context.Context, q string, args ...any) ([]string, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return out, nil
}

func (r *PostgresSubscriptionRepository) HasUsable(ctx context.Context, companyID, solutionID string) (bool, error) {
	var ok bool
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM subscriptions
			WHERE company_id = $1 AND solution_id = $2 AND status = ANY($3::text[]))`,
		companyID, solutionID, valueobject.UsableStatuses,
	).Scan(&ok)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return ok, nil
}

// PostgresSubscriptionAddonRepository implements repository.SubscriptionAddonRepository.
type PostgresSubscriptionAddonRepository struct {
	db *sql.DB
}

func NewPostgresSubscriptionAddonRepository(db *sql.DB) *PostgresSubscriptionAddonRepository {
	return &PostgresSubscriptionAddonRepository{db: db}
}

func (r *PostgresSubscriptionAddonRepository) Save(ctx context.Context, a *entity.SubscriptionAddon) error {
	const q = `
		INSERT INTO subscription_addons (id, subscription_id, addon_id, solution_id, quantity, unit_price_at_purchase,
			currency, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6::numeric, $7, $8, $9, $10)
		ON CONFLICT (id) DO UPDATE SET
			quantity = EXCLUDED.quantity,
			unit_price_at_purchase = EXCLUDED.unit_price_at_purchase,
			currency = EXCLUDED.currency,
			status = EXCLUDED.status
		RETURNING created_at, updated_at`

	err := execFromContext(ctx, r.db).QueryRowContext(ctx, q,
		a.ID, a.SubscriptionID, a.AddonID, a.SolutionID, a.Quantity, a.UnitPriceAtPurchase.String(),
		a.Currency.String(), string(a.Status), a.CreatedAt, a.UpdatedAt,
	).Scan(&a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		if isUniqueViolation(err) {
			return domainerr.New(constant.CodeSubscriptionAddonAlreadyActive)
		}
		if isForeignKeyViolation(err) {
			return domainerr.New(constant.CodeSubscriptionAddonUnavailable)
		}
		return domainerr.Wrap(constant.CodeSubscriptionPersistenceFailed, err)
	}
	return nil
}

const subscriptionAddonColumns = `id, subscription_id, addon_id, solution_id, quantity, unit_price_at_purchase::text, currency, status,
	created_at, updated_at`

func (r *PostgresSubscriptionAddonRepository) Find(ctx context.Context, subscriptionID, addonID string) (*entity.SubscriptionAddon, error) {
	return r.findOne(ctx, `subscription_id = $1 AND addon_id = $2`, subscriptionID, addonID)
}

func (r *PostgresSubscriptionAddonRepository) FindByID(ctx context.Context, subscriptionID, id string) (*entity.SubscriptionAddon, error) {
	return r.findOne(ctx, `subscription_id = $1 AND id = $2`, subscriptionID, id)
}

func (r *PostgresSubscriptionAddonRepository) findOne(ctx context.Context, where string, args ...any) (*entity.SubscriptionAddon, error) {
	a, err := scanSubscriptionAddon(execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT `+subscriptionAddonColumns+` FROM subscription_addons WHERE `+where, args...))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, domainerr.New(constant.CodeSubscriptionAddonNotFound)
		}
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return a, nil
}

func (r *PostgresSubscriptionAddonRepository) ListActive(ctx context.Context, subscriptionID string) ([]*entity.SubscriptionAddon, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx,
		`SELECT `+subscriptionAddonColumns+` FROM subscription_addons WHERE subscription_id = $1 AND status = 'active' ORDER BY id`, subscriptionID)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	defer rows.Close()
	var out []*entity.SubscriptionAddon
	for rows.Next() {
		a, err := scanSubscriptionAddon(rows)
		if err != nil {
			return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return out, nil
}

func scanSubscriptionAddon(row interface{ Scan(dest ...any) error }) (*entity.SubscriptionAddon, error) {
	var (
		a                       entity.SubscriptionAddon
		price, currency, status string
	)
	err := row.Scan(&a.ID, &a.SubscriptionID, &a.AddonID, &a.SolutionID, &a.Quantity, &price, &currency, &status, &a.CreatedAt, &a.UpdatedAt)
	if err != nil {
		return nil, err
	}
	if a.UnitPriceAtPurchase, err = pricingvo.NewPrice(price); err != nil {
		return nil, err
	}
	if a.Currency, err = pricingvo.NewCurrency(currency); err != nil {
		return nil, err
	}
	a.Status = entity.SubscriptionAddonStatus(status)
	return &a, nil
}

// PostgresTrialRepository implements repository.TrialRepository.
type PostgresTrialRepository struct {
	db *sql.DB
}

func NewPostgresTrialRepository(db *sql.DB) *PostgresTrialRepository {
	return &PostgresTrialRepository{db: db}
}

func (r *PostgresTrialRepository) Record(ctx context.Context, companyID, solutionID, subscriptionID string) error {
	_, err := execFromContext(ctx, r.db).ExecContext(ctx,
		`INSERT INTO subscription_trials (company_id, solution_id, subscription_id) VALUES ($1, $2, $3)`, companyID, solutionID, subscriptionID)
	if isUniqueViolation(err) {
		return domainerr.New(constant.CodeSubscriptionTrialUsed)
	}
	if err != nil {
		return domainerr.Wrap(constant.CodeSubscriptionPersistenceFailed, err)
	}
	return nil
}

func (r *PostgresTrialRepository) MarkReminded(ctx context.Context, subscriptionID string, trialEndsAt time.Time, days int) (bool, error) {
	res, err := execFromContext(ctx, r.db).ExecContext(ctx, `
		INSERT INTO subscription_trial_reminders (subscription_id, trial_ends_at, days) VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING`, subscriptionID, trialEndsAt.UTC(), days)
	if err != nil {
		return false, domainerr.Wrap(constant.CodeSubscriptionPersistenceFailed, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, domainerr.Wrap(constant.CodeSubscriptionPersistenceFailed, err)
	}
	return n > 0, nil
}

// PostgresSnapshotRepository implements repository.SnapshotRepository.
type PostgresSnapshotRepository struct {
	db *sql.DB
}

func NewPostgresSnapshotRepository(db *sql.DB) *PostgresSnapshotRepository {
	return &PostgresSnapshotRepository{db: db}
}

func (r *PostgresSnapshotRepository) ReplacePlanSnapshots(ctx context.Context, subscriptionID string, rows []entity.BenefitSnapshot) error {
	return r.replace(ctx, `DELETE FROM subscription_benefit_snapshots WHERE subscription_id = $1 AND subscription_addon_id IS NULL`, subscriptionID, rows)
}

func (r *PostgresSnapshotRepository) ReplaceAddonSnapshots(ctx context.Context, subscriptionAddonID string, rows []entity.BenefitSnapshot) error {
	return r.replace(ctx, `DELETE FROM subscription_benefit_snapshots WHERE subscription_addon_id = $1`, subscriptionAddonID, rows)
}

func (r *PostgresSnapshotRepository) replace(ctx context.Context, deleteQ, key string, rows []entity.BenefitSnapshot) error {
	exec := execFromContext(ctx, r.db)
	if _, err := exec.ExecContext(ctx, deleteQ, key); err != nil {
		return domainerr.Wrap(constant.CodeSubscriptionPersistenceFailed, err)
	}
	for _, s := range rows {
		_, err := exec.ExecContext(ctx, `
			INSERT INTO subscription_benefit_snapshots (id, subscription_id, subscription_addon_id, benefit_id, value, created_at)
			VALUES ($1, $2, $3, $4, $5::jsonb, $6)`,
			s.ID, s.SubscriptionID, s.SubscriptionAddonID, s.BenefitID, string(s.Value), s.CreatedAt)
		if err != nil {
			return domainerr.Wrap(constant.CodeSubscriptionPersistenceFailed, err)
		}
	}
	return nil
}

// PostgresBenefitValueSource implements service.BenefitValueSource.
type PostgresBenefitValueSource struct {
	db *sql.DB
}

func NewPostgresBenefitValueSource(db *sql.DB) *PostgresBenefitValueSource {
	return &PostgresBenefitValueSource{db: db}
}

func (r *PostgresBenefitValueSource) PlanBenefitValues(ctx context.Context, planID string) ([]service.BenefitValue, error) {
	return r.values(ctx, `SELECT benefit_id, value FROM plan_benefits WHERE plan_id = $1 ORDER BY benefit_id`, planID)
}

func (r *PostgresBenefitValueSource) AddonBenefitValues(ctx context.Context, addonID string) ([]service.BenefitValue, error) {
	return r.values(ctx, `SELECT benefit_id, value FROM addon_benefits WHERE addon_id = $1 ORDER BY benefit_id`, addonID)
}

func (r *PostgresBenefitValueSource) values(ctx context.Context, q, id string) ([]service.BenefitValue, error) {
	rows, err := execFromContext(ctx, r.db).QueryContext(ctx, q, id)
	if err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	defer rows.Close()
	var out []service.BenefitValue
	for rows.Next() {
		var (
			v     service.BenefitValue
			value []byte
		)
		if err := rows.Scan(&v.BenefitID, &value); err != nil {
			return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
		}
		v.Value = value
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return out, nil
}

func (r *PostgresTrialRepository) Used(ctx context.Context, companyID, solutionID string) (bool, error) {
	var ok bool
	if err := execFromContext(ctx, r.db).QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM subscription_trials WHERE company_id = $1 AND solution_id = $2)`, companyID, solutionID).Scan(&ok); err != nil {
		return false, domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return ok, nil
}

func (r *PostgresSubscriptionRepository) AutoSubscribePlan(ctx context.Context, companyID, solutionID string) (string, error) {
	var id string
	err := execFromContext(ctx, r.db).QueryRowContext(ctx, `
		SELECT p.id FROM solutions s JOIN plans p ON p.solution_id = s.id AND p.is_default
		WHERE s.id = $2 AND s.access_mode = 'subscription' AND s.auto_subscribe AND s.status = 'active'
		  AND NOT EXISTS (SELECT 1 FROM subscriptions x WHERE x.company_id = $1 AND x.solution_id = s.id)`, companyID, solutionID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", domainerr.Wrap(constant.CodeSubscriptionQueryFailed, err)
	}
	return id, nil
}

func (r *PostgresSubscriptionRepository) SolutionsNeedingSubscription(ctx context.Context, companyID string) (map[string]bool, error) {
	ids, err := r.ids(ctx, `SELECT s.id FROM solutions s WHERE s.access_mode = 'subscription'
		AND NOT EXISTS (SELECT 1 FROM subscriptions x WHERE x.company_id = $1 AND x.solution_id = s.id AND x.status = ANY($2::text[]))`,
		companyID, valueobject.LiveStatuses)
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}
