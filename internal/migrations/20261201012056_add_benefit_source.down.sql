ALTER TABLE solutions DROP COLUMN benefit_catalog_version;

ALTER TABLE benefits
    DROP CONSTRAINT ck_benefits_status,
    DROP CONSTRAINT ck_benefits_source,
    DROP COLUMN sort_order,
    DROP COLUMN group_name,
    DROP COLUMN status,
    DROP COLUMN source;
