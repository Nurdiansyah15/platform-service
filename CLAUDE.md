# CLAUDE.md — platform-service

Panduan ini dibaca otomatis oleh Claude Code setiap sesi. Isinya arsitektur, konvensi, dan aturan pengembangan. Diadaptasi dari `k-forum-api`.

- Dokumentasi teknis: `docs/README.md` (indeks; domain di `docs/domain/`, API & database di `docs/reference/`, keputusan di `docs/decisions.md`). Rujukan `spec §x` di kode dipetakan di `docs/README.md`.
- Roadmap: `docs/roadmap.md` (semua fase; yang selesai tetap dicatat dan ditandai `[x]`)
- Panduan integrasi solution (console `/docs`, khusus platform admin / permission `docs.read`): `web/content/docs/*.md`; API reference dari `web/public/openapi.json` (disalin `make dev-swagger`). Mengubah perilaku endpoint yang dipakai solution (auth, company/member/branch, role, permission, authz) → perbarui halaman docs terkait di perubahan yang sama.

---

## 0. Teori Umum DDD (Ringkas)

- **Ubiquitous Language**: istilah domain di spec, diskusi, dan kode harus sama (company, solution, plan, add-on, benefit, entitlement, snapshot, dst).
- **Bounded Context**: batas model domain agar istilah dan aturan tidak bercampur.
- **Entity**: objek domain dengan identitas dan siklus hidup.
- **Value Object**: objek tanpa identitas, dibandingkan berdasarkan nilai.
- **Aggregate**: kumpulan objek domain dengan satu aggregate root sebagai pintu perubahan.
- **Repository**: abstraksi akses aggregate ke storage.
- **Domain Service**: operasi domain yang tidak pas di satu entity.
- **Usecase**: orkestrasi alur bisnis lintas domain object dan port.

Domain model berisi rule bisnis inti. Usecase mengatur alur. Infrastruktur hanya detail teknis.

---

## 1. Stack & Layout

- Go 1.25, Gin, `database/sql` + `pgx/v5/stdlib` (SQL ditulis manual, tanpa ORM), migrator internal `internal/migrator` (file SQL di-embed, riwayat per file di tabel `migrations`), go-playground/validator (tag `binding`), golang-jwt/v5 (RS256), testify, testcontainers-go.
- PostgreSQL 16 (minimal 15 untuk `UNIQUE NULLS NOT DISTINCT`).
- `web/`: Nuxt 4 SPA (`ssr: false`), Nuxt UI v4 + Pinia, bun; dev via service `web` di compose (`make dev-up`) atau `make dev-web-serve`.
  - Tema: warna & font **hanya** di `web/app/assets/css/theme.css` (palet `brand`/`accent`/`ink` + token semantic `bg-canvas`, `bg-tile`, `text-tile-foreground`, `bg-nav-active`, `text-hero`, `--ui-chart-*`); identitas brand (nama, logo, tagline, footer): default di `app.config.ts` → `brand`, bisa ditimpa env `NUXT_PUBLIC_BRAND_*`; komponen membacanya lewat `useBrand()`, bukan `useAppConfig().brand`. Komponen memakai warna semantic (`primary`, `secondary`, `neutral`, token di atas), bukan hex/palet Tailwind langsung.
  - Komponen disusun atomic di `components/{atoms,molecules,organisms,templates}` (`pathPrefix: false`, nama = nama file).
  - UI dua bahasa (`id` bawaan, `en`; `@nuxtjs/i18n`, URL tanpa awalan bahasa). Teks UI tidak ditulis langsung: komponen memakai `useI18n().t` / `$t`, util & store memakai `tr` / `trOr` (`utils/i18n.ts`); util menyimpan kode/key, bukan label. Key wajib ada di `web/i18n/locales/id.json` **dan** `en.json` dalam perubahan yang sama, lalu `make dev-web-i18n-check`. Interpolasi pakai parameter bernama (`t('x', { name })`), jangan menyambung string; karakter `@` literal ditulis `{'@'}`. Data (nama plan, permission, role, company) tidak diterjemahkan. Bahasa aktif lewat `useAppLocale()` (bukan `useLocale` milik Nuxt UI); format tanggal/angka lewat `utils/format.ts` (`intlLocale()`), bukan locale tetap. Rencana: `docs/plan/console-i18n.md`.
  - Status → label/warna hanya lewat `utils/status.ts` (`StatusBadge`). Konfirmasi aksi pakai `useConfirm()` (bukan `window.confirm`); aksi permanen pakai `typeToConfirm`. Form pakai `UForm` + `validate`, error field API lewat `useApiError().fieldErrors`.

```
cmd/{app,migrate,seeder,worker}/main.go
internal/
  bootstrap/                 # wiring repo → usecase → handler → router (dipakai cmd/app & testhelper)
  config/ logger/ migrations/ seeders/ testhelper/
  domain/<ctx>/{entity,valueobject,constant,event,repository,service}/
  domain/errors/             # domainerr
  app/
    apperror/ dto/ port/
    usecase/<ctx>/           # <ctx>_usecase.go (semua usecase domain), helpers.go
  infrastructure/
    persistence/             # postgres_<ctx>_repository.go, postgres_<ctx>_query.go, postgres_transactor.go
    crypto/ keystore/ outbox/
  interfaces/http/
    handler/api/             # <ctx>_handler.go + <ctx>_handler_test.go
    middleware/ respond/ httperror/ httpquery/
    router/                  # router.go + <ctx>_routes.go (RegisterXxxRoutes)
locales/{en,id}.json
web/app/                   # UI Nuxt 4 (SPA), Nuxt UI v4 Dashboard
  assets/css/theme.css     #   palet & token tema (satu-satunya tempat warna); app.config.ts → brand
  layouts/default.vue      #   shell dashboard: sidebar (BrandLogo, CompanySwitcher, nav bergrup berlabel; grup kelola
                           #   company hanya di /companies/** untuk member — platform admin melihatnya sebagai tab di
                           #   atas halaman (CompanyPage) seperti SolutionPage; menu dari useCompanyNav)
                           #   AppPage: navbar = tombol sidebar, breadcrumb (diawali Beranda), ColorModeButton,
                           #   AppsMenu, UserMenu (avatar, selalu kanan atas). Heading di konten (bukan navbar):
                           #   judul + slot `title-trailing` (badge) & deskripsi / slot `description` di kiri,
                           #   slot `actions` (tombol aksi halaman) di kanan. Jangan menulis heading sendiri di halaman.
  layouts/hub.vue          #   shell beranda member (app hub): header + hero + kartu aplikasi
  pages/index.vue          #   beranda member (layout hub): aplikasi yang dilanggan company aktif; admin (layout default): ringkasan platform
  components/atoms/        #   BrandLogo, IconTile, ColorModeButton, AppIcon, StatusBadge, CopyText
  components/molecules/    #   AppCard, StatCard, SectionCard, CompanySwitcher, UserMenu, AppsMenu, UserPicker, ...
  components/organisms/    #   modal form, editor, daftar (ConfirmModal, SecretModal, RolePermissionsEditor, AppLauncher, ...)
  components/templates/    #   AppPage, CompanyPage, SolutionPage
  composables/             #   useApi, useListQuery (pagination+search+filter ↔ URL), useConfirm, useApiError,
                           #   useCompanyContext, useSolutionContext
  pages/companies/[cid]/   #   kelola company (masuk lewat menu avatar "Kelola company"): ringkasan, members, branches, roles, settings
  pages/admin/             #   khusus platform admin (middleware admin): companies, solutions, users
  pages/docs/              #   dokumentasi integrasi (platform admin / docs.read; layout docs, @nuxt/content) + api-reference (Scalar)
web/content/docs/          # markdown panduan integrasi solution (urut via prefix 01., 02., ...)
```

---

## 2. Alur Standar Pembuatan Endpoint

```
HTTP Handler -> Usecase -> Domain (Repository Interface / Entity / Domain Service) -> Persistence
```

Langkah membuat endpoint baru:

1. Migrasi (`make dev-migrate-create NAME=...`) bila ada tabel/kolom baru.
2. Domain: entity/VO + error code di `domain/<ctx>/constant` + interface repository.
3. Persistence: implementasi repository (dan query model bila perlu).
4. Usecase: tambahkan method baru di `<Ctx>UseCase` pada `usecase/<ctx>/<ctx>_usecase.go` (tambah dependency di `<Ctx>Deps` bila perlu).
5. DTO request/response di `app/dto/<ctx>_dto.go`.
6. Handler + swag annotation (`@Router` pakai path penuh, mis. `/api/v1/companies [post]`), lalu:
   - tambah field handler di `router.Handlers`,
   - buat `router/<ctx>_routes.go` berisi `RegisterXxxRoutes(r Routes, h *api.XxxHandler)` dan panggil dari `registerDomainRoutes`,
   - wiring repo → usecase → handler di `internal/bootstrap/bootstrap.go` (`bootstrap.New` → `App`). Tugas startup (mis. `EnsureActiveKey`) juga dijalankan di sana.
7. Handler test (§9). Endpoint tanpa test = belum selesai.
8. Perbarui `docs/reference/api.md` (dan dokumen domain / `docs/reference/database.md` bila terkait), lalu tandai `[x]` di `docs/roadmap.md` (jangan dihapus).

---

## 3. Tanggung Jawab Tiap Layer

### Handler
- Terima request, parsing & validasi dasar (`ShouldBindJSON` / `ShouldBindQuery` / `ShouldBindUri`).
- Ambil principal dari context, panggil **satu** usecase.
- Respons via `respond.OK` / `respond.Created` / `respond.SuccessWithMeta`; error via `httperror.Handle(c, err)`.
- Tidak berisi logika bisnis dan tidak akses DB.

### Usecase
- Orkestrator proses bisnis; jalankan rule lewat method domain atau domain service, bukan if/else panjang.
- **Usecase dikelompokkan per domain**, bukan satu file per usecase. Satu domain = satu struct `<Ctx>UseCase` dengan satu method per operasi:

  ```go
  // internal/app/usecase/organization/company_usecase.go
  type OrganizationDeps struct {
      Tx           port.Transactor
      Companies    orgrepo.CompanyRepository
      Members      orgrepo.CompanyMemberRepository
      Branches     orgrepo.BranchRepository
      CompanyQuery port.CompanyQueryReadModel
      BranchQuery  port.OrganizationQueryReadModel
      Outbox       port.EventOutbox
  }

  type CompanyUseCase struct{ deps OrganizationDeps }

  func NewCompanyUseCase(deps OrganizationDeps) *CompanyUseCase { return &CompanyUseCase{deps: deps} }

  // Required — auth: user | scope: -
  func (uc *CompanyUseCase) Create(ctx context.Context, actor *principal.Principal, req dto.CreateCompanyRequest) (*dto.CompanyResponse, error)
  // Required — auth: user (member / platform admin) | scope: -
  func (uc *CompanyUseCase) List(ctx context.Context, actor *principal.Principal, q dto.ListCompanyQuery) ([]dto.CompanyResponse, dto.Meta, error)
  ```
- Bila satu file domain terlalu besar (> ~500 baris) atau domain punya beberapa aggregate, boleh dipecah per sub-domain dalam paket yang sama, mis. `company_usecase.go` + `company_member_usecase.go` (`CompanyUseCase`, `CompanyMemberUseCase`). Jangan kembali ke satu file per operasi.
- Helper bersama paket (`mapXxxDomainError`, mapper domain → DTO) di `helpers.go`.
- Tidak berisi SQL atau detail driver DB.
- **Wajib** memetakan domain object ke DTO sebelum return. Handler tidak boleh menerima domain object.
- Beri komentar kebutuhan akses di atas tiap method usecase, contoh: `// Required — auth: user (platform admin) | scope: -`.
- Perubahan data yang memicu event: tulis ke outbox **di dalam transaksi yang sama** (`Transactor.WithTx`).

### Domain
- Entity, value object, domain service, error code, interface repository.
- Tidak boleh import `infrastructure` atau `interfaces`.

### Domain Service
- Untuk rule yang melibatkan beberapa entity/aggregate atau butuh data repository.
- Boleh bergantung pada interface repository domain, tidak pada implementasinya.
- Contoh di proyek ini: `SnapshotBuilder`, `EntitlementCalculator`, `ScopeValidator`, `PermissionEvaluator`, `LicenseVerifier`.

### Persistence
- Implementasi interface repository; mapping row ↔ domain object.
- Semua query lewat `execFromContext(ctx, r.db)` agar ikut transaksi di context.

---

## 4. Dependency Rule (Wajib)

```
interfaces -> app/usecase -> domain
infrastructure -> domain
```

Dilarang:
- Domain import infrastructure.
- Usecase import implementasi repository langsung.
- Handler akses DB tanpa usecase.

---

## 5. Repository & Query Model

- Interface repository: `internal/domain/<ctx>/repository`. Port aplikasi (query model, Transactor, EventOutbox, KeyStore, dst): `internal/app/port`.
- Implementasi: `internal/infrastructure/persistence`.
  - CRUD aggregate (Save/Update/FindByID/Delete/list sederhana) → `postgres_<ctx>_repository.go`.
  - Listing dengan pagination/filter/sort/join kompleks → `postgres_<ctx>_query.go`.
- Query model hanya dipakai bila benar-benar butuh pagination atau listing kompleks. Get by ID / unique field tetap lewat repository.

---

## 6. Error Mapping

Tiga tingkat:

1. **Domain** — `domainerr.New(code)` / `domainerr.Wrap(code, err)`. Code berformat `DOMAIN_<CTX>_<THING>`, didefinisikan di `domain/<ctx>/constant`, sekaligus key terjemahan di `locales/*.json`.
2. **Usecase** — `mapXxxDomainError(err)` → `apperror.BadRequest/Unauthorized/Forbidden/NotFound/Conflict/Unprocessable/Internal`.
3. **HTTP** — `httperror.Handle(c, err)` memetakan AppError ke status. Error validator → 422.

Persistence **wajib**:
- `sql.ErrNoRows` → `domainerr.New(constant.CodeXxxNotFound)`
- `pgconn.PgError` code `23505` → `domainerr.New(constant.CodeXxxDuplicateKey)`
- `23503` (FK, mis. composite FK lintas solution) → code domain yang sesuai (mis. `CodeXxxSolutionMismatch`), bukan error mentah
- Gagal INSERT/UPDATE/DELETE → `domainerr.Wrap(constant.CodeXxxPersistenceFailed, err)`
- Gagal SELECT → `domainerr.Wrap(constant.CodeXxxQueryFailed, err)`

Pakai helper di `persistence/pg_errors.go` (`isUniqueViolation`, `isForeignKeyViolation`, `isCheckViolation`, `constraintName`):

```go
if isUniqueViolation(err) {
    return domainerr.New(constant.CodeXxxDuplicateKey)
}
return domainerr.Wrap(constant.CodeXxxPersistenceFailed, err)
```

Persistence tidak pernah mengembalikan AppError.

Envelope respons:
- Sukses: `{status: "success", status_code, message, data, meta}`
  - Pengecualian: dokumen standar yang dibaca library pihak ketiga dikirim tanpa envelope — JWKS, openid-configuration, dan `POST /oauth/token` & `POST /oauth/introspect` (respons & error RFC 6749/7662 via `dto.OAuthError`).
- Error: `{status: "error", status_code, error_code, errors}` — `errors` berisi pesan terjemahan dari message key (string) atau map field → pesan untuk validasi.

Message key lintas domain (auth, dsb.) ada di `apperror` (`MsgTokenMissing`, `MsgInsufficientScope`, ...). Setiap key baru wajib ditambahkan ke **kedua** `locales/en.json` dan `locales/id.json`.

---

## 7. Pagination

```go
// app/dto/pagination_dto.go
type PaginationParams struct {
    Page     *int
    Limit    *int
    SortBy   *string
    SortType *string
}

type Meta struct {
    CurrentPage int64 `json:"current_page"`
    PerPage     int64 `json:"per_page"`
    Total       int64 `json:"total"`
    TotalPages  int64 `json:"total_pages"`
}
```

- DTO query list: field pagination pointer dengan tag `form:"page"`, `form:"limit"`, `form:"sort_by"`, `form:"sort_type"`.
- Usecase list **wajib** mengembalikan tiga nilai: `([]dto.XxxItem, dto.Meta, error)`. Jangan bungkus data + meta dalam satu struct.
- Persistence pakai `resolvePaginationParams(...)` untuk normalisasi limit/offset/sort (whitelist kolom sort).
- Handler list pakai `respond.SuccessWithMeta`.

---

## 8. Aturan Khusus Platform

### 8.1 Konsistensi solution (composite FK)
Tabel `plans`, `addons`, `benefits`, `subscriptions`, `permissions`, `roles` punya `UNIQUE (id, solution_id)`. Tabel relasi menyimpan `solution_id` dan FK ke `(xxx_id, solution_id)`. Jangan hilangkan kolom/constraint ini demi "menyederhanakan" — DB yang menolak relasi lintas solution. Usecase tetap memvalidasi lebih awal agar pesan error jelas.

### 8.2 Soft delete
- `branches`, `plans`, `addons`, `roles`: set `deleted_at`; semua query default `WHERE deleted_at IS NULL`.
- `companies` (entitas tertinggi): tidak di-soft delete; status `active`/`suspended`/`closed`.
- `company_members`: `status = 'inactive'` + hapus role assignment user di company itu. `suspended` menghentikan akses tetapi mempertahankan role.
- `subscription_addons`: `status = 'canceled'` + hapus snapshot benefit add-on.

### 8.3 Snapshot benefit
Entitlement **selalu** dihitung dari `subscription_benefit_snapshots`, bukan dari `plan_benefits` / `addon_benefits` langsung. Perubahan plan/add-on master tidak memengaruhi subscription berjalan.

Perhitungan memakai `entitlement/service.Calculate` + `Resolver` — jangan menghitung ulang di usecase lain. Nilai benefit angka `-1` = unlimited; aritmetika angka pakai `big.Rat` (tanpa float).

### 8.4 Outbox
Setiap perubahan yang ada di katalog event (`docs/domain/events-webhooks.md`) menulis baris `events` di transaksi yang sama dengan perubahan data, lewat `port.EventOutbox.Append`. Implementasinya menolak (`ErrOutboxRequiresTx`) bila dipanggil di luar `Transactor.WithTx`. Jangan kirim webhook langsung dari usecase.
- Pengiriman dilakukan `cmd/worker` (`webhook.Dispatcher`, dirangkai `bootstrap.NewDispatcher`). Aturan routing event → solution ada di satu tempat (`eventRoutedToSolution` di `postgres_webhook_repository.go`) dan dipakai fan-out maupun `GET /events` — ubah keduanya bersamaan.
- Retensi (worker): delivery hanya dihapus bersama event-nya; syarat fan-out dan retensi memakai `eventAwaitingFanOut` yang sama.
- Event user (tanpa company & solution) wajib memuat `user_id` di payload agar bisa di-route.
- Test dispatcher: `testSrv.NewDispatcher()` + `httptest.Server`; endpoint webhook di test lain pakai URL yang langsung menolak koneksi (`http://127.0.0.1:1/...`), jangan domain publik.

### 8.4b Audit
- Event outbox otomatis diaudit (`usecase/audit.Outbox`); event baru wajib dipetakan di `entryOf` atau `skipped`. Perubahan keamanan tanpa event wajib `port.AuditLog.Record` di transaksi yang sama; kegagalan/penolakan pakai `RecordDetached` di luar transaksi.
- Metadata tidak boleh memuat password, token, secret, nilai identifier, maupun input login. Pelaku & asal request dari context (`app/audit`); jangan diteruskan manual. Detail: `docs/domain/audit.md`.

### 8.5 Autentikasi & otorisasi
- Token user: `typ=user`, `aud = solutions.code`, `cid` boleh kosong. Token service: `typ=service`, `aud=platform`, `sol`, `scope`.
- Endpoint per-company (path `/companies/{companyId}/...`) wajib lewat domain service `organization/service.AccessPolicy.EnsureCanAccess` di usecase: platform admin bebas; token service hanya untuk company yang boleh memakai solution client-nya (gate langganan); user lain wajib `cid` = companyId, member `active`, dan company `active`. Route-nya memakai `RequireUserOrService(scope)` (users:*, org:*, entitlements:read). Endpoint identitas & pemilihan company (`/auth/*`, `GET/POST /companies`) boleh tanpa `cid`.
- Resource anak company yang diakses lewat ID-nya sendiri (mis. `/branches/{branchId}`): muat resource, cek `AccessPolicy` terhadap company pemiliknya, dan laporkan **404** bila akses ditolak (jangan bocorkan keberadaan data company lain). `cid` kosong tetap 403.
- **Permission platform** (administrasi company): `company.manage`, `member.manage`, `branch.manage`, `role.manage`, `role.assign`, `audit.read`, `subscription.manage` (`authz/constant.Perm*`) adalah katalog solution console (`CONSOLE_SOLUTION_CODE`), dipasang `seeders.ConsoleSolutionSeeder` beserta role sistem `company_admin`. `docs.read` (akses console `/docs`) juga di katalog itu tetapi `AdminOnly`: tidak masuk `company_admin`, tidak dihitung "seluruh permission platform", dan `EnsureCanGrant` tetap mewajibkan pemberi memegangnya. Operasi tulis company/member/branch/role custom/assignment dengan token user wajib lewat `authz/service.CompanyAdminPolicy.EnsurePermission` (setelah `AccessPolicy`); baca tetap terbuka untuk member aktif. Platform admin & token service dibebaskan. Role milik solution console hanya boleh dikelola/di-assign pemegang seluruh permission platform (`EnsurePlatformRoleControl`, anti eskalasi). Pembuat company (non-admin) otomatis diberi `company_admin` di transaksi yang sama. RBAC solution tetap lewat `authz/check` (`authz/service.Evaluate`, hierarki scope company ⊇ branch).
- **Scope RBAC:** scope **tidak** disimpan di `roles` / `permissions`. `role_permissions.scope_type` (`company` default | `branch` | scope type custom `solution_scope_types`) menentukan level tiap permission di role; `user_role_assignments.scope_values` (JSONB `{scope_type: nilai}`) menyimpan nilai untuk setiap scope_type non-company yang dipakai role — wajib lengkap, kunci lain ditolak. Grant = scope_type + nilai assignment (`postgres_authz_repository.go` `Grants`). `role.assign` level company dibutuhkan bila role memberi permission ber-scope company/custom; cukup level cabang bila seluruhnya ber-scope branch (`assignScope`). Pemberian `company_admin` wajib lewat `usecase/authz.CompanyAdminGranter` (ikut memberi role `grant_to_company_admin`). Katalog (permission, permission group, scope type) punya `source` `sync|manual`: sync hanya mengelola entri sync, bentrok code manual → 409, entri sync read-only di platform, hapus = `deprecated`. Permission group boleh bertingkat (`parent_id`, maks 3 level, divalidasi `permission/service.ValidateGroupTree`); satu permission hanya satu grup (grup modul pemilik datanya).
- **Anti eskalasi:** setiap jalur token user yang memberi role atau menambah permission role wajib lewat `CompanyAdminPolicy.EnsureCanGrant` (pemberi memegang permission itu pada scope-nya; pemegang seluruh permission platform, platform admin, dan token service dikecualikan). Level pemasangan permission dibatasi `permissions.allowed_scopes` lewat `ResolvePermissions`.
- Operasi company yang dapat mengambil alih akun (link reset/aktivasi, identifier) wajib lewat `RecoveryUseCase.linkTargetAllowed`: pelaku memegang seluruh hak target.
- Kolom `TEXT[]` dibaca dengan `to_jsonb(kolom)` + `jsonStrings`; jangan menyimpan `pgtype.Map` bersama di repository (data race).
- Pendaftaran mandiri (`Register`/`CompleteRegistration` di usecase recovery) tidak boleh membuat akun sebelum email terbukti, dan respons `Register` tidak boleh bergantung pada keberadaan akun.
- Service client hanya boleh akses data `solution_id`-nya dan company yang lolos gate langganan solution tersebut. Data per-solution (subscription, entitlement, usage) wajib difilter ke `principal.SolutionID` untuk token service.
- Perubahan subscription wajib lewat `SubscriptionUseCase.withSubscription` (kunci baris). Tingkat akses (`full`/`read_only`/`none`) hanya dihitung `subscription/service.AccessRules`; jangan menyimpulkannya dari status.
- Hak company selalu lewat `entitlement/service.Source.Entitlement` (memperhitungkan override), pemakaian lewat `usage/service.CurrentUsage` (sumber laporan atau platform). `entitlement.changed` dilengkapi `usecase/entitlement.Outbox`: simpan data sebelum `Append`. Jalur baru yang memberi role wajib memanggil `SeatReserver.Reserve` sebelum kunci role (kecuali `CompanyAdminGranter`).
- Langganan baru dari jalur mana pun wajib `SubscriptionUseCase.lockForCreate` lalu `create` (urutan kunci role company_admin → company → subscription → plan). Aksi company hanya lewat `CompanySubscriptionUseCase` (plan publik `self_service`, tanpa force); jangan membuka endpoint subscription platform admin untuk company.
- Akhir periode, trial, dan status company diproses `usecase/subscription.Lifecycle` (worker `RunDue`/`RemindTrials`; `CompanyStatusChanged` di transaksi ubah status). Perubahan keadaan hanya lewat method `entity.Subscription`; event dipilih `changeEvents`. Urutan kunci company → subscription → plan (`FOR SHARE`). Waktu diberikan sebagai parameter; test memundurkan periode lewat SQL (`endPeriod`) lalu `runDue`, tanpa sleep.
- Katalog plan/add-on/benefit: setiap perubahan mengunci `Solutions.LockCatalog` lebih dulu lalu baris plan/add-on (`withPlan`/`withAddon`), dan diaudit di transaksi yang sama. Pemakai plan/add-on (subscription) memuatnya dengan `FindByIDForShare` di dalam transaksi. Harga & masa hanya di `plan_cycles` (jangan dihapus, `months` tetap). Benefit `source=sync` hanya diubah sync.
- Subscription: maksimal satu yang live per company per solution.
- **Gate langganan:** syarat company berlangganan hanya lewat `subscription/service.Gate` (`solutions.access_mode = subscription`, menolak akses `none` saja, console tidak pernah kena). Jangan memeriksa status subscription untuk akses di tempat lain. Jalur baru yang memberi hak/role atau membuka sesi company wajib lewat `Gate.Ensure` (403 `SUBSCRIPTION_REQUIRED`); jalur token service lewat `AccessPolicy`. Pembersihan (mencabut role, mengeluarkan member, hapus custom role) dan baca company/langganan/entitlement memakai `Accessor.WithoutGate`. `access_mode` hanya diubah `SetAccessMode`. Di test: `setGate`.
- Endpoint idempotent (mis. usage): insert record ber-unique key di dalam transaksi; unique violation → baca record asli di luar transaksi, payload sama = replay (200), beda = 409. Penghitung memakai upsert atomik (`used = used + EXCLUDED.used`), bukan read-modify-write.
- Platform admin = `users.is_platform_admin` → `RequirePlatformAdmin`.
- Middleware (`interfaces/http/middleware/auth.go`): `Authenticate(port.TokenAuthenticator)` menyimpan `*principal.Principal` di gin context (ambil dengan `middleware.PrincipalFrom(c)`), lalu guard `RequireUser`, `RequireService(scope)`, `RequireUserOrService(scope)`, `RequirePlatformAdmin`, `RequireActiveCompany`. Handler meneruskan principal ke usecase; usecase tidak membaca gin context.
- Route terproteksi didaftarkan di `Routes.Authenticated` (sudah memasang `Authenticate`); route publik di `Routes.V1`.
- Token JWT RS256 diterbitkan lewat `port.TokenIssuer` dan diverifikasi `jwttoken.Authenticator` (key dari `signing_keys` + `port.KeyStore`). Private key tidak pernah disimpan di DB maupun di-log.
- Token user selalu divalidasi ulang ke DB oleh `AuthUseCase.ResolveUserPrincipal` (dirangkai di `bootstrap`): sesi aktif, user & solution `active`, `cid` sama dengan sesi, member & company `cid` masih active. Saat member/company tidak lagi active, sesi dilepas dari company (`AuthSessionRepository.DetachCompany`) di transaksi yang sama. Jangan mempercayai `IsPlatformAdmin` dari sumber lain.
- Pencabutan sesi wajib lewat `usecase/session.Revoker` (mencakup turunan SSO dan menulis `user.sessions_revoked`); perubahan password selalu mencabut sesi. Pemeriksaan password wajib lewat `port.LoginGuard` (`Reserve` **sebelum** verifikasi, `Clear` setelah berhasil). Pembuatan sesi mengunci baris user / sesi induk (`FindByIDForShare`) agar tidak lolos dari pencabutan. Endpoint auth publik memakai `Routes.LoginLimit` / `TokenLimit`; rate limit mati di test kecuali `WithRateLimit`.
- Identifier login (email, telepon, username) wajib lewat `user/service.Identifiers` (`Build`, `Apply`, `Find`, `Key`); jangan mencari user lewat `FindByEmail` untuk input login. Ketiganya nullable di respons dan event. Perubahan identifier lewat `recovery.ApplyIdentifiers` (token dibatalkan, alamat lama diberi tahu).
- Akun yang sudah ada masuk company sebagai `invited` (hanya platform admin boleh langsung `active`). Hak company atas akun (reset, aktivasi, identifier) wajib diperiksa dengan `CompanyMember.ControlsAccount`, bukan sekadar "bukan inactive". Operasi yang menghentikan akses atau mencabut role member wajib melewati `CompanyAdminGranter.EnsureNotLast` (mengunci baris company). Perubahan status member lewat `CompanyMemberUseCase.saveStatus`.
- Password baru wajib lewat `usecase/password.Manager` (`Prepare` di luar transaksi, `Record` di dalam). Perubahan user wajib lewat `FindByIDForUpdate` (jangan muat–ubah–simpan tanpa kunci); urutan kunci selalu user → sesi. Token akun hanya lewat `usecase/recovery`; email hanya lewat `port.MailQueue` (jangan mengirim dari request, jangan me-log alamat/link). `MailJob.Locale` untuk user yang sudah ada selalu `u.MailLocale(<bahasa request / konfigurasi>)` (bahasa pilihan penerima menang).
- SSO console → solution: authorization code + PKCE (`AuthUseCase.Authorize` / `ExchangeCode`, `auth_authorization_codes`). Hanya sesi `CONSOLE_SOLUTION_CODE` yang boleh authorize; `redirect_uri` dicocokkan persis dengan `solutions.redirect_uris`; semua kegagalan tukar kode → satu error `INVALID_GRANT`. Sesi hasil tukar menyimpan `parent_session_id` dan ikut dicabut saat sesi console logout. Jangan meneruskan token console ke solution lewat URL.
- Token service juga divalidasi ulang ke DB oleh `SolutionClientUseCase.ResolveServicePrincipal`: client & solution `active`, `sol` cocok, scope di-intersect dengan scope client terkini. Guard `RequireService(scope)` karenanya selalu memakai scope terbaru.
- Pesan error login / token endpoint tidak boleh membedakan "akun/client tidak ada" dan "password/secret salah".
- Secret (client secret, refresh token) hanya disimpan sebagai hash; webhook secret dienkripsi. Secret mentah hanya ditampilkan sekali di respons create/rotate.

### 8.6 Deployment mode
- `DEPLOYMENT_MODE` dibaca dari config (`cloud` / `on_prem`).
- Endpoint yang dikelola license (`docs/domain/licensing.md`) dibungkus `routes.Deployment.LicenseManaged()` → 403 `LICENSE_MANAGED` di `on_prem`.
- Endpoint license/installation dibungkus `routes.Deployment.OnPremOnly()` → 404 di `cloud`.
- Saat `license_state` `read_only` / `invalid`, operasi tulis data bisnis ditolak.

---

## 9. Handler Test: Wajib Ada, Wajib Dicek

### Aturan utama
1. Menambah/mengubah handler → cek `<ctx>_handler_test.go` di direktori yang sama. Belum ada → buat. Sudah ada → tambah/perbarui test yang relevan.
2. Endpoint baru belum dianggap selesai sebelum handler test-nya hijau.
3. Saat review/debug handler → jalankan test sebelum dan sesudah perubahan.

### Gaya
- **Black-box integration test, tanpa mock usecase/repository.** Server dibangun lengkap (repo Postgres nyata via testcontainers); hanya adapter eksternal yang diganti fake di `testhelper/noop.go`.
- Package `api_test` di `internal/interfaces/http/handler/api/`.
- Satu fungsi per skenario: `Test<Domain>_<Endpoint>_<Scenario>`, contoh `TestCompany_CreateMember_Forbidden`. Pisahkan grup endpoint dengan banner komentar `// ── Members ──────`.
- `require` untuk setup/prasyarat, `assert` untuk pengecekan. Decode respons ke anonymous struct `struct{ Data struct{...} \`json:"data"\` }`.
- Data unik per test (`uniqueEmail`, `uniqueCode`, `uniqueSlug`) — DB dipakai bersama tanpa truncate.
- Efek samping (outbox event, snapshot, soft delete) dicek lewat SQL langsung: `testSrv.DB.QueryRowContext(...)`.
- Helper setup via API diberi prefix `must` dan memanggil `t.Helper()`.

```go
func TestCompany_Create_Unauthenticated(t *testing.T) {
	w := testSrv.POST("/api/v1/companies", map[string]any{"name": "Acme", "slug": uniqueSlug("acme")})
	assert.Equal(t, 401, w.Code)
}

func TestCompany_Create_Success(t *testing.T) {
	tok, _, _ := mustLoginNewUser(t)
	slug := uniqueSlug("acme")

	w := testSrv.POST("/api/v1/companies", map[string]any{"name": "Acme", "slug": slug},
		testhelper.BearerHeader(tok.AccessToken))
	require.Equal(t, 201, w.Code, "create company: %s", w.Body.String())

	var resp struct {
		Data struct {
			ID   string `json:"id"`
			Slug string `json:"slug"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	assert.Equal(t, slug, resp.Data.Slug)
}
```

### Skenario wajib per endpoint
- `Unauthenticated` → 401 untuk semua endpoint terproteksi
- `Forbidden` → 403 (bukan platform admin / bukan member / scope service kurang / company tidak subscribe / `LICENSE_MANAGED`)
- `InvalidPayload` → 400/422 untuk endpoint ber-body (missing required dari Gin = 422; boleh `assert.True(t, w.Code == 400 || w.Code == 422)`)
- `NotFound` → 404 untuk endpoint by ID
- `Duplicate` / `Conflict` → 409 bila ada unique constraint
- `Success` → 2xx + assert isi `data` (dan `meta` untuk list)

### Infrastruktur test
```
internal/testhelper/
  testdb.go       → MustStartTestDB (postgres:16-alpine + semua migrasi)
  testserver.go   → MustStartTestServer(opts...) [WithDeploymentMode, WithAuthenticator], TestConfig,
                    GET/POST/PUT/PATCH/DELETE/DELETEBody, POSTForm, BearerHeader, DecodeBody, DecodeError
                    memakai internal/bootstrap + router.Setup yang sama dengan cmd/app (jangan duplikasi route)
                    TestServer.MustDerive(opts...) → engine lain di DB yang sama (mis. mode on_prem)
                    TestServer.Issuer → menerbitkan JWT asli; TestServer.KeyStore (memory)
                    Authenticator test = FakeAuthenticator dulu, lalu verifier JWT
  fake_auth.go    → FakeAuthenticator: UserToken, PlatformAdminToken, ServiceToken, Issue(principal)
  seed.go         → UniqueCode, UniqueEmail, MustSeedSolution, MustSeedSigningKey, SetUserStatus, ... (insert langsung ke DB)
  TestPasswordHasher() → bcrypt cost minimum (dipakai TestServer & seeder di test)
  txhelper.go     → WithTestTx (selalu rollback)
  assert.go       → AssertDomainError
  (ditambah saat dibutuhkan fase domain)
  fixtures.go     → data statis (mis. license test yang ditandatangani test key)
  noop.go         → fake KeyStore, fake clock, fake webhook sender

internal/interfaces/http/handler/api/
  main_test.go      → TestMain, var testSrv, testOnPremSrv, testAdminTok (login admin sungguhan via seeder)
  mustCompanyOwner   → token ASLI ber-cid lewat alur login → company → subscribe → switch-company
  testutil_test.go  → adminHeader, userHeader (fake), mustCreateSolution, mustCreateUser, mustLogin,
                      mustLoginNewUser, mustCreateClient, mustServiceToken, mustCreateCompany,
                      mustCreateBranch, mustCompanyOwner, companyToken (fake, kasus khusus), principalUser,
                      mustCreateBenefit, mustCreatePlan, mustCreateAddon, mustSubscribe, mustSwitchCompany,
                      countEvents, ...
                      (helper lewat API, prefix must)
  Catatan: FakeAuthenticator.ServiceToken tidak melewati validasi client di DB — untuk skenario
  yang bergantung pada status/scope client, pakai mustServiceToken (token asli).
```

### Test lain
- Domain service dengan logika murni (`EntitlementCalculator`, `PermissionEvaluator`, state license) → unit test table-driven di `internal/domain/<ctx>/service/*_test.go`, fake ditulis di file test.
- Repository/transactor → `internal/infrastructure/persistence/*_test.go` (package `persistence_test`, `TestMain` dengan `MustStartTestDB`, global `testDB`). Helper unexported diuji di `*_internal_test.go` (package `persistence`).
- Middleware & httperror → unit test dengan `gin.New()` + `httptest` (lihat `middleware/auth_test.go`).

### Menjalankan test
```bash
go test ./internal/interfaces/http/handler/api/... -count=1 -timeout 300s
go test ./internal/interfaces/http/handler/api/ -run "TestCompany" -v -timeout 120s
go test ./... -count=1
# atau via Makefile
make dev-test-handler RUN=TestCompany
make dev-test        # semua (di container toolbox)
make dev-lint        # golangci-lint v2 via Docker
```
Docker harus jalan (testcontainers).

### Nuance
- Jangan menamai kolom output sama dengan kolom yang dipakai `ORDER BY` bila tipenya berubah (mis. `price::text`): PostgreSQL mengutamakan nama kolom output → urutan jadi teks. Qualify kolom sort dengan nama/alias tabel (`plans.price`).
- Test repository di dalam `WithTestTx` yang sengaja memicu error SQL (mis. unique violation) wajib dibungkus `SAVEPOINT` / `ROLLBACK TO SAVEPOINT` bila masih ada statement setelahnya — Postgres membatalkan seluruh transaksi setelah satu error.
- `http.NewRequest` di testserver membuat `RemoteAddr` kosong → `c.ClientIP()` = `""`. Untuk kolom `INET` gunakan `NULLIF($n, '')::inet`.

---

## 10. Penamaan File Migrasi (Wajib Timestamp)

```bash
make dev-migrate-create NAME=create_companies
# internal/migrations/20261014120000_create_companies.up.sql
# internal/migrations/20261014120000_create_companies.down.sql
```

- Jangan buat file migrasi manual dengan nomor urut; selalu pakai `make dev-migrate-create`.
- `NAME` pakai `snake_case` deskriptif.
- Setiap `up` wajib punya `down` yang benar-benar membalikkan perubahan.
- Seluruh kolom enum diberi `CHECK (kolom IN (...))`; tabel, enum & index dicatat di `docs/reference/database.md`.

Alasan: nomor urut dari dua branch berbeda bisa bertabrakan.

Cara kerja migrator (`internal/migrator`, dipakai `cmd/migrate` & `testhelper`):
- Setiap file yang diterapkan dicatat di tabel `migrations` (versi, nama, checksum file up). `up` menjalankan **semua file yang belum tercatat**, urut versi — termasuk migrasi dari branch lain yang timestamp-nya lebih tua dari migrasi terakhir yang sudah jalan.
- Satu file = satu transaksi (SQL + catatan riwayat), jadi tidak ada state "dirty"; jangan memakai statement yang tidak boleh di dalam transaksi (mis. `CREATE INDEX CONCURRENTLY`).
- `down [N]` membalik N migrasi terakhir menurut **urutan diterapkan**, bukan versi.
- `status` menampilkan `applied` / `pending` / `changed` (isi file up diubah setelah diterapkan — tidak dijalankan ulang; buat migrasi baru) / `missing` (tercatat di DB, file tidak ada — biasanya dari branch lain).
