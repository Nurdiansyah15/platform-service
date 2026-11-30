-- suspended: akses dihentikan tetapi role dipertahankan (inactive = dikeluarkan beserta role-nya).
-- created_account: akun dibuat bersama keanggotaan ini, jadi company boleh mengaktivasinya sebelum
-- undangan diterima. Dilepas saat member dikeluarkan.
ALTER TABLE company_members
    DROP CONSTRAINT ck_company_members_status,
    ADD CONSTRAINT ck_company_members_status CHECK (status IN ('invited', 'active', 'suspended', 'inactive')),
    ADD COLUMN invited_by            UUID        NULL REFERENCES users (id),
    ADD COLUMN invited_at            TIMESTAMPTZ NULL,
    ADD COLUMN invitation_expires_at TIMESTAMPTZ NULL,
    ADD COLUMN created_account       BOOLEAN     NOT NULL DEFAULT FALSE;
