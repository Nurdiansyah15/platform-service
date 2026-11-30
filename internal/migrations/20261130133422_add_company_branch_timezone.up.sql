-- Nama zona waktu IANA (mis. Asia/Jakarta). NULL pada branch = ikut company; NULL pada
-- company = default milik solution.
ALTER TABLE companies ADD COLUMN timezone VARCHAR(64) NULL;
ALTER TABLE branches ADD COLUMN timezone VARCHAR(64) NULL;
