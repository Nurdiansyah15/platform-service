-- Level (scope_type) tempat permission boleh dipasang di role. Kosong = semua level.
ALTER TABLE permissions
    ADD COLUMN allowed_scopes TEXT[] NOT NULL DEFAULT '{}',
    ADD CONSTRAINT ck_permissions_allowed_scopes CHECK (array_position(allowed_scopes, NULL) IS NULL);
