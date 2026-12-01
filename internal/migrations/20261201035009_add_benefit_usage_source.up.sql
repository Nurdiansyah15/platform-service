-- Asal angka pemakaian: laporan solution, atau dihitung platform dari datanya sendiri.
ALTER TABLE benefits
    ADD COLUMN usage_source VARCHAR(30) NOT NULL DEFAULT 'reported',
    ADD CONSTRAINT ck_benefits_usage_source CHECK (usage_source IN ('reported', 'platform.members', 'platform.branches')),
    ADD CONSTRAINT ck_benefits_platform_usage CHECK (usage_source = 'reported' OR (value_type = 'integer' AND metering = 'gauge'));
