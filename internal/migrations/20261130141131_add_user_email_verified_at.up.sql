-- NULL = belum terverifikasi. Akun lama dianggap belum terverifikasi.
ALTER TABLE users ADD COLUMN email_verified_at TIMESTAMPTZ NULL;
