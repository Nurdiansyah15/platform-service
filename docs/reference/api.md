# Referensi API

Base URL `/api/v1`. Dokumen ini mencantumkan 110 endpoint yang terdaftar di router beserta aksesnya. Skema request dan response ada di [OpenAPI](../swagger/swagger.yaml) atau console pada `/docs/api-reference`. Endpoint yang belum dibuat ada di [roadmap](../roadmap.md).

## Konvensi

**Autentikasi.** `Authorization: Bearer <access token>`, kecuali endpoint publik.

**Respons sukses.** `{status, status_code, message, data, meta}`. JWKS dan `POST /oauth/token` dikirim tanpa envelope.

**Respons error.** `{status, status_code, error_code, errors}`. `errors` berupa pesan, atau map field ke pesan untuk validasi. Daftar kode ada di [panduan error](../../web/content/docs/17.errors.md).

**Pagination.** Query `page`, `limit`, `sort_by`, `sort_type`; `meta` berisi `current_page`, `per_page`, `total`, `total_pages`. `GET /events` memakai cursor.

## Arti kolom akses

| Akses | Arti |
|---|---|
| Publik | Tanpa access token |
| Token valid | Token user atau service apa pun; data nonaktif disembunyikan dari non-admin |
| User | Token user |
| Member | Token user, member aktif dengan `cid` = company tersebut |
| Member dengan `x` | Member yang juga memiliki [permission platform](../domain/organization.md#permission-platform) `x` |
| Service `x` | Token service dengan scope `x`, dibatasi ke data yang menjadi hak client |
| Platform admin | `users.is_platform_admin` |
| LM | *License managed*: 403 `LICENSE_MANAGED` di mode `on_prem` |

Kolom MVP menandai endpoint minimum dari spec awal (54 endpoint; 49 sudah ada, sisanya endpoint license di [roadmap](../roadmap.md#milestone-mvp)). Endpoint lain adalah pelengkap, termasuk yang dibuat khusus untuk console: `member-candidates`, `summary`, dan `admin/summary`.

Platform admin selalu memenuhi syarat Member. Parameter path ditulis dalam bentuk `{nama}`.

## Sistem & key

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/healthz` |  | Publik | Di luar `/api/v1`; 503 bila database tidak sehat |
| GET | `/.well-known/jwks.json` | ✓ | Publik | Format RFC 7517 |
| POST | `/oauth/token` | ✓ | Publik (kredensial client) | OAuth2 client credentials |
| POST | `/oauth/introspect` |  | Publik (kredensial client) | RFC 7662, tanpa envelope |
| GET | `/.well-known/openid-configuration` (root, tanpa `/api/v1`) |  | Publik | Tanpa envelope |

## Autentikasi

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| POST | `/auth/login` | ✓ | Publik | Wajib `solution` |
| POST | `/auth/refresh` | ✓ | Publik (refresh token) | Rotasi refresh token |
| POST | `/auth/token-exchange` |  | Publik (authorization code) | Tukar kode SSO |
| POST | `/auth/logout` | ✓ | User | Ikut mencabut sesi turunan |
| POST | `/auth/logout-all` |  | User | Mencabut semua sesi, termasuk sesi ini |
| GET | `/auth/sessions` |  | User | Sesi aktif milik sendiri |
| DELETE | `/auth/sessions/{sessionId}` |  | User | Milik sendiri; ikut mencabut turunan SSO |
| GET | `/auth/password/policy` |  | Publik | Aturan password |
| POST | `/auth/password/forgot` |  | Publik | Selalu 202 |
| POST | `/auth/register` |  | Publik | Selalu 202; 403 bila pendaftaran mandiri mati |
| POST | `/auth/register/complete` |  | Publik (token) | Membuat akun dengan email terverifikasi |
| POST | `/auth/password/reset` |  | Publik (token) | Mencabut semua sesi |
| POST | `/auth/email/verify` |  | Publik (token) |  |
| POST | `/users/me/email/verification` |  | User | Kirim tautan verifikasi |
| GET | `/auth/me` | ✓ | User | User dan sesi |
| GET | `/auth/companies` | ✓ | User | Company yang dapat dipilih; `is_last` = terakhir dipilih, `subscription_required` = wajib berlangganan dulu |
| GET | `/auth/invitations` |  | User | Undangan yang menunggu jawaban |
| POST | `/auth/invitations/{companyId}/accept` |  | User | Email wajib terverifikasi (bila ada) |
| POST | `/auth/invitations/{companyId}/decline` |  | User |  |
| POST | `/auth/switch-company` | ✓ | User | Menerbitkan token baru; 403 `SUBSCRIPTION_REQUIRED` |
| GET | `/auth/branches` | ✓ | User | Cabang yang boleh dipilih sebagai cabang aktif; `all_branches`, `active_branch_id` |
| POST | `/auth/switch-branch` | ✓ | User (company aktif) | `branch_id` atau `null`; token baru dengan `bid`; 403 bila cabang tidak boleh dipilih |
| POST | `/auth/authorize` |  | User (sesi console) | Terbitkan kode SSO; 403 `SUBSCRIPTION_REQUIRED` |
| GET | `/auth/apps` |  | User | Menu aplikasi |

## User

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/users/me` |  | User |  |
| PATCH | `/users/me` |  | User | Ganti password wajib `current_password`; `locale` (`id` \| `en`, `""` = hapus) tanpa event `user.updated` bila hanya itu yang diganti |
| GET | `/users` |  | Platform admin |  |
| POST | `/users` |  | Platform admin |  |
| GET | `/users/{userId}` |  | Platform admin | Memuat keanggotaan company |
| PATCH | `/users/{userId}` |  | Platform admin |  |
| PATCH | `/users/{userId}/status` |  | Platform admin |  |

## Company & member

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/companies` | ✓ | User | Admin: semua; user: company miliknya |
| POST | `/companies` | ✓ | User |  |
| GET | `/companies/{companyId}` | ✓ | Member, atau service `users:read` |  |
| PATCH | `/companies/{companyId}` |  | Member dengan `company.manage`, atau service `org:write` | `status` hanya platform admin |
| GET | `/companies/{companyId}/summary` |  | Member, atau service `users:read` | Ringkasan jumlah |
| GET | `/companies/{companyId}/members` | ✓ | Member, atau service `users:read` | Filter `user_ids` (maks 100) |
| POST | `/companies/{companyId}/users/{userId}/password-reset` |  | Member dengan `member.manage`, atau service `users:write` | Link sekali pakai atau email |
| PATCH | `/companies/{companyId}/users/{userId}/identifiers` |  | Member dengan `member.manage`, atau service `users:write` | Email, telepon, username |
| POST | `/companies/{companyId}/members` | ✓ | Member dengan `member.manage`, atau service `users:write` | User yang sudah ada; menjadi `invited` |
| POST | `/companies/{companyId}/users` |  | Member dengan `member.manage`, atau service `users:write` | Buat user sekaligus member; tanpa password → aktivasi |
| POST | `/companies/{companyId}/members/{userId}/invitation/resend` |  | Member dengan `member.manage`, atau service `users:write` | Undangan, atau aktivasi bila belum punya password |
| GET | `/companies/{companyId}/members/{userId}` |  | Member, atau service `users:read` |  |
| PATCH | `/companies/{companyId}/members/{userId}` |  | Member dengan `member.manage`, atau service `users:write` | [Transisi status](../domain/organization.md#perubahan-status-oleh-company) |
| DELETE | `/companies/{companyId}/members/{userId}` |  | Member dengan `member.manage`, atau service `users:write` | Menjadi `inactive` |
| GET | `/companies/{companyId}/member-candidates` |  | Member dengan `member.manage`, atau service `users:write` | Minimal 3 karakter, maksimal 10 hasil |

## Audit

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/companies/{companyId}/audit-logs` |  | Member dengan `audit.read` | Filter `action` (akhiran titik = awalan), `actor_id`, `actor_type`, `target_type`, `target_id`, `solution_id`, `from`, `to` |
| GET | `/admin/audit-logs` |  | Platform admin | Sama, ditambah `company_id` |

## Branch

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/companies/{companyId}/branches` | ✓ | Member, atau service `org:read` |  |
| POST | `/companies/{companyId}/branches` | ✓ | Member dengan `branch.manage`, atau service `org:write` |  |
| GET | `/branches/{branchId}` |  | Member, atau service `org:read` |  |
| PATCH | `/branches/{branchId}` |  | Member dengan `branch.manage`, atau service `org:write` |  |
| DELETE | `/branches/{branchId}` |  | Member dengan `branch.manage`, atau service `org:write` | Soft delete |
| GET | `/companies/{companyId}/solutions/{solutionId}/branches` |  | Member, atau service milik solution `org:read` | Cabang beserta `active` / `limited` di solution; filter `active`, `status`, `search` |
| PUT | `/companies/{companyId}/solutions/{solutionId}/branches/{branchId}` |  | Member dengan `branch.manage` di cabang, atau service milik solution `org:write` | Aktifkan; 409 `BRANCH_LIMIT_REACHED` / `DOMAIN_SOLUTION_BRANCHES_NOT_LIMITED` |
| DELETE | `/companies/{companyId}/solutions/{solutionId}/branches/{branchId}` |  | Sama dengan PUT | Nonaktifkan |

## Solution & client

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/solutions` | ✓ | Token valid |  |
| GET | `/solutions/{solutionId}` |  | Token valid |  |
| POST | `/solutions` |  | Platform admin · LM |  |
| PATCH | `/solutions/{solutionId}` |  | Platform admin · LM | `code` tidak dapat diubah |
| GET | `/solutions/{solutionId}/clients` |  | Platform admin |  |
| POST | `/solutions/{solutionId}/clients` | ✓ | Platform admin | Secret tampil sekali |
| GET | `/solution-clients/{clientId}` |  | Platform admin | `clientId` = UUID |
| PATCH | `/solution-clients/{clientId}` |  | Platform admin |  |
| POST | `/solution-clients/{clientId}/rotate-secret` | ✓ | Platform admin | Secret tampil sekali |
| POST | `/solution-clients/{clientId}/revoke` |  | Platform admin |  |

## Benefit, plan, add-on

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/solutions/{solutionId}/benefits` |  | Token valid |  |
| POST | `/solutions/{solutionId}/benefits` |  | Platform admin · LM |  |
| PUT | `/solutions/{solutionId}/benefits/sync` |  | Platform admin, atau service `catalog:sync` · LM | Replace-all, idempotent per `version` |
| GET | `/benefits/{benefitId}` |  | Token valid |  |
| PATCH | `/benefits/{benefitId}` |  | Platform admin · LM | Hanya benefit manual |
| GET | `/solutions/{solutionId}/plans` | ✓ | Token valid |  |
| POST | `/solutions/{solutionId}/plans` | ✓ | Platform admin · LM |  |
| GET | `/plans/{planId}` |  | Token valid |  |
| PATCH | `/plans/{planId}` |  | Platform admin · LM |  |
| DELETE | `/plans/{planId}` |  | Platform admin · LM | Arsip; 409 bila dipakai atau default |
| POST | `/plans/{planId}/apply` |  | Platform admin · LM | Segarkan snapshot langganan; `dry_run` |
| GET | `/solutions/{solutionId}/gate-preview` |  | Platform admin | Company pemakai tanpa akses langganan |
| PUT | `/solutions/{solutionId}/access-mode` |  | Platform admin · LM | `open` / `subscription`; `confirm` |
| POST | `/solutions/{solutionId}/enroll` |  | Platform admin · LM | Daftarkan company lama; `plan_id`, `dry_run` |
| PUT, DELETE | `/plans/{planId}/benefits/{benefitId}` |  | Platform admin · LM | Satu nilai |
| GET | `/plans/{planId}/benefits` | ✓ | Token valid |  |
| PUT | `/plans/{planId}/benefits` | ✓ | Platform admin · LM | Replace-all |
| GET | `/solutions/{solutionId}/addons` | ✓ | Token valid |  |
| POST | `/solutions/{solutionId}/addons` | ✓ | Platform admin · LM |  |
| GET | `/addons/{addonId}` |  | Token valid |  |
| PATCH | `/addons/{addonId}` |  | Platform admin · LM |  |
| DELETE | `/addons/{addonId}` |  | Platform admin · LM | Arsip; 409 bila dipakai |
| PUT, DELETE | `/addons/{addonId}/benefits/{benefitId}` |  | Platform admin · LM | Satu nilai |
| GET | `/addons/{addonId}/benefits` | ✓ | Token valid |  |
| PUT | `/addons/{addonId}/benefits` | ✓ | Platform admin · LM | Replace-all |

## Subscription

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/companies/{companyId}/subscriptions` | ✓ | Member, atau service `entitlements:read` |  |
| POST | `/companies/{companyId}/subscriptions` | ✓ | Platform admin · LM | Membuat snapshot |
| GET | `/subscriptions/{subscriptionId}` |  | Member, atau service `entitlements:read` |  |
| PATCH | `/subscriptions/{subscriptionId}` |  | Platform admin · LM | Perpanjangan otomatis, tanggal, harga khusus, catatan |
| POST | `/subscriptions/{subscriptionId}/change-plan` | ✓ | Platform admin · LM | `effective`, `force` |
| POST | `/subscriptions/{subscriptionId}/scheduled-change/cancel` |  | Platform admin · LM |  |
| POST | `/subscriptions/{subscriptionId}/reactivate` |  | Platform admin · LM |  |
| POST | `/subscriptions/{subscriptionId}/cancel` | ✓ | Platform admin · LM |  |
| GET | `/subscriptions/{subscriptionId}/addons` | ✓ | Member, atau service `entitlements:read` |  |
| POST | `/subscriptions/{subscriptionId}/addons` | ✓ | Platform admin · LM | Membuat snapshot add-on |
| PATCH, DELETE | `/subscriptions/{subscriptionId}/addons/{subscriptionAddonId}` |  | Platform admin · LM | Ubah jumlah, lepas |

## Langganan oleh company

Semua path berawalan `/companies/{companyId}/solutions/{solutionId}`, kecuali yang ditulis penuh. **SM** = `subscription.manage`.

| Method | Path | Akses | Catatan |
|---|---|---|---|
| GET | `/subscription` | Member, atau service `entitlements:read` | Langganan, trial, pengajuan menunggu |
| GET | `/plans` | Member | Plan publik beserta `action` |
| POST | `/subscribe` | SM · LM | 201, atau 200 bila sudah |
| POST | `/subscription/change-plan`, `/subscription/cancel`, `/subscription/resume`, `/subscription/scheduled-change/cancel` | SM · LM |  |
| GET | `/plan-requests` | Member |  |
| POST | `/plan-requests` | SM · LM |  |
| POST | `/plan-requests/{planRequestId}/cancel` (penuh) | SM · LM |  |
| GET | `/plan-requests` (penuh) | Platform admin | Lintas company |
| POST | `/plan-requests/{planRequestId}/approve`, `/reject` (penuh) | Platform admin · LM |  |
| GET | `/subscriptions` (penuh) | Platform admin | Lintas company |

## Entitlement & usage

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/companies/{companyId}/solutions/{solutionId}/entitlements` | ✓ | Member, atau service `entitlements:read` |  |
| GET | `/companies/{companyId}/solutions/{solutionId}/entitlements/{benefitCode}` | ✓ | Member, atau service `entitlements:read` |  |
| POST | `/companies/{companyId}/solutions/{solutionId}/entitlements/check` |  | Member, atau service `entitlements:read` | Cek kuota |
| GET | `/companies/{companyId}/solutions/{solutionId}/usage`, `.../usage/{benefitCode}` |  | Member, atau service `entitlements:read` |  |
| GET | `/companies/{companyId}/solutions/{solutionId}/overrides` |  | Platform admin |  |
| PUT, DELETE | `/companies/{companyId}/solutions/{solutionId}/overrides/{benefitCode}` |  | Platform admin · LM |  |
| POST | `/companies/{companyId}/solutions/{solutionId}/usage` | ✓ | Service `usage:write` | Delta (counter) |
| PUT | `/companies/{companyId}/solutions/{solutionId}/usage/{benefitCode}` | ✓ | Service `usage:write` | Absolute (gauge) |

## Katalog permission

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/solutions/{solutionId}/catalog-version` |  | User / service | Versi katalog permission & role |
| PUT | `/solutions/{solutionId}/permissions/sync` | ✓ | Service `catalog:sync`, atau platform admin | Replace-all, idempotent |
| PUT | `/solutions/{solutionId}/roles/sync` |  | Service `catalog:sync`, atau platform admin | Role sistem; replace-all, idempotent |
| GET | `/solutions/{solutionId}/permissions` |  | Token valid |  |
| POST | `/solutions/{solutionId}/permissions` |  | Platform admin | Entri `manual` |
| GET | `/permissions/{permissionId}` |  | Token valid |  |
| PATCH | `/permissions/{permissionId}` |  | Platform admin | Hanya entri `manual` |
| GET | `/solutions/{solutionId}/permission-groups` |  | Token valid |  |
| POST | `/solutions/{solutionId}/permission-groups` |  | Platform admin | Entri `manual` |
| GET | `/permission-groups/{groupId}` |  | Token valid |  |
| PATCH | `/permission-groups/{groupId}` |  | Platform admin | Hanya entri `manual` |
| GET | `/solutions/{solutionId}/scope-types` |  | Token valid |  |
| POST | `/solutions/{solutionId}/scope-types` |  | Platform admin | Entri `manual` |
| GET | `/scope-types/{scopeTypeId}` |  | Token valid |  |
| PATCH | `/scope-types/{scopeTypeId}` |  | Platform admin | Hanya entri `manual` |

## Role

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/solutions/{solutionId}/roles` | ✓ | Token valid | Hanya role global |
| POST | `/solutions/{solutionId}/roles` | ✓ | Platform admin |  |
| GET | `/roles/{roleId}` |  | Token valid |  |
| PATCH | `/roles/{roleId}` |  | Platform admin |  |
| DELETE | `/roles/{roleId}` |  | Platform admin | Soft delete |
| GET | `/roles/{roleId}/permissions` | ✓ | Token valid | Custom role: hanya company pemilik |
| PUT | `/roles/{roleId}/permissions` | ✓ | Platform admin | Replace-all |
| GET | `/companies/{companyId}/solutions/{solutionId}/roles` | ✓ | Member, atau service `roles:write` | Global dan custom |
| POST | `/companies/{companyId}/solutions/{solutionId}/roles` | ✓ | Member dengan `role.manage`, atau service `roles:write` |  |
| GET | `/companies/{companyId}/roles/{roleId}` |  | Member, atau service `roles:write` |  |
| PATCH | `/companies/{companyId}/roles/{roleId}` |  | Member dengan `role.manage`, atau service `roles:write` |  |
| DELETE | `/companies/{companyId}/roles/{roleId}` |  | Member dengan `role.manage`, atau service `roles:write` | Soft delete |
| GET | `/companies/{companyId}/roles/{roleId}/members` |  | Member, atau service `roles:write` | Pemegang role |
| GET | `/companies/{companyId}/roles/{roleId}/permissions` |  | Member, atau service `roles:write` | Role global atau custom milik company |
| PUT | `/companies/{companyId}/roles/{roleId}/permissions` | ✓ | Member dengan `role.manage`, atau service `roles:write` | Replace-all |

## Assignment & authz

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/companies/{companyId}/users/{userId}/role-assignments` |  | Member, atau service `roles:write` |  |
| POST | `/companies/{companyId}/users/{userId}/role-assignments` | ✓ | Member dengan `role.assign`, atau service `roles:write` |  |
| PUT | `/companies/{companyId}/users/{userId}/role-assignments` |  | Member dengan `role.assign`, atau service `roles:write` | Ganti seluruh role user pada satu solution |
| POST | `/companies/{companyId}/role-assignments/bulk` |  | Member dengan `role.assign`, atau service `roles:write` | Satu role, maks 200 user; [anti eskalasi](../domain/authorization.md#anti-eskalasi) berlaku untuk semua pemberian |
| PATCH | `/role-assignments/{assignmentId}` |  | Member dengan `role.assign`, atau service `roles:write` | Ubah scope; hasilnya ber-ID baru |
| DELETE | `/role-assignments/{assignmentId}` |  | Member dengan `role.assign`, atau service `roles:write` |  |
| GET | `/companies/{companyId}/users/{userId}/effective-permissions` |  | Member, atau service `authz:check` |  |
| GET | `/companies/{companyId}/permission-holders` |  | Member, atau service `authz:check` | Pemegang permission pada scope |
| POST | `/authz/check` | ✓ | User (diri sendiri), atau service `authz:check` |  |
| POST | `/authz/check-batch` | ✓ | User (diri sendiri), atau service `authz:check` | 1–100 cek |

## Impor solution

Kontrak dan aturan di [impor solution](../domain/solution-import.md).

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| GET | `/import-schemas/{version}` |  | Token valid | JSON Schema bundle (`application/schema+json`), tanpa envelope; 404 versi tidak dikenal |
| POST | `/solutions/{solutionId}/imports` |  | Service `org:import` milik solution, atau platform admin | Body maks 10 MiB (413). 201 impor baru; 200 replay (bundle sama) atau jalan ulang (bundle berbeda, disamakan per ref). 422 `IMPORT_INVALID` dengan `errors` = `[{path, code}]`. 409 `IMPORT_STALE` (`exported_at` mundur), `IMPORT_ALREADY_COMPLETED`, `IMPORT_IN_PROGRESS` (kunci > 30 detik). Query `expect_plan_fingerprint` (dari dry run): rencana berbeda → 409 `IMPORT_PLAN_CHANGED`. `existing_accounts: activate` hanya platform admin. Mode `merge` ke `target_company_id` (company `active` yang boleh diakses pelaku) |
| POST | `/solutions/{solutionId}/imports/dry-run` |  | Service `org:import` milik solution, atau platform admin | Rencana + `plan_fingerprint` tanpa menyimpan apa pun. Galat bundle = 200 `valid: false` |
| GET | `/solutions/{solutionId}/imports` |  | Service `org:import` milik solution, atau platform admin | Riwayat impor, terbaru lebih dulu. Filter `status`, `company_id`; sort `created_at`, `updated_at` |
| GET | `/solutions/{solutionId}/imports/{importId}` |  | Service `org:import` milik solution, atau platform admin | Hasil run terakhir dan refs; 404 bila milik solution lain |
| GET | `/solutions/{solutionId}/imports/{importId}/refs` |  | Service `org:import` milik solution, atau platform admin | Pemetaan ref (termasuk penugasan) dengan `origin` `created`/`matched`. Filter `entity_type`; default 50, maks 500 per halaman |
| POST | `/solutions/{solutionId}/imports/{importId}/complete` |  | Service `org:import` milik solution, atau platform admin | `applied` → `completed`, idempotent. Sesudahnya bundle berbeda 409 `IMPORT_ALREADY_COMPLETED`; impor `reverted` → 409 |
| POST | `/solutions/{solutionId}/imports/{importId}/revert` |  | Platform admin | `applied` → `reverted`, idempotent (`revert_counts` hanya pada pembatalan pertama). 409 `IMPORT_REVERT_BLOCKED` (company berubah di luar impor), `IMPORT_ALREADY_COMPLETED` |

## Event, webhook, admin

| Method | Path | MVP | Akses | Catatan |
|---|---|:-:|---|---|
| POST | `/solutions/{solutionId}/webhooks` | ✓ | Platform admin | Secret tampil sekali |
| GET | `/solutions/{solutionId}/webhooks` |  | Platform admin |  |
| GET, PATCH, DELETE | `/webhooks/{webhookId}` |  | Platform admin |  |
| POST | `/webhooks/{webhookId}/rotate-secret` |  | Platform admin | Secret tampil sekali |
| POST | `/webhooks/{webhookId}/test` |  | Platform admin | 200 walau penerima gagal; lihat `success` |
| GET | `/webhooks/{webhookId}/deliveries` |  | Platform admin | Filter `status`, `event_type` |
| POST | `/webhook-deliveries/{deliveryId}/retry` |  | Platform admin | 409 bila antre / dimatikan |
| GET | `/event-types` |  | User / service | `emitted` = sudah ditulis platform |
| GET | `/events` | ✓ | Service `events:read` | Cursor |
| GET | `/admin/summary` |  | Platform admin |  |

## Perilaku list

- `search` memakai `ILIKE`; karakter `%` dan `_` dari pengguna di-escape.
- Filter utama: `status` dan `search` (solution, member, branch, permission), `value_type`, `metering`, `status`, dan `source` (benefit, default 50 per halaman), `is_active` (plan, add-on), `billing_cycle` (add-on), `kind` (role). Daftar lengkap ada di OpenAPI.
- Plan diurutkan menurut `sort_order`, add-on dari harga termurah, secara default.
- Respons list diperkaya `member_count` (company), `role_count` (member), serta `permission_count` dan `member_count` (role).
- Query yang gagal di-parse (misalnya `limit=abc` atau `since` bukan RFC 3339) menghasilkan 400.
- Respons JWKS memuat `Cache-Control: public, max-age=300`; `POST /oauth/token` memuat `Cache-Control: no-store`, dan `WWW-Authenticate` bila HTTP Basic gagal.
