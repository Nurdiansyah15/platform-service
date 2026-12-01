-- Plan kembali memakai satu siklus: siklus aktif terpendek. Siklus selain 1 bulan menjadi yearly.
DROP INDEX idx_subscriptions_plan_id;

ALTER TABLE subscriptions DROP CONSTRAINT ck_subscriptions_billing_cycle;
UPDATE subscriptions s SET billing_cycle = CASE WHEN c.months = 1 THEN 'monthly' ELSE 'yearly' END
FROM plan_cycles c WHERE c.plan_id = s.plan_id AND c.code = s.billing_cycle AND s.billing_cycle NOT IN ('monthly', 'yearly');
UPDATE subscriptions SET billing_cycle = 'monthly' WHERE billing_cycle NOT IN ('monthly', 'yearly');
ALTER TABLE subscriptions ADD CONSTRAINT ck_subscriptions_billing_cycle CHECK (billing_cycle IN ('monthly', 'yearly'));

ALTER TABLE plans
    ADD COLUMN price         NUMERIC(18,2) NOT NULL DEFAULT 0,
    ADD COLUMN billing_cycle VARCHAR(30)   NOT NULL DEFAULT 'monthly';

UPDATE plans p SET price = c.price, billing_cycle = CASE WHEN c.months = 1 THEN 'monthly' ELSE 'yearly' END
FROM (SELECT DISTINCT ON (plan_id) plan_id, price, months FROM plan_cycles ORDER BY plan_id, is_active DESC, months, code) c
WHERE c.plan_id = p.id;

ALTER TABLE plans
    ADD CONSTRAINT ck_plans_billing_cycle CHECK (billing_cycle IN ('monthly', 'yearly')),
    ADD CONSTRAINT ck_plans_price CHECK (price >= 0);

DROP TABLE plan_cycles;
