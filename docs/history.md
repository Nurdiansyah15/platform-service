# Riwayat Pengerjaan

> Catatan perubahan dari spec dan roadmap awal. Rincian per fase ada di [roadmap](roadmap.md); perilaku terkini ada di dokumen domain.

## Sudah diganti

| Catatan lama | Keadaan sekarang |
|---|---|
| Endpoint dan tabel `companies` di Fase 6 (`/companies/{companyId}/companies`) | Artefak penggantian nama tenant menjadi company; endpoint itu tidak ada |
| `permission_codes` saat memasang permission role (Fase 14) | `permissions: [{code, scope_type}]` |
| `scope_type`/`scope_id` dan index `(scope_type, scope_id)` di assignment (Fase 15) | `role_permissions.scope_type`, `scope_values` (JSONB), dan index GIN |
| Scope `company`, `company`, `branch` di `ScopeValidator` (Fase 15) | `company`, `branch`, dan scope custom |
| Semua member aktif boleh mengelola company dan custom role (Fase 5, 14, 15) | Wajib permission platform |
| Company wajib subscribe (Fase 10, 11, 14, 15) | Wajib hanya bila `solutions.access_mode = subscription` (S6) |
| Spec tidak punya solution console (Fase 3) | Ada: `CONSOLE_SOLUTION_CODE` |
| Event `company.status_changed` di katalog spec | Tidak ada; perubahan status memakai `company.updated` |
| Event `company.created` disebut ditulis (Fase 6) | Baru ditulis sejak 2026-11-30 |
| Refresh ditolak bila membership/company tidak aktif (Fase 5) | Refresh berhasil tanpa `cid` |
| Scope role bebas diubah setelah diberikan (L6) | Ditolak 409 bila assignment belum punya nilainya |
| `cmd/migrate` `version`/`force`, golang-migrate (Fase 0) | Migrator internal: `up`, `down`, `fresh`, `status` |
| CRUD permission manual, GET/PATCH/DELETE role "belum" (Fase 13, 14) | Sudah ada (L6) |

## Changelog spec awal

| # | Perubahan |
|---|---|
| 1 | Composite FK `(id, solution_id)` untuk menjaga konsistensi solution di `plan_benefits`, `addon_benefits`, `subscriptions`, `subscription_addons`, `role_permissions` |
| 2 | Tabel baru `subscription_benefit_snapshots`; entitlement dihitung dari snapshot |
| 3 | `user_role_assignments`: FK ke `company_members`, unique `(user_id, role_id, scope_type, scope_id)`, aturan validasi role & scope |
| 4 | CHECK constraint untuk seluruh kolom status/enum |
| 5 | Index baru untuk FK yang belum ter-index |
| 6 | Soft delete (`deleted_at`) untuk `branches`, `plans`, `addons`, `roles`; `updated_at` di `companies` & `branches` |
| 7 | Custom role per company per solution: `roles.company_id`, partial unique, endpoint `/companies/{companyId}/...roles` |
| 8 | `solution_clients` + scope service + `POST /oauth/token` (client credentials) |
| 9 | `signing_keys`, endpoint JWKS & openid-configuration, definisi claim user & service token |
| 10 | Events (outbox), `webhook_endpoints`, `webhook_deliveries`, katalog event, endpoint polling `/events` |
| 11 | `auth_sessions` (refresh token, company aktif), endpoint `/auth/companies`, `/auth/switch-company`, manajemen sesi |
| 12 | Usage reporting: `benefits.metering` & `usage_reset`, `usage_records`, `company_usage`, entitlement memuat `used`/`remaining` |
| 13 | Catalog sync: `permissions.status`, `solutions.permission_catalog_version`, endpoint sync permission & system role |
| 14 | Deployment mode `cloud`/`on_prem`; licensing: `installations`, `licenses`, `license_checkins`, state `valid`/`grace`/`read_only`/`invalid`, endpoint license, daftar endpoint yang dinonaktifkan di `on_prem` |
| 15 | **Hirarki baru:** `companies` menjadi entitas tertinggi (menggantikan `tenants`); `tenant_members` → `company_members`; `tenant_usage` → `company_usage`; seluruh `tenant_id` → `company_id`, claim `tid` → `cid`, event `tenant.*`/`tenant_member.*` → `company.*`/`company_member.*`, scope authz `company` \| `branch` |
