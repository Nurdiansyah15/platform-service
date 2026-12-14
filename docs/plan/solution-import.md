# Plan Impor Solution Standalone ke Platform

Status: **F0–F9 selesai 2026-12-14** (kontrak: [domain](../domain/solution-import.md), [skema](../reference/import-bundle.v1.schema.json), [fixture](../../internal/testhelper/fixtures/import/README.md), kode `internal/domain/solutionimport`, tabel di [database](../reference/database.md#solution_imports)); fase di bagian 8 · Cakupan: platform-service saja · Dasar: platform `main` `5ddc30b`

Arah sebaliknya dari init yang sudah ada. Selama ini company **lahir di platform** (console), lalu solution membuat salinannya saat pertama dibuka (POS: `PlatformCompanyProvisioner`, plan [ERP-POS](erp-pos-integration.md) A4; HR: pemetaan company → tenant). Plan ini menangani kasus sebaliknya: company yang **sudah berjalan di solution standalone** (POS Web, POS Local, HR lama, solution berikutnya) dengan cabang, user, role, dan password sendiri, lalu **dipindah ke platform**. Setelah pindah, platform menjadi sumber kebenaran dan solution kembali ke pola cermin yang sudah ada.

**Cakupan: hanya repo platform-service.** Plan ini menyelesaikan sisi platform: kontrak impor, validasi, penerapan, idempotensi, dry run, siklus hidup, console, dan dokumentasi. Pekerjaan di tiap solution (adapter ekspor, pemetaan data lokal, pembekuan, pindah saklar, pilot dengan data nyata) **tidak** termasuk; masing-masing solution punya plan sendiri yang memakai kontrak ini (bagian 9). POS dan HR hanya disebut sebagai contoh calon pemakai.

Inti plan: platform menerima **satu dokumen impor per company** dengan bentuk yang dikunci (skema berversi, ketat, terdokumentasi), memvalidasinya seluruhnya sebelum menulis apa pun, lalu menerapkannya dalam **satu transaksi**. Solution tidak lagi memutar ulang puluhan panggilan tulis-terus (`POST /users`, `PUT /permissions`, `role-assignments`, …) yang bisa gagal di tengah jalan.

## 1. Mengapa bukan endpoint yang sudah ada

| Masalah dengan merangkai endpoint biasa | Akibat |
|---|---|
| Tidak atomik: 500 user + 40 role + 900 penugasan = ratusan request | Gagal di tengah meninggalkan company setengah jadi; impor ulang menabrak 409 |
| `POST /companies` tidak boleh dengan token service | Solution tidak bisa membuat company tanpa platform admin di console |
| `POST /companies/{id}/users` hanya menerima password mentah | Password lama hilang; semua user harus reset |
| Tidak ada tempat menyimpan id lokal solution | Pemetaan id lokal ↔ id platform hanya ada di solution; tidak bisa diaudit atau dipulihkan dari platform |
| Tidak ada kontrak impor resmi (contoh: kode tulis-terus POS sudah usang, M1/M2 di [plan ERP-POS](erp-pos-integration.md)) | Setiap solution menebak sendiri bentuk data; platform hanya tahu saat request ditolak satu per satu |
| Event per baris langsung terkirim ke webhook solution yang sedang mengimpor | Solution menerima gema datanya sendiri di tengah impor |

## 2. Keputusan (dikunci di F0, 2026-12-14)

Jawaban Q1–Q6 (bagian 10) sudah tercermin di bawah dan di [keputusan desain](../decisions.md#impor-solution).

| # | Keputusan | Alasan |
|---|---|---|
| K1 | Satu **bundle impor** per company, format JSON, skema berversi (`schema_version: "1"`). Satu-satunya jalur solution → platform untuk data organisasi; tulis-terus lama tidak dipakai untuk impor | Platform pasti tahu bentuk data yang diterima; satu tempat validasi |
| K2 | Skema **ketat**: field tak dikenal ditolak (`DisallowUnknownFields`), enum tertutup, versi tak dikenal 422 `IMPORT_SCHEMA_UNSUPPORTED`. JSON Schema dipublikasikan dan menjadi kontrak resmi | Kesalahan solution terlihat saat validasi, bukan saat data sudah salah tersimpan |
| K3 | Di dalam bundle semua rujukan memakai **`ref` lokal solution** (string, mis. id integer lokal `"17"`), bukan UUID platform. Platform yang mengurai ref, menyimpan pemetaannya, dan mengembalikannya | Solution tidak perlu tahu id platform sebelum impor; pemetaan dapat diaudit |
| K4 | **Validasi penuh dulu, tulis kemudian.** Semua kesalahan dikumpulkan sekaligus dengan path JSON (`users[3].email`) dan kode. Satu kesalahan = tidak ada yang ditulis | Tidak ada keadaan setengah jadi |
| K5 | Penerapan **atomik** dalam satu `Transactor.WithTx`, dengan batas ukuran (bagian 4.4). Di atas batas: 413, dipecah tidak didukung di v1 | Company standalone terbesar yang diketahui jauh di bawah batas; job asinkron baru dibuat bila dibutuhkan |
| K6 | Dua mode: `create` (company baru) dan `merge` (ke company platform yang sudah ada, mis. company sudah memakai solution A lalu data solution B-nya pindah). `merge` mencocokkan hanya dengan kunci eksplisit: cabang lewat `code`, user lewat identifier. **Tidak pernah lewat nama** | Mencocokkan lewat nama = salah gabung diam-diam |
| K7 | **Impor idempotent** (rincian bagian 5). Kunci setiap entitas = `(solution, source.instance, jenis, ref)`. Menjalankan bundle yang sama berapa kali pun = hasil sama, tanpa data dobel (200, `unchanged`). Bundle yang diperbarui selama `applied` = platform **menyamakan** ke isi bundle (create/update per ref, tidak pernah membuat baris kedua). Setelah `completed`, bundle identik tetap 200 no-op; bundle berbeda 409 `IMPORT_ALREADY_COMPLETED` karena platform sudah memegang data | Timeout, retry, dan jalan ulang operator tidak boleh merusak data; setelah pindah impor tidak boleh menimpa perubahan di platform |
| K8 | Password: hanya **hash bcrypt** (`$2a$`, `$2b$`, `$2y$`, cost 4–31) atau tanpa password (user menerima tautan aktivasi). Password mentah **ditolak** di bundle | Bundle tidak boleh membawa rahasia yang bisa dibaca; Go `bcrypt.CompareHashAndPassword` membaca `$2y$` (dibuktikan test F1) |
| K9 | Akun yang identifier-nya **sudah ada** di platform: tidak ditimpa (nama, password, identifier lain tetap). Masuk company sebagai `invited`, kecuali impor dijalankan platform admin dengan `existing_accounts: "activate"` | Aturan yang sama dengan penambahan member sekarang; mencegah pengambilalihan akun lintas company |
| K10 | Hak impor = scope baru **`org:import`** pada client solution, tidak termasuk scope bawaan, diberikan platform admin hanya selama masa migrasi. Platform admin (token user) juga boleh | Membuat company dengan token service adalah hak baru yang besar |
| K11 | Bundle mentah **tidak disimpan** (berisi hash password dan identifier). Yang disimpan: hash bundle, ringkasan jumlah, laporan validasi tanpa nilai identifier, dan pemetaan ref | Aturan audit 8.4b |
| K12 | Event: event per entitas tetap ditulis seperti jalur biasa (audit, entitlement, routing ke solution lain), dengan `origin: "import"` dan `import_id` di payload. Ditambah satu event ringkasan `company.imported` | Solution pengimpor bisa melewati gema; solution lain tetap konsisten |
| K13 | Katalog (permission, role sistem, benefit) **tidak** ikut bundle. Wajib sudah disync lewat `permissions/sync`, `roles/sync`, `benefits/sync` sebelum impor | Katalog milik solution dan sudah punya jalurnya |

## 3. Alur per company

Alur yang **disediakan** platform. Langkah bertanda "Solution" hanya menyebut apa yang diharapkan kontrak; caranya dirinci di plan solution masing-masing.

| # | Di mana | Langkah |
|---|---|---|
| 0 | Platform admin | Solution dan client sudah terdaftar, katalog sudah disync, plan sudah ada. Beri scope `org:import` ke client |
| 1 | Solution | Bekukan perubahan user, role, cabang company itu (solution yang mengatur) |
| 2 | Solution | Bangun bundle dari data lokal (adapter per solution) |
| 3 | Solution → platform | **Dry run**: `POST /solutions/{sid}/imports/dry-run`. Laporan menunjukkan persis apa yang akan dibuat, diubah, ditautkan, dan ditolak (bagian 4.6). Perbaiki data sampai `valid: true` dan rencananya sesuai, boleh diulang berapa pun tanpa efek |
| 4 | Solution → platform | `POST /solutions/{sid}/imports` dengan bundle yang sama. Respons: `import_id`, `company_id`, pemetaan ref → id platform. Timeout atau respons hilang = **kirim ulang bundle yang sama** (idempotent, bagian 5); jangan membuat bundle baru dengan ref lain |
| 5 | Solution | Simpan id platform (`platform_company_id`, `platform_branch_id`, `platform_user_id`, `platform_role_id`), bandingkan hitungan |
| 6 | Solution → platform | `POST /solutions/{sid}/imports/{id}/complete`: impor dikunci, revert tidak lagi tersedia |
| 7 | Solution | Nyalakan mode dikelola platform, cairkan pembekuan. Mulai dari sini pola cermin yang sudah ada (webhook, `GET /events`) |

Rollback sebelum langkah 6: `POST /solutions/{sid}/imports/{id}/revert` (bagian 4.3), solution mematikan saklarnya dan kembali seperti semula karena data lokal tidak pernah dihapus. Setelah langkah 6 tidak ada revert otomatis.

## 4. Kontrak

### 4.1 Endpoint

| Endpoint | Hak | Fungsi |
|---|---|---|
| `GET /import-schemas/{version}` | Terautentikasi | JSON Schema bundle (sama dengan `docs/reference/import-bundle.v1.schema.json`) |
| `POST /solutions/{sid}/imports/dry-run` | `org:import` / platform admin | Simulasi penuh `apply` lalu rollback (bagian 4.6). Mengembalikan rencana per entitas, galat, peringatan, dan `plan_fingerprint`. Tidak ada yang tersimpan, tidak ada event |
| `POST /solutions/{sid}/imports` | `org:import` / platform admin | Validasi ulang lalu terapkan atomik. 201 impor pertama company itu; 200 jalan ulang (hasil per entitas `created`/`updated`/`unchanged`/`conflict`) |
| `GET /solutions/{sid}/imports` | `org:import` / platform admin | Riwayat impor (paginasi, filter status, company) |
| `GET /solutions/{sid}/imports/{id}` | `org:import` / platform admin | Ringkasan, laporan, status |
| `GET /solutions/{sid}/imports/{id}/refs` | `org:import` / platform admin | Pemetaan lengkap ref → id platform (paginasi) |
| `POST /solutions/{sid}/imports/{id}/complete` | `org:import` / platform admin | `applied` → `completed` |
| `POST /solutions/{sid}/imports/{id}/revert` | Platform admin saja | `applied` → `reverted` |

Token service hanya untuk `sid` = solution client-nya (`principal.SolutionID`), seperti endpoint katalog.

### 4.2 Bentuk bundle v1

```json
{
  "schema_version": "1",
  "source": {
    "system": "acme-app",
    "instance": "acme-cloud",
    "exported_at": "2026-12-14T03:00:00Z"
  },
  "mode": "create",
  "target_company_id": null,
  "existing_accounts": "invite",
  "company": {
    "ref": "12",
    "name": "Toko Maju",
    "slug": "toko-maju",
    "timezone": "Asia/Jakarta"
  },
  "branches": [
    { "ref": "31", "code": "B31", "name": "Pusat", "status": "active", "timezone": null },
    { "ref": "32", "code": "B32", "name": "Bandung", "status": "inactive", "timezone": null }
  ],
  "roles": [
    {
      "ref": "7",
      "code": "kasir",
      "name": "Kasir",
      "description": null,
      "permissions": [
        { "code": "create_sales_order", "scope_type": "branch" },
        { "code": "view_item", "scope_type": "company" }
      ]
    }
  ],
  "users": [
    {
      "ref": "101",
      "name": "Budi",
      "email": "budi@example.com",
      "phone": null,
      "username": null,
      "password": { "algorithm": "bcrypt", "hash": "$2y$10$..." },
      "member_status": "active"
    },
    {
      "ref": "102",
      "name": "Sari",
      "email": null,
      "phone": "+6281234567890",
      "username": "sari",
      "password": null,
      "member_status": "active"
    }
  ],
  "owners": ["101"],
  "assignments": [
    { "user_ref": "102", "role": { "ref": "7" }, "scope_values": { "branch": { "ref": "31" } } },
    { "user_ref": "101", "role": { "system_code": "acme_admin" }, "scope_values": {} }
  ],
  "subscription": {
    "plan_code": "standard",
    "cycle": "monthly",
    "status": "active",
    "current_period_start": "2026-12-01T00:00:00Z",
    "current_period_end": "2027-01-01T00:00:00Z",
    "trial_ends_at": null
  },
  "active_branches": ["31"]
}
```

Aturan per bagian:

| Bagian | Wajib | Aturan |
|---|---|---|
| `schema_version` | Ya | `"1"`. Lainnya 422 `IMPORT_SCHEMA_UNSUPPORTED` |
| `source.exported_at` | Ya | RFC 3339 dengan offset. Tidak boleh mundur dari run sebelumnya (R8) |
| `source.system`, `source.instance` | Ya | `[a-z0-9-]{1,50}`. `instance` membedakan sumber dengan id yang bisa bentrok (mis. server cloud dan server lokal solution yang sama, masing-masing dengan auto-increment sendiri). Bagian dari kunci ref |
| `mode` | Ya | `create` \| `merge`. `merge` wajib `target_company_id` (UUID company platform yang `active`) |
| `existing_accounts` | Tidak | `invite` (default) \| `activate` (platform admin saja; token service → 403) |
| `ref` (semua entitas) | Ya | String 1–100, unik per jenis di dalam bundle. Bukan UUID platform |
| `company` | Ya | `name` ≤ 255; `slug` opsional (kosong = diturunkan dari nama, bentrok diberi akhiran), bentrok slug yang dikirim eksplisit = galat; `timezone` IANA. Di `merge` hanya `ref` yang dipakai, sisanya diabaikan dan dilaporkan |
| `branches` | Ya, min 1 | `code` unik di bundle dan sesuai aturan code cabang platform; `status` `active` \| `inactive`. `merge`: `code` yang sudah ada di company = dipakai (dilaporkan `matched`), tidak diubah |
| `roles` | Tidak | Role **custom company** saja. `code` sesuai aturan role; setiap `permissions[].code` ada di katalog solution dan tidak `deprecated`; `scope_type` `company` \| `branch` \| scope type custom solution, dalam `allowed_scopes` permission. Tanpa permission diperbolehkan |
| `users` | Ya, min 1 | Minimal satu identifier; dinormalisasi dan diperiksa lewat `user/service.Identifiers` (sama dengan login). Identifier unik di bundle. `password`: `null` atau `{algorithm: "bcrypt", hash}`. `member_status`: `active` \| `invited` \| `suspended` \| `inactive` |
| `owners` | Ya, min 1 | `user_ref` dengan `member_status: active`. Diberi `company_admin` lewat `CompanyAdminGranter` (ikut role `grant_to_company_admin`) |
| `assignments` | Tidak | `role` = `{ref}` (role di bundle) atau `{system_code}` (role sistem/global solution ini). `scope_values` lengkap untuk setiap scope_type non-company role itu; nilai `branch` = `{ref}` cabang di bundle, scope custom = string mentah (+ `label` opsional). Hanya untuk user `active`/`suspended`; role milik solution lain atau console ditolak |
| `subscription` | Wajib bila solution `access_mode = subscription` | `plan_code` plan solution ini yang aktif; `cycle` = code siklus aktif plan (`plan_cycles`); `status` `active` \| `trialing` (nilai yang sama dengan `CreateSubscriptionRequest`); periode berjalan dibawa dari sistem lama (masa yang sudah dibayar tidak hilang). `merge` dengan langganan live = galat |
| `active_branches` | Untuk solution berbatas cabang | Ref cabang `active` yang diaktifkan untuk solution; kosong = aturan otomatis PB4 (cabang tertua sampai batas) |

Yang **tidak** ada di v1, dan ditolak bila dikirim: password mentah, permission langsung per user, benefit override, data usage, platform admin, add-on, role global baru.

### 4.3 Hasil dan status

Respons `POST /imports` (bentuk dry run di 4.6):

```json
{
  "import_id": "…",
  "status": "applied",
  "company_id": "…",
  "valid": true,
  "run": 2,
  "replay": false,
  "counts": {
    "branches":    { "created": 0, "updated": 1, "unchanged": 1, "conflict": 0 },
    "roles":       { "created": 0, "updated": 0, "unchanged": 1, "conflict": 0 },
    "users":       { "created": 0, "linked": 0, "updated": 0, "unchanged": 2, "conflict": 0 },
    "assignments": { "created": 0, "removed": 0, "unchanged": 2 }
  },
  "warnings": [ { "path": "branches[1].name", "code": "IMPORT_PLATFORM_CHANGED_KEPT" } ],
  "refs": {
    "company": { "12": "…" },
    "branches": { "31": "…", "32": "…" },
    "roles": { "7": "…" },
    "users": { "101": "…", "102": "…" }
  }
}
```

Galat validasi: 422 dengan `error_code: IMPORT_INVALID` dan `errors` berupa daftar `{path, code}` (kode = key terjemahan di `locales/*.json`), urut path, lengkap (bukan berhenti di galat pertama).

| Status | Arti | Transisi |
|---|---|---|
| `applied` | Data sudah tertulis, solution belum memastikan. Boleh dijalankan ulang (menyamakan, bagian 5) | → `applied` (jalan ulang), → `completed`, → `reverted` |
| `completed` | Solution sudah pindah; impor terkunci. Bundle identik tetap 200 no-op | — |
| `reverted` | Dibatalkan sebelum pindah | — (ref dilepas; bundle yang sama berikutnya = impor baru, company baru) |

Satu catatan impor per `(solution, source.instance, company.ref)`; setiap `POST` dicatat sebagai *run* (nomor urut, hash bundle, `exported_at`, hasil). `complete` dan `revert` idempotent: memanggil ulang pada status tujuan = 200 tanpa perubahan.

Revert (`mode=create`): company diubah `closed`, member dikeluarkan lewat jalur biasa, user yang dibuat impor dan tidak punya keanggotaan lain dinonaktifkan, langganan impor dibatalkan, ref dilepas. Tidak ada hard delete (aturan 8.2). Revert `mode=merge` hanya membatalkan yang ditambah impor (cabang, role custom, keanggotaan, penugasan baru). Ditolak 409 `IMPORT_REVERT_BLOCKED` bila sesudah impor ada perubahan lain pada company itu (dicek lewat event sesudah `import_id`).

### 4.4 Batas

| Batas | Nilai awal | Melewati |
|---|---|---|
| Ukuran body | 10 MiB | 413 |
| `branches` | 1.000 | 413 `IMPORT_TOO_LARGE` |
| `roles` | 500 (permission per role 5.000, `TOO_MANY_ITEMS`) | 413 |
| `users` | 5.000 | 413 |
| `owners` | 100 | `TOO_MANY_ITEMS` |
| `assignments` | 20.000 | 413 |
| Impor berjalan per company | 1 (kunci baris `solution_imports` / advisory lock atas kunci impor) | Request kedua **menunggu** lalu dijalankan sebagai jalan ulang; lewat 30 detik 409 `IMPORT_IN_PROGRESS` |

Angka ditetapkan platform di F0. Solution yang butuh lebih mengajukannya di plan-nya sendiri; platform menaikkan batas atau membuat jalur asinkron (Q4).

### 4.5 Kode galat (awal)

`IMPORT_SCHEMA_UNSUPPORTED`, `IMPORT_INVALID`, `IMPORT_TOO_LARGE`, `IMPORT_IN_PROGRESS`, `IMPORT_ALREADY_COMPLETED`, `IMPORT_STALE`, `IMPORT_PLAN_CHANGED`, `IMPORT_REVERT_BLOCKED`, `IMPORT_NOT_FOUND`. Kode per path (di `errors[]`), daftar lengkap di [dokumen domain](../domain/solution-import.md#kode-galat): `FIELD_REQUIRED`, `FIELD_UNKNOWN`, `FIELD_INVALID`, `TOO_FEW_ITEMS`, `TOO_MANY_ITEMS`, `REF_INVALID`, `OWNER_NOT_ACTIVE`, `ROLE_CODE_DUPLICATE`, `PERMISSION_DUPLICATE`, `ASSIGNMENT_USER_NOT_ACTIVE`, `ASSIGNMENT_DUPLICATE`, `BRANCH_NOT_ACTIVE`, `PERIOD_INVALID`, `REF_DUPLICATE`, `REF_UNKNOWN`, `IDENTIFIER_REQUIRED`, `IDENTIFIER_INVALID`, `IDENTIFIER_DUPLICATE`, `PASSWORD_HASH_INVALID`, `PASSWORD_PLAINTEXT_FORBIDDEN`, `PERMISSION_UNKNOWN`, `PERMISSION_DEPRECATED`, `SCOPE_NOT_ALLOWED`, `SCOPE_VALUES_INCOMPLETE`, `ROLE_FOREIGN`, `BRANCH_CODE_DUPLICATE`, `SLUG_TAKEN`, `OWNER_REQUIRED`, `PLAN_UNKNOWN`, `CYCLE_UNKNOWN`, `SUBSCRIPTION_REQUIRED`, `SUBSCRIPTION_LIVE_EXISTS`, `SEAT_LIMIT_REACHED`, `BRANCH_LIMIT_REACHED`, `REF_IDENTITY_CHANGED`, `REF_PLATFORM_GONE`, `JSON_DUPLICATE_KEY`, `TEXT_INVALID`, `TIME_INVALID`. Peringatan (tidak menolak): `IMPORT_USER_EXISTING_INVITED`, `IMPORT_BRANCH_MATCHED`, `IMPORT_FIELD_IGNORED`, `IMPORT_PLATFORM_CHANGED_KEPT`, `IMPORT_ENTITY_MISSING_KEPT`.

### 4.6 Dry run

Dry run menjalankan **kode `apply` yang sama** di dalam transaksi yang selalu di-rollback, bukan validator terpisah. Hasilnya karena itu sama persis dengan yang akan dilakukan `apply` pada keadaan platform saat itu, termasuk cek ke DB yang tidak bisa dilakukan validator murni (identifier yang sudah ada, slug, kursi, batas cabang, plan, langganan live, `REF_IDENTITY_CHANGED`, perubahan di console sejak run sebelumnya).

| Aturan | Rincian |
|---|---|
| Tanpa efek | Transaksi di-rollback: tidak ada baris, event outbox, email, maupun `solution_import_runs`. Audit hanya `RecordDetached` "dry run dijalankan" tanpa isi. Tidak menaikkan `last_exported_at` |
| Kunci | Kunci impor company diambil sebentar (sama dengan `apply`) agar hasil konsisten; bila sedang ada `apply` berjalan → menunggu, lewat batas 409 `IMPORT_IN_PROGRESS` |
| Status apa pun | Boleh untuk impor baru, `applied` (melihat selisih jalan ulang), dan `completed` (bundle identik → `replay: true`; berbeda → laporan galat `IMPORT_ALREADY_COMPLETED`) |
| Id platform | Entitas yang sudah ada: id aslinya. Entitas baru: `null` di `refs` (UUID dari transaksi yang di-rollback tidak dikembalikan agar tidak dipakai solution) |
| Galat | Selalu 200 dengan `valid: false` dan `errors` lengkap; 4xx hanya untuk galat transport (401/403/413, JSON tidak terbaca, versi skema) |
| Tidak menjamin | Keadaan bisa berubah sebelum `apply` (R16); karena itu ada `plan_fingerprint` |

Rencana per entitas (selain `counts`, `warnings`, `errors` seperti 4.3):

```json
{
  "dry_run": true,
  "valid": true,
  "replay": false,
  "bundle_hash": "sha256:…",
  "plan_fingerprint": "sha256:…",
  "plan": {
    "company":  [ { "ref": "12", "action": "create", "platform_id": null } ],
    "branches": [
      { "ref": "31", "action": "unchanged", "platform_id": "…" },
      { "ref": "32", "action": "update", "platform_id": "…", "fields": ["status"] },
      { "ref": "33", "action": "create", "platform_id": null }
    ],
    "users": [
      { "ref": "101", "action": "create", "platform_id": null, "member_status": "active" },
      { "ref": "102", "action": "link_existing", "platform_id": "…", "member_status": "invited" }
    ],
    "assignments": [ { "ref": "102|r:7|branch=31", "action": "create" } ],
    "subscription": { "action": "create", "plan_code": "standard", "seats": { "used": 2, "limit": -1 } }
  }
}
```

`action`: `create`, `update` (dengan daftar `fields`, tanpa nilai), `unchanged`, `link_existing`, `keep_platform` (perubahan console dipertahankan, R7), `missing_kept` (ID5), `remove` (hanya penugasan milik impor). Nilai identifier dan hash tidak pernah ada di laporan.

`plan_fingerprint` = hash dari rencana itu (aksi per ref + field). `POST /imports` boleh membawa `"expect_plan_fingerprint": "sha256:…"`: bila rencana yang dihitung ulang di dalam transaksi berbeda, `apply` dibatalkan dengan 409 `IMPORT_PLAN_CHANGED` beserta rencana baru. Dengan begitu yang diterapkan **persis** yang sudah dilihat operator. Panduan integrasi mewajibkan adapter solution mengirimnya; tanpa field ini `apply` tetap jalan (untuk platform admin / alat manual).

Uji: `TestImport_DryRun_NoSideEffects` (jumlah baris, event, run, audit tidak berubah), `TestImport_DryRun_MatchesApply` (rencana dry run = hasil `apply` sesudahnya untuk bundle baru, jalan ulang, dan `completed`), `TestImport_Apply_PlanChanged` (cabang diubah di console di antara dry run dan apply → 409).

## 5. Idempotensi dan penangkal data rusak

### 5.1 Aturan idempotensi

Prinsip: **hasil akhir hanya ditentukan isi bundle dan keadaan platform, bukan berapa kali atau kapan request dikirim.**

| # | Aturan |
|---|---|
| ID1 | Kunci impor = `(solution, source.instance, company.ref)`. Kunci entitas = `(solution, source.instance, jenis, ref)` di `external_refs`. Ref yang sudah terpetakan **selalu** menunjuk entitas platform yang sama; tidak pernah membuat baris kedua |
| ID2 | Hash bundle = SHA-256 dari bentuk kanonik (JSON hasil decode, kunci terurut, string dinormalisasi). Hash sama dengan run terakhir = **replay**: tidak ada tulis, tidak ada event, respons berisi hasil run terakhir (`replay: true`, 200) |
| ID3 | Bundle berbeda selama `applied` = **menyamakan** per entitas: ref baru → `created`; ref lama dengan nilai berbeda → `updated`; sama → `unchanged`. Semua dalam satu transaksi seperti run pertama |
| ID4 | Nilai turunan dibuat **deterministik dan sekali**: slug company dan code yang diturunkan platform disimpan saat run pertama dan dipakai ulang lewat ref, tidak diturunkan ulang (akhiran bentrok tidak bergeser antar-run) |
| ID5 | Entitas yang hilang dari bundle pada jalan ulang **tidak dihapus** otomatis (cabang, role, user): dilaporkan `IMPORT_ENTITY_MISSING_KEPT`. Pengecualian: penugasan role yang **dibuat impor** disamakan penuh (ditambah/dicabut) karena sepenuhnya milik bundle; penugasan yang dibuat di platform tidak disentuh |
| ID6 | Field yang sudah diubah di platform sesudah run sebelumnya **tidak ditimpa** (lihat 5.2 R7); dilaporkan `IMPORT_PLATFORM_CHANGED_KEPT` |
| ID7 | `complete` dan `revert` idempotent (status tujuan sudah tercapai = 200 tanpa efek). Dry run tidak pernah menulis |
| ID8 | Event outbox ditulis hanya untuk perubahan nyata (`created`/`updated`/`removed`). Run `unchanged` atau replay tidak menghasilkan event, jadi webhook tidak banjir saat retry |

### 5.2 Risiko yang membuat data rusak

| # | Risiko | Penangkal |
|---|---|---|
| R1 | Gagal di tengah (DB, timeout, crash) meninggalkan company setengah jadi | Satu transaksi (K5); tidak ada commit sebagian |
| R2 | Client timeout padahal server sudah commit, lalu kirim ulang → data dobel | ID1–ID2: kirim ulang = replay/menyamakan, bukan create baru. Solution wajib memakai ref yang sama, bukan menghasilkan ref baru |
| R3 | Dua request bersamaan untuk company yang sama (double click, dua worker) | Kunci per kunci impor (advisory lock + baris `solution_imports` `FOR UPDATE`) sebelum membaca keadaan; unique index `external_refs` sebagai pengaman terakhir (23505 → ulang sebagai jalan ulang, bukan 500) |
| R4 | Id lokal bentrok antar-sumber (server cloud company 1 vs server lokal company 1) | `source.instance` bagian dari setiap kunci (ID1) |
| R5 | Id lokal **dipakai ulang** di sumber (baris dihapus, id auto-increment diulang, DB dipulihkan) sehingga ref lama menunjuk orang/cabang lain | `identity_hash` per ref (cabang: `code`; user: kunci identifier ternormalisasi; role: `code`). Ref sama dengan identitas berbeda → `REF_IDENTITY_CHANGED`, impor ditolak; tidak pernah menimpa diam-diam |
| R6 | Satu entitas platform dipetakan dua ref (dua user lokal ber-email sama) → dua sumber saling menimpa | Unique `(…, platform_id)`; duplikat identifier di bundle ditolak sebelum menulis (`IDENTIFIER_DUPLICATE`) |
| R7 | **Lost update**: admin mengubah nama cabang di console setelah run 1, run 2 mengembalikan nilai lama | `applied_hashes` per field = hash nilai yang terakhir ditulis impor. Field ditulis hanya bila nilai platform saat ini masih sama dengan yang terakhir diimpor; bila berbeda, nilai platform menang (ID6) |
| R8 | Bundle **lama** dikirim setelah bundle lebih baru (antrean retry, operator salah file) → data mundur | `exported_at` wajib dan harus ≥ `last_exported_at`; lebih tua → 409 `IMPORT_STALE`. Sama persis = replay |
| R9 | Salah gabung ke akun atau cabang yang salah karena nama mirip | Pencocokan hanya lewat kunci eksplisit (K6); tidak ada pencocokan nama, tidak ada fuzzy |
| R10 | Pengambilalihan akun: bundle membawa email milik akun company lain lalu menimpa password/nama | K9: akun yang ada tidak pernah diubah (password, nama, identifier), hanya ditautkan sebagai `invited` |
| R11 | Perbedaan normalisasi (huruf besar, spasi, format telepon `08…` vs `+628…`) membuat satu orang jadi dua akun, atau dua orang jadi satu | Semua identifier lewat `Identifiers.Key` sebelum cek duplikat dan pencocokan; bundle menerima bentuk mentah, platform yang menormalisasi, laporan menyebut bentrok pasca-normalisasi |
| R12 | JSON berbahaya diam-diam: kunci ganda (`encoding/json` Go mengambil yang terakhir), angka besar untuk id (presisi hilang di JS/PHP), `null` vs tidak ada | Decoder menolak kunci ganda (`JSON_DUPLICATE_KEY`); semua `ref` wajib **string** (angka ditolak skema); field wajib dibedakan dari `null` secara eksplisit di skema |
| R13 | Teks rusak: UTF-8 tidak sah, byte NUL, karakter kontrol, spasi di ujung, bentuk Unicode berbeda (nama sama terlihat beda) | Ditolak `TEXT_INVALID` (UTF-8 tidak sah, NUL, kontrol); trim dan normalisasi NFC sebelum disimpan dan sebelum hash (ID2) |
| R14 | Waktu bergeser zona (contoh nyata: bug "geser 7 jam" di POS) | Semua waktu RFC 3339 **dengan offset** (`Z` atau `+07:00`); tanpa offset → `TIME_INVALID`; disimpan UTC. Periode langganan: `start < end`, `trial_ends_at` wajib untuk `trialing`, opsional untuk `active` (trial yang sudah terpakai) |
| R15 | Hash password rusak → user tidak bisa login, atau password mentah yang menyerupai hash tersimpan | Format bcrypt divalidasi penuh (prefix, cost 4–31, panjang 60, alfabet bcrypt); selain itu `PASSWORD_HASH_INVALID`. Field `password` mentah tidak ada di skema |
| R16 | Katalog, plan, atau platform berubah antara dry run dan `apply`, sehingga yang diterapkan berbeda dari yang sudah diperiksa | `apply` selalu memvalidasi ulang **di dalam** transaksi dengan kunci: `LockCatalog` (share) solution, plan `FindByIDForShare`, kursi lewat `SeatReserver`. Bila `apply` membawa `expect_plan_fingerprint` dan rencananya kini berbeda → 409 `IMPORT_PLAN_CHANGED`, tidak ada yang ditulis (4.6) |
| R17 | Entitas yang terpetakan sudah dihapus/ditutup di platform (cabang dihapus, company `closed`) lalu run ulang menghidupkannya | Tidak dihidupkan: `REF_PLATFORM_GONE` (ditolak untuk company, peringatan untuk cabang/role/user). Pemulihan hanya lewat console |
| R18 | Deadlock dengan jalur lain (penugasan role, langganan, sesi) | Urutan kunci tetap (bagian 6) dan sama dengan jalur biasa; kunci impor diambil paling awal |
| R19 | Gema event: solution pengimpor menerima event datanya sendiri lalu menulis ulang cermin dengan id belum tersimpan | `origin: "import"` + `import_id` di payload (K12); ID8 mencegah event pada retry. Solution menyimpan `refs` dulu (langkah 5) sebelum memproses event |
| R20 | Solution menyimpan sebagian `refs` lalu crash → id platform di solution tidak lengkap | `GET …/imports/{id}/refs` selalu bisa dibaca ulang; atau kirim ulang bundle (replay mengembalikan `refs` lengkap) |
| R21 | Data di sumber berubah selama impor (pembekuan solution bocor) | Platform tidak bisa mendeteksinya; karena idempotent, jalankan ulang dengan bundle terbaru sebelum `complete`. Laporan hitungan di langkah 5 menjadi pemeriksaan akhir |
| R22 | Penugasan menunjuk user `inactive`/`invited`, atau role ber-scope cabang ke cabang `inactive` / nonaktif untuk solution | Ditolak validasi (aturan bundle 4.2, PB6) |
| R23 | Owner hilang: semua owner `suspended`/tanpa `company_admin` setelah run ulang | Minimal satu owner `active` wajib setiap run; pencabutan `company_admin` dari jalan ulang lewat `EnsureNotLast` |
| R24 | Rahasia bocor lewat log/audit (hash password, email) | Body impor tidak pernah di-log; laporan galat hanya `path` + `code`; audit tanpa identifier (8.4b); bundle tidak disimpan (K11) |
| R25 | Revert merusak data yang sudah dipakai | Revert hanya `applied`, ditolak bila ada aktivitas lain sesudah impor (`IMPORT_REVERT_BLOCKED`); tidak ada hard delete |

### 5.3 Pembuktian

Setiap risiko di 5.2 punya minimal satu test (handler test atau unit test validator) yang namanya merujuk nomornya, mis. `TestImport_Apply_RetryAfterTimeout_NoDuplicate` (R2), `TestImport_Apply_ConcurrentSameCompany` (R3), `TestImport_Apply_RefReused_Rejected` (R5), `TestImport_Apply_PlatformEditKept` (R7), `TestImport_Apply_StaleBundle` (R8), `TestBundle_Decode_DuplicateKey` (R12). Test idempotensi utama: jalankan bundle yang sama 3 kali → jumlah baris tiap tabel, event, dan audit identik dengan sesudah run pertama.

## 6. Aturan platform yang tetap berlaku

Impor bukan jalan pintas; ia memakai domain service yang sama dengan jalur biasa:

| Aturan | Dipakai lewat |
|---|---|
| Identifier login | `user/service.Identifiers` (`Build`, `Find`, `Key`) |
| Pemberian `company_admin` | `CompanyAdminGranter` |
| Anti eskalasi & level permission | `ResolvePermissions` (`allowed_scopes`), `ScopeValidator`; `EnsureCanGrant` tidak berlaku (token service/platform admin dikecualikan, sama seperti sekarang) |
| Kursi | `SeatReserver.Reserve` sebelum kunci role; kelebihan kursi menolak impor saat validasi (pilih plan lebih besar atau override dulu) |
| Cabang aktif per solution | Aturan PB (`solution_branches`, `BRANCH_LIMIT_REACHED`) |
| Langganan | `SubscriptionUseCase.lockForCreate` lalu `create`, dengan periode dari bundle (`current_period_start/end`, `trial_ends_at` sudah didukung untuk impor) |
| Gate | `subscription/service.Gate` |
| Urutan kunci | solution (impor) → role `company_admin` → company → subscription → plan |
| Outbox & audit | `port.EventOutbox.Append` di transaksi yang sama; `entryOf` untuk event baru; satu `AuditLog.Record` ringkasan impor; validasi yang ditolak `RecordDetached` tanpa nilai identifier |
| Hash password | Disimpan apa adanya; tidak masuk `password_history` sebagai perubahan (bukan password baru). Tidak memicu `user.sessions_revoked` |

## 7. Data baru

| Tabel | Kolom | Catatan |
|---|---|---|
| `solution_imports` | `id`, `solution_id`, `source_system`, `source_instance`, `company_ref`, `company_id`, `mode`, `status` (`applied`/`completed`/`reverted`, CHECK), `last_bundle_hash`, `last_exported_at`, `actor_client_id` / `actor_user_id`, `created_at`, `updated_at`, `completed_at`, `reverted_at` | Unique parsial `(solution_id, source_instance, company_ref)` dan `(solution_id, company_id)` untuk status `applied`/`completed`: satu impor live per company, dari sisi sumber maupun platform |
| `solution_import_runs` | `import_id`, `run` (urut), `bundle_hash`, `schema_version`, `exported_at`, `counts` JSONB, `warnings` JSONB (path + kode, tanpa nilai), `actor_*`, `created_at` | PK `(import_id, run)`. Riwayat run yang menulis (replay tidak dicatat, jadi tanpa kolom `replay`); tidak menyimpan isi bundle |
| `external_refs` | `solution_id`, `source_instance`, `entity_type` (`company`/`branch`/`role`/`user`/`assignment`, CHECK), `external_ref`, `platform_id`, `origin` (`created`/`matched`, CHECK), `identity_hash`, `applied_hashes` JSONB, `import_id`, `created_at`, `updated_at` | PK `(solution_id, source_instance, entity_type, external_ref)`; unique `(solution_id, source_instance, entity_type, platform_id)` (satu entitas platform tidak bisa dipetakan dua ref). `identity_hash` (SHA-256, agar identifier tidak tersalin) dan `applied_hashes` (hash per field) dipakai bagian 5. Ref penugasan = turunan deterministik `user_ref|role|scope_values` |

Kolom `users.password_hash` sudah ada; tidak perlu kolom baru untuk hash impor.

## 8. Fase pengerjaan platform

Setiap fase berakhir dengan kode yang bisa di-merge ke `main` sendiri: test hijau (`make dev-test`, `make dev-lint`), dokumen fase itu diperbarui, dan tidak ada endpoint setengah jadi yang terbuka. Endpoint baru baru didaftarkan di router pada fase yang juga membawa handler test-nya.

Nama paket: `solutionimport` (`import` adalah kata kunci Go). Konteks domain = `solutionimport`, prefix kode galat domain `DOMAIN_SOLUTION_IMPORT_*`, galat API `IMPORT_*` (4.5).

```
F0 Keputusan & kontrak ──▶ F1 Decoder & validator ──▶ F2 Data & prasyarat ──▶ F3 Apply (create, run pertama)
                                                                                     │
                                                                                     ▼
                                                     F6 Mode merge ◀── F4 Idempotensi & jalan ulang ──▶ F5 Dry run & fingerprint
                                                          │                          │
                                                          └──────▶ F7 Siklus hidup (complete/revert/riwayat) ◀┘
                                                                                     │
                                                                                     ▼
                                                                    F8 Console & dokumentasi ──▶ F9 Uji kontrak E2E
```

| Fase | Isi | Prasyarat | Ukuran |
|---|---|---|---|
| F0 | Keputusan dan kontrak (dokumen saja) | — | S |
| F1 | Decoder ketat, kanonisasi, validator murni | F0 | M |
| F2 | Migrasi, repository, prasyarat di domain lain | F1 | M |
| F3 | `apply` mode `create` untuk run pertama + endpoint | F2 | L |
| F4 | Idempotensi: replay, menyamakan, kunci, penangkal R2–R8, R17 | F3 | L |
| F5 | Dry run + `plan_fingerprint` | F4 | M |
| F6 | Mode `merge` + `existing_accounts` | F4 | M |
| F7 | `complete`, `revert`, riwayat, refs | F4 (revert merge: F6) | M |
| F8 | Console + dokumentasi integrasi | F5, F7 | M |
| F9 | Uji kontrak end-to-end dengan klien referensi dan data besar bangkitan | F5, F7 | M |

### F0 — Keputusan dan kontrak

Tujuan: bentuk data dikunci **sebelum** ada kode dan dipublikasikan sebagai kontrak platform.

| # | Pekerjaan |
|---|---|
| F0.1 | Jawab Q1–Q6 (bagian 10); pindahkan jawabannya ke bagian 2 dan `docs/decisions.md` |
| F0.2 | Tetapkan angka batas 4.4 sebagai batas platform (ukuran body, jumlah per bagian, waktu kunci), dengan dasar uji beban F9 |
| F0.3 | `docs/reference/import-bundle.v1.schema.json` (JSON Schema 2020-12): semua field 4.2, `additionalProperties: false`, `ref` bertipe string, pola waktu RFC 3339 ber-offset, enum tertutup |
| F0.4 | Fixture di `internal/testhelper/fixtures/import/`: `valid/minimal.json`, `valid/full.json`, `valid/merge.json`, dan satu file per galat di `invalid/` (`unknown_field`, `duplicate_key`, `ref_number`, `ref_unknown`, `plaintext_password`, `bad_hash`, `time_no_offset`, `nul_byte`, `identifier_duplicate_normalized`, `owner_missing`, …). Nama file = kode galat yang diharapkan |
| F0.5 | `docs/domain/solution-import.md`: alur, kontrak, idempotensi (bagian 5), siklus hidup. Plan ini tetap sebagai catatan pengerjaan |

Selesai bila: skema, fixture, dan dokumen domain di-commit; keputusan tercatat; angka batas terisi. Masukan solution yang datang kemudian ditangani lewat versi skema (perubahan tidak kompatibel = `schema_version` baru).

**Hasil F0 (2026-12-14):**

- F0.1: Q1–Q6 dijawab (bagian 10), dicatat di `docs/decisions.md` bagian "Impor solution".
- F0.2: batas 4.4 ditetapkan sebagai batas platform (plus permission per role 5.000, owner 100); ditinjau ulang di F9.
- F0.3: `docs/reference/import-bundle.v1.schema.json`. Aturan format sama dengan value object platform: code cabang `^[A-Z0-9][A-Z0-9._-]*$`, code role `^[a-z][a-z0-9_-]*$`, permission, scope type, slug, plan, siklus. Kunci `email`/`phone`/`username` wajib ada (boleh `null`, minimal satu terisi); `trialing` mewajibkan `trial_ends_at` dan `current_period_end: null`, `active` mewajibkan `current_period_end`.
- F0.4: 4 fixture sah dan 44 tidak sah di `internal/testhelper/fixtures/import/` (20 tahap skema, 4 decoder, 20 validator) dengan `manifest.json`. Diperiksa dengan `jsonschema` 2020-12: fixture sah lolos, fixture tahap skema gagal di path yang dimaksud, fixture tahap decoder/validator lolos skema. Hash `$2y$`/`$2a$`/`$2b$` dibuat PHP dan diverifikasi `password_verify`.
- F0.5: `docs/domain/solution-import.md`, ditautkan dari `docs/README.md`.

### F1 — Decoder ketat, kanonisasi, validator murni

Tujuan: semua yang bisa diputuskan **tanpa DB** ditolak di sini, dengan path dan kode yang tepat.

| # | Pekerjaan | Lokasi |
|---|---|---|
| F1.1 | Kode galat domain + key terjemahan | `internal/domain/solutionimport/constant/`, `locales/{en,id}.json` |
| F1.2 | VO `Bundle` v1 (struct per bagian 4.2) dan `Decode(r io.Reader) (Bundle, []FieldError)`: tolak kunci ganda (scan token `json.Decoder` sebelum decode), `DisallowUnknownFields`, `schema_version`, batas ukuran jumlah 4.4, UTF-8 sah, tanpa NUL/kontrol, trim + NFC (`golang.org/x/text/unicode/norm`), waktu ber-offset → UTC | `internal/domain/solutionimport/valueobject/bundle.go` |
| F1.3 | Bentuk kanonik + `Hash()` (SHA-256 dari JSON terurut setelah normalisasi; urutan array dipertahankan kecuali yang tidak bermakna: `owners`, `active_branches` diurutkan) | `valueobject/bundle_hash.go` |
| F1.4 | `service.BundleValidator.Validate(b) []FieldError`: ref unik per jenis, rujukan internal (owner, assignment → user/role/branch), identifier minimal satu + normalisasi lewat `user/service.Identifiers` + duplikat pasca-normalisasi, format bcrypt (prefix `$2a$/$2b$/$2y$`, cost 4–31, panjang 60), owner `active`, assignment hanya untuk user `active`/`suspended`, aturan periode langganan. Galat diurutkan path | `internal/domain/solutionimport/service/bundle_validator.go` |
| F1.5 | Turunan ref penugasan deterministik (`user_ref|role|scope_values` terurut) | `valueobject/assignment_ref.go` |

**Hasil F1 (2026-12-14):** `internal/domain/solutionimport/{constant,valueobject,service}`, `internal/testhelper/import_fixtures.go`, terjemahan `DOMAIN_SOLUTION_IMPORT_*` dan `import.<KODE>` di `locales/{en,id}.json`, `golang.org/x/text` menjadi dependensi langsung.

- Decoder membangun pohon dari token JSON (kunci ganda terdeteksi; angka tetap `json.Number`), lalu memeriksa aturan skema dan mengumpulkan semua galat dengan path persis. Nilai berpola (code, slug, uuid, zona waktu) harus persis tanpa normalisasi; teks bebas di-trim + NFC dan ditolak bila berisi karakter kontrol C0/DEL/C1. Galat tingkat request: `MALFORMED` (sintaks, data sesudah objek, kedalaman > 16), `SCHEMA_UNSUPPORTED` (juga untuk versi berupa angka), `TOO_LARGE` (body > 10 MiB atau bagian utama melewati batas, diperiksa sebelum isi).
- Validator memakai value object user (`NewEmail`, `NewPhone`, `NewUsername`) sehingga duplikat dihitung setelah normalisasi yang sama dengan login. Kelengkapan `scope_values` diperiksa untuk role di bundle; role `system_code` diserahkan ke F3. Aturan periode disamakan dengan entity subscription: untuk `active`, `trial_ends_at` (trial yang sudah terpakai) boleh kapan pun.
- `Bundle.Hash()` (kanonik: hasil decode, `owners`/`active_branches` diurutkan) dan `Assignment.AssignmentRef()` (label tidak ikut, nilai custom di-escape).
- Fixture `ref_duplicate` diperbaiki agar tidak memutus rujukan lain (duplikat kini di `branches[2].ref`).
- Test: 4 + 44 fixture lewat manifest (setiap fixture tidak sah menghasilkan tepat satu galat yang diharapkan), normalisasi, galat terkumpul dan urutan path alami, galat tingkat request, hash kanonik, ref penugasan, hash `$2y$`/`$2a$`/`$2b$` dibaca `bcrypt` Go, semua kode punya terjemahan, kode di manifest dikenal. Coverage: constant 100 %, service 97,6 %, valueobject 91,6 %. `go vet` bersih; `make dev-lint` hanya melaporkan temuan lama di `solution_branch_usecase.go:119`.

Test: table-driven yang memuat **setiap** fixture F0.4 (`valid/*` tanpa galat, `invalid/<code>.json` menghasilkan tepat kode itu); hash stabil terhadap urutan kunci objek dan spasi; `bcrypt.CompareHashAndPassword` membaca hash `$2y$` dari Laravel (fixture hash dibuat `password_hash()` PHP / `htpasswd -B`, tanpa data nyata). Selesai bila: semua fixture lulus, coverage paket ≥ 90 %.

### F2 — Data dan prasyarat di domain lain

Tujuan: tabel, repository, dan kemampuan kecil yang belum ada di domain lain, tanpa endpoint.

| # | Pekerjaan | Lokasi |
|---|---|---|
| F2.1 | Migrasi `make dev-migrate-create NAME=create_solution_imports`: `solution_imports`, `solution_import_runs`, `external_refs` (bagian 7), CHECK enum, unique parsial, FK ke `solutions`/`companies`; `down` membalik semuanya | `internal/migrations/` |
| F2.2 | Entity `Import` (status + transisi `Apply`/`Complete`/`Revert`, menolak transisi tidak sah) dan `ExternalRef` | `internal/domain/solutionimport/entity/` |
| F2.3 | Interface repository: `ImportRepository` (`FindByKeyForUpdate`, `Save`, `Update`, `AppendRun`, `LastRun`), `ExternalRefRepository` (`FindMany(instance, type, refs)`, `FindByPlatformID`, `Upsert`, `DeleteByImport`) | `internal/domain/solutionimport/repository/` |
| F2.4 | Implementasi + query riwayat/refs berpaginasi; 23505 → `CodeImportRefConflict`, 23503 → kode yang sesuai | `persistence/postgres_solution_import_repository.go`, `postgres_solution_import_query.go` |
| F2.5 | Kunci impor: `pg_advisory_xact_lock(hashtext(solution|instance|company_ref))` dengan `lock_timeout` 30 detik | sama |
| F2.6 | Prasyarat domain lain: `PlanRepository.FindByCode(solutionID, code)`; jalur simpan user dengan hash impor (`entity.User` konstruktor `NewImportedUser` yang menerima hash tervalidasi; tidak menulis `password_history`); periksa `Identifiers` menyediakan `Key` untuk pencocokan massal (`FindMany` bila perlu, agar tidak N+1) | `domain/plan`, `domain/user`, persistence terkait |

Test: `internal/infrastructure/persistence/*_test.go` untuk repository (unique parsial, advisory lock dua koneksi, `FindMany`), unit test transisi entity. Selesai bila: `make dev-migrate` + `down` bersih di DB kosong dan DB dev.

Hasil F2 (2026-12-14):
- Migrasi `20261214025358_create_solution_imports`: tiga tabel bagian 7 + trigger `updated_at`; tercatat di [database](../reference/database.md#solution_imports).
- Penyesuaian dari rancangan: `identity_key` → `identity_hash` (SHA-256, PII tidak tersalin ke tabel ref); `applied_hash` → `applied_hashes` JSONB per field (R7 bekerja per field, bukan per entitas); `solution_import_runs` tanpa kolom `replay` (replay tidak menulis run). Transisi entity: `RecordRun`/`Complete`/`Revert` (`Complete`/`Revert` idempotent, mengembalikan "berubah"); `EnsureCanRun` menolak completed/reverted/bundle basi.
- Repository: `ImportRepository` (`Lock`, `FindLiveByKey`, `FindByID`, `FindByIDForUpdate`, `Save`, `Update`, `AppendRun`, `LastRun`), `ExternalRefRepository` (`FindMany`, `FindByImport`, `Upsert`, `Delete`, `DeleteByImport`). `Lock` = `pg_advisory_xact_lock(hashtextextended(...))` dengan `lock_timeout` lokal (default 30 detik, dipulihkan setelahnya), 55P03 → `IMPORT_IN_PROGRESS`, di luar transaksi → `REQUIRES_TX`. `Upsert` menolak ref yang berganti `platform_id` dan entitas yang sudah punya ref lain → `REF_CONFLICT`.
- Query berpaginasi (riwayat, refs) dipindah ke F7 bersama endpointnya. `FindByPlatformID` tidak dibuat (cukup unique constraint).
- Prasyarat: `PlanRepository.FindByCodeForShare`, `UserRepository.FindByIdentifiers` (satu query untuk semua identifier bundle). `NewImportedUser` tidak perlu: `entity.NewUser` sudah menerima hash; usecase F3 cukup tidak menulis `password_history`.
- Test: unit entity; persistence (unique parsial + pakai ulang setelah revert, advisory lock dua koneksi, nomor run, konflik ref, plan terhapus, pencarian identifier).

### F3 — Apply mode `create`, run pertama

Tujuan: satu company standalone bisa diimpor sekali, lengkap dan atomik. Jalan ulang belum didukung: bundle kedua untuk kunci yang sama → 409 sementara (`IMPORT_IN_PROGRESS`/`IMPORT_ALREADY_COMPLETED`), diganti F4.

| # | Pekerjaan | Lokasi |
|---|---|---|
| F3.1 | Scope `org:import` di `solutionclient/constant` (tidak termasuk default), validasi form client | `internal/domain/solutionclient/constant/` |
| F3.2 | `ImportUseCase` dengan `ImportDeps` (Tx, repo impor, company, branch, role, permission resolver, user, member, assignment, `CompanyAdminGranter`, `SeatGuard`, solution branch, `SubscriptionUseCase`, outbox, audit, clock) | `internal/app/usecase/solutionimport/solution_import_usecase.go` |
| F3.3 | `Apply` langkah tetap: kunci impor → `LockCatalog` (share) → validasi DB (katalog/`ResolvePermissions`, scope type, plan `FindByCode` + `FindByIDForShare`, slug, identifier yang ada, gate) → company → cabang → role custom + permission → user/member → owner (`GrantCompanyAdmin`) → `SeatGuard.Reserve` + penugasan → langganan (`lockForCreate`, `create`) → cabang aktif → `external_refs` → run → event + audit. Satu `WithTx` | sama, `helpers.go` |
| F3.4 | Event: payload event yang ada diberi `origin`, `import_id` (tanpa mengubah konsumen lama); event baru `company.imported` di `webhook/constant`, `entryOf` audit, routing ke solution pengimpor | `domain/webhook/constant`, `usecase/audit/outbox.go`, `postgres_webhook_repository.go` (`eventRoutedToSolution`) |
| F3.5 | DTO + handler + route `POST /solutions/{sid}/imports`, `GET /solutions/{sid}/imports/{id}`; batas body 10 MiB; galat 422 `IMPORT_INVALID` berbentuk daftar `{path, code}` (bentuk baru di `httperror`, envelope tetap) | `app/dto/solution_import_dto.go`, `handler/api/solution_import_handler.go`, `router/solution_import_routes.go`, `bootstrap.go` |
| F3.6 | `GET /import-schemas/1` menyajikan file skema F0.3 (embed) | sama |

Test (`solution_import_handler_test.go`): `Unauthenticated`, `Forbidden` (tanpa `org:import`, solution lain, user biasa), `InvalidPayload` (setiap fixture `invalid/*` lewat HTTP → path + kode), `TooLarge`, `Duplicate` (slug eksplisit, identifier sudah ada → `invited`), sukses `valid/full.json` (cek SQL: jumlah baris per tabel, `external_refs`, member status, `company_admin` + role solution ber-`grant_to_company_admin`, langganan dengan periode bundle, cabang aktif), login `POST /auth/login` dengan password asli dari hash `$2y$`, event ber-`origin`, satu audit ringkasan, atomik (galat di langkah terakhir → nol baris di semua tabel). Selesai bila: semua hijau, `docs/reference/api.md` memuat dua endpoint.

Hasil F3 (2026-12-14):
- Endpoint `POST /solutions/{sid}/imports` (201 baru, 200 replay), `GET …/imports/{id}`, `GET /import-schemas/{version}` (skema di-embed di `domain/solutionimport/schema`, diuji sama dengan salinan docs). Scope `org:import` di katalog scope client dan console.
- Jalur impor di domain lain, tanpa menduplikasi aturan: `organization.ImportWriter` (company/cabang/akun+member tanpa `password_history`), `RoleUseCase.CreateCompanyRoleForImport`, `AuthzUseCase.AssignForImport` (kunci member, gate, `Seats.Reserve`), `SubscriptionUseCase.CreateForImport` (`lockForCreate` → `createWith`, `Fill` cabang hanya bila `active_branches` kosong). Prasyarat baru: `SolutionRepository.ShareCatalog`, `CompanyRepository.SlugsWithPrefix`.
- `origin`/`import_id` lewat context (`port.WithEventOrigin`), digabungkan outbox Postgres ke payload objek tanpa menimpa key. `company.imported` ber-`solution_id` sehingga routing yang ada sudah mengirimnya hanya ke solution pengimpor; `eventRoutedToSolution` tidak diubah.
- Keputusan baru: impor tidak mengirim email (aktivasi/undangan); akun lama berstatus `inactive` di bundle tidak dibuatkan keanggotaan; minimal satu owner `active`; slug turunan dari nama dengan akhiran; `actor_client_id` dicari dari `client_id` token. Sementara sampai fasenya: bundle berbeda → 409 `IMPORT_IN_PROGRESS` (F4), `merge` → 422 (F6). Pemeriksaan lisensi `on_prem` menunggu tabel lisensi.
- Test handler 16 skenario (termasuk setiap fixture invalid lewat HTTP, atomik, replay, akun lama, slug turunan, login dengan hash `$2y$`, event ber-`origin`, satu audit ringkasan). Panduan integrasi `web/content/docs` ditunda ke F8.

### F4 — Idempotensi dan jalan ulang

Tujuan: bagian 5 berlaku penuh. Ini fase terpenting; kontrak tidak boleh dipublikasikan untuk dipakai solution sebelum fase ini selesai.

| # | Pekerjaan |
|---|---|
| F4.1 | Replay (ID2): hash sama dengan run terakhir → kembalikan hasil run terakhir tanpa tulis/event; `replay: true` |
| F4.2 | `exported_at` mundur → `IMPORT_STALE` (R8) |
| F4.3 | Menyamakan per entitas (ID3): pemetaan ref → entitas lewat `external_refs`, hasil `created`/`updated`/`unchanged` |
| F4.4 | `identity_hash` (R5): beda → `REF_IDENTITY_CHANGED` untuk seluruh impor |
| F4.5 | `applied_hashes` per field (R7): field hanya ditulis bila nilai platform = nilai impor terakhir; selain itu `keep_platform` + peringatan |
| F4.6 | Entitas hilang dari bundle → `missing_kept` (ID5); penugasan milik impor disamakan penuh lewat `EnsureNotLast` untuk `company_admin` (R23) |
| F4.7 | Entitas terpetakan yang sudah dihapus/ditutup di platform → `REF_PLATFORM_GONE` (R17) |
| F4.8 | Event hanya untuk perubahan nyata (ID8); run `unchanged` tetap dicatat di `solution_import_runs` |
| F4.9 | Konkurensi (R3): request kedua menunggu kunci lalu berjalan sebagai jalan ulang; 23505 pada `external_refs` diulang sekali sebagai jalan ulang |

Test: `TestImport_Apply_SameBundleThreeTimes` (jumlah baris, event, audit identik setelah run 1), `TestImport_Apply_RetryAfterTimeout_NoDuplicate`, `TestImport_Apply_ConcurrentSameCompany` (dua goroutine), `TestImport_Apply_RefReused_Rejected`, `TestImport_Apply_PlatformEditKept`, `TestImport_Apply_StaleBundle`, `TestImport_Apply_EntityMissingKept`, `TestImport_Apply_AssignmentsConverge`, `TestImport_Apply_PlatformGone`, `TestImport_Apply_LastOwnerProtected`. Selesai bila: semua risiko R1–R25 punya test yang dirujuk namanya (bagian 5.3) atau dicatat sebagai tanggung jawab solution (R21).

Hasil F4 (2026-12-14):
- `ImportUseCase.rerun`: replay bila hash sama; selain itu `EnsureCanRun` (completed → 409, `exported_at` mundur → `IMPORT_STALE`) lalu applier yang sama dengan run pertama dalam mode jalan ulang (`solutionimport/rerun.go`). Kontrak "bundle berbeda → 409 sementara" dari F3 dihapus.
- Pemetaan dimuat dari `external_refs` milik impor (`FindByImport`); ref yang dipetakan impor lain di instance yang sama tetap ditolak `Upsert` (409). Company dikunci (`ImportWriter.LockCompany`), role terpetakan dikunci (`RoleUseCase.LoadCompanyRoleForImport`, permission dipetakan id → code).
- R7 per field (`applier.field`): tulis hanya bila nilai platform = hash impor terakhir; berbeda → `IMPORT_PLATFORM_CHANGED_KEPT`. Hash identitas user kini dari identifier bundle (sebelumnya akun platform untuk akun yang ditautkan) dan `member_status` disimpan juga untuk akun yang ditautkan, dengan `inactive` = tanpa keanggotaan.
- Jalur domain baru: `ImportWriter.UpdateCompany/UpdateBranch/MemberForUpdate/SaveMemberStatus` (`saveMemberStatus` dipakai bersama `CompanyMemberUseCase.saveStatus`), `RoleUseCase.UpdateCompanyRoleForImport`, `AuthzUseCase.RevokeForImport`.
- Keputusan baru (lihat [decisions](../decisions.md#impor-solution)): akun tidak diubah jalan ulang; owner hanya ditambah; langganan dibuat sekali lalu dikelola platform; `active_branches` hanya menambah; penugasan milik impor yang dicabut di platform tidak dibuat ulang; transisi member tanpa override; perubahan status yang menghentikan akses dijalankan sesudah owner.
- F4.9: 23505 pada `external_refs` tidak perlu diulang. Advisory lock membuat request kedua menunggu lalu membaca impor pertama (replay / jalan ulang); 23505 hanya mungkin dari impor lain dan memang konflik (409).
- Test handler bertambah 12 (total 28). Pemetaan risiko (5.3):

| Risiko | Bukti |
|---|---|
| R1 | `TestImport_Apply_Atomic` |
| R2 | `TestImport_Apply_RetryAfterTimeout_NoDuplicate`, `TestImport_Apply_SameBundleThreeTimes` |
| R3 | `TestImport_Apply_ConcurrentSameCompany` (juga `-race`), `TestImportRepository_LockBlocksSameKey` |
| R4 | `TestImport_Apply_RefsScopedByInstance` |
| R5 | `TestImport_Apply_RefReused_Rejected` |
| R6 | fixture `email/phone/username_duplicate_normalized`, `TestExternalRefRepository_UpsertFindDelete` (konflik ref) |
| R7 | `TestImport_Apply_PlatformEditKept` |
| R8 | `TestImport_Apply_StaleBundle`, `TestImport_RunRules` |
| R9, R10 | `TestImport_Apply_ExistingAccount` |
| R11 | fixture `*_duplicate_normalized`, `TestDecodeBundle_Normalization` |
| R12 | fixture `duplicate_key`, `ref_number`; `TestDecodeBundle_InvalidFixtures` |
| R13, R14 | fixture `text_*`, `time_without_offset` |
| R15 | fixture `password_*`, `plaintext_password`; login di `TestImport_Apply_Success`; `TestFixtureHashes_ReadableByGoBcrypt` |
| R16 | Validasi ulang di transaksi berkunci (`TestImport_Apply_Atomic`); `TestImport_Apply_PlanChanged` (F5) |
| R17 | `TestImport_Apply_PlatformGone` |
| R18 | Urutan kunci tetap (bagian 6, `docs/domain/solution-import.md#penerapan`); tidak ada test deadlock |
| R19 | `TestImport_Apply_Success` (origin), `TestImport_Apply_RerunUnchanged_NoEvents` (ID8) |
| R20 | `TestImport_Apply_Replay` (refs lengkap), `TestImport_Refs_Success` |
| R21 | Tanggung jawab solution (bagian 9) |
| R22 | fixture `assignment_user_not_active`, `assignment_branch_inactive`, `active_branch_inactive` |
| R23 | `TestImport_Apply_LastOwnerProtected`, `TestImport_Apply_OwnerWouldBeInvited`, `TestImport_Apply_MemberStatusSynced` |
| R24 | Galat hanya `{path, code}` (`TestImport_Apply_InvalidPayload`); body tidak di-log |
| R25 | `TestImport_Revert_Blocked`, `TestImport_Complete_Success` (revert setelah complete 409), `TestImportRepository_HasForeignEvents` |

### F5 — Dry run dan fingerprint

| # | Pekerjaan |
|---|---|
| F5.1 | `DryRun` = jalur `Apply` dengan transaksi yang selalu di-rollback (`Transactor.WithTx` + galat sentinel `errDryRunRollback`); tanpa `solution_import_runs`, tanpa outbox (rollback), audit `RecordDetached` tanpa isi |
| F5.2 | Rencana per entitas (4.6): `Apply` mengumpulkan `PlanEntry{type, ref, action, platform_id, fields}` di setiap langkah, dipakai juga untuk respons `apply`. UUID entitas baru dikosongkan di respons dry run |
| F5.3 | `plan_fingerprint` = hash rencana; `expect_plan_fingerprint` pada `apply` → 409 `IMPORT_PLAN_CHANGED` + rencana baru |
| F5.4 | Route `POST /solutions/{sid}/imports/dry-run` |

Test: `TestImport_DryRun_NoSideEffects` (hitung semua tabel terkait + `events` + `audit_logs` sebelum/sesudah), `TestImport_DryRun_MatchesApply` (bundle baru, jalan ulang dengan perubahan, `completed`), `TestImport_DryRun_InvalidReturns200`, `TestImport_Apply_PlanChanged`. Selesai bila: rencana dry run identik dengan hasil apply di ketiga keadaan.

Hasil F5 (2026-12-14):
- `ImportUseCase.DryRun` memakai isi transaksi yang sama dengan `Apply` (`applyTx`) lalu mengembalikan galat sentinel `errDryRunRollback`, jadi transaksi selalu di-rollback. Galat bundle dipetakan ke `valid: false` (`dryRunInvalid`); galat lain tetap HTTP.
- Rencana dikumpulkan applier di setiap langkah tulis (`plan.go`), dipakai respons apply maupun dry run. `applier.field` mencatat `fields`/`kept`, sehingga rencana dan R7 tidak mungkin berbeda. `plan_fingerprint` = SHA-256 rencana tanpa id platform. Dry run mengosongkan id entitas baru (`dryRunView`).
- Penyimpangan dari rancangan: (1) `expect_plan_fingerprint` dikirim sebagai **query parameter**, bukan field bundle, karena bundle berskema ketat dan hash-nya menentukan replay; (2) dry run **tidak** menulis audit, karena operasi baca tidak diaudit di platform dan uji tanpa jejak menghitung `audit_logs`; (3) `subscription` di rencana hanya `{action, plan_code}`; perkiraan kursi (`seats`) ditunda sampai ada kebutuhan console (F8).
- `ImportRefs` kini bernilai `*string` (null untuk entitas baru pada dry run); bentuk JSON apply tidak berubah.
- Test handler bertambah 6 (total 34): `TestImport_DryRun_{Unauthenticated,Forbidden,NoSideEffects,MatchesApply,InvalidReturns200}`, `TestImport_Apply_PlanChanged`. `MatchesApply` membandingkan fingerprint, rencana tanpa id, counts, dan peringatan untuk impor baru, jalan ulang (perubahan bundle + perubahan console + cabang baru/hilang + penugasan dicabut), dan impor `completed`.

### F6 — Mode `merge`

| # | Pekerjaan |
|---|---|
| F6.1 | `target_company_id`: company `active`, token service lolos `AccessPolicy` untuk company itu, belum punya impor live dari sumber lain untuk solution yang sama |
| F6.2 | Pencocokan cabang lewat `code` (`IMPORT_BRANCH_MATCHED`, tidak diubah); user lewat `Identifiers.Key`; tidak ada pencocokan nama |
| F6.3 | `existing_accounts`: `invite` default; `activate` hanya platform admin (token service → 403) |
| F6.4 | Langganan live untuk solution itu sudah ada → `SUBSCRIPTION_LIVE_EXISTS` (bundle tidak boleh membawa `subscription`) |
| F6.5 | Penanda entitas yang dibuat vs ditautkan impor di `external_refs` (kolom `origin` `created`/`matched`) untuk revert merge F7 |

Test: merge ke company yang sudah memakai solution lain (cabang dan user yang ada tidak berubah, hanya ditautkan), `activate` oleh service ditolak, langganan live ditolak, identifier milik company lain → `invited`. Selesai bila: event ke solution lain untuk company itu hanya berisi entitas yang benar-benar baru.

Hasil F6 (2026-12-14):
- `solutionimport/merge.go`: `loadTarget` (kunci company → `AccessPolicy` → active; satu kode `TARGET_COMPANY_UNAVAILABLE`), `checkMergeBranches` (pencocokan code lewat `BranchRepository.FindByCodes`, satu query), `writeMerge` (impor + ref company `matched`, tanpa membuat company), `linkBranch`, `existingMember`. Jalan ulang: `checkMergeTarget` (mode dan company tujuan tetap, akses diperiksa ulang); cabang baru yang code-nya sudah ada ikut ditautkan.
- Entitas yang ditautkan disimpan tanpa hash field, jadi R7 tidak pernah menulisnya pada jalan ulang. `origin` (`created`/`matched`) di `external_refs` sudah ada sejak F2 (F6.5).
- Keputusan: owner diabaikan pada merge (tidak memberi `company_admin` di company yang sudah punya admin; token impor solution tidak boleh menjadi jalan pengambilalihan company); member yang sudah ada tidak diubah dan statusnya tidak disamakan; langganan opsional pada merge walau solution ber-langganan.
- Perbaikan F5: dry run merge tidak lagi mengosongkan `company_id` (company tujuan sudah ada).
- Catatan keamanan: untuk solution `open`, token service ber-`org:import` dapat menargetkan company aktif mana pun, sama dengan scope service lain (`org:write`, `users:write`) pada model akses yang ada. Scope `org:import` karena itu hanya diberikan selama masa migrasi.
- Test handler bertambah 5 (total 39): `TestImport_Merge_{Success,Forbidden,SubscriptionLive,CompanyTaken,Rerun}`. `Success` juga membandingkan dry run dengan apply dan memastikan cabang/member yang ditautkan tidak menghasilkan event.

### F7 — Siklus hidup dan riwayat

| # | Pekerjaan |
|---|---|
| F7.1 | `POST …/imports/{id}/complete` (idempotent) |
| F7.2 | `POST …/imports/{id}/revert` (platform admin, idempotent): `create` → company `closed` lewat jalur status company, member dikeluarkan lewat `saveStatus`, user hasil impor tanpa keanggotaan lain dinonaktifkan, langganan dibatalkan, `external_refs` dihapus; `merge` → hanya entitas `origin = created` dan keanggotaan/penugasan baru |
| F7.3 | `IMPORT_REVERT_BLOCKED`: ada event untuk company itu sesudah run terakhir yang bukan `origin: import` |
| F7.4 | `GET …/imports` (paginasi, filter `status`, `company_id`) dan `GET …/imports/{id}/refs` (paginasi, filter `entity_type`) |

Test: complete dua kali, revert dua kali, revert setelah complete (409), revert setelah ada aktivitas console (409), impor ulang sesudah revert membuat company baru, list/refs dengan `meta`. Selesai bila: semua endpoint 4.1 terdaftar dengan handler test.

Hasil F7 (2026-12-14):
- `solutionimport/lifecycle.go`: `Complete`, `Revert`, `List`, `Refs`. `complete` dan `revert` memuat impor, mengambil kunci impor (advisory, sama dengan apply), lalu `FindByIDForUpdate`; audit `solution_import.completed` / `solution_import.reverted` di transaksi yang sama.
- Revert memakai jalur biasa lewat method `…ForImport` di dalam transaksi revert (transactor tidak bersarang): `ImportWriter.CloseCompany` (simpan, lepas sesi, `Lifecycle.CompanyStatusChanged`, `company.updated`), `ImportWriter.DeleteBranch`, `SaveMemberStatus` (override ke `inactive`), `RoleUseCase.DeleteCompanyRoleForImport`, `AuthzUseCase.RevokeForImport`, `SubscriptionUseCase.CancelForImport`, `UserUseCase.DeactivateForImport`. Urutan kunci: impor → role company_admin → company → baris lain. Event revert diberi `origin: import` dan `import_id` impor itu.
- F7.3: `ImportRepository.HasForeignEvents` memeriksa event company sejak impor **dibuat** (bukan sejak run terakhir) yang `payload->>'import_id'`-nya bukan impor ini. Lebih ketat dari rancangan: perubahan console di antara run juga menghalangi, karena revert akan membuangnya. Event worker (trial, perpanjangan) ikut menghalangi.
- Mode merge: keanggotaan "ditambahkan impor" = ref user yang punya hash `member_status` (member yang sudah ada ditautkan tanpa hash); langganan "dibuat impor" = hash `subscription` company tidak kosong. Mengeluarkan `company_admin` aktif terakhir → `IMPORT_REVERT_BLOCKED`.
- Penyimpangan: revert **tidak** melepas pemetaan user `origin = created` (`ExternalRefRepository.ReleaseByImport`). Tanpa itu impor ulang sesudah revert gagal: akun yang dinonaktifkan dikenali sebagai akun yang sudah ada sehingga owner menjadi `invited` (`OWNER_NOT_ACTIVE`). Run pertama impor baru (`reclaim.go`) memakai kembali akun itu bila identifier bundle masih menunjuknya dan impor pemilik pemetaannya `reverted`: akun diaktifkan lagi (`UserUseCase.ReactivateForImport`) dan diperlakukan sebagai akun yang dibuat impor; pemetaan yang tidak cocok dilepas sebelum ditulis. Tanpa migrasi.
- Riwayat: `port.ImportQueryReadModel` (`postgres_solution_import_query.go`); refs tanpa hash identitas dan hash field. Respons revert pertama membawa `revert_counts`.
- Test handler bertambah 17 (total 56): `TestImport_Complete_{Unauthenticated,Forbidden,NotFound,Success}`, `TestImport_Revert_{Unauthenticated,Forbidden,NotFound,Create,Blocked,Reimport,Merge}`, `TestImport_List_{Unauthenticated,Forbidden,InvalidPayload,Success}`, `TestImport_Refs_{NotFound,Success}`. Persistence: `TestExternalRefRepository_ReleaseByImport`, `TestImportRepository_HasForeignEvents`.

### F8 — Console dan dokumentasi

| # | Pekerjaan | Lokasi |
|---|---|---|
| F8.1 | Tab "Impor" di halaman solution (platform admin): riwayat (`useListQuery`), detail run (hitungan, peringatan, galat per path), tombol revert (`useConfirm` + `typeToConfirm`), status lewat `utils/status.ts` | `web/app/pages/admin/solutions/[id]/imports*.vue`, `components/organisms/` |
| F8.2 | Scope `org:import` di form client dengan peringatan "hanya selama migrasi" | form client solution |
| F8.3 | Panduan integrasi solution: urutan bagian 3, skema, contoh, dry run, idempotensi (apa yang boleh dan tidak saat retry), kode galat | `web/content/docs/NN.impor-company.md` |
| F8.4 | `docs/reference/api.md`, `docs/reference/database.md`, `docs/domain/events-webhooks.md` (`company.imported`, `origin`), `docs/roadmap.md`, `docs/decisions.md`, `make dev-swagger` | `docs/` |

Selesai bila: alur bagian 3 bisa dijalankan dan diaudit hanya dari console + panduan.

Hasil F8 (2026-12-14):
- Console: tab **Impor** di halaman solution (`pages/admin/solutions/[solutionId]/imports.vue`): riwayat ber-filter status (`useListQuery`, URL tersinkron), aksi tandai selesai (`useConfirm`) dan revert (`danger` + `typeToConfirm` = ref company, toast berisi `revert_counts`), tautan ke company. `organisms/ImportDetail.vue`: run terakhir (status, waktu, hash bundle, jumlah per entitas, peringatan per path) dan refs berpaginasi per jenis. Label status `applied`/`completed`/`reverted` di `utils/status.ts`; tipe di `types/api.ts`.
- Form client: peringatan saat `org:import` dipilih (scope dan deskripsinya sudah ada sejak F0).
- Panduan `web/content/docs/16.impor-company.md` (persiapan, alur, bundle, akun, dry run, apply & retry, merge, status & revert, event, kode galat, checklist); `errors` dan `checklist-roadmap` digeser ke 17/18. Scope `org:import` di panduan token service, baris `IMPORT_*` di panduan error, butir checklist integrasi.
- `make dev-swagger` dijalankan (endpoint impor F3–F7 masuk OpenAPI dan `web/public/openapi.json`); roadmap L10. `database.md`, `api.md`, `events-webhooks.md`, `decisions.md` sudah diperbarui di fase sebelumnya.
- Penyimpangan: galat per path yang menolak bundle tidak ditampilkan di console karena run yang gagal tidak disimpan (aturan tanpa jejak); solution menerimanya di respons apply / dry run. Detail run menampilkan peringatan saja.

### F9 — Uji kontrak end-to-end

Tanpa solution sungguhan. Klien referensi kecil di repo ini (`scripts/import-client/` atau test Go berlabel `e2e`) yang berperilaku seperti adapter solution: membangun bundle, dry run, apply dengan `expect_plan_fingerprint`, menyimpan `refs`, retry.

| # | Skenario |
|---|---|
| F9.1 | Bundle bangkitan di batas 4.4 (mis. 1.000 cabang, 5.000 user, 20.000 penugasan): durasi apply, durasi dry run, lama kunci, ukuran memori. Hasilnya menjadi dasar angka batas F0.2 |
| F9.2 | Alur penuh bagian 3: dry run → apply → `refs` → `complete`; login user hasil impor dengan password asli; SSO console ke solution uji |
| F9.3 | Retry: koneksi diputus setelah commit lalu kirim ulang (replay); dua klien bersamaan; bundle lama setelah bundle baru (`IMPORT_STALE`) |
| F9.4 | Jalan ulang dengan perubahan di console di antaranya (`keep_platform`); revert lalu impor ulang; `complete` lalu bundle berbeda 409 |
| F9.5 | Mode `merge` ke company yang sudah memakai solution lain, dengan webhook solution lain tercatat (hanya entitas baru yang terkirim) |

Selesai bila: semua skenario lulus dan tercatat di `docs/domain/solution-import.md`; angka batas final.

Hasil F9 (2026-12-14):
- Klien referensi `internal/testhelper/importclient` (`client.go`: dry run, apply dengan fingerprint, retry byte yang sama, refs berhalaman, complete/revert; `generate.go`: bundle bangkitan deterministik) dan suite `solution_import_e2e_test.go` (build tag `e2e`, HTTP sungguhan lewat `httptest.NewServer`). F9.1–F9.5 lulus; hasil dan perintahnya di [domain: Uji kontrak](../domain/solution-import.md#uji-kontrak).
- Pengukuran pertama F9.1 di batas penuh: apply 77 detik, dry run 83 detik. Penyebabnya penugasan sekitar 4 ms per baris. Optimasi: `AuthzUseCase.AssignForImport` menerima `ImportAssignState` per run. Kunci member, gate dan role (`roleForAssign`), kursi per user per solution, dan role terkunci beserta scope_type, permission, dan status company_admin-nya (`prepareRole`) dimuat sekali per transaksi. Jalur pemberian biasa memakai `prepareRole` + `assignPrepared` yang sama, perilakunya tidak berubah. Hasil: apply 33 detik, dry run 34 detik, puncak heap 93 MiB.
- Angka batas F0.2 final tanpa perubahan. Direkomendasikan timeout baca proxy/klien ≥ 120 detik untuk endpoint impor; platform sendiri tidak memasang timeout request.
- Penyimpangan: klien referensi ditaruh sebagai paket Go di `internal/testhelper/importclient`, bukan `scripts/import-client/`, agar dipakai langsung oleh test `e2e`.

**Tambahan setelah F9 (2026-12-14): hash Argon2id.** Ditemukan saat menyusun [handoff HR](../handoff/import-hr-system.md): HR menyimpan password sebagai Argon2id, sehingga K8 (bcrypt saja) memaksa semua user HR reset. Kontrak v1 diperluas tanpa versi baru (tambahan nilai, bundle lama tetap sah):
- `password.algorithm` menerima `argon2id` dengan hash format PHC versi 19. Batas parameter m 8.192–131.072 KiB, t 1–10, p 1–16, salt 8–64 byte, key 16–64 byte. Parser di `user/valueobject.ParseArgon2id`, dipakai decoder impor dan verifikasi login.
- `crypto.BcryptHasher.Verify` mengenali `$argon2id$` (hash di luar batas ditolak tanpa dihitung). `Hash` tetap bcrypt, jadi password berikutnya disimpan bcrypt. Tidak ada rehash otomatis saat login: sejalan dengan Q1, hash impor sah sampai user mengganti password.
- Skema (`allOf` per algoritma), salinan embed, fixture `valid/argon2id.json` dan `invalid/password_argon2id_params.json` (tahap decoder). `password_algorithm_unknown.json` kini memakai `scrypt`.
- Test: `TestParseArgon2id_*`, `TestBcryptHasher_VerifyArgon2id` (hash Go dan PHP `password_hash(PASSWORD_ARGON2ID)`), `TestImport_Apply_Argon2idPassword` (impor, login dengan password asli, ganti password menjadi bcrypt).

## 9. Di luar cakupan: plan per solution

Setiap solution yang akan memindahkan company standalone ke platform membuat plan sendiri (mis. lanjutan [plan ERP-POS](erp-pos-integration.md), plan HR), setelah kontrak dipublikasikan (F1 untuk validasi offline lewat skema dan fixture, F5 untuk dry run, F7 untuk complete/revert). Platform tidak menunggu plan solution untuk menyelesaikan F0–F9.

Yang diharapkan kontrak dari setiap adapter solution, dan harus dijawab plan solution itu:

| # | Kewajiban adapter | Rujukan kontrak |
|---|---|---|
| S1 | Membangun bundle v1 yang lolos skema; memetakan role sistem lokal ke `owners` / `system_code`, role custom ke `roles` dengan `scope_type`, penugasan per cabang ke `scope_values` | 4.2 |
| S2 | `ref` = primary key lokal yang tidak pernah berubah, sebagai string; `source.instance` tetap per server; `exported_at` dari jam server, ber-offset | 4.2, ID1, R5, R8 |
| S3 | Selalu dry run dulu, apply dengan `expect_plan_fingerprint`; retry = kirim ulang bundle yang sama, bukan bundle baru dengan ref lain | 4.6, ID2, R2 |
| S4 | Membekukan tulis user/role/cabang company selama impor | R21 |
| S5 | Menyimpan `refs` sebelum memproses event; melewati event ber-`origin: import` miliknya | R19, R20 |
| S6 | `complete` lalu menyalakan mode dikelola platform; atau `revert` lalu mematikannya | 3, 4.3 |
| S7 | Menyelesaikan data yang tidak memenuhi kontrak sebelum ekspor (identifier kosong, email ganda) | Q2, Q3 |

Handoff per solution (pemetaan data, alur, keputusan terbuka): [ERP-POS](../handoff/import-erp-pos.md), [HR System](../handoff/import-hr-system.md).

Catatan untuk ERP-POS: kode tulis-terus lama (`PlatformUserService`, `PlatformRoleService`, M1/M2) tidak perlu diperbaiki karena impor tidak memakainya, dan PL1 (`password_hash`) tertutup oleh kontrak ini.

## 10. Pertanyaan (dijawab 2026-12-14)

| # | Pertanyaan | Jawaban |
|---|---|---|
| Q1 | Hash password impor sah selamanya, atau wajib ganti password pada login pertama? | Sah selamanya; kebijakan password berlaku saat ganti berikutnya |
| Q2 | Akun yang identifier-nya sudah ada di platform masuk sebagai apa? | `invited` (default); `activate` hanya platform admin. Sejalan dengan keputusan B4 |
| Q3 | User tanpa identifier sah | Ditolak validasi; solution mengisi `username` turunan sebelum ekspor |
| Q4 | Job asinkron untuk company di atas batas 4.4? | Tidak di v1; sinkron dengan batas ukuran |
| Q5 | Revert setelah ada aktivitas di platform | Ditolak (`IMPORT_REVERT_BLOCKED`); perbaikan manual oleh platform admin |
| Q6 | Mode `on_prem`: impor ikut penolakan tulis saat lisensi `read_only`/`invalid`? | Ya, ikut aturan 8.6 |

## 11. Selesai bila

- Skema v1 dan fixture dipublikasikan; semua fixture lulus di validator platform.
- F0–F8 selesai sesuai kriteria tiap fase, dengan handler test hijau.
- Uji kontrak F9 lulus: alur penuh dengan klien referensi, user hasil impor login dengan password asli. Rencana dry run sama persis dengan hasil apply, dan dry run tidak meninggalkan jejak data. Apply diulang 3× tanpa perubahan data maupun event; apply dengan bundle diperbarui hanya mengubah selisihnya; revert lalu impor ulang berhasil; `complete` lalu bundle identik 200, bundle berbeda 409.
- Roadmap dan keputusan dicatat.
