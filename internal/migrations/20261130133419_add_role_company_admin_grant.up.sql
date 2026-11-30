-- Role sistem milik solution (PUT /solutions/{id}/roles/sync).
-- grant_to_company_admin: role otomatis diberikan ke pemegang company_admin (maks. satu per solution).
-- company_admin_granted_at: pemberian ke pemegang company_admin yang sudah ada hanya sekali, agar
-- pencabutan manual tidak dibatalkan sync berikutnya.
ALTER TABLE roles
    ADD COLUMN grant_to_company_admin   BOOLEAN     NOT NULL DEFAULT FALSE,
    ADD COLUMN company_admin_granted_at TIMESTAMPTZ NULL,
    ADD CONSTRAINT ck_roles_company_admin_grant_system CHECK (NOT grant_to_company_admin OR is_system);

CREATE UNIQUE INDEX uq_roles_company_admin_grant ON roles (solution_id)
    WHERE grant_to_company_admin AND deleted_at IS NULL;

ALTER TABLE solutions
    ADD COLUMN role_catalog_version VARCHAR(50) NULL;
