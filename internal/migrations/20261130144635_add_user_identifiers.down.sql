DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM users WHERE email IS NULL) THEN
        RAISE EXCEPTION 'rollback add_user_identifiers dibatalkan: ada user tanpa email; isi email-nya dulu';
    END IF;
END $$;

-- Token ganti email tidak dikenal skema lama.
DELETE FROM user_tokens WHERE purpose = 'email_change';
ALTER TABLE user_tokens
    DROP CONSTRAINT ck_user_tokens_purpose,
    ADD CONSTRAINT ck_user_tokens_purpose CHECK (purpose IN ('password_reset', 'activation', 'email_verification'));

ALTER TABLE users
    DROP CONSTRAINT ck_users_identifier,
    DROP CONSTRAINT ck_users_username,
    DROP CONSTRAINT ck_users_phone,
    DROP CONSTRAINT uq_users_username,
    DROP CONSTRAINT uq_users_phone,
    ALTER COLUMN email SET NOT NULL,
    DROP COLUMN username,
    DROP COLUMN phone;
