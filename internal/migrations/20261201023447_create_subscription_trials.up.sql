-- Trial hanya sekali per company per solution, dicatat permanen.
CREATE TABLE subscription_trials (
    company_id      UUID        NOT NULL REFERENCES companies (id),
    solution_id     UUID        NOT NULL REFERENCES solutions (id),
    subscription_id UUID        NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT pk_subscription_trials PRIMARY KEY (company_id, solution_id),
    CONSTRAINT fk_subscription_trials_subscription FOREIGN KEY (subscription_id, solution_id) REFERENCES subscriptions (id, solution_id)
);

INSERT INTO subscription_trials (company_id, solution_id, subscription_id)
SELECT company_id, solution_id, id FROM subscriptions WHERE trial_ends_at IS NOT NULL
ON CONFLICT DO NOTHING;

-- Pemberitahuan akhir trial yang sudah dikirim, sekali per tanggal akhir.
CREATE TABLE subscription_trial_reminders (
    subscription_id UUID        NOT NULL REFERENCES subscriptions (id),
    trial_ends_at   TIMESTAMPTZ NOT NULL,
    days            SMALLINT    NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT pk_subscription_trial_reminders PRIMARY KEY (subscription_id, trial_ends_at, days)
);
