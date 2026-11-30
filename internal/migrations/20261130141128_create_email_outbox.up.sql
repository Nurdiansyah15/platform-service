-- Antrean email. payload_encrypted (AES-256-GCM) berisi alamat dan link, dikosongkan setelah
-- terkirim atau gagal permanen.
CREATE TABLE email_outbox (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    payload_encrypted TEXT        NULL,
    status            VARCHAR(20) NOT NULL DEFAULT 'pending',
    attempt_count     INTEGER     NOT NULL DEFAULT 0,
    next_attempt_at   TIMESTAMPTZ NOT NULL,
    expires_at        TIMESTAMPTZ NOT NULL,
    last_error        TEXT        NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at       TIMESTAMPTZ NULL,

    CONSTRAINT ck_email_outbox_status CHECK (status IN ('pending', 'sent', 'dead')),
    CONSTRAINT ck_email_outbox_payload CHECK ((status = 'pending') = (payload_encrypted IS NOT NULL))
);

CREATE INDEX idx_email_outbox_due ON email_outbox (next_attempt_at) WHERE status = 'pending';
CREATE INDEX idx_email_outbox_finished_at ON email_outbox (finished_at) WHERE status <> 'pending';
