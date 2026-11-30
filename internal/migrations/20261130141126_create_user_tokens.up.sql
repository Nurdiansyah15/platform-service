-- Token sekali pakai milik user (reset password, aktivasi, verifikasi email). Hanya hash yang disimpan.
-- delivered_via = link: diserahkan admin company (company_id); aturan targetnya diperiksa lagi saat dipakai.
-- allow_privileged: penerbit boleh me-reset pemegang role console.
CREATE TABLE user_tokens (
    id               UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID         NOT NULL REFERENCES users (id),
    purpose          VARCHAR(30)  NOT NULL,
    token_hash       TEXT         NOT NULL,
    delivered_via    VARCHAR(10)  NOT NULL,
    email            VARCHAR(255) NULL,
    company_id       UUID         NULL REFERENCES companies (id),
    solution_id      UUID         NULL REFERENCES solutions (id),
    allow_privileged BOOLEAN      NOT NULL DEFAULT FALSE,
    expires_at       TIMESTAMPTZ  NOT NULL,
    used_at          TIMESTAMPTZ  NULL,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),

    CONSTRAINT uq_user_tokens_token_hash UNIQUE (token_hash),
    CONSTRAINT ck_user_tokens_purpose CHECK (purpose IN ('password_reset', 'activation', 'email_verification')),
    CONSTRAINT ck_user_tokens_delivered_via CHECK (delivered_via IN ('email', 'link')),
    CONSTRAINT ck_user_tokens_delivery CHECK (
        (delivered_via = 'email' AND email IS NOT NULL) OR (delivered_via = 'link' AND company_id IS NOT NULL))
);

-- Satu token hidup per tujuan.
CREATE UNIQUE INDEX uq_user_tokens_live ON user_tokens (user_id, purpose) WHERE used_at IS NULL;
CREATE INDEX idx_user_tokens_expires_at ON user_tokens (expires_at);
