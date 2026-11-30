DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM company_members WHERE status = 'suspended') THEN
        RAISE EXCEPTION 'rollback add_member_invitation_and_suspend dibatalkan: ada member suspended; aktifkan atau keluarkan dulu';
    END IF;
END $$;

ALTER TABLE company_members
    DROP COLUMN created_account,
    DROP COLUMN invitation_expires_at,
    DROP COLUMN invited_at,
    DROP COLUMN invited_by,
    DROP CONSTRAINT ck_company_members_status,
    ADD CONSTRAINT ck_company_members_status CHECK (status IN ('invited', 'active', 'inactive'));
