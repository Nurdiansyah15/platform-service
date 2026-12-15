# Roadmap

Memuat seluruh pekerjaan. Yang selesai **tetap dicatat** dan ditandai `[x]` atau ✅; yang belum ditandai `[ ]`.

> Uraian di bawah fase selesai adalah catatan saat dikerjakan. Sebagian sudah diganti keputusan berikutnya: lihat [daftar perubahannya](history.md#sudah-diganti). Perilaku terkini ada di dokumen domain. Target `make` lama kini berawalan `dev-` (mis. `dev-migrate`, `dev-lint`).

## Ringkasan

| Bagian | Status |
|---|---|
| Fase 0–16 | ✅ Selesai |
| Fase 17 (licensing) | Belum |
| L1 — Identity & Session | ✅ Selesai |
| L2 — Company & Organization | 8 selesai, 1 belum |
| L3 — Catalog | 1 selesai, 3 belum |
| L4 — Subscription | 0 selesai, 3 belum |
| L5 — Entitlement & Usage (read) | 0 selesai, 3 belum |
| L6 — RBAC | 13 selesai, 3 belum |
| L7 — Service Auth & Keys | 1 selesai, 3 belum |
| L8 — Webhooks & Events | ✅ Selesai |
| L9 — License | 0 selesai, 2 belum |
| Endpoint pembantu UI console | ✅ Selesai |

## Aturan Umum

- **Fase 0** = fondasi; wajib selesai sebelum domain pertama masuk.
- **Fase 1–17** = per domain, urut dependensi. Hanya endpoint **MVP (spec §4)** + *enabler*.
- **Fase L1–L9** = endpoint non-MVP (spec §3), dikerjakan setelah Milestone MVP.
- *Enabler* = endpoint non-MVP yang ikut dikerjakan karena dibutuhkan agar alur MVP bisa dipakai.
- **Definisi selesai per fase:**
  - Migrasi up/down bersih (`make migrate-up` / `make migrate-down`).
  - Semua endpoint fase terdaftar di router, dengan method usecase di `<Ctx>UseCase` (satu file per domain) + DTO + swag annotation.
  - `<domain>_handler_test.go` ada dan memuat skenario wajib (lihat di bawah).
  - `go build ./...`, `go test ./... -count=1`, `make lint` hijau.
  - Seed helper baru ditambahkan ke `internal/testhelper/seed.go` bila domain dipakai fase berikutnya.
- **Skenario handler test wajib per endpoint:**
  - `Unauthenticated` → 401 (semua endpoint terproteksi)
  - `Forbidden` → 403 (bukan platform admin / bukan member company / scope service kurang / company tidak subscribe / `LICENSE_MANAGED`)
  - `InvalidPayload` → 400/422 (endpoint ber-body)
  - `NotFound` → 404 (endpoint by ID)
  - `Duplicate` / `Conflict` → 409 (bila ada unique constraint)
  - `Success` → 2xx + assert isi `data` (dan `meta` untuk list)

Keputusan desain di luar spec:

- Platform admin diidentifikasi lewat kolom `users.is_platform_admin BOOLEAN NOT NULL DEFAULT FALSE` + middleware `RequirePlatformAdmin`.
- Dokumentasi diperbarui ([panduan](README.md#memperbarui-dokumentasi)).

## Bug diketahui

- [x] (2026-12-01) Laporan usage untuk benefit `usage_reset = billing_period` menghasilkan 500 bila company tidak memiliki subscription usable. Penyebabnya `DOMAIN_SUBSCRIPTION_NOT_FOUND` tidak dipetakan di usecase usage; baru dapat terjadi sejak GATE-SUBSCRIPTION dinonaktifkan.
- [x] (2026-12-01) `cancel` dan `change-plan` bersamaan: keduanya 200, tetapi subscription aktif lagi ([plan S1](plan/subscription.md#s1--perbaikan-dasar)).
- [x] (2026-12-01) Subscription yang periodenya sudah lewat tetap `active` dan memberi hak penuh ([plan S3](plan/subscription.md#s3--siklus-hidup-subscription)).

---

## Fase 0 — Fondasi ✅

### 0.1 Scaffolding & tooling
- [x] `go.mod` (module `platform-service`, Go 1.25) + layout direktori (lihat `CLAUDE.md` §1)
- [x] `Makefile`: `dev-up`, `dev-down`, `run`, `build`, `migrate-up/down/fresh/version/force`, `migrate-create NAME=`, `seed`, `test`, `test-unit`, `test-handler`, `test-integration`, `lint`, `swagger`, `docker-build`
- [x] `Dockerfile` multi-stage (target `app`, `migrate`, `seeder`; target `worker` ditambah di Fase 16)
- [x] `docker-compose.dev.yml` (postgres:16-alpine, port host 5442)
- [x] `.env.example`, `.gitignore`, `.dockerignore`, `test.http`
- [x] `.golangci.yml` (golangci-lint v2, dijalankan via Docker)
- [x] CI `.github/workflows/ci.yml`: lint + build + vet + `go test ./...`

### 0.2 Core runtime
- [x] `internal/config`: env + godotenv, `DEPLOYMENT_MODE=cloud|on_prem` (divalidasi), `ISSUER_URL`, `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`, `CORS_ALLOW_ORIGINS`
- [x] `internal/logger`: slog (JSON di production) + request_id dari context
- [x] `infrastructure/database`: pool `database/sql` + `pgx/stdlib`
- [x] `cmd/migrate` (up/down/fresh/version/force) dengan migrasi di-embed (`internal/migrations`)
- [x] Migrasi awal: fungsi trigger `set_updated_at()` (UUID memakai `gen_random_uuid()` bawaan PG13+, tanpa `pgcrypto`)
- [x] `port.Transactor` + `persistence/postgres_transactor.go` (`TxFromContext`, `NewTxContext`, `execFromContext`) + test
- [x] `cmd/seeder` + `internal/seeders` (registry kosong; seeder platform admin di Fase 3)

### 0.3 Error & response
- [x] `internal/domain/errors` (`domainerr.New(code)`, `domainerr.Wrap(code, err)`)
- [x] `internal/app/apperror` (`BadRequest`, `Unauthorized`, `Forbidden`, `NotFound`, `Conflict`, `Unprocessable`, `ServiceUnavailable`, `Internal`, `LicenseManaged`) + message key auth
- [x] `interfaces/http/respond` (`OK`, `Created`, `Success`, `SuccessWithMeta`, `Error`)
- [x] `interfaces/http/httperror` (`Handle`, `Middleware` recover, `NoRoute`, validator → 422 dengan nama field json) + `locales/{en,id}.json`
- [x] `dto.PaginationParams`, `dto.Meta`, `dto.NewMeta`, `resolvePaginationParams`, `httpquery.List`
- [x] `persistence/pg_errors.go`: `isUniqueViolation`, `isForeignKeyViolation`, `isCheckViolation`, `constraintName`

### 0.4 HTTP shell
- [x] `router.Setup` + `Routes{V1, Authenticated, Deployment}`; domain mendaftar lewat `RegisterXxxRoutes` di `registerDomainRoutes`
- [x] Middleware: request-id, request-logger, locale, recover, CORS (`CORS_ALLOW_ORIGINS` ∪ origin URL aplikasi & redirect URI solution active, cache 30 dtk + invalidasi saat solution diubah)
- [x] `GET /healthz` (system usecase → ping DB; 503 bila DB tidak sehat)
- [x] Auth middleware: `Authenticate(port.TokenAuthenticator)` + `principal.Principal` (Kind `user`/`service`) + guard `RequireUser`, `RequireService(scope)`, `RequireUserOrService(scope)`, `RequirePlatformAdmin`, `RequireActiveCompany`
  - Fase 0–1 `bootstrap` memakai `rejectAllAuthenticator`; diganti verifier JWT di Fase 2
- [x] `DeploymentGuard`: `LicenseManaged()` (403 `LICENSE_MANAGED` di on_prem), `CloudOnly()` / `OnPremOnly()` (404)

### 0.5 Outbox dasar
- [x] Migrasi `events` + index `idx_events_occurred_at`, `idx_events_company_id`
- [x] `port.EventOutbox.Append(ctx, events...)` → `PostgresEventOutbox` (menolak dipanggil di luar transaksi: `ErrOutboxRequiresTx`)

### 0.6 Test infrastructure
- [x] `internal/bootstrap.NewEngine`: wiring repo → usecase → handler → router, dipakai `cmd/app` **dan** testhelper
- [x] `testhelper/testdb.go`: testcontainers postgres:16-alpine + semua migrasi (embed)
- [x] `testhelper/testserver.go`: `MustStartTestServer(opts...)` (`WithDeploymentMode`, `WithAuthenticator`), `GET/POST/PUT/PATCH/DELETE/DELETEBody`, `BearerHeader`, `DecodeBody`, `DecodeError`
- [x] `testhelper/txhelper.go`, `assert.go`
- [x] `handler/api/main_test.go`, `system_handler_test.go`
- [x] Test lain: config, system usecase, middleware auth & deployment guard, httperror, persistence (transactor, outbox, pagination, pg errors)
- Ditunda ke fase yang membutuhkan: `fixtures.go` (Fase 17)

**Verifikasi (2026-10-14):** `make dev-up && make migrate-up/down/up` bersih, `GET /healthz` 200, `go test ./... -count=1` hijau, `make lint` 0 issue, `make swagger` & `docker build --target app` berhasil.

---

## Fase Domain (MVP)

### Fase 1 — Solution Catalog ✅
- Tabel: `solutions`
- Endpoint:
  - [x] `GET /solutions` (MVP) — token valid apa pun; non-admin hanya melihat `active`; filter `status` (admin), `search`, pagination & sort
  - [x] `POST /solutions` (enabler) — platform admin; `LICENSE_MANAGED` di on_prem
  - [x] `GET /solutions/{solutionId}` (enabler) — solution `inactive` hanya terlihat oleh platform admin (lainnya 404)
- Test: `solution_handler_test.go` (21 skenario), `solution_test.go` (entity), `postgres_solution_repository_test.go`
- Seed: `testhelper.MustSeedSolution`, `testhelper.UniqueCode`
- Test infra tambahan:
  - `testhelper.FakeAuthenticator` (`UserToken`, `PlatformAdminToken`, `ServiceToken`) — dipakai default oleh `MustStartTestServer` sampai login nyata ada
  - `TestServer.MustDerive(opts...)` → `testOnPremSrv` (mode on_prem, DB sama) untuk skenario `LICENSE_MANAGED`

### Fase 2 — Signing Keys & JWKS ✅
- Tabel: `signing_keys` (unique `kid`, CHECK status, partial unique `uq_signing_keys_single_active`)
- Domain: entity `SigningKey` (kid `YYYYMMDD-xxxxxxxx`, transisi active → retiring → retired), `KeyStatus.IsPublished()`
- Port:
  - `KeyStore` bergaya KMS: `Generate` → (`private_key_ref`, public key PEM), `Signer(ref)` → `crypto.Signer`
  - `TokenIssuer`: `IssueUserToken`, `IssueServiceToken` (dipakai Fase 3 & 4)
- Infrastruktur:
  - `keystore.FileKeyStore` (`KEYSTORE_DIR`, file 0600, ref `file:<uuid>.pem`) dan `keystore.MemoryKeyStore` (test)
  - `jwttoken.KeyRing` (cache signer & public key per kid, TTL 1 menit), `Issuer` (RS256 manual via `crypto.Signer`), `Authenticator` (golang-jwt, `alg` dikunci RS256, cek `iss`/`exp`/`iat`/`typ`/`aud`)
- Startup: `SigningKeyUseCase.EnsureActiveKey` membuat key bila belum ada; aman untuk banyak instance
- Endpoint:
  - [x] `GET /.well-known/jwks.json` (MVP, publik) — format RFC 7517 tanpa envelope, `Cache-Control: public, max-age=300`
- `bootstrap.New` → `App{Engine, TokenIssuer}`; authenticator produksi = JWT (menggantikan `rejectAllAuthenticator`). Test memakai rantai `FakeAuthenticator` → JWT
- Test: `jwks_handler_test.go`, `jwttoken_test.go` (round trip, rotasi, token ditolak: payload diubah / HS256 / issuer lain / kedaluwarsa / kid tak dikenal / claim kurang), `key_store_test.go`, `signing_key_test.go`, `postgres_signing_key_repository_test.go`
- Belum: pengecekan sesi & status user pada token user (Fase 3), status solution client pada token service (Fase 4), endpoint rotasi (L7)

### Fase 3 — Users & Auth Session ✅
- Tabel: `users` (+ `is_platform_admin`, CHECK email lowercase), `auth_sessions` (unique `refresh_token_hash`, index sesi aktif; FK `company_id` menyusul Fase 5)
- Domain:
  - `User` (VO `Email` ter-normalisasi, `UserStatus`, `ValidatePassword` 8–72 karakter)
  - `AuthSession` (`EnsureUsable`, `Rotate` dengan masa berlaku sliding, `Revoke` idempotent)
- Usecase:
  - `AuthUseCase`: `Login`, `Refresh`, `Logout`, `Me`, `ResolveUserPrincipal`
  - `UserUseCase`: `Create`, `EnsurePlatformAdmin`
- Keamanan:
  - Email/password salah & email tidak terdaftar → 401 dengan pesan sama + waktu setara (dummy bcrypt)
  - Status user dicek setelah password benar (tidak membocorkan status akun)
  - Refresh token opaque 256 bit, disimpan sebagai SHA-256; rotasi compare-and-swap (`SaveRotation`)
  - Setiap request token user divalidasi ke DB: sesi aktif, user `active`, solution `active`, claim cocok dengan sesi; `IsPlatformAdmin` diisi dari DB
- Endpoint:
  - [x] `POST /auth/login` (MVP; wajib `solution`)
  - [x] `POST /auth/refresh` (MVP)
  - [x] `POST /auth/logout` (MVP)
  - [x] `GET /auth/me` (MVP)
  - [x] `POST /users` (enabler, admin)
- Seeder: `platform-admin` (`PLATFORM_ADMIN_EMAIL`, `PLATFORM_ADMIN_PASSWORD`, `PLATFORM_ADMIN_NAME`), idempotent, tidak menimpa password user lama
- Test: `auth_handler_test.go`, `user_handler_test.go`, entity user & session, repository (termasuk konflik rotasi & kolom INET), seeder. `testAdminTok` kini hasil login sungguhan via seeder
- Catatan:
  - Platform admin login lewat solution aktif mana pun (spec tidak punya solution "console")
  - `ResolveUserPrincipal` = 3 query per request; digabung jadi 1 query bila perlu optimasi
  - Belum ada deteksi pemakaian ulang refresh token lama (reuse detection → revoke sesi) — kandidat L1

### Fase 4 — Solution Clients & Service Auth ✅
- Tabel: `solution_clients` (unique `client_id`, `scopes TEXT[]`, CHECK status, index `solution_id`)
- Domain: `SolutionClient` (`SecretMatches` constant-time, `RotateSecret`, `Revoke`, `GrantableScopes`), VO `Scopes` (whitelist 11 scope spec §2.8)
- Kredensial: `client_id` = `cli_` + 24 hex; secret 256 bit base64url, disimpan SHA-256, tampil sekali
- Endpoint:
  - [x] `POST /solutions/{solutionId}/clients` (MVP, platform admin)
  - [x] `POST /solution-clients/{clientId}/rotate-secret` (MVP, platform admin; `{clientId}` = UUID `id`; client revoked → 409)
  - [x] `POST /oauth/token` (MVP) — RFC 6749 §4.4: form-urlencoded, kredensial via HTTP Basic **atau** body (tidak boleh keduanya), parameter `scope` opsional (subset), respons/error format OAuth2 tanpa envelope, `Cache-Control: no-store`, `WWW-Authenticate` saat Basic gagal
- Authenticator: token service divalidasi ke DB tiap request (`ResolveServicePrincipal`): client `active`, solution `active`, claim `sol` cocok, scope di-intersect dengan scope client terkini (revoke/pengurangan scope langsung berlaku)
- Test: `solution_client_handler_test.go`, `oauth_handler_test.go`, entity, usecase (`ResolveServicePrincipal` dengan repo fake), repository (`TEXT[]` round trip)
- Test infra: `TestServer.POSTForm`, helper `mustCreateClient`, `mustServiceToken`

### Fase 5 — Company & Membership ✅
- Tabel: `companies` (unique slug, CHECK status), `company_members` (PK `(company_id, user_id)`, CHECK status, index `user_id`), FK `auth_sessions.company_id` → `companies(id)`
- Domain:
  - `Company` (VO `Slug`), `CompanyMember` (`NewCompanyMember`, `Rejoin` untuk member inactive)
  - Domain service `AccessPolicy.EnsureCanAccess`: platform admin bebas; user lain wajib `cid` = companyId **dan** member `active` (spec §2.7). `cid` kosong → 403 `AUTH_COMPANY_NOT_SELECTED`
  - Event `company_member.added` (payload company_id, user_id, status, joined_at)
- Keputusan:
  - Semua user login boleh membuat company; pembuat non-admin otomatis member active. Platform admin tidak otomatis jadi member
  - `POST /companies` & `GET /companies` boleh tanpa `cid` (onboarding / pemilihan company); endpoint per-company wajib `cid`
  - Tambah member via `user_id` **atau** `email` (user harus sudah ada), status `active` (default) / `invited`; member inactive diaktifkan ulang; sudah active/invited → 409
  - Akses token service (`users:read` / `users:write`) ditambahkan di Fase 10
- Endpoint:
  - [x] `POST /companies` (MVP)
  - [x] `GET /companies` (MVP) — admin: semua; user: company tempat ia member active
  - [x] `GET /companies/{companyId}` (MVP)
  - [x] `GET /companies/{companyId}/members` (MVP) — join data user, filter status/search, pagination
  - [x] `POST /companies/{companyId}/members` (MVP)
- Test: `company_handler_test.go`, `company_member_handler_test.go`, entity, `access_policy_test.go`, repository
- Test infra: `companyToken(userID, companyID)` (FakeAuthenticator, sementara), `mustCreateCompany`, `mustCompanyOwner`, `countEvents`
- Lainnya: pencarian `ILIKE` di query model kini meng-escape `%` / `_` (`likePattern`)

### Fase 6 — Company & Branch ✅
- Tabel: `companies`, `branches` (soft delete `deleted_at`, partial unique `(company_id, code)` / `(company_id, code)` `WHERE deleted_at IS NULL`, index FK, CHECK status)
- Domain `organization`: `Company`, `Branch`, VO `OrgCode` (huruf/angka/`.`/`_`/`-`, dinormalisasi UPPERCASE), `OrgStatus`; event `company.created`, `branch.created` (payload memuat `company_id` & `updated_at`)
- Akses:
  - `/companies/{companyId}/companies` → `AccessPolicy` company
  - `/companies/{companyId}/branches` → `AccessPolicy` terhadap company tersebut; company lain → **403**. `cid` kosong tetap 403
  - Akses token service (`org:read` / `org:write`) ditambahkan di Fase 10
- Endpoint:
  - [x] `GET /companies/{companyId}/companies` (MVP) — tanpa yang terhapus, filter status/search, pagination
  - [x] `POST /companies/{companyId}/companies` (MVP)
  - [x] `GET /companies/{companyId}/branches` (MVP)
  - [x] `POST /companies/{companyId}/branches` (MVP)
- Test: `company_handler_test.go`, `branch_handler_test.go`, entity, repository (duplikat, soft delete, reuse code)
- Test infra: `mustCreateCompany`, `principalUser`

### Fase 7 — Benefits (enabler) ✅
- Tabel: `benefits` (unique `(solution_id, code)`, `UNIQUE (id, solution_id)` target composite FK, CHECK 4 enum, index `solution_id`)
- Domain `benefit`: entity `Benefit`, VO `BenefitCode` (snake_case), `ValueType`, `AggregationStrategy`, `Metering`, `UsageReset`
- Aturan kombinasi (keputusan Fase 7, spec hanya mendaftar enum):
  - `boolean`: `any_true` / `override`; `integer` & `decimal`: `sum` / `max` / `min` / `override`; `string` & `json`: `override`
  - `metering` `counter` / `gauge` hanya untuk `integer` / `decimal`
  - `usage_reset` selain `never` hanya untuk `counter` (gauge tidak di-reset)
- `Benefit.ValidateValue(json)` — validasi nilai plan/addon benefit per `value_type` (integer harus bulat, json harus object/array); dipakai Fase 8–9
- Akses: create = platform admin + `LICENSE_MANAGED` di on_prem; baca = token valid apa pun, solution `inactive` disembunyikan (404) dari non-admin
- Endpoint:
  - [x] `POST /solutions/{solutionId}/benefits` (enabler)
  - [x] `GET /solutions/{solutionId}/benefits` (enabler) — filter `value_type`, `metering`, `search`; default 50/halaman
  - [x] `GET /benefits/{benefitId}` (enabler)
- Test: `benefit_handler_test.go`, `benefit_test.go` (matriks kombinasi & ValidateValue), repository
- Test infra: `mustCreateBenefit`
- Unlimited untuk benefit angka = `-1` (diputuskan Fase 12)

### Fase 8 — Plans & Plan Benefits ✅
- Tabel: `plans` (soft delete, partial unique `(solution_id, code)`, `UNIQUE (id, solution_id)`, CHECK billing_cycle & `price >= 0`), `plan_benefits` (PK `(plan_id, benefit_id)`, composite FK ke `plans(id, solution_id)` & `benefits(id, solution_id)`, index `benefit_id`)
- Domain:
  - `pricing` (dipakai plan, add-on, subscription): VO `Price` (NUMERIC(18,2) sebagai string, tanpa float), `Currency` (ISO 4217, default IDR), `BillingCycle`
  - `plan`: entity `Plan`, `PlanBenefit`, VO `PlanCode`
  - `benefit/service.AssignmentValidator` (dipakai juga add-on): benefit unik, ada, satu solution, nilai cocok `value_type`
- Harga: request menerima angka atau string angka (maks 2 desimal, tanpa notasi eksponen); respons selalu string (`"150000.00"`)
- Akses: tulis = platform admin + `LICENSE_MANAGED`; baca = token valid, non-admin hanya plan `is_active` dari solution aktif (selain itu 404)
- Endpoint:
  - [x] `POST /solutions/{solutionId}/plans` (MVP)
  - [x] `GET /solutions/{solutionId}/plans` (MVP) — default urut harga termurah, filter `is_active` (admin) / `billing_cycle` / `search`
  - [x] `GET /plans/{planId}/benefits` (MVP)
  - [x] `PUT /plans/{planId}/benefits` (MVP) — replace-all dalam satu transaksi, idempotent, array kosong = hapus semua
- Tidak ada event outbox (perubahan plan tidak memengaruhi subscription berjalan)
- Test: `plan_handler_test.go`, pricing VO, plan entity, `assignment_validator_test.go`, repository (NUMERIC round trip, composite FK menolak benefit lintas solution)
- Bug yang ditemukan test: `ORDER BY price` merujuk kolom output `price::text` → urut teks; diperbaiki dengan kolom ter-qualify (`plans.price`)

### Fase 9 — Add-ons & Add-on Benefits ✅
- Tabel: `addons` (pola sama `plans`: soft delete, partial unique code, `UNIQUE (id, solution_id)`, NUMERIC price), `addon_benefits` (composite FK ke `addons` & `benefits`, index `benefit_id`)
- Domain `addon`: entity `Addon`, `AddonBenefit`, VO `AddonCode`; memakai ulang `pricing` VO dan `AssignmentValidator`
- `pricing.ParsePriceJSON` — parsing harga JSON (angka / string) dipindah ke domain pricing, dipakai plan & add-on
- Akses identik dengan plan (tulis = admin + `LICENSE_MANAGED`; baca = token valid, non-admin hanya add-on aktif dari solution aktif)
- Endpoint:
  - [x] `POST /solutions/{solutionId}/addons` (MVP)
  - [x] `GET /solutions/{solutionId}/addons` (MVP)
  - [x] `GET /addons/{addonId}/benefits` (MVP)
  - [x] `PUT /addons/{addonId}/benefits` (MVP) — replace-all
- Test: `addon_handler_test.go`, entity, repository (composite FK), `ParsePriceJSON`
- Test infra: `mustCreateAddon`

### Fase 10 — Subscriptions, Snapshot & Company Switch ✅
- Tabel: `subscriptions` (composite FK ke `plans`, `UNIQUE (id, solution_id)`, CHECK status & billing_cycle), `subscription_addons` (composite FK ke `subscriptions` & `addons`, unique `(subscription_id, addon_id)`, CHECK quantity & status), `subscription_benefit_snapshots` (`UNIQUE NULLS NOT DISTINCT`), index spec §2.11
- Keputusan:
  - Subscription dibuat/diubah platform admin (+ `LICENSE_MANAGED`); belum ada integrasi pembayaran
  - Maksimal satu subscription **live** (`trialing`/`active`/`past_due`) per company per solution — partial unique `uq_subscriptions_live_company_solution` → 409
  - Subscription **usable** (dipakai pilih company, akses service) = `trialing`/`active`
  - Periode: `current_period_end` = mulai + 1 bulan / 1 tahun dengan tanggal dijepit ke akhir bulan (31 Jan → 28 Feb, 29 Feb + 1 th → 28 Feb)
  - Add-on yang dibatalkan lalu dipasang lagi → baris lama diaktifkan ulang (sesuai unique spec)
- Domain `subscription`: `Subscription` (`ChangePlan`, `Cancel`, `AttachAddon`), `SubscriptionAddon` (`Reactivate`), `BenefitSnapshot`; domain service `SnapshotBuilder` (sumber nilai via port `BenefitValueSource`); event `subscription.created`, `subscription.plan_changed`, `subscription.status_changed`, `subscription_addon.added`, `entitlement.changed` (semua membawa `company_id` & `solution_id`)
- Endpoint:
  - [x] `POST /companies/{companyId}/subscriptions` (MVP) — admin + `LICENSE_MANAGED`
  - [x] `GET /companies/{companyId}/subscriptions` (MVP) — user (AccessPolicy) / service `entitlements:read` (hanya solution miliknya)
  - [x] `POST /subscriptions/{subscriptionId}/change-plan` (MVP) — ganti snapshot plan
  - [x] `POST /subscriptions/{subscriptionId}/cancel` (MVP) — snapshot tetap sebagai histori
  - [x] `GET /subscriptions/{subscriptionId}/addons` (MVP) — subscription company lain → 404
  - [x] `POST /subscriptions/{subscriptionId}/addons` (MVP)
  - [x] `GET /auth/companies` (MVP) — company: member active + company active + subscription usable untuk solution sesi; tandai `is_active`
  - [x] `POST /auth/switch-company` (MVP) — update `auth_sessions.company_id` + rotasi refresh token (compare-and-swap) + token baru
- Auth:
  - Login otomatis mengisi `cid` bila hanya ada satu company yang bisa dipilih
  - Refresh ditolak bila membership / company aktif sesi tidak lagi `active` (spec §2.7)
  - Access token lama (cid berbeda dari sesi) ditolak platform setelah switch
- Akses token service (menutup tunda Fase 5 & 6): `AccessPolicy` menerima token service hanya untuk company yang subscribe (usable) solution client
  - company & member: `users:read` / `users:write`; company & branch: `org:read` / `org:write`
  - `POST /companies` & `GET /companies` tetap khusus token user
- Test: `subscription_handler_test.go`, `auth_company_handler_test.go`, `service_access_handler_test.go`, entity (periode & transisi), access policy (service), repository (live unique, NULLS NOT DISTINCT, HasUsable)
- Test infra: `mustCompanyOwner` kini memakai alur nyata (login → company → subscribe → switch-company); helper `mustSubscribe`, `mustSwitchCompany`, `mustSolutionID`, `newSubFixture`, `snapshotValues`, `eventTypesFor`. `companyToken` (fake) hanya untuk cid company tempat user bukan member
- Belum: event `entitlement.changed` belum memuat nilai entitlement (dihitung Fase 12); `past_due`/`expired` belum ada job otomatis (perlu scheduler billing)

### Fase 11 — Usage & Metering ✅
- Tabel: `usage_records` (composite FK benefit, unique `(solution_id, idempotency_key)`, CHECK mode, index spec), `company_usage` (PK `(company_id, benefit_id, period_start)`, composite FK benefit; **tambahan** `last_occurred_at` agar laporan gauge basi tidak menimpa)
- Domain `usage`: VO `Quantity` (NUMERIC(18,4), angka/string), `Mode`, `IdempotencyKey`; entity `UsageRecord` (counter ← delta > 0, gauge ← absolute ≥ 0, none ditolak), `CompanyUsage`; `ResolvePeriod` (never = periode tetap 1970-01-01 tanpa akhir; monthly = bulan kalender UTC; billing_period = periode subscription usable)
- Akses: khusus token service `usage:write`; `solutionId` path harus milik client (403); company wajib subscribe usable (403)
- Idempotensi: key sama + payload sama → 200 `replayed: true` (tidak diterapkan ulang); payload beda → 409. Insert record + update usage dalam satu transaksi; counter = upsert atomik `used = used + delta`
- Endpoint:
  - [x] `POST /companies/{companyId}/solutions/{solutionId}/usage` (MVP) — delta / counter, 201 diterapkan / 200 replay
  - [x] `PUT /companies/{companyId}/solutions/{solutionId}/usage/{benefitCode}` (MVP) — absolute / gauge, laporan lebih lama dari `last_occurred_at` diabaikan
- Test: `usage_handler_test.go` (termasuk 20 laporan paralel → total tepat), entity & quantity, `ResolvePeriod`, repository (gauge basi, duplikat key)
- `limit` / `remaining` & event `usage.limit_reached` ditambahkan di Fase 12; delta negatif untuk koreksi tidak didukung

### Fase 12 — Effective Entitlements ✅
- Keputusan user:
  - **Unlimited = `-1`** pada benefit angka; respons `unlimited: true`, `limit: null`. Nilai benefit angka lain wajib ≥ 0 (validasi diperketat)
  - **`override`**: add-on aktif yang paling akhir dipasang menang; tanpa add-on → plan
- Domain `entitlement`:
  - `Calculate` (domain service murni, aritmetika `big.Rat`): `sum` = plan + Σ(add-on × quantity); `max` / `min` (quantity tidak dikalikan; `-1` menang di max, diabaikan di min kecuali semua unlimited); `any_true` = OR; `override` = add-on terbaru
  - `Resolver`: subscription usable + snapshot efektif (snapshot plan + snapshot add-on yang masih `active`) via port `SnapshotReader`
  - `Remaining` = max(limit − used, 0) + `limit_reached`
  - Event `usage.limit_reached`
- Endpoint:
  - [x] `GET /companies/{companyId}/solutions/{solutionId}/entitlements` (MVP) — seluruh benefit solution; tanpa subscription → `subscription: null`, semua `granted: false`
  - [x] `GET /companies/{companyId}/solutions/{solutionId}/entitlements/{benefitCode}` (MVP)
  - Akses: user (AccessPolicy) atau service `entitlements:read` khusus solution miliknya
- Benefit di-meter memuat `limit`, `used`, `remaining`, `limit_reached`, `period_start/end` (periode dihitung seperti Fase 11)
- Usage (lanjutan Fase 11): respons laporan memuat `limit` / `remaining` / `limit_reached`; `usage.limit_reached` ditulis di transaksi laporan **hanya saat melewati limit** (sebelumnya < limit, sekarang ≥ limit)
- Test: `entitlement_handler_test.go` (tanpa subscription, plan + add-on × qty, add-on dibatalkan, unlimited, subscription dibatalkan, akses member & service, limit_reached sekali), `calculator_test.go` (matriks 17 kasus + `Remaining`), validasi nilai negatif benefit
- Belum: entitlement mode on_prem dari license (Fase 17); endpoint `POST .../entitlements/check` (L5)

### Fase 13 — Permissions & Catalog Sync ✅
- Tabel: `permissions` (unique `(solution_id, code)`, `UNIQUE (id, solution_id)`, CHECK status)
- Domain `permission`: VO `PermissionCode` (segmen huruf kecil dipisah `.` / `:`), `CatalogVersion`; entity `Permission` (`Apply`, `Deprecate`); domain service murni `PlanCatalogSync` (created / updated / reactivated / deprecated / unchanged)
- Endpoint:
  - [x] `PUT /solutions/{solutionId}/permissions/sync` (MVP) — token service `catalog:sync` milik solution tersebut **atau** platform admin; idempotent per `version` (versi sama → `changed: false`); permission yang hilang → `deprecated` (tidak dihapus); baris solution dikunci `FOR UPDATE` selama sync
  - [x] `GET /solutions/{solutionId}/permissions` (enabler) — token valid apa pun, filter status/search, solution inactive disembunyikan dari non-admin
- Tidak ada event outbox (katalog event spec tidak memuat event permission)
- Test: `catalog_sync_handler_test.go` (siklus create → no-op → update/deprecate → reactivate, 5 sync paralel versi sama = diterapkan sekali), `catalog_sync_test.go` (planner), validasi code
- Belum: `roles/sync` (system role, L6), `catalog-version` (L6), CRUD permission manual (L6)

### Fase 14 — Roles (Global & Company Custom) ✅
- Tabel: `roles` (CHECK `NOT is_system OR company_id IS NULL`, partial unique code global & per company, `UNIQUE (id, solution_id)`, soft delete, index spec), `role_permissions` (composite FK ke `roles` & `permissions`, index `permission_id`)
- Domain `role`: entity `Role` (`IsGlobal`, `IsOwnedBy`, `EnsureEditable`), VO `RoleCode`; domain service `ResolvePermissions` (code dikenal & tidak dobel; permission `deprecated` tidak boleh ditambahkan baru, tapi yang sudah terpasang boleh tetap); event `role.created`, `role.permissions_changed` (payload memuat `permissions` — `[{code, scope_type}]`)
- Permission dipasang memakai **`permission_codes`** (bukan UUID), replace-all dalam satu transaksi
- Endpoint:
  - [x] `GET /solutions/{solutionId}/roles` (MVP) — hanya role global; token valid apa pun
  - [x] `POST /solutions/{solutionId}/roles` (MVP) — platform admin
  - [x] `GET /roles/{roleId}/permissions` (MVP) — role global: token valid; custom role: hanya company pemilik (selain itu 404)
  - [x] `PUT /roles/{roleId}/permissions` (MVP) — platform admin; role sistem → 403; custom role → 404 (pakai path company)
  - [x] `GET /companies/{companyId}/solutions/{solutionId}/roles` (MVP) — role global + custom milik company
  - [x] `POST /companies/{companyId}/solutions/{solutionId}/roles` (MVP) — company wajib subscribe (usable) → selain itu 403
  - [x] `PUT /companies/{companyId}/roles/{roleId}/permissions` (MVP) — hanya custom role milik company (global / company lain → 404)
  - Akses endpoint company: user (AccessPolicy) atau service `roles:write` milik solution tersebut
- Test: `role_handler_test.go` (global & company, deprecated tetap, role sistem immutable, isolasi antar company), `permission_assignment_test.go`, repository (partial unique, CHECK sistem, composite FK)
- Semua member aktif company boleh mengelola custom role (dikonfirmasi di Fase 15)
- Belum: GET/PATCH/DELETE role, `roles/sync` system role (L6)

### Fase 15 — Role Assignment & Authz Check ✅
- ~~Keputusan user: endpoint administratif company tetap terbuka untuk **semua member aktif**~~ — diganti (2026-10-30) dengan permission platform (lihat L2)
- Tabel: `user_role_assignments` (FK `(company_id, user_id)` → `company_members`, unique `(user_id, role_id, scope_type, scope_id)`, CHECK scope_type, index spec)
- Domain `authz`:
  - `ScopeValidator`: company = company itu sendiri (scope_id boleh kosong), company = milik company, branch = dari company milik company (company/branch wajib scope_id; yang dihapus tidak berlaku)
  - `Evaluate` (murni): assignment company → seluruh company; company → company itu & branch-nya; branch → hanya branch itu; cek level company hanya dipenuhi assignment company; mengembalikan `granted_by`
  - `GrantReader`: assignment → role solution (belum dihapus, global atau custom company) → permission (termasuk deprecated yang masih terpasang)
  - Event `role_assignment.created`
- Endpoint:
  - [x] `POST /companies/{companyId}/users/{userId}/role-assignments` (MVP) — user (AccessPolicy) / service `roles:write` milik solution role; validasi member active, subscription usable (403), custom role milik company (422), scope (422), duplikat (409)
  - [x] `POST /authz/check` (MVP)
  - [x] `POST /authz/check-batch` (MVP) — 1–100 cek
  - Check: service `authz:check` wajib `company_id` + `user_id` (solution = milik client); user mengecek dirinya sendiri pada `cid` (tanpa cid → 403, user lain → 403). `allowed: false` bila member tidak active, subscription tidak usable, role dihapus, atau permission tidak dikenal
- Test: `authz_handler_test.go` (validasi assignment, hierarki scope, member inactive, subscription dibatalkan, role dihapus, token user, batch), `permission_evaluator_test.go` (matriks), repository (duplikat, FK member)
- Bug yang ditemukan test: scope company tanpa `scope_id` → UUID kosong ke Postgres → 500; kini ditolak 422 sebelum query
- Belum: GET/PATCH/DELETE role-assignments & `effective-permissions` (L6)

### Fase 16 — Webhooks & Event Delivery ✅
- Tabel: `webhook_endpoints` (event_types `TEXT[]`, CHECK status, index spec), `webhook_deliveries` (unique `(event_id, webhook_endpoint_id)`, partial index pending/failed)
- Domain `webhook`: VO URL (https; http hanya di luar production via `WEBHOOK_*`/`AllowInsecureURL`), event types tervalidasi terhadap katalog spec §2.9, `Delivery.Evaluate` (2xx = success; selain itu failed + backoff 30 dtk × 2^(n-1) maks 6 jam; percobaan ke-8 → `dead`), `service.Sign/Verify` (`sha256=` + hex HMAC-SHA256 `timestamp.body`)
- Aturan routing (dipakai fan-out **dan** `GET /events`): event milik solution; event company (`solution_id` NULL) bila company berlangganan solution (`trialing`/`active`/`past_due`); event user (company & solution NULL, `payload.user_id`) bila user member aktif company pelanggan solution. Webhook hanya menerima event yang terjadi setelah endpoint dibuat
- Secret webhook `whsec_…` dienkripsi AES-256-GCM (`WEBHOOK_SECRET_KEY`, base64 32 byte; production wajib diisi, dev memakai kunci bawaan)
- `cmd/worker` (+ `make run-worker`, target `worker` di `Dockerfile`): loop `WEBHOOK_POLL_INTERVAL` → `Dispatcher.RunOnce` = fan-out events → deliveries, lalu klaim delivery jatuh tempo (`FOR UPDATE SKIP LOCKED` + lease `next_attempt_at`, aman multi-replika) dan kirim HTTP di luar transaksi; graceful shutdown menyelesaikan siklus berjalan
- Endpoint:
  - [x] `POST /solutions/{solutionId}/webhooks` (MVP; platform admin; secret tampil sekali)
  - [x] `GET /events` (MVP; service `events:read`, dibatasi solution pemanggil, filter `since`, `event_type`, `company_id`, pagination cursor `meta.next_cursor` urut `(occurred_at, id)`, `limit` 1–200)
- Test: `webhook_handler_test.go` (create, events routing/filter/cursor, dispatcher dengan `httptest.Server`: header & signature, kirim sekali, retry/backoff, pulih, dead, routing), repository (fan-out idempoten, lease klaim, endpoint disabled), `aes_cipher_test.go`, domain entity/signature
- Perbaikan lintas fase: query param yang gagal di-parse (`limit=abc`, `since` bukan RFC3339) kini 400, bukan 500
- Belum: GET/PATCH/DELETE webhook, rotate-secret, test, riwayat & retry manual delivery, `/event-types` (L8); pembersihan event/delivery lama

### Fase 17 — Licensing (on_prem)

Rancangan lengkap: [licensing](domain/licensing.md).

- [ ] Tabel `installations`, `licenses`, `license_checkins`
- [ ] `LicenseVerifier`, state license, dan verifikasi berkala
- [ ] Deteksi jam mundur
- [ ] `ReadOnlyGuard`
- [ ] Entitlement dari license
- [ ] Pembatasan `POST /companies` sesuai license

Rincian:

- Tabel: `installations`, `licenses`, `license_checkins`
- Domain:
  - `LicenseVerifier` — public key vendor di-embed di binary (`//go:embed`)
  - state machine `valid` / `grace` / `read_only` / `invalid`
  - deteksi jam mundur (HMAC `last_seen_at`)
  - state di-cache di memori + re-verify berkala
- Aktifkan guard:
  - `LICENSE_MANAGED` (403) untuk endpoint katalog/subscription di spec §2.14
  - `ReadOnlyGuard` untuk operasi tulis saat `read_only` / `invalid`
  - endpoint license → 404 di mode `cloud`
- Endpoint:
  - [ ] `GET /installation` (MVP)
  - [ ] `GET /license` (MVP)
  - [ ] `POST /license` (MVP)
  - [ ] `GET /license/raw` (MVP)
  - [ ] `GET /license/usage-report` (MVP)
- Test: `license_handler_test.go` memakai server kedua `testOnPremSrv` (`MustStartTestServer(WithDeploymentMode("on_prem"))`, database terpisah di container yang sama) + license fixture yang ditandatangani test key
  - cloud → 404, signature invalid 422, fingerprint berbeda → `invalid`
  - `POST /solutions/{id}/plans` → 403 `LICENSE_MANAGED`
  - `grace` → normal + peringatan, `read_only` → tulis ditolak

### Milestone MVP
- [ ] 56 endpoint spec §4 + enabler terimplementasi (tabel spec §4 berisi 54 endpoint: 49 selesai, 5 endpoint license tersisa)
- [ ] `go test ./... -count=1` hijau, `make lint` bersih

---

## Fase Lanjutan (non-MVP, spec §3)

Pola sama: usecase + handler + handler test wajib.

### L1 — Identity & Session
- [x] `GET /auth/sessions`, `DELETE /auth/sessions/{sessionId}`, `POST /auth/logout-all`
- [x] `GET /users/me`, `PATCH /users/me` (ganti password wajib `current_password`)
- [x] `GET /users`, `GET /users/{userId}` (+ keanggotaan company), `PATCH /users/{userId}`, `PATCH /users/{userId}/status`
- [x] Deteksi pemakaian ulang refresh token
- [x] Pendaftaran mandiri, SSO mobile, company terakhir, introspeksi token (2026-12-01, [plan C3](plan/auth-authz.md#c3--kenyamanan--mobile))
- [x] Jejak audit (2026-12-01, [plan C1](plan/auth-authz.md#c1--audit-log))
- [x] Undangan member, aktivasi akun, status `suspended`, perlindungan admin terakhir (2026-11-30, [plan B4](plan/auth-authz.md#b4--membership--undangan))
- [x] Identifier login email, telepon, username; email opsional (2026-11-30, [plan B3](plan/auth-authz.md#b3--identifier-login))
- [x] Email, lupa/reset password, reset oleh company, verifikasi email, kebijakan & riwayat password (2026-11-30, [plan B2](plan/auth-authz.md#b2--email--reset-password))
- [x] Trusted proxy, rate limit, lockout, dan pencabutan sesi saat password berubah (2026-11-30, [plan B1](plan/auth-authz.md#b1--keamanan-login--sesi))
- [x] SSO console → solution (authorization code + PKCE): `POST /auth/authorize` (hanya sesi console), `POST /auth/token-exchange` (sesi baru ber-`parent_session_id`; logout console mencabut sesi turunan), `GET /auth/apps` (launcher / menu apps); solution: `launch_url`, `icon_url`, `redirect_uris`
- [x] Cabang aktif sesi: claim `bid` nullable, `GET /auth/branches`, `POST /auth/switch-branch`, SSO meneruskan cabang console (2026-12-02, [plan cabang aktif](plan/branch-session.md))

### L2 — Company & Organization
- [x] Permission platform (katalog solution console + role sistem `company_admin`, backfill di seeder): `company.manage`, `member.manage`, `branch.manage`, `role.manage`, `role.assign` ditegakkan untuk token user di endpoint tulis; anti eskalasi role console
- [x] Anti eskalasi pemberian role dan `allowed_scopes` permission (2026-12-01, [plan C2](plan/auth-authz.md#c2--pengetatan-role))
- [x] `POST /companies/{companyId}/users` — buat akun user (ber-password) sekaligus member
- [x] `PATCH /companies/{companyId}` (status khusus platform admin)
- [x] `PATCH /companies/{companyId}/members/{userId}`, `DELETE /companies/{companyId}/members/{userId}` (status `inactive` + hapus role assignment)
- [x] `PATCH/DELETE /branches/{branchId}` (soft delete + hapus assignment ber-scope branch)
- [ ] `DELETE /companies/{companyId}`
- [x] `GET /branches/{branchId}`; timezone company dan branch; filter `user_ids` di list member (2026-11-30)
- [x] Tulis event `company.created` saat company dibuat (2026-11-30)
- [x] Perbaikan authz fase A1 ([plan](plan/auth-authz.md#a1--perbaikan-authz)): company tidak aktif tanpa hak, sesi dilepas dari company, scope role terpakai ditolak 409

### L3 — Catalog
- [x] `PATCH /solutions/{solutionId}` (kode tidak bisa diubah; solution sesi sendiri tidak bisa dinonaktifkan)
- [x] `GET/PATCH/DELETE /plans/{planId}`, `PUT/DELETE /plans/{planId}/benefits/{benefitId}`, siklus dan atribut plan, `POST /plans/{planId}/apply` (2026-12-01, [plan S2](plan/subscription.md#s2--katalog))
- [x] `GET/PATCH/DELETE /addons/{addonId}`, `PUT/DELETE /addons/{addonId}/benefits/{benefitId}` (2026-12-01)
- [x] `PATCH /benefits/{benefitId}`, `PUT /solutions/{solutionId}/benefits/sync`, UI katalog di console (2026-12-01)
- [ ] `GET /benefits/{benefitId}/plans`, `GET /benefits/{benefitId}/addons`

### L4 — Subscription
- [x] `GET/PATCH /subscriptions/{subscriptionId}`, `POST /subscriptions/{subscriptionId}/reactivate`, trial, perpanjangan, ganti plan terjadwal, jeda (2026-12-01, [plan S3](plan/subscription.md#s3--siklus-hidup-subscription))
- [x] (2026-12-01) `PATCH/DELETE /subscriptions/{subscriptionId}/addons/{subscriptionAddonId}`
- [x] Proses otomatis `past_due` dan `expired` (2026-12-01)

- [x] Company berlangganan sendiri, pengajuan plan, daftar lintas company, UI console (2026-12-01, [plan S5](plan/subscription.md#s5--company-berlangganan))
- [x] Gate per solution, pratinjau, pendaftaran company lama (2026-12-01, [plan S6](plan/subscription.md#s6--gate-per-solution))

### L5 — Entitlement & Usage (read)
- [x] (2026-12-01, [plan S4](plan/subscription.md#s4--entitlement--usage)) `POST /companies/{companyId}/solutions/{solutionId}/entitlements/check`, override per company, batas pengguna
- [x] (2026-12-01) `GET /companies/{companyId}/solutions/{solutionId}/usage`, `GET /companies/{companyId}/solutions/{solutionId}/usage/{benefitCode}`
- [x] `access_mode` dan `revision` di event `entitlement.changed` (2026-12-01); nilai benefit tidak dikirim, solution membaca ulang
- [x] Batas kursi memakai `error_code` `SEAT_LIMIT_REACHED` (409), terpisah dari `ERR_CONFLICT` (2026-12-02, [plan entitlement HR](plan/hr-entitlement.md))
- [x] Cabang aktif per solution: `benefits.enforcement` (`hard` untuk `platform.branches`), `GET/PUT/DELETE /companies/{companyId}/solutions/{solutionId}/branches`, `BRANCH_LIMIT_REACHED`, aktivasi otomatis, sesi & assignment hanya cabang aktif, event `solution_branch.*`, kartu Cabang aktif di console (2026-12-03, [cabang aktif solution](domain/entitlement-usage.md#cabang-aktif-solution))

### L6 — RBAC
- [x] `GET/PATCH/DELETE /roles/{roleId}` (hapus = soft delete + hapus assignment)
- [x] `GET/PATCH/DELETE /companies/{companyId}/roles/{roleId}` (+ `GET .../members`: pemegang role)
- [ ] `GET /companies/{companyId}/roles/{roleId}/permissions` (sementara: `GET /roles/{roleId}/permissions`)
- [x] `POST /solutions/{solutionId}/permissions`, `GET/PATCH /permissions/{permissionId}` (2026-11-24) — permission `manual` (platform admin), kolom `source` sync|manual; sync tidak menyentuh permission manual dan ditolak 409 bila memuat code-nya; permission sync read-only (PATCH 409); hapus = `status: deprecated`. Test: `catalog_sync_handler_test.go`, `catalog_sync_test.go`
- [x] `PUT /solutions/{solutionId}/roles/sync` — role sistem milik solution, versi tersimpan, `grant_to_company_admin` (2026-11-30)
- [x] `GET /solutions/{solutionId}/catalog-version`, `GET /companies/{companyId}/roles/{roleId}/permissions`
- [x] `GET /companies/{companyId}/permission-holders`, `POST /companies/{companyId}/role-assignments/bulk`, `PUT /companies/{companyId}/users/{userId}/role-assignments` (2026-11-30, [plan A2](plan/auth-authz.md#a2--otorisasi-untuk-solution))
- [x] `GET /companies/{companyId}/users/{userId}/role-assignments`, `DELETE /role-assignments/{assignmentId}`
- [x] `PATCH /role-assignments/{assignmentId}`
- [x] `GET /companies/{companyId}/users/{userId}/effective-permissions` (`solution_id` wajib untuk token user)
- [x] Scope custom per solution & permission group (2026-11-24, direvisi): scope di `role_permissions.scope_type` (company | branch | scope type custom), nilai di `user_role_assignments.scope_values` (JSONB); permission tanpa scope; sync katalog menerima `scope_types` (parent `company`/`branch`) dan `groups`; check menerima `parent_id`
  - [x] `GET /solutions/{solutionId}/permission-groups`
  - [x] `POST /solutions/{solutionId}/permission-groups`, `GET/PATCH /permission-groups/{groupId}` — grup `manual` (platform admin), aturan sama dengan permission manual (kolom `source`, sync bentrok 409, grup sync read-only, hapus = deprecated)
  - [x] Hierarki permission group (2026-11-24): `permission_groups.parent_id` (maks 3 level, tanpa siklus); sync `groups[].parent`, CRUD manual `parent`; respons permission memuat `group.parents`; filter `group` mencakup subgrup. Satu permission tetap satu grup.
  - [x] `GET /solutions/{solutionId}/scope-types` (company & branch built-in + custom)
  - [x] `POST /solutions/{solutionId}/scope-types`, `GET/PATCH /scope-types/{scopeTypeId}` — scope type `manual` (platform admin), aturan sama dengan permission/grup manual
  - Test: `catalog_sync_handler_test.go` (grup/scope type, payload lama, validasi, CRUD manual), `authz_handler_test.go` (role campuran company+custom, nilai scope wajib/berlebih, hierarki custom, role diubah setelah assign, batas role.assign cabang), `permission_evaluator_test.go`, `catalog_sync_test.go`, `role/service` ResolvePermissions

### L7 — Service Auth & Keys
- [x] `GET /.well-known/openid-configuration` — issuer, JWKS URI, token endpoint
- [ ] `GET /admin/signing-keys`, `POST /admin/signing-keys/rotate` (key lama menjadi `retiring`)
- [x] `GET /solutions/{solutionId}/clients`, `GET/PATCH /solution-clients/{clientId}`, `POST /solution-clients/{clientId}/revoke`
- [ ] Key store production (KMS atau Vault)

### L8 — Webhooks & Events
- [x] `GET /solutions/{solutionId}/webhooks`, `GET/PATCH/DELETE /webhooks/{webhookId}`
- [x] `POST /webhooks/{webhookId}/rotate-secret`, `POST /webhooks/{webhookId}/test`
- [x] `GET /webhooks/{webhookId}/deliveries`, `POST /webhook-deliveries/{deliveryId}/retry`
- [x] `GET /event-types` (2026-12-01, [plan C4](plan/auth-authz.md#c4--kelengkapan-spec))
- [x] Pembersihan event, delivery, dan catatan pemakaian lama (2026-12-01, [plan S7](plan/subscription.md#s7--pemeliharaan))

### L10 — Impor company dari solution standalone ([plan](plan/solution-import.md), [domain](domain/solution-import.md))
- [x] Kontrak bundle v1, skema `GET /import-schemas/{version}`, fixture, decoder & validator (F0–F1, 2026-12-14)
- [x] `POST /solutions/{solutionId}/imports` mode `create` & `merge`, idempotensi dan jalan ulang, dry run + `plan_fingerprint` (F2–F6, 2026-12-14)
- [x] `GET /solutions/{solutionId}/imports`, `GET …/imports/{importId}/refs`, `POST …/complete`, `POST …/revert` (F7, 2026-12-14)
- [x] Tab Impor di console solution, peringatan scope `org:import`, panduan [Impor company](../web/content/docs/16.impor-company.md) (F8, 2026-12-14)
- [x] Uji kontrak end-to-end dengan klien referensi dan data besar (F9, 2026-12-14, [hasil](domain/solution-import.md#uji-kontrak))
- [x] Hash password Argon2id di bundle impor dan login (2026-12-14, [aturan](domain/solution-import.md#akun-dan-password))

### L9 — License
- [ ] `GET /license/history`, `POST /license/activate`, `POST /license/checkin`, `GET /license/checkins`
- [ ] Job check-in berkala di `cmd/worker`

---

## Item Terbuka

- ~~Policy akses endpoint company-scoped untuk user~~ — diputuskan di Fase 15: tetap "platform admin atau member aktif"; pembatasan administrasi company dilakukan solution/console lewat `authz/check`.
- ~~GATE-SUBSCRIPTION~~ — diganti [gate langganan](domain/catalog-subscription.md#gate-langganan) per solution (2026-12-01, [plan S6](plan/subscription.md#s6--gate-per-solution)).
- **Implementasi `KeyStore` produksi** (KMS / Vault) — dev & test memakai file lokal / fake.

### Console dua bahasa ([plan](plan/console-i18n.md))
- [x] I1 — Fondasi: `@nuxtjs/i18n`, pemilih bahasa, `Accept-Language` mengikuti bahasa aktif, util label & format, pemeriksa key (2026-12-15)
- [x] I2 — Kerangka dan halaman akun (2026-12-15)
- [x] I3 — Kelola company (2026-12-15)
- [x] I4 — Platform admin (2026-12-15)
- [x] I5 — Preferensi bahasa di akun (`users.locale`, email memakai bahasa penerima) (2026-12-15)
- [x] I6 — Verifikasi (2026-12-15)

### Endpoint pembantu UI console (bukan spec)
- [x] `GET /companies/{companyId}/member-candidates?search=` — cari user terdaftar untuk ditambahkan sebagai member (min. 3 karakter, maks. 10 hasil, field minimal)
- [x] `GET /companies/{companyId}/summary` — jumlah member/branch/custom role/assignment
- [x] `GET /admin/summary` — jumlah user/company/solution/client (platform admin)
- [x] `GET /companies/{companyId}/members/{userId}` — detail satu member
- [x] Pengayaan list: `member_count` (companies), `role_count` (members), `permission_count`/`member_count` + filter `kind` (roles)
