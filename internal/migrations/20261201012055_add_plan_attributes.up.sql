ALTER TABLE plans
    ADD COLUMN price_model     VARCHAR(20) NOT NULL DEFAULT 'flat',
    ADD COLUMN unit_benefit_id UUID        NULL,
    ADD COLUMN trial_days      INTEGER     NOT NULL DEFAULT 0,
    ADD COLUMN is_public       BOOLEAN     NOT NULL DEFAULT TRUE,
    ADD COLUMN self_service    BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN is_default      BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN is_featured     BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN sort_order      INTEGER     NOT NULL DEFAULT 0,
    ADD CONSTRAINT ck_plans_price_model CHECK (price_model IN ('flat', 'per_unit', 'custom')),
    ADD CONSTRAINT ck_plans_unit_benefit CHECK ((price_model = 'per_unit') = (unit_benefit_id IS NOT NULL)),
    ADD CONSTRAINT ck_plans_trial_days CHECK (trial_days BETWEEN 0 AND 365),
    ADD CONSTRAINT ck_plans_self_service CHECK (is_public OR NOT self_service),
    ADD CONSTRAINT ck_plans_default CHECK (NOT is_default OR (is_active AND deleted_at IS NULL)),
    ADD CONSTRAINT fk_plans_unit_benefit FOREIGN KEY (unit_benefit_id, solution_id) REFERENCES benefits (id, solution_id);

-- Maksimal satu plan default per solution.
CREATE UNIQUE INDEX uq_plans_default ON plans (solution_id) WHERE is_default;
CREATE INDEX idx_plans_unit_benefit_id ON plans (unit_benefit_id) WHERE unit_benefit_id IS NOT NULL;
