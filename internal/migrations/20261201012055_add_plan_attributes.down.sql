DROP INDEX idx_plans_unit_benefit_id;
DROP INDEX uq_plans_default;

ALTER TABLE plans
    DROP CONSTRAINT fk_plans_unit_benefit,
    DROP CONSTRAINT ck_plans_default,
    DROP CONSTRAINT ck_plans_self_service,
    DROP CONSTRAINT ck_plans_trial_days,
    DROP CONSTRAINT ck_plans_unit_benefit,
    DROP CONSTRAINT ck_plans_price_model,
    DROP COLUMN sort_order,
    DROP COLUMN is_featured,
    DROP COLUMN is_default,
    DROP COLUMN self_service,
    DROP COLUMN is_public,
    DROP COLUMN trial_days,
    DROP COLUMN unit_benefit_id,
    DROP COLUMN price_model;
