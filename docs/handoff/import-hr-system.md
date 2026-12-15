# Handoff: Impor Tenant HR Lama ke Platform

Untuk tim HR System (`HR-SYSTEM-API`, integrasi platform di branch `platform-service-integration-1`, worktree `HR-SYSTEM-API-DEV-PLATFORM`). Disusun 2026-12-14 dari platform `main` `ad6fa3c` dan HR API `7b0b9df`.

Dokumen ini menjelaskan cara memindah **tenant HR yang sudah berjalan sebelum integrasi platform** (cabang, akun, role, langganan lokal) ke platform lewat kontrak impor. Integrasi untuk company baru (SSO, cermin, permission, entitlement) sudah selesai ([plan HR](../plan/hr-integration.md), `HR-SYSTEM-DOCS/integrations/platform/`). Di sana migrasi tenant lama masih tercatat sebagai keputusan K2 yang terbuka; dokumen ini adalah jawabannya dari sisi platform.

## 1. Ringkasan

- Platform sudah siap: endpoint impor, dry run, `complete`/`revert`, tab Impor di console, dan uji kontrak (F0–F9 [plan impor](../plan/solution-import.md)). Sisi HR **sudah diimplementasikan (2026-12-14, belum di-commit di HR)**: `cmd/platform-import` + target `make {dev,pdev,staging}-import-*`, runbook `HR-SYSTEM-API-DEV-PLATFORM/docs/integrations/platform-import.md`.
- Satu tenant HR = satu **bundle** JSON = satu request. Platform memvalidasi seluruh bundle lalu menulis dalam satu transaksi; gagal = tidak ada yang tertulis.
- **Password lama tetap berlaku.** Hash Argon2id HR (`$argon2id$v=19$m=65536,t=3,p=2$…`) diterima platform apa adanya sejak 2026-12-14. User login dengan password lamanya, dan password berikutnya disimpan bcrypt oleh platform.
- **HR wajib menautkan tenant lama ke company hasil impor sebelum login SSO pertama.** `ProvisionPlatformTenantUseCase.EnsureTenant` sekarang selalu membuat tenant baru untuk company platform yang belum dikenal; tanpa penautan, user hasil impor akan masuk ke tenant kosong.

Rujukan kontrak:

| Apa | Di mana |
|---|---|
| Aturan lengkap | [domain/solution-import.md](../domain/solution-import.md) |
| Panduan integrasi (console `/docs` → Impor company) | [web/content/docs/16.impor-company.md](../../web/content/docs/16.impor-company.md) |
| JSON Schema v1 | [reference/import-bundle.v1.schema.json](../reference/import-bundle.v1.schema.json), juga `GET /api/v1/import-schemas/1` |
| Contoh bundle sah/tidak sah | [internal/testhelper/fixtures/import/](../../internal/testhelper/fixtures/import/README.md) |
| Klien referensi (Go, bisa disalin ke HR) | [internal/testhelper/importclient/client.go](../../internal/testhelper/importclient/client.go) |

## 2. Prasyarat (platform admin, sekali)

| # | Langkah | Catatan |
|---|---|---|
| 1 | Tambah scope `org:import` ke client `hr-system` | Tidak termasuk scope bawaan. Cabut lagi setelah semua tenant pindah |
| 2 | Katalog sudah disync | `cmd/platform-sync` (jalan juga saat API start): permission, role sistem `tenant_admin`/`branch_admin`/`employee`, benefit |
| 3 | Plan HR di platform | Hanya bila solution `hr-system` ber-`access_mode = subscription` dan langganan ikut diimpor (D4) |
| 4 | Timeout baca ≥ 120 detik | Klien HTTP HR dan proxy di depan platform |

## 3. Pemetaan data HR → bundle

Ekspor dijalankan dari DB tempat tenant lama berada. Bila DB itu masih di skema branch `development` (tanpa kolom `platform_*`), migrasi `20261102000001_platform_identity_mapping` dan `20261202100717_platform_user_global` perlu dijalankan dulu di sana agar langkah penautan (bagian 5) punya kolomnya.

### `source` dan `company`

| Field bundle | Nilai dari HR |
|---|---|
| `source.system` | `hr-system` |
| `source.instance` | Nama tetap per deployment/DB, mis. `hr-prod`, `hr-staging`. HR tidak punya id instance; UUID tenant hanya unik per DB, jadi nama ini yang membedakan. **Jangan pernah diganti**. Simpan di config (`PLATFORM_IMPORT_INSTANCE`) |
| `source.exported_at` | Waktu bundle dibangun, RFC 3339 ber-offset. Tidak boleh mundur antar-run |
| `mode` | `create`. `merge` bila company sudah ada di platform (mis. dibuat untuk POS); lihat D5 |
| `company.ref` | `tenants.id` (UUID sebagai string) |
| `company.name` | `tenants.name` |
| `company.slug` | `tenants.slug` bila sesuai `^[a-z0-9]+(-[a-z0-9]+)*$`, selain itu kosongkan (slug yang sudah dipakai di platform → `SLUG_TAKEN`; kosong = diturunkan platform) |
| `company.timezone` | `tenants.timezone`, atau `Asia/Jakarta` bila NULL (`APP_TIMEZONE`) |

Tenant `terminated` tidak diekspor. Tenant `suspended`/`expired` boleh diekspor; status company platform diatur platform admin sesudahnya.

### `branches`

| Field | Nilai | Catatan |
|---|---|---|
| `ref` | `branches.id` | |
| `code` | `strtoupper(branches.id)`, mis. `3F2A9C1E-…` | HR tidak punya kolom code. Code adalah identitas cabang di platform dan **tidak boleh berubah**, jadi jangan diturunkan dari nama (nama boleh ganda dan bisa diganti). UUID huruf besar sah (`^[A-Z0-9][A-Z0-9._-]*$`, maks. 100). Bila ingin lebih pendek, simpan code turunan stabil di HR dulu |
| `name` | `branches.name` | |
| `status` | `is_active` → `active`, selain itu `inactive` | |
| `timezone` | `branches.timezone` atau `null` | |

### `roles` (role custom tenant)

Hanya role `tenant_id = tenant`, `is_system = false`, `deleted_at IS NULL`. Role sistem per tenant (`tenant_admin`, `branch_admin`, `employee`) **tidak** dikirim sebagai role custom; penugasannya memakai `system_code` (lihat di bawah).

| Field | Nilai | Catatan |
|---|---|---|
| `ref` | `roles.id` | |
| `code` | `role-` + id tanpa tanda hubung (huruf kecil), mis. `role-3f2a9c1e…` | HR hanya punya nama bebas. Code huruf kecil `^[a-z][a-z0-9_-]*$`, identitas tetap |
| `name` | `roles.name` | |
| `permissions[].code` | `role_permissions.permission_key` apa adanya (mis. `employees:read`) | Pola platform menerima `:`. Buang key yang tidak disync ke platform: `platform_*`, `users:*`, `roles:*`, `branch:write`, `entitlement:manage`, `billing:*` (`infrastructure/platform/catalog.go`), selain itu → `PERMISSION_UNKNOWN` |
| `permissions[].scope_type` | `tenant` → `company`, `branch` → `branch`, `self` → level tertinggi role itu (aturan yang sama dengan `catalog.go` untuk role sistem) | Semua permission HR ber-`allowed_scopes [company, branch]` |

Permission role sistem yang sudah diubah lewat `role_templates` di DB tidak ikut: platform memakai definisi kode yang disync. Bila tenant bergantung pada template yang diubah, buat role custom untuk perbedaannya.

### `users`

Sumbernya `tenant_members` tenant itu (bukan `employees`). Karyawan tanpa akun (`employees.user_id` NULL) tidak diekspor: tetap data HR. Akun staf platform HR (assignment `scope_type = 'platform'`, mis. `SEED_ADMIN_EMAIL`) tidak punya `tenant_members` dan tidak ikut.

| Field | Nilai | Catatan |
|---|---|---|
| `ref` | `users.id` | User global HR: satu orang di beberapa tenant memakai ref yang sama di setiap bundle. Itu benar, karena kunci ref platform juga per company |
| `name` | `users.display_name`, atau nama karyawan tenant itu, atau email | |
| `email` / `phone` / `username` | Kolom `users` apa adanya, `null` bila kosong | Minimal satu terisi. Username HR `^[a-zA-Z0-9_.]{3,30}$` lebih longgar dari platform `^[a-z][a-z0-9._-]{2,49}$` setelah huruf kecil: username yang diawali angka atau `_` → `IDENTIFIER_INVALID`. Kirim `null` untuk username itu bila email/telepon ada, atau perbaiki datanya |
| `password` | `{"algorithm": "argon2id", "hash": users.password_hash}`, atau `null` bila `password_hash` NULL | Format keluaran `argon2_hasher.go` HR diterima apa adanya. Batas platform: m ≤ 131.072 KiB, t ≤ 10, p ≤ 16 (parameter HR m=65536, t=3, p=2 lolos). Password lama di atas 72 byte tidak bisa dipakai login platform: user itu perlu reset |
| `member_status` | Dari `tenant_members.status` dan `users.status` (tabel di bawah) | |

| `tenant_members.status` | `users.status` | `member_status` |
|---|---|---|
| `active` | `active` | `active` |
| `active` | `pending` | `invited` (belum pernah aktivasi) |
| `active` | `locked`, `disabled` | `suspended` |
| `invited` | — | `invited` |
| `suspended` | — | `suspended` |
| `removed` | — | `inactive` (atau tidak dikirim) |

### `owners` dan `assignments`

| Bagian | Isi |
|---|---|
| `owners` | User `active` yang memegang `tenant_admin` di tenant itu. Platform memberi mereka `company_admin`, dan `tenant_admin` ikut otomatis (`grant_to_company_admin`). Jangan kirim penugasan `tenant_admin` terpisah untuk owner. Minimal satu owner `active`. Owner tanpa `password_hash` tetap boleh `active`; ia mengatur password lewat tautan aktivasi |
| `assignments` role sistem | `{"user_ref": u, "role": {"system_code": "branch_admin"}, "scope_values": {"branch": {"ref": "<scope_id>"}}}`; `employee` dengan `scope_values` sesuai level permission role itu di katalog |
| `assignments` role custom | `{"user_ref": u, "role": {"ref": "<roles.id>"}, "scope_values": …}` dari `role_assignments` |
| `scope_values` | `role_assignments.scope_type = 'branch'` → `{"branch": {"ref": "<scope_id>"}}`; `tenant` → `{}` |

Di platform, level scope ada di permission role. Nilai cabang **wajib** bila role punya permission ber-scope `branch`, dan **ditolak** bila tidak. Assignment HR level tenant untuk role yang punya permission cabang → `SCOPE_VALUES_INCOMPLETE`: pecah menjadi satu penugasan per cabang yang dimaksud, atau ubah scope permission role-nya. Laporkan kasus ini di dry run HR.

Penugasan hanya untuk user `active`/`suspended`.

### `subscription` dan `active_branches`

| Bagian | Isi |
|---|---|
| `subscription` | Wajib bila solution `hr-system` ber-`access_mode = subscription`. `plan_code` dari tabel pemetaan nama plan HR → code plan platform (D4); `cycle` dari `billing_cycle`; `status` `active` atau `trialing` (dengan `trial_ends_at`). `past_due`/`canceled` tidak dikirim; atur di console. Periode `period_start`/`period_end` (TIMESTAMPTZ) dikirim ber-offset |
| `active_branches` | HR berbatas cabang (`max_branches`, `enforcement: hard`): kirim ref cabang aktif, maksimal sesuai plan. Diabaikan dengan peringatan bila solution masih `open` |

## 4. Alur per tenant

```
1. Bekukan       tulis akun/role/cabang tenant itu di HR (bagian 5, I3)
2. Bangun        bundle dari DB HR (bagian 3)
3. Dry run       POST /api/v1/solutions/{sid}/imports/dry-run
                 → valid:false: tampilkan errors[].path + code, perbaiki data, ulangi
                 → valid:true : tampilkan plan + warnings untuk ditinjau operator
4. Apply         POST /api/v1/solutions/{sid}/imports?expect_plan_fingerprint=<dari dry run>
5. Tautkan       dari `refs`: tenants.platform_company_id, branches.platform_branch_id,
                 users.platform_user_id (bagian 5, I2) — SEBELUM ada yang login SSO
6. Aktivasi      hanya untuk akun tanpa password_hash: platform admin mengirim tautan aktivasi
                 ke owner; owner (company_admin) mengirimnya ke user lain dari console
7. Uji           owner login console → SSO ke HR → masuk ke tenant LAMA (data karyawan ada)
8. Complete      POST …/imports/{importId}/complete
   atau Revert   (platform admin, di console) bila batal sebelum complete
9. Buka beku     tenant kini dikelola platform (mode identitas platform)
```

Penanganan respons sama dengan [panduan impor](../../web/content/docs/16.impor-company.md#apply-dan-jalan-ulang). Singkatnya:

- Timeout, 5xx, atau `IMPORT_IN_PROGRESS`: kirim ulang **byte bundle yang sama**.
- `IMPORT_PLAN_CHANGED`: ulangi dari dry run.
- `IMPORT_STALE`: bangun ulang bundle.
- `IMPORT_INVALID`: perbaiki data per path.

Data HR berubah sebelum `complete`: kirim bundle baru dengan ref yang sama dan `exported_at` lebih baru.

## 5. Pekerjaan di HR

| # | Pekerjaan | Rincian |
|---|---|---|
| I1 | Command ekspor/impor (mis. `cmd/platform-import`) | Membangun bundle menurut bagian 3, dry run → konfirmasi operator → apply dengan fingerprint. Simpan bundle yang dikirim agar retry memakai byte yang sama. Klien referensi Go platform bisa disalin |
| I2 | Penautan tenant lama | Dari `refs`: isi `tenants.platform_company_id`, `branches.platform_branch_id`, `users.platform_user_id`. `EnsureTenant` lalu menemukan tenant itu dan tidak membuat tenant baru. Periksa juga `SyncBranches` (menonaktifkan cabang yang tidak ada di platform) dan `user_link.go` (penautan user lewat `platform_user_id` dulu) agar tidak mengubah data yang baru ditautkan. Cache `tenantFor` di memori perlu dibuang setelah penautan |
| I3 | Pembekuan per tenant | Selama langkah 1–8, tolak perubahan akun, role, cabang tenant itu di HR |
| I4 | Event impor | Event impor membawa `origin: "import"` dan `import_id`. Webhook HR sudah mengabaikan company yang belum dikenal; event yang datang setelah I2 boleh dilewati bila `origin = import` milik impor sendiri |
| I5 | Billing lokal | Setelah ditautkan, job billing HR melewati tenant itu (`postgres_subscription_repo.go`, `postgres_invoice_repo.go` sudah memfilter tenant tertaut). Pastikan langganan lokal tidak lagi ditagih |
| I6 | Uji | Satu tenant kecil di platform-dev: skenario bagian 7 |

**Status implementasi HR (2026-12-14):**

| # | Implementasi |
|---|---|
| I1 | `cmd/platform-import` (`list`, `export`, `dry-run`, `apply`, `link`, `status`, `complete`, `unlink`), paket `internal/platformimport` (`Load` snapshot DB → `Build` bundle → `Link`), klien `platformapi/import.go`. File kerja `var/platform-import/<slug>/{bundle,plan,result}.json`; apply mengirim ulang byte yang sama untuk 5xx/`IMPORT_IN_PROGRESS` |
| I2 | `apply` langsung menautkan dari `refs` dalam satu transaksi; konflik (baris sudah tertaut ke id lain, id dipakai baris lain) → tidak ada yang ditulis. `unlink` untuk revert (tenant + cabang; tautan user dipertahankan) |
| I3 | **Bukan per tenant**: mode platform HR berlaku per deployment, jadi pembekuan juga per deployment — `PLATFORM_IMPORT_FREEZE=true` (409 `PLATFORM_IMPORT_FREEZE` untuk tulis akun/role/cabang/tenant/billing, juga di Contract auth). Alur menjadi cutover: apply semua tenant → bekukan → apply final → `PLATFORM_ENABLED=true` → complete |
| I4 | Tidak perlu perubahan: handler webhook HR membaca ulang keadaan platform |
| I5 | Tidak perlu perubahan: job billing sudah melewati tenant tertaut |
| I6 | Unit test `Build`/`planLinks`/freeze/klien; `Load`/`Link`/`unlink` dan CLI diuji manual di Postgres sementara; bundle lolos JSON Schema v1. Uji end-to-end ke platform-dev belum dijalankan |

## 6. Keputusan yang perlu diambil

| # | Pertanyaan | Pilihan | Saran |
|---|---|---|---|
| D1 | ~~Password Argon2id~~ | **Selesai di platform (2026-12-14):** hash Argon2id diterima di bundle dan diverifikasi saat login; tidak ada rehash otomatis, password baru disimpan bcrypt | Kirim hash apa adanya |
| D2 | Satu orang di beberapa tenant | Impor tenant pertama membuat akunnya. Di tenant berikutnya akun itu sudah ada, sehingga masuk sebagai `invited` dan harus menerima undangan. Platform admin bisa menjalankan dengan `existing_accounts: activate` agar langsung `active` | Jalankan impor oleh platform admin (`activate`) untuk tenant dengan user bersama |
| D3 | Tenant dengan template role sistem yang diubah | Buat role custom untuk selisihnya, atau terima definisi katalog | Daftar dulu tenant yang terdampak |
| D4 | Langganan lokal | Pemetaan nama plan HR (Free, Starter, Pro, Enterprise) → code plan platform, atau tidak diimpor (diatur di console) | Impor saat `hr-system` masih `open`, atur plan di console |
| D5 | Company yang sudah ada di platform (mis. dari POS) | `mode: merge` + `target_company_id`; cabang dicocokkan lewat `code`, jadi pakai code cabang platform yang sudah ada untuk cabang yang sama | Putuskan per tenant |

## 7. Uji yang disarankan (platform-dev)

1. Dry run tenant dengan data bermasalah (username diawali angka, assignment tenant untuk role ber-permission cabang, permission `users:*` di role custom): galat muncul dengan path yang benar, tidak ada yang tertulis.
2. Apply → I2 → owner login console **dengan password HR lamanya** → SSO ke HR → masuk ke **tenant lama** dengan data karyawan utuh, bukan tenant baru.
3. Putus koneksi setelah apply, kirim ulang bundle yang sama → `replay: true`.
4. User di dua tenant: impor tenant kedua → `invited` (atau `active` dengan `activate`); setelah menerima undangan, user bisa berpindah company dan HR menautkan ke user HR yang sama.
5. Revert oleh platform admin → company ditutup; tautan di HR dilepas manual, lalu impor ulang berhasil.
6. `complete` → bundle berbeda ditolak 409.

## 8. Batas

1.000 cabang, 500 role (5.000 permission per role), 5.000 user, 20.000 penugasan, body 10 MiB per tenant. Diproses sinkron; tidak ada jalur asinkron.
