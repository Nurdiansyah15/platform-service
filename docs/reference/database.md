# Referensi Database

PostgreSQL 16 (minimal 15, karena memakai `UNIQUE NULLS NOT DISTINCT`). Dokumen ini meringkas hasil akhir `internal/migrations/*.up.sql`; bila berbeda, migrasi yang berlaku.

## Konvensi

- Primary key `UUID` dengan `gen_random_uuid()`; waktu memakai `TIMESTAMPTZ`.
- Tabel dengan `updated_at` memakai trigger `set_updated_at()`.
- Setiap kolom enum memiliki `CHECK`. Pengecualian: `role_permissions.scope_type` hanya dicek polanya, karena nilainya dapat berupa scope type custom.
- Riwayat migrasi disimpan di tabel `migrations` milik migrator dan tidak dicantumkan di bawah.

## Konsistensi solution (composite FK)

`plans`, `addons`, `benefits`, `subscriptions`, `permissions`, `permission_groups`, dan `roles` memiliki `UNIQUE (id, solution_id)`. Tabel relasi menyimpan `solution_id` dan mereferensikan `(xxx_id, solution_id)`, sehingga database menolak relasi lintas solution. Jangan menghapus kolom atau constraint ini.

Yang divalidasi service layer: kepemilikan custom role, kelengkapan dan kepemilikan nilai scope, serta kedalaman dan siklus permission group.

## Soft delete

| Tabel | Mekanisme |
|---|---|
| `branches`, `plans`, `addons`, `roles` | `deleted_at`; query default memfilter `deleted_at IS NULL` |
| `company_members` | `status = 'inactive'` dan hapus role assignment |
| `subscription_addons` | `status = 'canceled'` dan hapus snapshot add-on |
| `permissions`, `permission_groups`, `solution_scope_types` | `status = 'deprecated'` |
| `companies` | Tidak dihapus; `status = 'closed'` |

Data yang di-soft delete tetap utuh untuk histori dan relasi FK. `events` sengaja tanpa FK ke company dan solution, agar event tetap tersimpan walaupun sumbernya berubah.

Tabel `installations`, `licenses`, dan `license_checkins` belum dibuat; rancangannya ada di [licensing](../domain/licensing.md#rancangan-tabel).

## Nilai enum

| Kolom | Nilai |
|---|---|
| `users.status` | `active`, `inactive`, `suspended` |
| `companies.status` | `active`, `suspended`, `closed` |
| `audit_logs.actor_type` | `user`, `admin`, `service`, `system`, `anonymous` |
| `company_members.status` | `invited`, `active`, `suspended`, `inactive` |
| `branches.status` | `active`, `inactive` |
| `solutions.status` | `active`, `inactive` |
| `addons.billing_cycle` | `monthly`, `yearly` |
| `plans.price_model` | `flat`, `per_unit`, `custom` |
| `benefits.usage_source` | `reported`, `platform.members`, `platform.branches` |
| `benefits.enforcement` | `report`, `hard` (hanya `platform.branches`) |
| `plan_requests.status` | `pending`, `approved`, `rejected`, `canceled` |
| `solutions.access_mode` | `open`, `subscription` |
| `benefits.status` | `active`, `deprecated` |
| `benefits.source` | `sync`, `manual` |
| `benefits.value_type` | `boolean`, `integer`, `decimal`, `string`, `json` |
| `benefits.aggregation_strategy` | `sum`, `max`, `min`, `override`, `any_true` |
| `subscriptions.status` | `trialing`, `active`, `past_due`, `canceled`, `expired` |
| `subscription_addons.status` | `active`, `canceled` |
| `permissions.status` | `active`, `deprecated` |
| `benefits.metering` | `none`, `counter`, `gauge` |
| `benefits.usage_reset` | `never`, `billing_period`, `monthly` |
| `solution_clients.status` | `active`, `revoked` |
| `signing_keys.status` | `active`, `retiring`, `retired` |
| `webhook_endpoints.status` | `active`, `disabled` |
| `webhook_deliveries.status` | `pending`, `success`, `failed`, `dead` |
| `permission_groups.status`, `solution_scope_types.status` | `active`, `deprecated` |
| `permissions.source`, `permission_groups.source`, `solution_scope_types.source` | `sync`, `manual` |
| `solution_scope_types.parent_type` | `company`, `branch` |
| `usage_records.mode` | `delta`, `absolute` |
| `auth_authorization_codes.code_challenge_method` | `S256` |

## Format kode

| Kode | Pola | Maks |
|---|---|---|
| Solution, plan, add-on, slug company | `^[a-z0-9]+(-[a-z0-9]+)*$` | 100 |
| Branch (dinormalisasi huruf besar) | `^[A-Z0-9][A-Z0-9._-]*$` | 100 |
| Benefit | `^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$` | 100 |
| Siklus plan, `subscriptions.billing_cycle` | `^[a-z][a-z0-9_-]*$` | 30 |
| Role, permission group | `^[a-z][a-z0-9_-]*$` | 100 |
| Permission | `^[a-z][a-z0-9_-]*([.:][a-z0-9_-]+)*$` | 150 |
| Scope type custom | `^[a-z][a-z0-9_]*$`, bukan `company`/`branch` | 30 |
| Mata uang | `^[A-Z]{3}$` | 3 |

Nilai scope maksimal 150 karakter dan labelnya 255; `idempotency_key` 150; versi katalog 50.

## Tabel

### `events`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `event_type` | `VARCHAR(100)` | NOT NULL |
| `company_id` | `UUID` | NULL |
| `solution_id` | `UUID` | NULL |
| `payload` | `JSONB` | NOT NULL |
| `occurred_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- index `idx_events_occurred_at`: `(occurred_at)`
- index `idx_events_company_id`: `(company_id, occurred_at)`

### `solutions`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `code` | `VARCHAR(100)` | NOT NULL |
| `name` | `VARCHAR(255)` | NOT NULL |
| `description` | `TEXT` | NULL |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `permission_catalog_version` | `VARCHAR(50)` | NULL |
| `role_catalog_version` | `VARCHAR(50)` | NULL |
| `benefit_catalog_version` | `VARCHAR(50)` | NULL |
| `access_mode` | `VARCHAR(20)` | NOT NULL DEFAULT 'open'; `open`, `subscription` |
| `auto_subscribe` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `launch_url` | `TEXT` | NULL |
| `icon_url` | `TEXT` | NULL |
| `redirect_uris` | `TEXT[]` | NOT NULL DEFAULT '{}' |

- `uq_solutions_code`: `UNIQUE (code)`
- `ck_solutions_status`: `CHECK (status IN ('active', 'inactive'))`

### `signing_keys`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `kid` | `VARCHAR(100)` | NOT NULL |
| `algorithm` | `VARCHAR(20)` | NOT NULL DEFAULT 'RS256' |
| `public_key` | `TEXT` | NOT NULL |
| `private_key_ref` | `TEXT` | NOT NULL |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `retired_at` | `TIMESTAMPTZ` | NULL |

- `uq_signing_keys_kid`: `UNIQUE (kid)`
- `ck_signing_keys_status`: `CHECK (status IN ('active', 'retiring', 'retired'))`
- unique index `uq_signing_keys_single_active`: `(status) WHERE status = 'active'`

### `users`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `email` | `VARCHAR(255)` | NULL; unik (`uq_users_email`), lowercase |
| `phone` | `VARCHAR(16)` | NULL; E.164, unik (`uq_users_phone`) |
| `username` | `VARCHAR(50)` | NULL; unik (`uq_users_username`), diawali huruf |
| `name` | `VARCHAR(255)` | NOT NULL |
| `password_hash` | `TEXT` | NULL |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `is_platform_admin` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `email_verified_at` | `TIMESTAMPTZ` | NULL = belum terverifikasi |
| `locale` | `TEXT` | NULL = mengikuti bahasa request; bahasa console & email user |
| `last_company_id` | `UUID` | NULL REFERENCES companies (id); saran, bukan hak akses |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_users_email`: `UNIQUE (email)`
- `ck_users_email_lowercase`: `CHECK (email = LOWER(email))`
- `ck_users_status`: `CHECK (status IN ('active', 'inactive', 'suspended'))`
- `ck_users_identifier`: minimal satu dari `email`, `phone`, `username` terisi
- `locale`: `CHECK (locale IN ('id', 'en'))`
- `ck_users_phone`, `ck_users_username`: format

### `auth_sessions`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `user_id` | `UUID` | NOT NULL REFERENCES users (id) |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `company_id` | `UUID` | NULL |
| `refresh_token_hash` | `TEXT` | NOT NULL |
| `user_agent` | `TEXT` | NULL |
| `ip_address` | `INET` | NULL |
| `expires_at` | `TIMESTAMPTZ` | NOT NULL |
| `last_used_at` | `TIMESTAMPTZ` | NULL |
| `revoked_at` | `TIMESTAMPTZ` | NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `parent_session_id` | `UUID` | NULL REFERENCES auth_sessions (id) |
| `branch_id` | `UUID` | NULL; cabang aktif (claim `bid`) |

- `uq_auth_sessions_refresh_token_hash`: `UNIQUE (refresh_token_hash)`
- `fk_auth_sessions_company`: `FOREIGN KEY (company_id) REFERENCES companies (id)`
- `fk_auth_sessions_branch_company`: `FOREIGN KEY (branch_id, company_id) REFERENCES branches (id, company_id)`
- `ck_auth_sessions_branch_company`: `CHECK (branch_id IS NULL OR company_id IS NOT NULL)`
- index `idx_auth_sessions_branch`: `(branch_id) WHERE branch_id IS NOT NULL`
- index `idx_auth_sessions_user_id`: `(user_id)`
- index `idx_auth_sessions_active`: `(user_id, solution_id) WHERE revoked_at IS NULL`
- index `idx_auth_sessions_parent`: `(parent_session_id) WHERE parent_session_id IS NOT NULL`

### `auth_refresh_token_history`

Hash refresh token yang sudah dirotasi, untuk mendeteksi pemakaian ulang.

| Kolom | Tipe | Constraint |
|---|---|---|
| `token_hash` | `TEXT` | PRIMARY KEY |
| `session_id` | `UUID` | NOT NULL REFERENCES auth_sessions (id) ON DELETE CASCADE |
| `rotated_at` | `TIMESTAMPTZ` | NOT NULL |

- index `idx_auth_refresh_token_history_session_id`: `(session_id)`
- index `idx_auth_refresh_token_history_rotated_at`: `(rotated_at)`

### `user_tokens`

Token sekali pakai; hanya hash yang disimpan.

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY |
| `user_id` | `UUID` | NOT NULL REFERENCES users (id) |
| `purpose` | `VARCHAR(30)` | `password_reset`, `activation`, `email_verification`, `email_change` |
| `token_hash` | `TEXT` | NOT NULL UNIQUE |
| `delivered_via` | `VARCHAR(10)` | `email`, `link` |
| `email` | `VARCHAR(255)` | Alamat tujuan; wajib bila `email` |
| `company_id` | `UUID` | Penerbit link; wajib bila `link` |
| `solution_id` | `UUID` | NULL REFERENCES solutions (id) |
| `issued_by_user_id` | `UUID` | NULL REFERENCES users (id); user penerbit link (NULL = token service milik `solution_id`, atau token email) |
| `allow_privileged` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `expires_at`, `used_at`, `created_at` | `TIMESTAMPTZ` | |

- `uq_user_tokens_live`: unique `(user_id, purpose) WHERE used_at IS NULL`
- `ck_user_tokens_purpose`, `ck_user_tokens_delivered_via`, `ck_user_tokens_delivery`
- index `idx_user_tokens_expires_at`: `(expires_at)`, untuk pembersihan worker

### `email_registrations`

Pendaftaran mandiri yang menunggu konfirmasi; dihapus saat dipakai atau kedaluwarsa (worker).

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY |
| `email` | `VARCHAR(255)` | NOT NULL, lowercase; boleh lebih dari satu baris per email |
| `token_hash` | `TEXT` | NOT NULL UNIQUE |
| `solution_id` | `UUID` | NULL REFERENCES solutions (id) |
| `expires_at`, `created_at` | `TIMESTAMPTZ` | NOT NULL |

- `uq_email_registrations_token`, `ck_email_registrations_email`
- index `idx_email_registrations_email`, `idx_email_registrations_expires_at`

### `user_password_history`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY |
| `user_id` | `UUID` | NOT NULL REFERENCES users (id) |
| `password_hash` | `TEXT` | NOT NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL |

- index `idx_user_password_history_user`: `(user_id, created_at DESC)`

### `email_outbox`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY |
| `payload_encrypted` | `TEXT` | Terisi hanya saat `pending` (`ck_email_outbox_payload`) |
| `status` | `VARCHAR(20)` | `pending`, `sent`, `dead` |
| `attempt_count` | `INTEGER` | NOT NULL DEFAULT 0 |
| `next_attempt_at`, `expires_at`, `created_at`, `finished_at` | `TIMESTAMPTZ` | |
| `last_error` | `TEXT` | NULL |

- index `idx_email_outbox_due`: `(next_attempt_at) WHERE status = 'pending'`
- index `idx_email_outbox_finished_at`: `(finished_at) WHERE status <> 'pending'`

### `login_guards`

Penghitung percobaan password. `key_hash` = SHA-256 dari user ID, atau dari identifier yang tidak terdaftar.

| Kolom | Tipe | Constraint |
|---|---|---|
| `key_hash` | `CHAR(64)` | PRIMARY KEY |
| `failed_count` | `INTEGER` | NOT NULL |
| `locked_until` | `TIMESTAMPTZ` | NULL |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL |

- index `idx_login_guards_updated_at`: `(updated_at)`

### `rate_limit_counters`

`UNLOGGED`: isinya boleh hilang saat crash.

| Kolom | Tipe | Constraint |
|---|---|---|
| `key_hash` | `CHAR(64)` | PK `(key_hash, window_start)` |
| `window_start` | `TIMESTAMPTZ` | NOT NULL |
| `count` | `INTEGER` | NOT NULL |
| `expires_at` | `TIMESTAMPTZ` | NOT NULL |

- index `idx_rate_limit_counters_expires_at`: `(expires_at)`

### `solution_clients`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `name` | `VARCHAR(255)` | NOT NULL |
| `client_id` | `VARCHAR(100)` | NOT NULL |
| `client_secret_hash` | `TEXT` | NOT NULL |
| `scopes` | `TEXT[]` | NOT NULL DEFAULT '{}' |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `last_used_at` | `TIMESTAMPTZ` | NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `revoked_at` | `TIMESTAMPTZ` | NULL |

- `uq_solution_clients_client_id`: `UNIQUE (client_id)`
- `ck_solution_clients_status`: `CHECK (status IN ('active', 'revoked'))`
- index `idx_solution_clients_solution_id`: `(solution_id)`

### `companies`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `name` | `VARCHAR(255)` | NOT NULL |
| `slug` | `VARCHAR(100)` | NOT NULL |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `timezone` | `VARCHAR(64)` | NULL; nama IANA |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_companies_slug`: `UNIQUE (slug)`
- `ck_companies_status`: `CHECK (status IN ('active', 'suspended', 'closed'))`

### `company_members`

| Kolom | Tipe | Constraint |
|---|---|---|
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `user_id` | `UUID` | NOT NULL REFERENCES users (id) |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `joined_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `invited_by` | `UUID` | NULL REFERENCES users (id); NULL = token service |
| `invited_at` | `TIMESTAMPTZ` | NULL |
| `invitation_expires_at` | `TIMESTAMPTZ` | NULL = tanpa batas (undangan lama) |
| `created_account` | `BOOLEAN` | NOT NULL DEFAULT FALSE; akun dibuat bersama keanggotaan ini |

- `pk_company_members`: `PRIMARY KEY (company_id, user_id)`
- `ck_company_members_status`: `CHECK (status IN ('invited', 'active', 'suspended', 'inactive'))`
- index `idx_company_members_user_id`: `(user_id)`

### `audit_logs`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `BIGINT` | IDENTITY, PRIMARY KEY |
| `actor_type` | `VARCHAR(20)` | NOT NULL |
| `actor_id` | `VARCHAR(100)` | NULL; ID user atau `client_id` |
| `company_id`, `solution_id` | `UUID` | NULL, tanpa FK |
| `action` | `VARCHAR(100)` | NOT NULL |
| `target_type`, `target_id` | `VARCHAR(50)`, `VARCHAR(100)` | NULL |
| `metadata` | `JSONB` | NOT NULL DEFAULT '{}' |
| `ip` | `INET` | NULL |
| `user_agent`, `request_id` | `VARCHAR(500)`, `VARCHAR(100)` | NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `ck_audit_logs_actor_type`
- index `idx_audit_logs_company`: `(company_id, id DESC)`; `idx_audit_logs_actor`: `(actor_id, id DESC)`; `idx_audit_logs_target`: `(target_type, target_id, id DESC)`; `idx_audit_logs_created_at`: `(created_at)`
- trigger `trg_audit_logs_rows`, `trg_audit_logs_truncate` → `audit_logs_guard()`: [hanya tambah](../domain/audit.md#hanya-tambah)

### `branches`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `name` | `VARCHAR(255)` | NOT NULL |
| `code` | `VARCHAR(100)` | NOT NULL |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `timezone` | `VARCHAR(64)` | NULL; nama IANA |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `deleted_at` | `TIMESTAMPTZ` | NULL |

- `ck_branches_status`: `CHECK (status IN ('active', 'inactive'))`
- `uq_branches_id_company`: `UNIQUE (id, company_id)`, target FK komposit cabang aktif sesi
- unique index `uq_branches_company_code`: `(company_id, code) WHERE deleted_at IS NULL`
- index `idx_branches_company_id`: `(company_id)`

### `benefits`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `code` | `VARCHAR(100)` | NOT NULL |
| `name` | `VARCHAR(255)` | NOT NULL |
| `description` | `TEXT` | NULL |
| `value_type` | `VARCHAR(30)` | NOT NULL |
| `aggregation_strategy` | `VARCHAR(30)` | NOT NULL |
| `unit` | `VARCHAR(50)` | NULL |
| `metering` | `VARCHAR(30)` | NOT NULL DEFAULT 'none' |
| `usage_reset` | `VARCHAR(30)` | NOT NULL DEFAULT 'never' |
| `source` | `VARCHAR(20)` | NOT NULL DEFAULT 'manual' |
| `status` | `VARCHAR(20)` | NOT NULL DEFAULT 'active' |
| `usage_source` | `VARCHAR(30)` | NOT NULL DEFAULT 'reported' |
| `enforcement` | `VARCHAR(10)` | NOT NULL DEFAULT 'report' |
| `group_name` | `VARCHAR(100)` | NULL |
| `sort_order` | `INTEGER` | NOT NULL DEFAULT 0 |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_benefits_solution_code`: `UNIQUE (solution_id, code)`
- `uq_benefits_id_solution`: `UNIQUE (id, solution_id)`
- `ck_benefits_value_type`: `CHECK (value_type IN ('boolean', 'integer', 'decimal', 'string', 'json'))`
- `ck_benefits_aggregation_strategy`: `CHECK (aggregation_strategy IN ('sum', 'max', 'min', 'override', 'any_true'))`
- `ck_benefits_metering`: `CHECK (metering IN ('none', 'counter', 'gauge'))`
- `ck_benefits_usage_reset`: `CHECK (usage_reset IN ('never', 'billing_period', 'monthly'))`
- `ck_benefits_usage_source`: `CHECK (usage_source IN ('reported', 'platform.members', 'platform.branches'))`
- `ck_benefits_platform_usage`: `CHECK (usage_source = 'reported' OR (value_type = 'integer' AND metering = 'gauge'))`
- `ck_benefits_enforcement`: `CHECK (enforcement IN ('report', 'hard'))`
- `ck_benefits_hard_enforcement`: `CHECK (enforcement = 'report' OR usage_source = 'platform.branches')`
- `ck_benefits_source`: `CHECK (source IN ('sync', 'manual'))`
- `ck_benefits_status`: `CHECK (status IN ('active', 'deprecated'))`
- index `idx_benefits_solution_id`: `(solution_id)`

### `solution_branches`

Cabang company yang aktif di solution ber-batas cabang (benefit `platform.branches` hard, `access_mode = subscription`). Baris ada = aktif.

| Kolom | Tipe | Constraint |
|---|---|---|
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `branch_id` | `UUID` | NOT NULL |
| `activated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `activated_by` | `UUID` | NULL REFERENCES users (id); kosong = sistem |

- `pk_solution_branches`: `PRIMARY KEY (solution_id, branch_id)`
- `fk_solution_branches_branch_company`: `FOREIGN KEY (branch_id, company_id) REFERENCES branches (id, company_id)`
- index `idx_solution_branches_company_solution`: `(company_id, solution_id)`
- index `idx_solution_branches_branch`: `(branch_id)`

### `plans`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `code` | `VARCHAR(100)` | NOT NULL |
| `name` | `VARCHAR(255)` | NOT NULL |
| `description` | `TEXT` | NULL |
| `currency` | `VARCHAR(3)` | NOT NULL DEFAULT 'IDR' |
| `price_model` | `VARCHAR(20)` | NOT NULL DEFAULT 'flat' |
| `unit_benefit_id` | `UUID` | NULL |
| `trial_days` | `INTEGER` | NOT NULL DEFAULT 0 |
| `is_public` | `BOOLEAN` | NOT NULL DEFAULT TRUE |
| `self_service` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `is_default` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `is_featured` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `sort_order` | `INTEGER` | NOT NULL DEFAULT 0 |
| `is_active` | `BOOLEAN` | NOT NULL DEFAULT TRUE |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `deleted_at` | `TIMESTAMPTZ` | NULL |

- `uq_plans_id_solution`: `UNIQUE (id, solution_id)`
- `ck_plans_price_model`: `CHECK (price_model IN ('flat', 'per_unit', 'custom'))`
- `ck_plans_unit_benefit`: `CHECK ((price_model = 'per_unit') = (unit_benefit_id IS NOT NULL))`
- `ck_plans_trial_days`: `CHECK (trial_days BETWEEN 0 AND 365)`
- `ck_plans_self_service`: `CHECK (is_public OR NOT self_service)`
- `ck_plans_default`: `CHECK (NOT is_default OR (is_active AND deleted_at IS NULL))`
- `fk_plans_unit_benefit`: `FOREIGN KEY (unit_benefit_id, solution_id) REFERENCES benefits (id, solution_id)`
- unique index `uq_plans_default`: `(solution_id) WHERE is_default`
- index `idx_plans_unit_benefit_id`: `(unit_benefit_id) WHERE unit_benefit_id IS NOT NULL`
- unique index `uq_plans_solution_code`: `(solution_id, code) WHERE deleted_at IS NULL`
- index `idx_plans_solution_id`: `(solution_id)`

### `plan_cycles`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `plan_id` | `UUID` | NOT NULL REFERENCES plans (id) |
| `code` | `VARCHAR(30)` | NOT NULL |
| `months` | `INTEGER` | NOT NULL |
| `price` | `NUMERIC(18,2)` | NOT NULL DEFAULT 0 |
| `is_active` | `BOOLEAN` | NOT NULL DEFAULT TRUE |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_plan_cycles_plan_code`: `UNIQUE (plan_id, code)`
- `uq_plan_cycles_id_plan`: `UNIQUE (id, plan_id)`
- `ck_plan_cycles_code`: `CHECK (code ~ '^[a-z][a-z0-9_-]*$')`
- `ck_plan_cycles_months`: `CHECK (months BETWEEN 1 AND 120)`
- `ck_plan_cycles_price`: `CHECK (price >= 0)`

### `plan_benefits`

| Kolom | Tipe | Constraint |
|---|---|---|
| `plan_id` | `UUID` | NOT NULL |
| `benefit_id` | `UUID` | NOT NULL |
| `solution_id` | `UUID` | NOT NULL |
| `value` | `JSONB` | NOT NULL |

- `pk_plan_benefits`: `PRIMARY KEY (plan_id, benefit_id)`
- `fk_plan_benefits_plan`: `FOREIGN KEY (plan_id, solution_id) REFERENCES plans (id, solution_id)`
- `fk_plan_benefits_benefit`: `FOREIGN KEY (benefit_id, solution_id) REFERENCES benefits (id, solution_id)`
- index `idx_plan_benefits_benefit_id`: `(benefit_id)`

### `addons`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `code` | `VARCHAR(100)` | NOT NULL |
| `name` | `VARCHAR(255)` | NOT NULL |
| `description` | `TEXT` | NULL |
| `price` | `NUMERIC(18,2)` | NOT NULL DEFAULT 0 |
| `currency` | `VARCHAR(3)` | NOT NULL DEFAULT 'IDR' |
| `billing_cycle` | `VARCHAR(30)` | NOT NULL DEFAULT 'monthly' |
| `is_active` | `BOOLEAN` | NOT NULL DEFAULT TRUE |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `deleted_at` | `TIMESTAMPTZ` | NULL |

- `uq_addons_id_solution`: `UNIQUE (id, solution_id)`
- `ck_addons_billing_cycle`: `CHECK (billing_cycle IN ('monthly', 'yearly'))`
- `ck_addons_price`: `CHECK (price >= 0)`
- unique index `uq_addons_solution_code`: `(solution_id, code) WHERE deleted_at IS NULL`
- index `idx_addons_solution_id`: `(solution_id)`

### `addon_benefits`

| Kolom | Tipe | Constraint |
|---|---|---|
| `addon_id` | `UUID` | NOT NULL |
| `benefit_id` | `UUID` | NOT NULL |
| `solution_id` | `UUID` | NOT NULL |
| `value` | `JSONB` | NOT NULL |

- `pk_addon_benefits`: `PRIMARY KEY (addon_id, benefit_id)`
- `fk_addon_benefits_addon`: `FOREIGN KEY (addon_id, solution_id) REFERENCES addons (id, solution_id)`
- `fk_addon_benefits_benefit`: `FOREIGN KEY (benefit_id, solution_id) REFERENCES benefits (id, solution_id)`
- index `idx_addon_benefits_benefit_id`: `(benefit_id)`

### `subscriptions`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `plan_id` | `UUID` | NOT NULL |
| `plan_cycle_id` | `UUID` | NOT NULL |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `billing_cycle` | `VARCHAR(30)` | NOT NULL |
| `current_period_start` | `TIMESTAMPTZ` | NULL |
| `current_period_end` | `TIMESTAMPTZ` | NULL |
| `price_at_purchase` | `NUMERIC(18,2)` | NOT NULL |
| `currency` | `VARCHAR(3)` | NOT NULL DEFAULT 'IDR' |
| `anchor_day` | `SMALLINT` | NOT NULL |
| `trial_ends_at` | `TIMESTAMPTZ` | NULL |
| `convert_after_trial` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `auto_renew` | `BOOLEAN` | NOT NULL DEFAULT TRUE |
| `pending_plan_id` | `UUID` | NULL |
| `pending_cycle_id` | `UUID` | NULL |
| `cancel_at_period_end` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `canceled_at` | `TIMESTAMPTZ` | NULL; saat `canceled` atau `expired` |
| `paused_at` | `TIMESTAMPTZ` | NULL; company suspended |
| `custom_price` | `NUMERIC(18,2)` | NULL |
| `note` | `TEXT` | NULL |
| `access_notified_until` | `TIMESTAMPTZ` | NULL; akhir periode yang event habis tenggangnya sudah ditulis |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_subscriptions_id_solution`: `UNIQUE (id, solution_id)`
- `fk_subscriptions_plan`: `FOREIGN KEY (plan_id, solution_id) REFERENCES plans (id, solution_id)`
- `ck_subscriptions_status`: `CHECK (status IN ('trialing', 'active', 'past_due', 'canceled', 'expired'))`
- `ck_subscriptions_billing_cycle`: `CHECK (billing_cycle ~ '^[a-z][a-z0-9_-]*$')`
- unique index `uq_subscriptions_live_company_solution`: `(company_id, solution_id) WHERE status IN ('trialing', 'active', 'past_due')`
- index `idx_subscriptions_company_id`: `(company_id)`
- index `idx_subscriptions_solution_id`: `(solution_id)`
- index `idx_subscriptions_plan_id`: `(plan_id)`
- `fk_subscriptions_plan_cycle`: `FOREIGN KEY (plan_cycle_id, plan_id) REFERENCES plan_cycles (id, plan_id)`
- `fk_subscriptions_pending_plan`: `FOREIGN KEY (pending_plan_id, solution_id) REFERENCES plans (id, solution_id)`
- `fk_subscriptions_pending_cycle`: `FOREIGN KEY (pending_cycle_id, pending_plan_id) REFERENCES plan_cycles (id, plan_id)`
- `ck_subscriptions_anchor_day`: `CHECK (anchor_day BETWEEN 1 AND 31)`
- `ck_subscriptions_pending`: `CHECK ((pending_plan_id IS NULL) = (pending_cycle_id IS NULL))`
- `ck_subscriptions_trial`: `CHECK (status <> 'trialing' OR trial_ends_at IS NOT NULL)`
- `ck_subscriptions_custom_price`: `CHECK (custom_price >= 0)`
- index `idx_subscriptions_pending_plan_id`: `(pending_plan_id) WHERE pending_plan_id IS NOT NULL`
- index `idx_subscriptions_due`: `(current_period_end) WHERE status IN ('trialing', 'active', 'past_due') AND paused_at IS NULL`

### `company_benefit_overrides`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `solution_id` | `UUID` | NOT NULL |
| `benefit_id` | `UUID` | NOT NULL |
| `value` | `JSONB` | NOT NULL |
| `reason` | `TEXT` | NOT NULL |
| `expires_at` | `TIMESTAMPTZ` | NULL |
| `created_by` | `UUID` | NULL REFERENCES users (id) |
| `expiry_notified_at` | `TIMESTAMPTZ` | NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_company_benefit_overrides`: `UNIQUE (company_id, benefit_id)`
- `fk_company_benefit_overrides_benefit`: `FOREIGN KEY (benefit_id, solution_id) REFERENCES benefits (id, solution_id)`
- `ck_company_benefit_overrides_reason`: `CHECK (btrim(reason) <> '')`
- index `idx_company_benefit_overrides_company_solution`: `(company_id, solution_id)`
- index `idx_company_benefit_overrides_expiry`: `(expires_at) WHERE expires_at IS NOT NULL AND expiry_notified_at IS NULL`

### `plan_requests`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `solution_id` | `UUID` | NOT NULL |
| `plan_id` | `UUID` | NOT NULL |
| `plan_cycle_id` | `UUID` | NOT NULL |
| `status` | `VARCHAR(20)` | NOT NULL DEFAULT 'pending' |
| `note` | `TEXT` | NULL |
| `requested_by` | `UUID` | NOT NULL REFERENCES users (id) |
| `decided_by` | `UUID` | NULL REFERENCES users (id) |
| `decision_note` | `TEXT` | NULL |
| `decided_at` | `TIMESTAMPTZ` | NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `fk_plan_requests_plan`: `FOREIGN KEY (plan_id, solution_id) REFERENCES plans (id, solution_id)`
- `fk_plan_requests_cycle`: `FOREIGN KEY (plan_cycle_id, plan_id) REFERENCES plan_cycles (id, plan_id)`
- `ck_plan_requests_status`: `CHECK (status IN ('pending', 'approved', 'rejected', 'canceled'))`
- `ck_plan_requests_decided`: `CHECK ((status = 'pending') = (decided_at IS NULL))`
- `ck_plan_requests_rejected`: `CHECK (status <> 'rejected' OR btrim(decision_note) <> '')`
- unique index `uq_plan_requests_pending`: `(company_id, solution_id) WHERE status = 'pending'`
- index `idx_plan_requests_status`: `(status, created_at)`

### `subscription_trials`

| Kolom | Tipe | Constraint |
|---|---|---|
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `subscription_id` | `UUID` | NOT NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `pk_subscription_trials`: `PRIMARY KEY (company_id, solution_id)`
- `fk_subscription_trials_subscription`: `FOREIGN KEY (subscription_id, solution_id) REFERENCES subscriptions (id, solution_id)`

### `subscription_trial_reminders`

| Kolom | Tipe | Constraint |
|---|---|---|
| `subscription_id` | `UUID` | NOT NULL REFERENCES subscriptions (id) |
| `trial_ends_at` | `TIMESTAMPTZ` | NOT NULL |
| `days` | `SMALLINT` | NOT NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `pk_subscription_trial_reminders`: `PRIMARY KEY (subscription_id, trial_ends_at, days)`

### `subscription_addons`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `subscription_id` | `UUID` | NOT NULL |
| `addon_id` | `UUID` | NOT NULL |
| `solution_id` | `UUID` | NOT NULL |
| `quantity` | `INTEGER` | NOT NULL DEFAULT 1 |
| `unit_price_at_purchase` | `NUMERIC(18,2)` | NOT NULL |
| `currency` | `VARCHAR(3)` | NOT NULL DEFAULT 'IDR' |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_subscription_addons_subscription_addon`: `UNIQUE (subscription_id, addon_id)`
- `fk_subscription_addons_subscription`: `FOREIGN KEY (subscription_id, solution_id) REFERENCES subscriptions (id, solution_id)`
- `fk_subscription_addons_addon`: `FOREIGN KEY (addon_id, solution_id) REFERENCES addons (id, solution_id)`
- `ck_subscription_addons_quantity`: `CHECK (quantity > 0)`
- `ck_subscription_addons_status`: `CHECK (status IN ('active', 'canceled'))`
- index `idx_subscription_addons_subscription_id`: `(subscription_id)`

### `subscription_benefit_snapshots`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `subscription_id` | `UUID` | NOT NULL REFERENCES subscriptions (id) |
| `subscription_addon_id` | `UUID` | NULL REFERENCES subscription_addons (id) |
| `benefit_id` | `UUID` | NOT NULL REFERENCES benefits (id) |
| `value` | `JSONB` | NOT NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_sub_benefit_snapshots`: `UNIQUE NULLS NOT DISTINCT (subscription_id, subscription_addon_id, benefit_id)`
- index `idx_sub_benefit_snapshots_subscription_id`: `(subscription_id)`

### `usage_records`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `solution_id` | `UUID` | NOT NULL |
| `benefit_id` | `UUID` | NOT NULL |
| `mode` | `VARCHAR(30)` | NOT NULL |
| `quantity` | `NUMERIC(18,4)` | NOT NULL |
| `idempotency_key` | `VARCHAR(150)` | NOT NULL |
| `reported_by_client_id` | `UUID` | NOT NULL REFERENCES solution_clients (id) |
| `occurred_at` | `TIMESTAMPTZ` | NOT NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `fk_usage_records_benefit`: `FOREIGN KEY (benefit_id, solution_id) REFERENCES benefits (id, solution_id)`
- `uq_usage_records_idempotency`: `UNIQUE (solution_id, idempotency_key)`
- `ck_usage_records_mode`: `CHECK (mode IN ('delta', 'absolute'))`
- index `idx_usage_records_company_benefit`: `(company_id, benefit_id, occurred_at)`
- index `idx_usage_records_created_at`: `(created_at)`

### `company_usage`

| Kolom | Tipe | Constraint |
|---|---|---|
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `solution_id` | `UUID` | NOT NULL |
| `benefit_id` | `UUID` | NOT NULL |
| `period_start` | `TIMESTAMPTZ` | NOT NULL |
| `period_end` | `TIMESTAMPTZ` | NULL |
| `used` | `NUMERIC(18,4)` | NOT NULL DEFAULT 0 |
| `last_occurred_at` | `TIMESTAMPTZ` | NULL |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `pk_company_usage`: `PRIMARY KEY (company_id, benefit_id, period_start)`
- `fk_company_usage_benefit`: `FOREIGN KEY (benefit_id, solution_id) REFERENCES benefits (id, solution_id)`

### `permission_groups`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `parent_id` | `UUID` | NULL |
| `code` | `VARCHAR(100)` | NOT NULL |
| `name` | `VARCHAR(255)` | NOT NULL |
| `description` | `TEXT` | NULL |
| `sort_order` | `INT` | NOT NULL DEFAULT 0 |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `source` | `VARCHAR(10)` | NOT NULL DEFAULT 'sync' |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_permission_groups_solution_code`: `UNIQUE (solution_id, code)`
- `uq_permission_groups_id_solution`: `UNIQUE (id, solution_id)`
- `ck_permission_groups_status`: `CHECK (status IN ('active', 'deprecated'))`
- `ck_permission_groups_source`: `CHECK (source IN ('sync', 'manual'))`
- `ck_permission_groups_parent_not_self`: `CHECK (parent_id IS NULL OR parent_id <> id)`
- `fk_permission_groups_parent`: `FOREIGN KEY (parent_id, solution_id) REFERENCES permission_groups (id, solution_id)`
- index `idx_permission_groups_parent`: `(parent_id)`

### `solution_scope_types`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `code` | `VARCHAR(30)` | NOT NULL |
| `name` | `VARCHAR(255)` | NOT NULL |
| `description` | `TEXT` | NULL |
| `parent_type` | `VARCHAR(30)` | NOT NULL DEFAULT 'company' |
| `sort_order` | `INT` | NOT NULL DEFAULT 0 |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `source` | `VARCHAR(10)` | NOT NULL DEFAULT 'sync' |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_solution_scope_types_solution_code`: `UNIQUE (solution_id, code)`
- `ck_solution_scope_types_code`: `CHECK (code ~ '^[a-z][a-z0-9_]*$' AND code NOT IN ('company', 'branch'))`
- `ck_solution_scope_types_parent`: `CHECK (parent_type IN ('company', 'branch'))`
- `ck_solution_scope_types_status`: `CHECK (status IN ('active', 'deprecated'))`
- `ck_solution_scope_types_source`: `CHECK (source IN ('sync', 'manual'))`

### `permissions`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `code` | `VARCHAR(150)` | NOT NULL |
| `name` | `VARCHAR(255)` | NOT NULL |
| `description` | `TEXT` | NULL |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `source` | `VARCHAR(10)` | NOT NULL DEFAULT 'sync' |
| `group_id` | `UUID` | NULL |
| `allowed_scopes` | `TEXT[]` | NOT NULL DEFAULT '{}' (kosong = semua level) |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_permissions_solution_code`: `UNIQUE (solution_id, code)`
- `uq_permissions_id_solution`: `UNIQUE (id, solution_id)`
- `ck_permissions_status`: `CHECK (status IN ('active', 'deprecated'))`
- `ck_permissions_source`: `CHECK (source IN ('sync', 'manual'))`
- `ck_permissions_allowed_scopes`: `CHECK (array_position(allowed_scopes, NULL) IS NULL)`
- `fk_permissions_group`: `FOREIGN KEY (group_id, solution_id) REFERENCES permission_groups (id, solution_id)`
- index `idx_permissions_group`: `(group_id)`

### `roles`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `company_id` | `UUID` | NULL REFERENCES companies (id) |
| `code` | `VARCHAR(100)` | NOT NULL |
| `name` | `VARCHAR(255)` | NOT NULL |
| `description` | `TEXT` | NULL |
| `is_system` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `grant_to_company_admin` | `BOOLEAN` | NOT NULL DEFAULT FALSE |
| `company_admin_granted_at` | `TIMESTAMPTZ` | NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `deleted_at` | `TIMESTAMPTZ` | NULL |

- `uq_roles_id_solution`: `UNIQUE (id, solution_id)`
- `ck_roles_system_global`: `CHECK (NOT is_system OR company_id IS NULL)`
- `ck_roles_company_admin_grant_system`: `CHECK (NOT grant_to_company_admin OR is_system)`
- `uq_roles_company_admin_grant`: unique `(solution_id)` `WHERE grant_to_company_admin AND deleted_at IS NULL`
- unique index `uq_roles_global_code`: `(solution_id, code) WHERE company_id IS NULL AND deleted_at IS NULL`
- unique index `uq_roles_company_code`: `(solution_id, company_id, code) WHERE company_id IS NOT NULL AND deleted_at IS NULL`
- index `idx_roles_solution_id`: `(solution_id)`
- index `idx_roles_company_solution`: `(company_id, solution_id)`

### `role_permissions`

| Kolom | Tipe | Constraint |
|---|---|---|
| `role_id` | `UUID` | NOT NULL |
| `permission_id` | `UUID` | NOT NULL |
| `solution_id` | `UUID` | NOT NULL |
| `scope_type` | `VARCHAR(30)` | NOT NULL DEFAULT 'company' |

- `pk_role_permissions`: `PRIMARY KEY (role_id, permission_id)`
- `fk_role_permissions_role`: `FOREIGN KEY (role_id, solution_id) REFERENCES roles (id, solution_id)`
- `fk_role_permissions_permission`: `FOREIGN KEY (permission_id, solution_id) REFERENCES permissions (id, solution_id)`
- `ck_role_permissions_scope_type`: `CHECK (scope_type ~ '^[a-z][a-z0-9_]*$')`
- index `idx_role_permissions_permission_id`: `(permission_id)`

### `user_role_assignments`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `company_id` | `UUID` | NOT NULL |
| `user_id` | `UUID` | NOT NULL |
| `role_id` | `UUID` | NOT NULL REFERENCES roles (id) |
| `scope_values` | `JSONB` | NOT NULL DEFAULT '{}' |
| `scope_labels` | `JSONB` | NOT NULL DEFAULT '{}' |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `fk_user_role_assignments_member`: `FOREIGN KEY (company_id, user_id) REFERENCES company_members (company_id, user_id)`
- `uq_user_role_assignments`: `UNIQUE (user_id, role_id, company_id, scope_values)`
- `ck_user_role_assignments_scope_values`: `CHECK (jsonb_typeof(scope_values) = 'object')`
- `ck_user_role_assignments_scope_labels`: `CHECK (jsonb_typeof(scope_labels) = 'object')`
- index `idx_user_role_assignments_user_company`: `(user_id, company_id)`
- index `idx_user_role_assignments_role`: `(role_id)`
- index `idx_user_role_assignments_company_role`: `(company_id, role_id)`
- index `idx_user_role_assignments_scope_values`: `USING GIN (scope_values)`

### `webhook_endpoints`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `url` | `TEXT` | NOT NULL |
| `secret_encrypted` | `TEXT` | NOT NULL |
| `event_types` | `TEXT[]` | NOT NULL |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'active' |
| `event_type_since` | `JSONB` | NOT NULL DEFAULT '{}'; jenis event → waktu mulai menerima |
| `deleted_at` | `TIMESTAMPTZ` | NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `ck_webhook_endpoints_event_type_since`: `CHECK (jsonb_typeof(event_type_since) = 'object')`
- `ck_webhook_endpoints_status`: `CHECK (status IN ('active', 'disabled'))`
- index `idx_webhook_endpoints_solution_id`: `(solution_id)`

### `webhook_deliveries`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `event_id` | `UUID` | NOT NULL REFERENCES events (id) |
| `webhook_endpoint_id` | `UUID` | NOT NULL REFERENCES webhook_endpoints (id) |
| `status` | `VARCHAR(30)` | NOT NULL DEFAULT 'pending' |
| `attempt_count` | `INTEGER` | NOT NULL DEFAULT 0 |
| `next_attempt_at` | `TIMESTAMPTZ` | NULL |
| `last_response_code` | `INTEGER` | NULL |
| `last_error` | `TEXT` | NULL |
| `delivered_at` | `TIMESTAMPTZ` | NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `uq_webhook_deliveries_event_endpoint`: `UNIQUE (event_id, webhook_endpoint_id)`
- `ck_webhook_deliveries_status`: `CHECK (status IN ('pending', 'success', 'failed', 'dead'))`
- index `idx_webhook_deliveries_endpoint`: `(webhook_endpoint_id, created_at DESC, id)`
- index `idx_webhook_deliveries_pending`: `(next_attempt_at) WHERE status IN ('pending', 'failed')`

### `auth_authorization_codes`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY DEFAULT gen_random_uuid() |
| `code_hash` | `TEXT` | NOT NULL |
| `user_id` | `UUID` | NOT NULL REFERENCES users (id) |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `company_id` | `UUID` | NULL REFERENCES companies (id) |
| `parent_session_id` | `UUID` | NOT NULL REFERENCES auth_sessions (id) |
| `redirect_uri` | `TEXT` | NOT NULL |
| `code_challenge` | `TEXT` | NOT NULL |
| `code_challenge_method` | `VARCHAR(10)` | NOT NULL |
| `expires_at` | `TIMESTAMPTZ` | NOT NULL |
| `used_at` | `TIMESTAMPTZ` | NULL |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `branch_id` | `UUID` | NULL; cabang aktif sesi console saat authorize |

- `uq_auth_authorization_codes_code_hash`: `UNIQUE (code_hash)`
- `fk_auth_authorization_codes_branch_company`: `FOREIGN KEY (branch_id, company_id) REFERENCES branches (id, company_id)`
- `ck_auth_authorization_codes_branch_company`: `CHECK (branch_id IS NULL OR company_id IS NOT NULL)`
- `ck_auth_authorization_codes_method`: `CHECK (code_challenge_method IN ('S256'))`
- index `idx_auth_authorization_codes_expires_at`: `(expires_at)`

### `solution_imports`

Impor company dari solution standalone ([solution-import](../domain/solution-import.md)). Satu baris per kunci impor `(solution_id, source_instance, company_ref)`; jalan ulang menambah baris `solution_import_runs`.

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | `UUID` | PRIMARY KEY (dibuat aplikasi) |
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `source_system` | `VARCHAR(50)` | NOT NULL |
| `source_instance` | `VARCHAR(50)` | NOT NULL |
| `company_ref` | `VARCHAR(100)` | NOT NULL |
| `company_id` | `UUID` | NOT NULL REFERENCES companies (id) |
| `mode` | `VARCHAR(10)` | NOT NULL |
| `status` | `VARCHAR(10)` | NOT NULL |
| `last_bundle_hash` | `VARCHAR(80)` | NOT NULL; dasar replay |
| `last_exported_at` | `TIMESTAMPTZ` | NOT NULL; bundle lebih tua ditolak (`IMPORT_STALE`) |
| `actor_client_id` | `UUID` | NULL REFERENCES solution_clients (id) |
| `actor_user_id` | `UUID` | NULL REFERENCES users (id) |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `completed_at` | `TIMESTAMPTZ` | NULL |
| `reverted_at` | `TIMESTAMPTZ` | NULL |

- `ck_solution_imports_mode`: `CHECK (mode IN ('create', 'merge'))`
- `ck_solution_imports_status`: `CHECK (status IN ('applied', 'completed', 'reverted'))`
- `ck_solution_imports_actor`: tepat satu dari `actor_client_id` / `actor_user_id`
- `ck_solution_imports_completed` / `ck_solution_imports_reverted`: `completed_at` / `reverted_at` terisi tepat saat status itu
- unique index `uq_solution_imports_live_source`: `(solution_id, source_instance, company_ref) WHERE status IN ('applied', 'completed')`
- unique index `uq_solution_imports_live_company`: `(solution_id, company_id) WHERE status IN ('applied', 'completed')`
- index `idx_solution_imports_solution_created`: `(solution_id, created_at DESC)`
- index `idx_solution_imports_company`: `(company_id)`

Penerapan diserialkan per kunci impor dengan `pg_advisory_xact_lock` (bukan constraint).

### `solution_import_runs`

Riwayat run yang menulis; replay tidak dicatat. Isi bundle tidak disimpan.

| Kolom | Tipe | Constraint |
|---|---|---|
| `import_id` | `UUID` | NOT NULL REFERENCES solution_imports (id) |
| `run` | `INT` | NOT NULL; urut per impor mulai 1 |
| `bundle_hash` | `VARCHAR(80)` | NOT NULL |
| `schema_version` | `VARCHAR(10)` | NOT NULL |
| `exported_at` | `TIMESTAMPTZ` | NOT NULL |
| `counts` | `JSONB` | NOT NULL DEFAULT '{}'; `{"branches": {"created": 2}}` |
| `warnings` | `JSONB` | NOT NULL DEFAULT '[]'; `[{path, code}]` tanpa nilai field |
| `actor_client_id` | `UUID` | NULL REFERENCES solution_clients (id) |
| `actor_user_id` | `UUID` | NULL REFERENCES users (id) |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `pk_solution_import_runs`: `PRIMARY KEY (import_id, run)`
- `ck_solution_import_runs_run`: `CHECK (run > 0)`
- `ck_solution_import_runs_actor`: tepat satu pelaku

### `external_refs`

Pemetaan ref lokal solution ke entitas platform.

| Kolom | Tipe | Constraint |
|---|---|---|
| `solution_id` | `UUID` | NOT NULL REFERENCES solutions (id) |
| `source_instance` | `VARCHAR(50)` | NOT NULL |
| `entity_type` | `VARCHAR(20)` | NOT NULL |
| `external_ref` | `TEXT` | NOT NULL; ref penugasan diturunkan dari user, role, dan nilai scope |
| `platform_id` | `UUID` | NOT NULL (tanpa FK; jenis entitas bervariasi) |
| `origin` | `VARCHAR(10)` | NOT NULL |
| `identity_hash` | `VARCHAR(80)` | NOT NULL; SHA-256 identitas (code, identifier ternormalisasi), bukan nilai mentah |
| `applied_hashes` | `JSONB` | NOT NULL DEFAULT '{}'; hash per field nilai terakhir yang ditulis impor |
| `import_id` | `UUID` | NOT NULL REFERENCES solution_imports (id) |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |
| `updated_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

- `pk_external_refs`: `PRIMARY KEY (solution_id, source_instance, entity_type, external_ref)`
- `uq_external_refs_platform`: `UNIQUE (solution_id, source_instance, entity_type, platform_id)`
- `ck_external_refs_entity_type`: `CHECK (entity_type IN ('company', 'branch', 'role', 'user', 'assignment'))`
- `ck_external_refs_origin`: `CHECK (origin IN ('created', 'matched'))`
- index `idx_external_refs_import`: `(import_id)`
