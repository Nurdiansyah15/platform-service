-- Company terakhir yang dipilih user; hanya saran, bukan hak akses.
ALTER TABLE users
    ADD COLUMN last_company_id UUID NULL REFERENCES companies (id);

-- Pendaftaran mandiri yang menunggu konfirmasi email. Akun baru dibuat saat tautan dipakai, agar
-- email orang lain tidak dapat "diduduki". Boleh ada beberapa tautan hidup per email.
CREATE TABLE email_registrations (
    id          UUID         PRIMARY KEY,
    email       VARCHAR(255) NOT NULL,
    token_hash  TEXT         NOT NULL,
    solution_id UUID         NULL REFERENCES solutions (id),
    expires_at  TIMESTAMPTZ  NOT NULL,
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_email_registrations_token UNIQUE (token_hash),
    CONSTRAINT ck_email_registrations_email CHECK (email = LOWER(email))
);

CREATE INDEX idx_email_registrations_email ON email_registrations (email);
CREATE INDEX idx_email_registrations_expires_at ON email_registrations (expires_at);
