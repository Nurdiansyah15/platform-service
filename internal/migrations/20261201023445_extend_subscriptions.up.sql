-- Siklus hidup subscription: trial, perpanjangan, perubahan terjadwal, batal di akhir periode, jeda.
ALTER TABLE subscriptions
    ADD COLUMN plan_cycle_id        UUID          NULL,
    ADD COLUMN anchor_day           SMALLINT      NULL,
    ADD COLUMN trial_ends_at        TIMESTAMPTZ   NULL,
    ADD COLUMN convert_after_trial  BOOLEAN       NOT NULL DEFAULT FALSE,
    ADD COLUMN auto_renew           BOOLEAN       NOT NULL DEFAULT TRUE,
    ADD COLUMN pending_plan_id      UUID          NULL,
    ADD COLUMN pending_cycle_id     UUID          NULL,
    ADD COLUMN cancel_at_period_end BOOLEAN       NOT NULL DEFAULT FALSE,
    ADD COLUMN canceled_at          TIMESTAMPTZ   NULL,
    ADD COLUMN paused_at            TIMESTAMPTZ   NULL,
    ADD COLUMN custom_price         NUMERIC(18,2) NULL,
    ADD COLUMN note                 TEXT          NULL;

-- Siklus yang dirujuk subscription tetapi tidak ada di plan dibuat sebagai siklus nonaktif.
INSERT INTO plan_cycles (plan_id, code, months, price, is_active)
SELECT DISTINCT ON (s.plan_id, s.billing_cycle) s.plan_id, s.billing_cycle,
    CASE s.billing_cycle WHEN 'yearly' THEN 12 ELSE 1 END, s.price_at_purchase, FALSE
FROM subscriptions s
WHERE NOT EXISTS (SELECT 1 FROM plan_cycles c WHERE c.plan_id = s.plan_id AND c.code = s.billing_cycle)
ORDER BY s.plan_id, s.billing_cycle, s.created_at DESC;

UPDATE subscriptions s SET
    plan_cycle_id = c.id,
    anchor_day = EXTRACT(DAY FROM COALESCE(s.current_period_start, s.created_at) AT TIME ZONE 'UTC'),
    canceled_at = CASE WHEN s.status IN ('canceled', 'expired') THEN s.updated_at END,
    paused_at = CASE WHEN s.status IN ('trialing', 'active', 'past_due') AND co.status = 'suspended' THEN NOW() END
FROM plan_cycles c, companies co
WHERE c.plan_id = s.plan_id AND c.code = s.billing_cycle AND co.id = s.company_id;

-- Trial lama tidak punya tanggal akhir: berakhir di akhir periode, lalu menjadi active di plan yang sama.
UPDATE subscriptions SET
    trial_ends_at = COALESCE(current_period_end, created_at + INTERVAL '1 month'),
    current_period_end = COALESCE(current_period_end, created_at + INTERVAL '1 month'),
    convert_after_trial = TRUE
WHERE status = 'trialing';

-- Company yang sudah closed tidak boleh punya langganan hidup.
UPDATE subscriptions s SET status = 'canceled', canceled_at = NOW(), paused_at = NULL
FROM companies co WHERE co.id = s.company_id AND co.status = 'closed' AND s.status IN ('trialing', 'active', 'past_due');

ALTER TABLE subscriptions
    ALTER COLUMN plan_cycle_id SET NOT NULL,
    ALTER COLUMN anchor_day SET NOT NULL,
    ADD CONSTRAINT fk_subscriptions_plan_cycle FOREIGN KEY (plan_cycle_id, plan_id) REFERENCES plan_cycles (id, plan_id),
    ADD CONSTRAINT fk_subscriptions_pending_plan FOREIGN KEY (pending_plan_id, solution_id) REFERENCES plans (id, solution_id),
    ADD CONSTRAINT fk_subscriptions_pending_cycle FOREIGN KEY (pending_cycle_id, pending_plan_id) REFERENCES plan_cycles (id, plan_id),
    ADD CONSTRAINT ck_subscriptions_anchor_day CHECK (anchor_day BETWEEN 1 AND 31),
    ADD CONSTRAINT ck_subscriptions_pending CHECK ((pending_plan_id IS NULL) = (pending_cycle_id IS NULL)),
    ADD CONSTRAINT ck_subscriptions_trial CHECK (status <> 'trialing' OR trial_ends_at IS NOT NULL),
    ADD CONSTRAINT ck_subscriptions_custom_price CHECK (custom_price >= 0);

CREATE INDEX idx_subscriptions_pending_plan_id ON subscriptions (pending_plan_id) WHERE pending_plan_id IS NOT NULL;
-- Dibaca worker setiap siklus.
CREATE INDEX idx_subscriptions_due ON subscriptions (current_period_end)
    WHERE status IN ('trialing', 'active', 'past_due') AND paused_at IS NULL;
