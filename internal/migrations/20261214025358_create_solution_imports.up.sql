-- Impor company dari solution standalone (docs/domain/solution-import.md). Satu baris per kunci impor
-- (solution, source_instance, company_ref); setiap POST yang menulis dicatat di solution_import_runs.
CREATE TABLE solution_imports (
    id               UUID         PRIMARY KEY,
    solution_id      UUID         NOT NULL REFERENCES solutions (id),
    source_system    VARCHAR(50)  NOT NULL,
    source_instance  VARCHAR(50)  NOT NULL,
    company_ref      VARCHAR(100) NOT NULL,
    company_id       UUID         NOT NULL REFERENCES companies (id),
    mode             VARCHAR(10)  NOT NULL,
    status           VARCHAR(10)  NOT NULL,
    -- Hash bundle dan exported_at run terakhir: dasar replay dan penolakan bundle basi.
    last_bundle_hash VARCHAR(80)  NOT NULL,
    last_exported_at TIMESTAMPTZ  NOT NULL,
    -- Pembuat impor: client solution (token service) atau user (platform admin), tepat satu.
    actor_client_id  UUID         NULL REFERENCES solution_clients (id),
    actor_user_id    UUID         NULL REFERENCES users (id),
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    completed_at     TIMESTAMPTZ  NULL,
    reverted_at      TIMESTAMPTZ  NULL,

    CONSTRAINT ck_solution_imports_mode CHECK (mode IN ('create', 'merge')),
    CONSTRAINT ck_solution_imports_status CHECK (status IN ('applied', 'completed', 'reverted')),
    CONSTRAINT ck_solution_imports_actor CHECK ((actor_client_id IS NULL) <> (actor_user_id IS NULL)),
    CONSTRAINT ck_solution_imports_completed CHECK ((status = 'completed') = (completed_at IS NOT NULL)),
    CONSTRAINT ck_solution_imports_reverted CHECK ((status = 'reverted') = (reverted_at IS NOT NULL))
);

-- Satu impor live (applied / completed) per company, dilihat dari sumber maupun dari platform.
CREATE UNIQUE INDEX uq_solution_imports_live_source ON solution_imports (solution_id, source_instance, company_ref)
    WHERE status IN ('applied', 'completed');
CREATE UNIQUE INDEX uq_solution_imports_live_company ON solution_imports (solution_id, company_id)
    WHERE status IN ('applied', 'completed');
CREATE INDEX idx_solution_imports_solution_created ON solution_imports (solution_id, created_at DESC);
CREATE INDEX idx_solution_imports_company ON solution_imports (company_id);

CREATE TRIGGER trg_solution_imports_updated_at
    BEFORE UPDATE ON solution_imports
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Riwayat run yang menulis (replay tidak dicatat). Tidak menyimpan isi bundle.
CREATE TABLE solution_import_runs (
    import_id       UUID        NOT NULL REFERENCES solution_imports (id),
    run             INT         NOT NULL,
    bundle_hash     VARCHAR(80) NOT NULL,
    schema_version  VARCHAR(10) NOT NULL,
    exported_at     TIMESTAMPTZ NOT NULL,
    -- Jumlah per jenis entitas dan aksi, mis. {"branches": {"created": 2}}.
    counts          JSONB       NOT NULL DEFAULT '{}',
    -- [{path, code}] tanpa nilai field.
    warnings        JSONB       NOT NULL DEFAULT '[]',
    actor_client_id UUID        NULL REFERENCES solution_clients (id),
    actor_user_id   UUID        NULL REFERENCES users (id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT pk_solution_import_runs PRIMARY KEY (import_id, run),
    CONSTRAINT ck_solution_import_runs_run CHECK (run > 0),
    CONSTRAINT ck_solution_import_runs_actor CHECK ((actor_client_id IS NULL) <> (actor_user_id IS NULL))
);

-- Pemetaan ref lokal solution → entitas platform.
CREATE TABLE external_refs (
    solution_id     UUID        NOT NULL REFERENCES solutions (id),
    source_instance VARCHAR(50) NOT NULL,
    entity_type     VARCHAR(20) NOT NULL,
    -- Ref penugasan diturunkan dari user, role, dan nilai scope, sehingga bisa lebih dari 100 karakter.
    external_ref    TEXT        NOT NULL,
    platform_id     UUID        NOT NULL,
    -- created = dibuat impor; matched = entitas platform yang sudah ada dan ditautkan (mode merge).
    origin          VARCHAR(10) NOT NULL,
    -- SHA-256 identitas entitas (code cabang/role, identifier user ternormalisasi): ref yang dipakai
    -- ulang untuk entitas lain ditolak. Disimpan sebagai hash agar identifier tidak tersalin.
    identity_hash   VARCHAR(80) NOT NULL,
    -- Hash per field dari nilai yang terakhir ditulis impor, mis. {"name": "sha256:…"}: field yang
    -- sudah diubah di platform tidak ditimpa jalan ulang.
    applied_hashes  JSONB       NOT NULL DEFAULT '{}',
    import_id       UUID        NOT NULL REFERENCES solution_imports (id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT pk_external_refs PRIMARY KEY (solution_id, source_instance, entity_type, external_ref),
    CONSTRAINT uq_external_refs_platform UNIQUE (solution_id, source_instance, entity_type, platform_id),
    CONSTRAINT ck_external_refs_entity_type CHECK (entity_type IN ('company', 'branch', 'role', 'user', 'assignment')),
    CONSTRAINT ck_external_refs_origin CHECK (origin IN ('created', 'matched'))
);

CREATE INDEX idx_external_refs_import ON external_refs (import_id);

CREATE TRIGGER trg_external_refs_updated_at
    BEFORE UPDATE ON external_refs
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
