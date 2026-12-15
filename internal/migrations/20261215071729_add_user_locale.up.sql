-- Bahasa pilihan user (console & email). NULL = mengikuti bahasa request / konfigurasi.
ALTER TABLE users
    ADD COLUMN locale TEXT NULL CHECK (locale IN ('id', 'en'));
