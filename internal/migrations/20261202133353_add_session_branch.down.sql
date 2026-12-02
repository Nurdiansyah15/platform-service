ALTER TABLE auth_authorization_codes DROP CONSTRAINT IF EXISTS ck_auth_authorization_codes_branch_company;
ALTER TABLE auth_authorization_codes DROP CONSTRAINT IF EXISTS fk_auth_authorization_codes_branch_company;
ALTER TABLE auth_authorization_codes DROP COLUMN IF EXISTS branch_id;

DROP INDEX IF EXISTS idx_auth_sessions_branch;
ALTER TABLE auth_sessions DROP CONSTRAINT IF EXISTS ck_auth_sessions_branch_company;
ALTER TABLE auth_sessions DROP CONSTRAINT IF EXISTS fk_auth_sessions_branch_company;
ALTER TABLE auth_sessions DROP COLUMN IF EXISTS branch_id;

ALTER TABLE branches DROP CONSTRAINT IF EXISTS uq_branches_id_company;
