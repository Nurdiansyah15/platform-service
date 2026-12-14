# Plan Impor Solution Standalone ke Platform

Status: **disusun 2026-12-14**; belum dikerjakan · Dasar: platform `main` `5ddc30b`

Arah sebaliknya dari init yang sudah ada. Selama ini company **lahir di platform** (console), lalu solution membuat salinannya saat pertama dibuka (POS: `PlatformCompanyProvisioner`, plan [ERP-POS](erp-pos-integration.md) A4; HR: pemetaan company → tenant). Plan ini menangani kasus sebaliknya: company yang **sudah berjalan di solution standalone** (POS Web, POS Local, HR lama, solution berikutnya) dengan cabang, user, role, dan password sendiri, lalu **dipindah ke platform**. Setelah pindah, platform menjadi sumber kebenaran dan solution kembali ke pola cermin yang sudah ada.

Inti plan: platform menerima **satu dokumen impor per company** dengan bentuk yang dikunci (skema berversi, ketat, terdokumentasi), memvalidasinya seluruhnya sebelum menulis apa pun, lalu menerapkannya dalam **satu transaksi**. Solution tidak lagi memutar ulang puluhan panggilan tulis-terus (`POST /users`, `PUT /permissions`, `role-assignments`, …) yang bisa gagal di tengah jalan.

## 1. Mengapa bukan endpoint yang sudah ada

| Masalah dengan merangkai endpoint biasa | Akibat |
|---|---|
| Tidak atomik: 500 user + 40 role + 900 penugasan = ratusan request | Gagal di tengah meninggalkan company setengah jadi; impor ulang menabrak 409 |
| `POST /companies` tidak boleh dengan token service | Solution tidak bisa membuat company tanpa platform admin di console |
| `POST /companies/{id}/users` hanya menerima password mentah | Password lama hilang; semua user harus reset (PL1 di plan ERP-POS) |
| Tidak ada tempat menyimpan id lokal solution | Pemetaan id lokal ↔ id platform hanya ada di solution; tidak bisa diaudit atau dipulihkan dari platform |
| Kontrak tulis-terus POS sudah usang (M1, M2 di plan ERP-POS) | Setiap solution menebak sendiri bentuk data; platform hanya tahu saat request ditolak satu per satu |
| Event per baris langsung terkirim ke webhook solution yang sedang mengimpor | Solution menerima gema datanya sendiri di tengah impor |

## 2. Keputusan (usulan, dikunci di I0)

| # | Keputusan | Alasan |
|---|---|---|
| K1 | Satu **bundle impor** per company, format JSON, skema berversi (`schema_version: "1"`). Satu-satunya jalur solution → platform untuk data organisasi; tulis-terus lama tidak dipakai untuk impor | Platform pasti tahu bentuk data yang diterima; satu tempat validasi |
| K2 | Skema **ketat**: field tak dikenal ditolak (`DisallowUnknownFields`), enum tertutup, versi tak dikenal 422 `IMPORT_SCHEMA_UNSUPPORTED`. JSON Schema dipublikasikan dan menjadi kontrak resmi | Kesalahan solution terlihat saat validasi, bukan saat data sudah salah tersimpan |
| K3 | Di dalam bundle semua rujukan memakai **`ref` lokal solution** (string, mis. id integer POS `"17"`), bukan UUID platform. Platform yang mengurai ref, menyimpan pemetaannya, dan mengembalikannya | Solution tidak perlu tahu id platform sebelum impor; pemetaan dapat diaudit |
| K4 | **Validasi penuh dulu, tulis kemudian.** Semua kesalahan dikumpulkan sekaligus dengan path JSON (`users[3].email`) dan kode. Satu kesalahan = tidak ada yang ditulis | Tidak ada keadaan setengah jadi |
| K5 | Penerapan **atomik** dalam satu `Transactor.WithTx`, dengan batas ukuran (bagian 4.4). Di atas batas: 413, dipecah tidak didukung di v1 | Company standalone terbesar yang diketahui jauh di bawah batas; job asinkron baru dibuat bila dibutuhkan |
| K6 | Dua mode: `create` (company baru) dan `merge` (ke company platform yang sudah ada, mis. company sudah memakai HR lalu POS-nya pindah). `merge` mencocokkan hanya dengan kunci eksplisit: cabang lewat `code`, user lewat identifier. **Tidak pernah lewat nama** | Mencocokkan lewat nama = salah gabung diam-diam |
| K7 | **Impor idempotent** (rincian bagian 5). Kunci setiap entitas = `(solution, source.instance, jenis, ref)`. Menjalankan bundle yang sama berapa kali pun = hasil sama, tanpa data dobel (200, `unchanged`). Bundle yang diperbarui selama `applied` = platform **menyamakan** ke isi bundle (create/update per ref, tidak pernah membuat baris kedua). Setelah `completed`, bundle identik tetap 200 no-op; bundle berbeda 409 `IMPORT_ALREADY_COMPLETED` karena platform sudah memegang data | Timeout, retry, dan jalan ulang operator tidak boleh merusak data; setelah pindah impor tidak boleh menimpa perubahan di platform |
| K8 | Password: hanya **hash bcrypt** (`$2a$`, `$2b$`, `$2y$`, cost 4–31) atau tanpa password (user menerima tautan aktivasi). Password mentah **ditolak** di bundle | Bundle tidak boleh membawa rahasia yang bisa dibaca; Go `bcrypt.CompareHashAndPassword` membaca `$2y$` (dibuktikan test I3) |
| K9 | Akun yang identifier-nya **sudah ada** di platform: tidak ditimpa (nama, password, identifier lain tetap). Masuk company sebagai `invited`, kecuali impor dijalankan platform admin dengan `existing_accounts: "activate"` | Aturan yang sama dengan penambahan member sekarang; mencegah pengambilalihan akun lintas company |
| K10 | Hak impor = scope baru **`org:import`** pada client solution, tidak termasuk scope bawaan, diberikan platform admin hanya selama masa migrasi. Platform admin (token user) juga boleh | Membuat company dengan token service adalah hak baru yang besar |
| K11 | Bundle mentah **tidak disimpan** (berisi hash password dan identifier). Yang disimpan: hash bundle, ringkasan jumlah, laporan validasi tanpa nilai identifier, dan pemetaan ref | Aturan audit 8.4b |
| K12 | Event: event per entitas tetap ditulis seperti jalur biasa (audit, entitlement, routing ke solution lain), dengan `origin: "import"` dan `import_id` di payload. Ditambah satu event ringkasan `company.imported` | Solution pengimpor bisa melewati gema; solution lain tetap konsisten |
| K13 | Katalog (permission, role sistem, benefit) **tidak** ikut bundle. Wajib sudah disync lewat `permissions/sync`, `roles/sync`, `benefits/sync` sebelum impor | Katalog milik solution dan sudah punya jalurnya |

## 3. Alur per company

| # | Di mana | Langkah |
|---|---|---|
| 0 | Platform admin | Solution dan client sudah terdaftar, katalog sudah disync, plan sudah ada. Beri scope `org:import` ke client |
| 1 | Solution | Bekukan perubahan user, role, cabang company itu (solution yang mengatur) |
| 2 | Solution | Bangun bundle dari data lokal (adapter per solution, mis. `platform:import --company=X` POS) |
| 3 | Solution → platform | **Dry run**: `POST /solutions/{sid}/imports/dry-run`. Laporan menunjukkan persis apa yang akan dibuat, diubah, ditautkan, dan ditolak (bagian 4.6). Perbaiki data sampai `valid: true` dan rencananya sesuai, boleh diulang berapa pun tanpa efek |
| 4 | Solution → platform | `POST /solutions/{sid}/imports` dengan bundle yang sama. Respons: `import_id`, `company_id`, pemetaan ref → id platform. Timeout atau respons hilang = **kirim ulang bundle yang sama** (idempotent, bagian 5); jangan membuat bundle baru dengan ref lain |
| 5 | Solution | Simpan id platform (`platform_company_id`, `platform_branch_id`, `platform_user_id`, `platform_role_id`), bandingkan hitungan |
| 6 | Solution → platform | `POST /solutions/{sid}/imports/{id}/complete`: impor dikunci, revert tidak lagi tersedia |
| 7 | Solution | Nyalakan mode dikelola platform (POS: `USE_CMS` + company tertaut), cairkan pembekuan. Mulai dari sini pola cermin yang sudah ada (webhook, `GET /events`) |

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
    "system": "erp-pos",
    "instance": "pos-cloud",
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
    { "user_ref": "101", "role": { "system_code": "pos_admin" }, "scope_values": {} }
  ],
  "subscription": {
    "plan_code": "standard",
    "cycle_months": 1,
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
| `source.system`, `source.instance` | Ya | `[a-z0-9-]{1,50}`. `instance` membedakan sumber dengan id yang bisa bentrok (POS Cloud vs POS Local; masalah K1 di dokumen K-Motion). Bagian dari kunci ref |
| `mode` | Ya | `create` \| `merge`. `merge` wajib `target_company_id` (UUID company platform yang `active`) |
| `existing_accounts` | Tidak | `invite` (default) \| `activate` (platform admin saja; token service → 403) |
| `ref` (semua entitas) | Ya | String 1–100, unik per jenis di dalam bundle. Bukan UUID platform |
| `company` | Ya | `name` ≤ 255; `slug` opsional (kosong = diturunkan dari nama, bentrok diberi akhiran), bentrok slug yang dikirim eksplisit = galat; `timezone` IANA. Di `merge` hanya `ref` yang dipakai, sisanya diabaikan dan dilaporkan |
| `branches` | Ya, min 1 | `code` unik di bundle dan sesuai aturan code cabang platform; `status` `active` \| `inactive`. `merge`: `code` yang sudah ada di company = dipakai (dilaporkan `matched`), tidak diubah |
| `roles` | Tidak | Role **custom company** saja. `code` sesuai aturan role; setiap `permissions[].code` ada di katalog solution dan tidak `deprecated`; `scope_type` `company` \| `branch` \| scope type custom solution, dalam `allowed_scopes` permission. Tanpa permission diperbolehkan |
| `users` | Ya, min 1 | Minimal satu identifier; dinormalisasi dan diperiksa lewat `user/service.Identifiers` (sama dengan login). Identifier unik di bundle. `password`: `null` atau `{algorithm: "bcrypt", hash}`. `member_status`: `active` \| `invited` \| `suspended` \| `inactive` |
| `owners` | Ya, min 1 | `user_ref` dengan `member_status: active`. Diberi `company_admin` lewat `CompanyAdminGranter` (ikut role `grant_to_company_admin`) |
| `assignments` | Tidak | `role` = `{ref}` (role di bundle) atau `{system_code}` (role sistem/global solution ini). `scope_values` lengkap untuk setiap scope_type non-company role itu; nilai `branch` = `{ref}` cabang di bundle, scope custom = string mentah (+ `label` opsional). Hanya untuk user `active`/`suspended`; role milik solution lain atau console ditolak |
| `subscription` | Wajib bila solution `access_mode = subscription` | `plan_code` plan solution ini yang aktif; `cycle_months` ada di `plan_cycles`; `status` `active` \| `trial`; periode berjalan dibawa dari sistem lama (masa yang sudah dibayar tidak hilang). `merge` dengan langganan live = galat |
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
| `roles` | 500 | 413 |
| `users` | 5.000 | 413 |
| `assignments` | 20.000 | 413 |
| Impor berjalan per company | 1 (kunci baris `solution_imports` / advisory lock atas kunci impor) | Request kedua **menunggu** lalu dijalankan sebagai jalan ulang; lewat 30 detik 409 `IMPORT_IN_PROGRESS` |

Angka dikonfirmasi di I0 terhadap company POS terbesar (`platform:import` dry run di salinan production).

### 4.5 Kode galat (awal)

`IMPORT_SCHEMA_UNSUPPORTED`, `IMPORT_INVALID`, `IMPORT_TOO_LARGE`, `IMPORT_IN_PROGRESS`, `IMPORT_ALREADY_COMPLETED`, `IMPORT_STALE`, `IMPORT_PLAN_CHANGED`, `IMPORT_REVERT_BLOCKED`, `IMPORT_NOT_FOUND`. Kode per path (di `errors[]`): `REF_DUPLICATE`, `REF_UNKNOWN`, `IDENTIFIER_REQUIRED`, `IDENTIFIER_INVALID`, `IDENTIFIER_DUPLICATE`, `PASSWORD_HASH_INVALID`, `PASSWORD_PLAINTEXT_FORBIDDEN`, `PERMISSION_UNKNOWN`, `PERMISSION_DEPRECATED`, `SCOPE_NOT_ALLOWED`, `SCOPE_VALUES_INCOMPLETE`, `ROLE_FOREIGN`, `BRANCH_CODE_DUPLICATE`, `SLUG_TAKEN`, `OWNER_REQUIRED`, `PLAN_UNKNOWN`, `CYCLE_UNKNOWN`, `SUBSCRIPTION_REQUIRED`, `SUBSCRIPTION_LIVE_EXISTS`, `SEAT_LIMIT_REACHED`, `BRANCH_LIMIT_REACHED`, `REF_IDENTITY_CHANGED`, `REF_PLATFORM_GONE`, `JSON_DUPLICATE_KEY`, `TEXT_INVALID`, `TIME_INVALID`. Peringatan (tidak menolak): `IMPORT_USER_EXISTING_INVITED`, `IMPORT_BRANCH_MATCHED`, `IMPORT_FIELD_IGNORED`, `IMPORT_PLATFORM_CHANGED_KEPT`, `IMPORT_ENTITY_MISSING_KEPT`.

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

`plan_fingerprint` = hash dari rencana itu (aksi per ref + field). `POST /imports` boleh membawa `"expect_plan_fingerprint": "sha256:…"`: bila rencana yang dihitung ulang di dalam transaksi berbeda, `apply` dibatalkan dengan 409 `IMPORT_PLAN_CHANGED` beserta rencana baru. Dengan begitu yang diterapkan **persis** yang sudah dilihat operator. Adapter solution wajib mengirimnya (P1); tanpa field ini `apply` tetap jalan (untuk platform admin / alat manual).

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
| R4 | Id lokal bentrok antar-sumber (POS Cloud company 1 vs POS Local company 1) | `source.instance` bagian dari setiap kunci (ID1) |
| R5 | Id lokal **dipakai ulang** di sumber (baris dihapus, id auto-increment diulang, DB dipulihkan) sehingga ref lama menunjuk orang/cabang lain | `identity_key` per ref (cabang: `code`; user: kunci identifier ternormalisasi; role: `code`). Ref sama dengan identitas berbeda → `REF_IDENTITY_CHANGED`, impor ditolak; tidak pernah menimpa diam-diam |
| R6 | Satu entitas platform dipetakan dua ref (dua user lokal ber-email sama) → dua sumber saling menimpa | Unique `(…, platform_id)`; duplikat identifier di bundle ditolak sebelum menulis (`IDENTIFIER_DUPLICATE`) |
| R7 | **Lost update**: admin mengubah nama cabang di console setelah run 1, run 2 mengembalikan nilai lama | `applied_hash` per entitas = hash nilai yang terakhir ditulis impor. Field ditulis hanya bila nilai platform saat ini masih sama dengan yang terakhir diimpor; bila berbeda, nilai platform menang (ID6) |
| R8 | Bundle **lama** dikirim setelah bundle lebih baru (antrean retry, operator salah file) → data mundur | `exported_at` wajib dan harus ≥ `last_exported_at`; lebih tua → 409 `IMPORT_STALE`. Sama persis = replay |
| R9 | Salah gabung ke akun atau cabang yang salah karena nama mirip | Pencocokan hanya lewat kunci eksplisit (K6); tidak ada pencocokan nama, tidak ada fuzzy |
| R10 | Pengambilalihan akun: bundle membawa email milik akun company lain lalu menimpa password/nama | K9: akun yang ada tidak pernah diubah (password, nama, identifier), hanya ditautkan sebagai `invited` |
| R11 | Perbedaan normalisasi (huruf besar, spasi, format telepon `08…` vs `+628…`) membuat satu orang jadi dua akun, atau dua orang jadi satu | Semua identifier lewat `Identifiers.Key` sebelum cek duplikat dan pencocokan; bundle menerima bentuk mentah, platform yang menormalisasi, laporan menyebut bentrok pasca-normalisasi |
| R12 | JSON berbahaya diam-diam: kunci ganda (`encoding/json` Go mengambil yang terakhir), angka besar untuk id (presisi hilang di JS/PHP), `null` vs tidak ada | Decoder menolak kunci ganda (`JSON_DUPLICATE_KEY`); semua `ref` wajib **string** (angka ditolak skema); field wajib dibedakan dari `null` secara eksplisit di skema |
| R13 | Teks rusak: UTF-8 tidak sah, byte NUL, karakter kontrol, spasi di ujung, bentuk Unicode berbeda (nama sama terlihat beda) | Ditolak `TEXT_INVALID` (UTF-8 tidak sah, NUL, kontrol); trim dan normalisasi NFC sebelum disimpan dan sebelum hash (ID2) |
| R14 | Waktu bergeser (bug "geser 7 jam" yang pernah terjadi di POS) | Semua waktu RFC 3339 **dengan offset** (`Z` atau `+07:00`); tanpa offset → `TIME_INVALID`; disimpan UTC. Periode langganan: `start < end`, `trial_ends_at` hanya untuk `trial` |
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
| Langganan | `SubscriptionUseCase.lockForCreate` lalu `create`, dengan periode dari bundle (parameter baru, hanya jalur impor) |
| Gate | `subscription/service.Gate` |
| Urutan kunci | solution (impor) → role `company_admin` → company → subscription → plan |
| Outbox & audit | `port.EventOutbox.Append` di transaksi yang sama; `entryOf` untuk event baru; satu `AuditLog.Record` ringkasan impor; validasi yang ditolak `RecordDetached` tanpa nilai identifier |
| Hash password | Disimpan apa adanya; tidak masuk `password_history` sebagai perubahan (bukan password baru). Tidak memicu `user.sessions_revoked` |

## 7. Data baru

| Tabel | Kolom | Catatan |
|---|---|---|
| `solution_imports` | `id`, `solution_id`, `source_system`, `source_instance`, `company_ref`, `company_id`, `mode`, `status` (`applied`/`completed`/`reverted`, CHECK), `last_bundle_hash`, `last_exported_at`, `actor_client_id` / `actor_user_id`, `created_at`, `updated_at`, `completed_at`, `reverted_at` | Unique parsial `(solution_id, source_instance, company_ref)` dan `(solution_id, company_id)` untuk status `applied`/`completed`: satu impor live per company, dari sisi sumber maupun platform |
| `solution_import_runs` | `import_id`, `run` (urut), `bundle_hash`, `schema_version`, `exported_at`, `replay`, `counts` JSONB, `warnings` JSONB (path + kode, tanpa nilai), `actor_*`, `created_at` | PK `(import_id, run)`. Riwayat setiap jalan; tidak menyimpan isi bundle |
| `external_refs` | `solution_id`, `source_instance`, `entity_type` (`company`/`branch`/`role`/`user`/`assignment`, CHECK), `external_ref`, `platform_id`, `identity_key`, `applied_hash`, `import_id`, `created_at`, `updated_at` | PK `(solution_id, source_instance, entity_type, external_ref)`; unique `(solution_id, source_instance, entity_type, platform_id)` (satu entitas platform tidak bisa dipetakan dua ref). `identity_key` dan `applied_hash` dipakai bagian 5. Ref penugasan = turunan deterministik `user_ref|role|scope_values` |

Kolom `users.password_hash` sudah ada; tidak perlu kolom baru untuk hash impor.

## 8. Pekerjaan platform

| # | Pekerjaan | Rincian |
|---|---|---|
| I0 | Kunci keputusan | Jawab pertanyaan bagian 10; ukur batas 4.4 dari dry run POS; perbarui bagian 2 |
| I1 | Kontrak dulu | `docs/reference/import-bundle.v1.schema.json` (JSON Schema 2020-12), contoh bundle sah dan tidak sah di `internal/testhelper/fixtures/import/`, `docs/domain/solution-import.md` (termasuk bagian 5). Ditinjau bersama tim POS **sebelum** kode |
| I2 | Migrasi | `make dev-migrate-create NAME=create_solution_imports` (tiga tabel bagian 7, CHECK, index); `docs/reference/database.md` |
| I3 | Domain | `domain/import`: entity `Import` (transisi status), VO `Bundle` v1 (decoder ketat), `service.BundleValidator` murni (struktur, rujukan internal, duplikat, format hash) dengan unit test table-driven; test `$2y$` dibaca `bcrypt.CompareHashAndPassword` |
| I4 | Persistence | `postgres_import_repository.go` (import + external_refs), `postgres_import_query.go` (riwayat, refs berpaginasi), pemetaan galat 23505/23503 |
| I5 | Usecase | `usecase/import.ImportUseCase`: `DryRun` (jalur `Apply` yang sama di transaksi yang selalu di-rollback, 4.6), `Apply` (satu `WithTx`, urutan kunci bagian 6, idempotensi dan penangkal bagian 5), `Complete`, `Revert`, `List`, `Get`, `Refs`. Parameter periode impor di `SubscriptionUseCase.create` |
| I6 | HTTP | Scope `org:import` (katalog scope client + console), handler + routes, batas body, swag; event `company.imported` di katalog event, `entryOf`, routing; `locales/{en,id}.json` |
| I7 | Handler test | Semua risiko 5.2 (bagian 5.3), test idempotensi 3× run, test dry run 4.6, lalu `Unauthenticated`, `Forbidden` (tanpa scope, solution lain, `activate` oleh service), `InvalidPayload` (field tak dikenal, versi, path galat), `TooLarge`, `Duplicate` (slug, identifier), `Conflict` (completed, in progress), sukses `create` dan `merge`, replay, revert, login dengan hash `$2y$` hasil impor, event `origin: import`, seat/branch limit |
| I8 | Console | Platform admin: halaman solution → tab "Impor" (riwayat, status, laporan, tombol revert); scope `org:import` di form client dengan peringatan |
| I9 | Docs | `docs/reference/api.md`, panduan solution `web/content/docs` (urutan bagian 3, skema, contoh, kode galat), `docs/roadmap.md`, `docs/decisions.md`; PL1 di plan ERP-POS ditutup oleh plan ini |

Urutan: I0 → I1 (tunggu persetujuan kontrak) → I2–I7 → I8–I9. I3 dan I4 boleh paralel.

## 9. Pekerjaan solution (contoh POS)

| # | Pekerjaan | Rincian |
|---|---|---|
| P1 | Adapter bundle | `platform:import --company=X` membangun bundle v1 dari DB POS (ganti dry run lama), `--dry-run` memanggil endpoint dry run dan mencetak rencana per entitas (default bila tanpa opsi), `--apply` menjalankan dry run, meminta konfirmasi, lalu menerapkan dengan `expect_plan_fingerprint` dan menyimpan `platform_*_id` dari `refs` |
| P2 | Pemetaan | `source.instance` = `pos-cloud` / id server Local; user `is_super_admin` tidak diekspor; role sistem POS "Company Admin" → `owners` + `system_code: pos_admin`; role custom → `roles` dengan `scope_type` dari permission (Pengaturan = company, sisanya sesuai penugasan); penugasan per cabang → `scope_values.branch` |
| P3 | Pembekuan | Kunci tulis user/role/cabang company selama impor (pakai `cms.readonly` A6) |
| P4 | Pindah & rollback | `complete` lalu saklar dikelola platform; atau `revert` lalu saklar mati |
| P5 | Gema event | Lewati event ber-`origin: import` untuk `import_id` sendiri |
| P6 | Ref stabil | `ref` = primary key lokal yang tidak pernah berubah, sebagai string; `source.instance` tetap per server; `exported_at` dari jam server (UTC). Retry selalu mengirim ulang bundle yang sama, bukan membangun ulang dengan ref baru |

Kode tulis-terus lama (`PlatformUserService`, `PlatformRoleService`, M1/M2) tidak perlu diperbaiki; impor tidak memakainya.

## 10. Pertanyaan terbuka

| # | Pertanyaan | Usulan |
|---|---|---|
| Q1 | Hash password impor dianggap sah selamanya, atau user wajib ganti password pada login pertama? | Sah; kebijakan password berlaku saat ganti berikutnya |
| Q2 | Satu email di beberapa company POS: impor company kedua menautkan akun yang sama sebagai `invited` (K9). Cukup, atau platform admin perlu `activate` untuk impor massal? | `invite` default; `activate` hanya lewat platform admin |
| Q3 | User tanpa identifier sah (POS lama tanpa email/telepon/username) | Ditolak validasi; solution mengisi `username` turunan sebelum ekspor |
| Q4 | Perlu job asinkron untuk company di atas batas 4.4? | Tidak di v1; dibuka bila dry run menemukan company sebesar itu |
| Q5 | Revert setelah ada aktivitas di platform | Ditolak (`IMPORT_REVERT_BLOCKED`); perbaikan manual oleh platform admin |
| Q6 | Mode `on_prem` (Fase 17): impor termasuk operasi tulis bisnis yang ditolak saat lisensi `read_only`/`invalid`? | Ya, ikut aturan 8.6 |

## 11. Selesai bila

- Skema v1 dipublikasikan dan disetujui tim POS; contoh fixture lulus di validator platform.
- I2–I7 selesai dengan handler test hijau; I8–I9 selesai.
- Satu company POS dari salinan production diimpor di platform-dev: validasi bersih, apply, hitungan cocok, owner dan kasir login dengan password lama. Rencana dry run sama persis dengan hasil apply, dan dry run tidak meninggalkan jejak data. Apply diulang 3× tanpa perubahan data maupun event; apply dengan bundle diperbarui hanya mengubah selisihnya; revert lalu impor ulang berhasil; `complete` lalu bundle identik 200, bundle berbeda 409.
- Roadmap dan keputusan dicatat.
