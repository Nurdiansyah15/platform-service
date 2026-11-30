ALTER TABLE permissions
    DROP CONSTRAINT ck_permissions_allowed_scopes,
    DROP COLUMN allowed_scopes;
