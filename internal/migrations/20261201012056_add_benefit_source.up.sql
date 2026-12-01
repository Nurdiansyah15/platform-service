ALTER TABLE benefits
    ADD COLUMN source     VARCHAR(20)  NOT NULL DEFAULT 'manual',
    ADD COLUMN status     VARCHAR(20)  NOT NULL DEFAULT 'active',
    ADD COLUMN group_name VARCHAR(100) NULL,
    ADD COLUMN sort_order INTEGER      NOT NULL DEFAULT 0,
    ADD CONSTRAINT ck_benefits_source CHECK (source IN ('sync', 'manual')),
    ADD CONSTRAINT ck_benefits_status CHECK (status IN ('active', 'deprecated'));

ALTER TABLE solutions ADD COLUMN benefit_catalog_version VARCHAR(50) NULL;
