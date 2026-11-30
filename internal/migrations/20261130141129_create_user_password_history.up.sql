-- Hash password yang pernah dipakai, agar tidak dipakai ulang.
CREATE TABLE user_password_history (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID        NOT NULL REFERENCES users (id),
    password_hash TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_user_password_history_user ON user_password_history (user_id, created_at DESC);
