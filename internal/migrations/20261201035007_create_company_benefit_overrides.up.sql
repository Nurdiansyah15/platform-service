-- Penyesuaian nilai benefit untuk satu company. Satu per benefit per company.
CREATE TABLE company_benefit_overrides (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id         UUID        NOT NULL REFERENCES companies (id),
    solution_id        UUID        NOT NULL,
    benefit_id         UUID        NOT NULL,
    value              JSONB       NOT NULL,
    reason             TEXT        NOT NULL,
    expires_at         TIMESTAMPTZ NULL,
    created_by         UUID        NULL REFERENCES users (id),
    -- Saat event berakhirnya override ditulis.
    expiry_notified_at TIMESTAMPTZ NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_company_benefit_overrides UNIQUE (company_id, benefit_id),
    CONSTRAINT fk_company_benefit_overrides_benefit FOREIGN KEY (benefit_id, solution_id) REFERENCES benefits (id, solution_id),
    CONSTRAINT ck_company_benefit_overrides_reason CHECK (btrim(reason) <> '')
);

CREATE INDEX idx_company_benefit_overrides_company_solution ON company_benefit_overrides (company_id, solution_id);
CREATE INDEX idx_company_benefit_overrides_expiry ON company_benefit_overrides (expires_at)
    WHERE expires_at IS NOT NULL AND expiry_notified_at IS NULL;

CREATE TRIGGER trg_company_benefit_overrides_updated_at
    BEFORE UPDATE ON company_benefit_overrides
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Batas waktu akses past_due (akhir tenggang / baca saja) terakhir yang event-nya sudah ditulis.
ALTER TABLE subscriptions ADD COLUMN access_notified_until TIMESTAMPTZ NULL;
