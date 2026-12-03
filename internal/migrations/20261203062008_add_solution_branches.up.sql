-- Penegakan batas benefit: report = hanya dilaporkan (default), hard = platform menolak melewati batas.
-- hard hanya untuk platform.branches: cabang yang boleh dipakai solution dibatasi lewat solution_branches.
ALTER TABLE benefits
    ADD COLUMN enforcement VARCHAR(10) NOT NULL DEFAULT 'report',
    ADD CONSTRAINT ck_benefits_enforcement CHECK (enforcement IN ('report', 'hard')),
    ADD CONSTRAINT ck_benefits_hard_enforcement CHECK (enforcement = 'report' OR usage_source = 'platform.branches');

-- Cabang company yang aktif di solution ber-batas cabang (benefit platform.branches hard). Baris ada = aktif.
CREATE TABLE solution_branches (
    company_id   UUID        NOT NULL REFERENCES companies (id),
    solution_id  UUID        NOT NULL REFERENCES solutions (id),
    branch_id    UUID        NOT NULL,
    activated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- Kosong = diaktifkan sistem (cabang baru, langganan pertama, solution mulai dibatasi).
    activated_by UUID        NULL REFERENCES users (id),

    CONSTRAINT pk_solution_branches PRIMARY KEY (solution_id, branch_id),
    CONSTRAINT fk_solution_branches_branch_company FOREIGN KEY (branch_id, company_id) REFERENCES branches (id, company_id)
);

CREATE INDEX idx_solution_branches_company_solution ON solution_branches (company_id, solution_id);
CREATE INDEX idx_solution_branches_branch ON solution_branches (branch_id);
