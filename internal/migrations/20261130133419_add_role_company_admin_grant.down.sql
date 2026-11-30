ALTER TABLE solutions
    DROP COLUMN role_catalog_version;

DROP INDEX uq_roles_company_admin_grant;

ALTER TABLE roles
    DROP CONSTRAINT ck_roles_company_admin_grant_system,
    DROP COLUMN company_admin_granted_at,
    DROP COLUMN grant_to_company_admin;
