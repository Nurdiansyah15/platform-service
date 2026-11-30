-- Jejak audit: hanya INSERT. Tanpa FK agar catatan bertahan melewati data yang dirujuknya, dan agar
-- penulisan tidak pernah gagal karena referensi.
CREATE TABLE audit_logs (
    id          BIGINT GENERATED ALWAYS AS IDENTITY,
    actor_type  VARCHAR(20)  NOT NULL,
    actor_id    VARCHAR(100) NULL,
    company_id  UUID         NULL,
    solution_id UUID         NULL,
    action      VARCHAR(100) NOT NULL,
    target_type VARCHAR(50)  NULL,
    target_id   VARCHAR(100) NULL,
    metadata    JSONB        NOT NULL DEFAULT '{}',
    ip          INET         NULL,
    user_agent  VARCHAR(500) NULL,
    request_id  VARCHAR(100) NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT pk_audit_logs PRIMARY KEY (id),
    CONSTRAINT ck_audit_logs_actor_type CHECK (actor_type IN ('user', 'admin', 'service', 'system', 'anonymous'))
);

CREATE INDEX idx_audit_logs_company ON audit_logs (company_id, id DESC) WHERE company_id IS NOT NULL;
CREATE INDEX idx_audit_logs_actor ON audit_logs (actor_id, id DESC) WHERE actor_id IS NOT NULL;
CREATE INDEX idx_audit_logs_target ON audit_logs (target_type, target_id, id DESC) WHERE target_id IS NOT NULL;
CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at);

-- UPDATE dan TRUNCATE selalu ditolak. DELETE hanya untuk job retensi (SET LOCAL platform.audit_retention),
-- dan tidak pernah untuk catatan yang lebih muda dari 30 hari.
CREATE FUNCTION audit_logs_guard() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('platform.audit_retention', TRUE) = 'on' THEN
        IF OLD.created_at < NOW() - INTERVAL '30 days' THEN
            RETURN OLD;
        END IF;
    END IF;
    RAISE EXCEPTION 'audit_logs hanya boleh ditambah (% ditolak)', TG_OP;
END $$;

CREATE TRIGGER trg_audit_logs_rows BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_guard();
CREATE TRIGGER trg_audit_logs_truncate BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_guard();
