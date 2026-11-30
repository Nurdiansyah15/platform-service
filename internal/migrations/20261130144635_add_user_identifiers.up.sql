-- Identifier login: email, telepon (E.164), username; masing-masing unik di seluruh platform dan
-- minimal satu terisi. Username diawali huruf, sehingga tidak bisa menyerupai telepon / email.
ALTER TABLE users
    ADD COLUMN phone    VARCHAR(16) NULL,
    ADD COLUMN username VARCHAR(50) NULL,
    ALTER COLUMN email DROP NOT NULL,
    ADD CONSTRAINT uq_users_phone UNIQUE (phone),
    ADD CONSTRAINT uq_users_username UNIQUE (username),
    ADD CONSTRAINT ck_users_phone CHECK (phone ~ '^\+[1-9][0-9]{7,14}$'),
    ADD CONSTRAINT ck_users_username CHECK (username ~ '^[a-z][a-z0-9._-]{2,49}$'),
    ADD CONSTRAINT ck_users_identifier CHECK (email IS NOT NULL OR phone IS NOT NULL OR username IS NOT NULL);

-- email_change: user mengganti email sendiri; alamat baru aktif setelah dikonfirmasi.
ALTER TABLE user_tokens
    DROP CONSTRAINT ck_user_tokens_purpose,
    ADD CONSTRAINT ck_user_tokens_purpose CHECK (purpose IN ('password_reset', 'activation', 'email_verification', 'email_change'));
