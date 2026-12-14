# Handoff: Impor Company ERP-POS ke Platform

Untuk tim ERP-POS (`GLOBAL-ERP-POS-API`, branch `sync-kmotionhub`). Disusun 2026-12-14 dari platform `main` `ad6fa3c` dan ERP-POS API `f832023`.

Dokumen ini menjelaskan cara memindah company POS yang **sudah berjalan sebelum KMotionHub** (cabang, user, role, password sendiri) ke platform lewat kontrak impor. Integrasi untuk company baru (SSO, cermin, permission, entitlement) sudah ada di [plan ERP-POS](../plan/erp-pos-integration.md) dan tidak diulang di sini.

## 1. Ringkasan

- Platform sudah siap: endpoint impor, dry run, `complete`/`revert`, tab Impor di console, dan uji kontrak (F0–F9 [plan impor](../plan/solution-import.md)). Sisi POS belum ada; `platform:import` sekarang hanya laporan dan tidak memanggil platform.
- Satu company POS = satu **bundle** JSON = satu request. Platform memvalidasi seluruh bundle lalu menulis dalam satu transaksi; gagal = tidak ada yang tertulis.
- **Password lama tetap berlaku.** Hash Laravel `$2y$10$…` dikirim apa adanya (PL1 di plan ERP-POS tertutup oleh kontrak ini; tidak butuh branch `to-pos-sync-changes`).
- Kode tulis-terus lama (`PlatformUserService`, `PlatformRoleService`, M1/M2) **tidak dipakai** dan tidak perlu diperbaiki untuk impor.
- Yang dikerjakan POS: `platform:import --apply` (membangun bundle, dry run, apply, simpan pemetaan id), pembekuan tulis per company, dan langkah pindah setelahnya.

Rujukan kontrak:

| Apa | Di mana |
|---|---|
| Aturan lengkap | [domain/solution-import.md](../domain/solution-import.md) |
| Panduan integrasi (console `/docs` → Impor company) | [web/content/docs/16.impor-company.md](../../web/content/docs/16.impor-company.md) |
| JSON Schema v1 | [reference/import-bundle.v1.schema.json](../reference/import-bundle.v1.schema.json), juga `GET /api/v1/import-schemas/1` |
| Contoh bundle sah/tidak sah | [internal/testhelper/fixtures/import/](../../internal/testhelper/fixtures/import/README.md) |
| Klien referensi (Go, contoh perilaku adapter) | [internal/testhelper/importclient/client.go](../../internal/testhelper/importclient/client.go) |

## 2. Prasyarat (platform admin, sekali)

| # | Langkah | Catatan |
|---|---|---|
| 1 | Tambah scope `org:import` ke client `pos` | Tidak termasuk scope bawaan. Cabut lagi setelah semua company pindah |
| 2 | Katalog sudah disync | `make pdev-platform-sync` (permission, role `pos_admin`, benefit). Permission yang belum ada di katalog → `PERMISSION_UNKNOWN` |
| 3 | Plan `free`/`standard`/`pro` dan siklusnya ada | Sudah lewat `platform:setup-plans` (A7.2). Hanya dibutuhkan bila solution `pos` ber-`access_mode = subscription` |
| 4 | Timeout baca ≥ 120 detik | Klien HTTP POS (`PlatformClient`) dan proxy di depan platform. Company besar bisa butuh puluhan detik |

## 3. Pemetaan data POS → bundle

Jalankan hanya di **node Cloud** (`APP_NODE_ROLE=cloud`). Node Local mencerminkan company yang sama dengan id yang sama dan tidak pernah memanggil platform; `platform:import` sudah menolak node Local.

### `source` dan `company`

| Field bundle | Nilai dari POS |
|---|---|
| `source.system` | `erp-pos` |
| `source.instance` | Nama tetap server Cloud, mis. `pos-cloud`. **Jangan pernah diganti**: bagian dari kunci setiap ref. Simpan di config (`PLATFORM_IMPORT_INSTANCE`) |
| `source.exported_at` | Waktu bundle dibangun, ber-offset (`now()->toIso8601String()`). Tidak boleh mundur antar-run |
| `mode` | `create` (company baru di platform). `merge` hanya bila company sudah ada di platform (mis. sudah memakai HR); lihat bagian 6 |
| `company.ref` | `(string) companies.id` |
| `company.name` | `companies.name` |
| `company.slug` | Kosongkan (platform menurunkan dari nama dan memberi akhiran bila bentrok) |
| `company.timezone` | `Asia/Jakarta` (POS tidak menyimpan zona company; zona aplikasi `config('app.timezone')`) |

### `branches`

Ambil cabang company yang **tidak** soft-deleted. Cabang terhapus tidak dikirim.

| Field | Nilai | Catatan |
|---|---|---|
| `ref` | `(string) branches.id` | |
| `code` | `B{id}`, mis. `B109` | POS tidak punya kolom code. Code adalah identitas cabang di platform dan **tidak boleh berubah** antar-run, jadi jangan diturunkan dari nama (cara tulis-terus `CABANG-BANDUNG` berubah saat cabang diganti nama) |
| `name` | `branches.name` | |
| `status` | `active` | POS tidak punya status cabang selain soft delete |
| `timezone` | `branches.timezone` atau `null` | |

### `roles` (role custom company)

Hanya role dengan `roles.company_id = company`. Role global (`company_id` NULL: Super Admin, Company Admin, Admin Assistant) **tidak** dikirim sebagai role custom.

| Field | Nilai | Catatan |
|---|---|---|
| `ref` | `(string) roles.id` | |
| `code` | `role-{id}`, mis. `role-57` | POS hanya punya nama. Code huruf kecil `^[a-z][a-z0-9_-]*$`, identitas tetap, unik per company |
| `name` | `roles.name` | |
| `permissions` | Dari `role_has_permissions` dengan `allowed = true` saja | `code` = `strtolower(permissions.name)` (sama dengan `PlatformCatalog`). Pivot `allowed = false` dibuang |
| `permissions[].scope_type` | `company` untuk permission grup Pengaturan (`allowed_scopes: [company]` di `config/platform_catalog.php`) dan `view_branch`; selain itu `branch` | Mengikuti perilaku POS sekarang: user non-admin hanya bekerja di `users.branch_id`, kecuali punya `VIEW_BRANCH`. `roles.branch_id` tidak dikirim |

Permission langsung per user (`model_has_permissions`) tidak ada padanannya di platform dan ditolak bila dikirim. Pindahkan ke role sebelum ekspor atau laporkan.

### `users`

Ambil user dengan `users.company_id = company`, **kecuali**:

| Dikecualikan | Alasan |
|---|---|
| `is_super_admin`, Admin Assistant | Akun Yubi (umumnya `company_id` NULL, sudah tidak ikut) |
| `is_yubi_account = true` | Akun internal Yubi; **belum** difilter `platform:import` sekarang |
| `is_customer_service = true` | Akun internal |
| User EasyPOS (`easy_pos_sync_users`) | Sama dengan aturan dry run sekarang |
| `id ≥ 1000000000` | User khusus node Local |

| Field | Nilai | Catatan |
|---|---|---|
| `ref` | `(string) users.id` | |
| `name` | `users.name` | |
| `email` | `users.email` atau `null` | Dikirim apa adanya; platform menurunkan ke huruf kecil. Login POS memakai email, jadi user tanpa email perlu identifier lain |
| `phone` | `users.phone` atau `null` | Format lokal `0812…` diterima; platform menormalisasi ke `+62…` |
| `username` | `null`, kecuali user tanpa email dan telepon | Kolom `username` POS tidak unik dan tidak dipakai login. Untuk user tanpa email/telepon kirim username turunan stabil, mis. `pos-{id}` (`^[a-z][a-z0-9._-]{2,49}$`) |
| `password` | `{"algorithm": "bcrypt", "hash": users.password}` | Hash `$2y$10$…` diterima apa adanya. Kosong → `null` (akun tanpa password, butuh tautan aktivasi) |
| `member_status` | `is_active` → `active`, selain itu `inactive` | |

Minimal satu dari `email`/`phone`/`username` wajib terisi (tiga kuncinya tetap ditulis, nilai boleh `null`). Email ganda setelah huruf kecil ditolak `IDENTIFIER_DUPLICATE`.

### `owners` dan `assignments`

| Bagian | Isi |
|---|---|
| `owners` | Ref user `active` yang memegang role global **Company Admin**. Platform memberi mereka `company_admin`, dan role `pos_admin` ikut otomatis (`grant_to_company_admin`). Jangan kirim penugasan `pos_admin` terpisah untuk owner. Minimal satu owner `active` |
| `assignments` | Untuk setiap user non-owner yang punya role custom: `{"user_ref": "<user>", "role": {"ref": "<role>"}, "scope_values": {"branch": {"ref": "<users.branch_id>"}}}`. Bila role tidak punya permission ber-scope `branch`, `scope_values` = `{}` |

Penugasan hanya untuk user `active`/`suspended`. User dengan role ber-scope cabang tetapi `branch_id` NULL atau menunjuk cabang terhapus tidak bisa dikirim (`SCOPE_VALUES_INCOMPLETE` / `REF_UNKNOWN`): laporkan di dry run POS dan perbaiki datanya dulu. User tanpa role tetap dikirim (menjadi member tanpa role POS).

### `subscription` dan `active_branches`

Selama solution `pos` masih `access_mode = open` (keputusan 8 plan ERP-POS), **jangan kirim** keduanya: `active_branches` diabaikan dengan peringatan, dan langganan tidak dibutuhkan.

Bila impor dijalankan setelah *Wajibkan langganan* (A7.7), `subscription` wajib:

| Field | Nilai |
|---|---|
| `plan_code` | Nama plan POS huruf kecil: Free → `free`, Standard → `standard`, Pro → `pro` (`config/platform_plans.php`) |
| `cycle` | Dari `plan_duration_options.duration_months`: 1 → `monthly`, 3 → `quarterly`, 6 → `semiannual`, 12 → `annual` |
| `status` | `active` (POS tidak punya trial; langganan `expired`/`cancelled` tidak dikirim, atur di console sesudahnya) |
| `current_period_start` / `current_period_end` | `started_at` / `ends_at`. **Disimpan sebagai jam Jakarta tanpa offset**: kirim dengan `+07:00` (`Carbon::parse($v, 'Asia/Jakarta')->toIso8601String()`), jangan sebagai `Z`. Bug "geser 7 jam" (`0fb5e79`) adalah kebalikan dari kasus ini. `ends_at` NULL tidak bisa dikirim sebagai `active`: tentukan dulu |
| `active_branches` | Ref cabang yang dipakai POS, maksimal sebanyak `max_branches` plan. Melewati batas → `BRANCH_LIMIT_REACHED` |

## 4. Alur per company

```
1. Bekukan       tulis user/role/cabang company itu di POS (bagian 5)
2. Bangun        bundle dari DB POS (bagian 3)
3. Dry run       POST /api/v1/solutions/{sid}/imports/dry-run
                 → valid:false: tampilkan errors[].path + code, perbaiki data, ulangi
                 → valid:true : tampilkan plan + warnings untuk ditinjau operator
4. Apply         POST /api/v1/solutions/{sid}/imports?expect_plan_fingerprint=<dari dry run>
                 → 201 (impor pertama) / 200 (replay atau jalan ulang)
5. Simpan id     dari respons `refs` (atau GET …/imports/{id}/refs, halaman 500) ke
                 companies/branches/users/roles.platform_*_id
6. Uji           login beberapa user dengan password lama; SSO dari console
7. Complete      POST …/imports/{importId}/complete   → company dikelola platform
   atau Revert   (platform admin, di console) bila batal sebelum complete
8. Buka beku     company kini read-only di POS (cms.readonly), dikelola di console
```

Token service: `POST /oauth/token` `client_credentials` dengan scope `org:import`. `{sid}` = id solution `pos`.

Penanganan respons:

| Respons | Tindakan POS |
|---|---|
| Timeout, koneksi putus, 5xx | Kirim ulang **byte bundle yang sama** (jangan dibangun ulang). Bila sudah tertulis, platform menjawab replay |
| 409 `IMPORT_IN_PROGRESS` | Tunggu beberapa detik, kirim ulang bundle yang sama |
| 409 `IMPORT_PLAN_CHANGED` | Keadaan platform berubah sejak dry run: ulangi dari dry run |
| 409 `IMPORT_STALE` | Bundle lebih tua dari run terakhir: bangun ulang |
| 409 `IMPORT_ALREADY_COMPLETED` | Company sudah pindah; data POS yang berubah dikelola di console |
| 422 `IMPORT_INVALID` | Perbaiki data menurut `errors[].path`; tidak ada yang tertulis |

Data POS berubah setelah apply tetapi sebelum `complete`: bangun bundle baru (`exported_at` lebih baru) dengan ref yang sama, lalu kirim. Platform hanya mengubah selisihnya, dan nilai yang sudah diubah di console dipertahankan (`IMPORT_PLATFORM_CHANGED_KEPT`). **Jangan** membuat ref baru untuk entitas yang sama.

## 5. Pekerjaan di ERP-POS

| # | Pekerjaan | Rincian |
|---|---|---|
| I1 | `platform:import --apply {company}` | Membangun bundle menurut bagian 3 (perluas dry run yang ada: tambahkan filter `is_yubi_account`/`is_customer_service`, code `B{id}`/`role-{id}`, permission + scope, owner, assignment), lalu dry run → konfirmasi operator → apply dengan fingerprint. Simpan bundle yang dikirim (mis. `storage/app/platform-import/{company}-{exported_at}.json`) agar retry memakai byte yang sama |
| I2 | Simpan pemetaan | Dari `refs`: `companies.platform_company_id`, `branches.platform_branch_id`, `users.platform_user_id`, `roles.platform_role_id`. Ini menggantikan pencocokan nama/email di `platform:link-company` untuk company hasil impor; setelah itu `platform:mirror {company}` boleh dijalankan untuk menyegarkan cermin |
| I3 | Pembekuan per company | Selama langkah 1–7, tolak tulis user/role/cabang company itu (409 seperti `MANAGED_BY_CMS`), dan matikan tulis-terus untuk company itu agar tidak membuat duplikat di platform |
| I4 | Event impor | Event dari impor membawa `origin: "import"` dan `import_id`. Event itu terkirim ke webhook POS saat company belum ditautkan; pastikan `ProcessPlatformEvent` mengabaikannya (company tidak dikenal), bukan membuat data. Setelah I2, `platform:events-catch-up` boleh melewati event `origin = import` milik impor sendiri: datanya sudah ada dari `refs` |
| I5 | `complete` | `platform:import --complete {company}` (atau tombol di console oleh platform admin). Setelah `complete`, platform sumber kebenaran; bundle berbeda ditolak 409 |
| I6 | Uji | Satu company kecil di platform-dev: skenario bagian 7 |

## 6. Keputusan yang perlu diambil tim POS

| # | Pertanyaan | Saran |
|---|---|---|
| D1 | Urutan terhadap A7.7 (wajibkan langganan) | Impor dulu saat solution masih `open`, lalu atur plan di console per company, baru *Wajibkan langganan*. Bundle jadi tanpa `subscription` dan `active_branches` |
| D2 | User tanpa email | Kirim telepon bila ada; selain itu username `pos-{id}`. User baru bisa login ke POS lewat SSO console (login POS sendiri berbasis email) |
| D3 | Satu orang di beberapa company POS (email berbeda per company) | Tetap akun platform terpisah, sesuai data POS. Bila email sama dengan akun platform yang sudah ada, user masuk sebagai `invited` dan harus menerima undangan; platform admin boleh menjalankan dengan `existing_accounts: activate` |
| D4 | Company yang sudah ada di platform (mis. memakai HR) | `mode: merge` dengan `target_company_id`. Cabang dicocokkan lewat `code`, jadi code `B{id}` POS tidak akan cocok dengan cabang HR: cabang POS dibuat baru. Bila harus memakai cabang yang sama, kirim code cabang platform yang sudah ada untuk cabang POS itu |
| D5 | `ends_at` NULL pada langganan aktif | Hanya relevan bila D1 tidak diikuti |

## 7. Uji yang disarankan (platform-dev)

1. Dry run company dengan data bermasalah (email ganda, user tanpa identifier, role ber-scope cabang tanpa `branch_id`): semua galat muncul dengan path yang benar, tidak ada yang tertulis.
2. Apply → user login ke POS lewat SSO console dengan **password lama**; owner melihat role `pos_admin`; kasir hanya melihat cabangnya.
3. Putus koneksi setelah apply, kirim ulang bundle yang sama → `replay: true`, tidak ada data ganda.
4. Ubah nama cabang di console, impor ulang dengan bundle diperbarui → nama console dipertahankan (`keep_platform`).
5. Revert oleh platform admin di console → company ditutup, akun dinonaktifkan; impor ulang berhasil dan owner bisa login lagi.
6. `complete` → bundle berbeda ditolak 409; company read-only di POS.

## 8. Batas

1.000 cabang, 500 role (5.000 permission per role), 5.000 user, 20.000 penugasan, body 10 MiB per company. Diproses sinkron; tidak ada jalur asinkron.
