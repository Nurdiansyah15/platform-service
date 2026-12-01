ALTER TABLE benefits
    DROP CONSTRAINT ck_benefits_platform_usage,
    DROP CONSTRAINT ck_benefits_usage_source,
    DROP COLUMN usage_source;
