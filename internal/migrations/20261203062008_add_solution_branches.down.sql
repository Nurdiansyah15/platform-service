DROP TABLE solution_branches;

ALTER TABLE benefits
    DROP CONSTRAINT ck_benefits_hard_enforcement,
    DROP CONSTRAINT ck_benefits_enforcement,
    DROP COLUMN enforcement;
