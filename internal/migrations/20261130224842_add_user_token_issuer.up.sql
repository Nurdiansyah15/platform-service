-- User penerbit link, agar haknya diperiksa lagi saat link dipakai. NULL = token service
-- (solution_id menunjuk solution-nya) atau token email.
ALTER TABLE user_tokens
    ADD COLUMN issued_by_user_id UUID NULL REFERENCES users (id);
