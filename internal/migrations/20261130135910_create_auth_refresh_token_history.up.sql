-- Hash refresh token yang sudah dirotasi, untuk mendeteksi pemakaian ulang (token dicuri).
CREATE TABLE auth_refresh_token_history (
    token_hash TEXT        NOT NULL,
    session_id UUID        NOT NULL REFERENCES auth_sessions (id) ON DELETE CASCADE,
    rotated_at TIMESTAMPTZ NOT NULL,

    CONSTRAINT pk_auth_refresh_token_history PRIMARY KEY (token_hash)
);

CREATE INDEX idx_auth_refresh_token_history_session_id ON auth_refresh_token_history (session_id);
CREATE INDEX idx_auth_refresh_token_history_rotated_at ON auth_refresh_token_history (rotated_at);
