-- Penghitung percobaan password (lockout). key_hash = SHA-256 hex dari user ID, atau dari
-- identifier yang tidak terdaftar agar perilaku dan waktu responsnya sama.
CREATE TABLE login_guards (
    key_hash     CHAR(64)    NOT NULL,
    failed_count INTEGER     NOT NULL,
    locked_until TIMESTAMPTZ NULL,
    updated_at   TIMESTAMPTZ NOT NULL,

    CONSTRAINT pk_login_guards PRIMARY KEY (key_hash)
);

CREATE INDEX idx_login_guards_updated_at ON login_guards (updated_at);
