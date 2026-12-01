-- Siklus plan: satu plan dapat ditawarkan dalam beberapa siklus (mis. bulanan, triwulanan, tahunan).
-- Siklus tidak dihapus, hanya dinonaktifkan.
CREATE TABLE plan_cycles (
    id         UUID          PRIMARY KEY DEFAULT gen_random_uuid(),
    plan_id    UUID          NOT NULL REFERENCES plans (id),
    code       VARCHAR(30)   NOT NULL,
    months     INTEGER       NOT NULL,
    price      NUMERIC(18,2) NOT NULL DEFAULT 0,
    is_active  BOOLEAN       NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ   NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_plan_cycles_plan_code UNIQUE (plan_id, code),
    CONSTRAINT uq_plan_cycles_id_plan UNIQUE (id, plan_id),
    CONSTRAINT ck_plan_cycles_code CHECK (code ~ '^[a-z][a-z0-9_-]*$'),
    CONSTRAINT ck_plan_cycles_months CHECK (months BETWEEN 1 AND 120),
    CONSTRAINT ck_plan_cycles_price CHECK (price >= 0)
);

CREATE TRIGGER trg_plan_cycles_updated_at
    BEFORE UPDATE ON plan_cycles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

INSERT INTO plan_cycles (plan_id, code, months, price)
SELECT id, billing_cycle, CASE billing_cycle WHEN 'yearly' THEN 12 ELSE 1 END, price FROM plans;

ALTER TABLE plans
    DROP COLUMN price,
    DROP COLUMN billing_cycle;

CREATE INDEX idx_subscriptions_plan_id ON subscriptions (plan_id);

-- subscriptions.billing_cycle kini menyimpan kode siklus plan.
ALTER TABLE subscriptions DROP CONSTRAINT ck_subscriptions_billing_cycle;
ALTER TABLE subscriptions ADD CONSTRAINT ck_subscriptions_billing_cycle CHECK (billing_cycle ~ '^[a-z][a-z0-9_-]*$');
