-- Pengajuan plan yang tidak dapat dipilih sendiri oleh company.
CREATE TABLE plan_requests (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id      UUID        NOT NULL REFERENCES companies (id),
    solution_id     UUID        NOT NULL,
    plan_id         UUID        NOT NULL,
    plan_cycle_id   UUID        NOT NULL,
    status          VARCHAR(20) NOT NULL DEFAULT 'pending',
    note            TEXT        NULL,
    requested_by    UUID        NOT NULL REFERENCES users (id),
    decided_by      UUID        NULL REFERENCES users (id),
    decision_note   TEXT        NULL,
    decided_at      TIMESTAMPTZ NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_plan_requests_plan FOREIGN KEY (plan_id, solution_id) REFERENCES plans (id, solution_id),
    CONSTRAINT fk_plan_requests_cycle FOREIGN KEY (plan_cycle_id, plan_id) REFERENCES plan_cycles (id, plan_id),
    CONSTRAINT ck_plan_requests_status CHECK (status IN ('pending', 'approved', 'rejected', 'canceled')),
    CONSTRAINT ck_plan_requests_decided CHECK ((status = 'pending') = (decided_at IS NULL)),
    CONSTRAINT ck_plan_requests_rejected CHECK (status <> 'rejected' OR btrim(decision_note) <> '')
);

-- Maksimal satu yang menunggu per company per solution.
CREATE UNIQUE INDEX uq_plan_requests_pending ON plan_requests (company_id, solution_id) WHERE status = 'pending';
CREATE INDEX idx_plan_requests_status ON plan_requests (status, created_at);

CREATE TRIGGER trg_plan_requests_updated_at
    BEFORE UPDATE ON plan_requests
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
