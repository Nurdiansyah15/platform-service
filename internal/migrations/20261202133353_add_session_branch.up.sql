-- Cabang aktif sesi (claim bid). Kosong = seluruh company; hanya boleh terisi bersama
-- company_id, dan cabangnya wajib milik company sesi (FK komposit).
ALTER TABLE branches ADD CONSTRAINT uq_branches_id_company UNIQUE (id, company_id);

ALTER TABLE auth_sessions ADD COLUMN branch_id UUID NULL;
ALTER TABLE auth_sessions ADD CONSTRAINT fk_auth_sessions_branch_company
    FOREIGN KEY (branch_id, company_id) REFERENCES branches (id, company_id);
ALTER TABLE auth_sessions ADD CONSTRAINT ck_auth_sessions_branch_company
    CHECK (branch_id IS NULL OR company_id IS NOT NULL);
CREATE INDEX idx_auth_sessions_branch ON auth_sessions (branch_id) WHERE branch_id IS NOT NULL;

-- Cabang aktif sesi console saat authorize, untuk sesi solution hasil tukar kode.
ALTER TABLE auth_authorization_codes ADD COLUMN branch_id UUID NULL;
ALTER TABLE auth_authorization_codes ADD CONSTRAINT fk_auth_authorization_codes_branch_company
    FOREIGN KEY (branch_id, company_id) REFERENCES branches (id, company_id);
ALTER TABLE auth_authorization_codes ADD CONSTRAINT ck_auth_authorization_codes_branch_company
    CHECK (branch_id IS NULL OR company_id IS NOT NULL);
