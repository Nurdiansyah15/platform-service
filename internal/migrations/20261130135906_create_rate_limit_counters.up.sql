-- Penghitung rate limit (fixed window). key_hash = SHA-256 hex dari kunci (IP / identifier /
-- client), sehingga nilai aslinya tidak tersimpan. UNLOGGED: boleh hilang saat crash.
CREATE UNLOGGED TABLE rate_limit_counters (
    key_hash     CHAR(64)    NOT NULL,
    window_start TIMESTAMPTZ NOT NULL,
    count        INTEGER     NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,

    CONSTRAINT pk_rate_limit_counters PRIMARY KEY (key_hash, window_start)
);

CREATE INDEX idx_rate_limit_counters_expires_at ON rate_limit_counters (expires_at);
