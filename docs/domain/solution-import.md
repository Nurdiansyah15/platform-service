# Impor Company dari Solution Standalone

> **Status: F0–F9 selesai.** Impor mode `create` dan `merge`, jalan ulang yang idempotent, dry run, `complete`/`revert`, dan riwayat sudah berjalan (`POST /solutions/{sid}/imports`, `POST …/imports/dry-run`, `GET …/imports`, `GET …/imports/{id}`, `GET …/imports/{id}/refs`, `POST …/imports/{id}/complete`, `POST …/imports/{id}/revert`, `GET /import-schemas/{version}`). Console: tab Impor di halaman solution; panduan integrasi: `web/content/docs/16.impor-company.md`. Uji kontrak end-to-end: bagian [Uji kontrak](#uji-kontrak); catatan pengerjaan di [plan impor](../plan/solution-import.md).

Company yang sudah berjalan di solution standalone (cabang, user, role, password sendiri) dipindah ke platform dalam **satu bundle per company**. Setelah pindah, platform menjadi sumber kebenaran dan solution mencerminkan data lewat webhook dan `GET /events`, sama seperti company yang dibuat di console.

Dokumen ini hanya mengatur sisi platform. Cara tiap solution membangun bundle diatur di plan solution itu.

## Kontrak

| Bagian | Sumber |
|---|---|
| Bentuk bundle | [`reference/import-bundle.v1.schema.json`](../reference/import-bundle.v1.schema.json) (JSON Schema 2020-12), juga disajikan di `GET /import-schemas/1` |
| Contoh sah dan tidak sah | [`internal/testhelper/fixtures/import/`](../../internal/testhelper/fixtures/import/README.md) dengan `manifest.json` (tahap, path, kode galat) |
| Batas ukuran | Bagian [Batas](#batas) |

Versi skema dinaikkan (`schema_version`) untuk setiap perubahan yang tidak kompatibel. Platform menolak versi yang tidak dikenalnya dengan 422 `IMPORT_SCHEMA_UNSUPPORTED`.

### Isi bundle

| Bagian | Wajib | Ringkasan |
|---|---|---|
| `schema_version` | Ya | `"1"` |
| `source` | Ya | `system`, `instance` (server asal; bagian dari kunci setiap ref), `exported_at` (tidak boleh mundur) |
| `mode` | Ya | `create` (company baru) atau `merge` (ke `target_company_id` yang sudah ada) |
| `existing_accounts` | Tidak | `invite` (default) atau `activate` (platform admin saja) |
| `company` | Ya | `ref`, `name`, `slug` opsional, `timezone` (pada `merge` hanya `ref` yang dipakai) |
| `branches` | Ya, ≥ 1 | `ref`, `code` (huruf besar), `name`, `status` |
| `roles` | Tidak | Role custom company: `ref`, `code`, `name`, `permissions[{code, scope_type}]` |
| `users` | Ya, ≥ 1 | `ref`, `name`, `email`/`phone`/`username` (minimal satu, kunci wajib ada, nilai boleh `null`), `password` (`null`, hash bcrypt, atau hash Argon2id), `member_status` |
| `owners` | Ya, ≥ 1 | Ref user `active` yang diberi `company_admin` (diabaikan pada `merge`) |
| `assignments` | Tidak | `user_ref`, `role` (`{ref}` atau `{system_code}`), `scope_values` (`branch: {ref}`, scope custom `{value, label}`) |
| `subscription` | Bila solution ber-`access_mode = subscription` | `plan_code`, `cycle`, `status` (`active`/`trialing`), periode berjalan dari sistem lama |
| `active_branches` | Tidak | Untuk solution berbatas cabang |

Aturan bentuk yang sering terlewat:

- Semua `ref` adalah **string** `^[A-Za-z0-9._:-]{1,100}$`. Id angka dikirim sebagai `"17"`, bukan `17`.
- Waktu memakai RFC 3339 **dengan offset** (`Z` atau `+07:00`). Tanpa offset ditolak.
- Kunci JSON ganda ditolak. Teks dengan NUL, karakter kontrol, atau kosong setelah trim juga ditolak.
- Identifier dikirim apa adanya. Platform yang menormalisasi (email huruf kecil, telepon ke E.164 dengan kode negara config, username huruf kecil), lalu memeriksa duplikat setelah normalisasi.
- Code cabang dikirim dalam bentuk baku platform (huruf besar). Code role dan permission huruf kecil.
- Password hanya berupa hash: `{"algorithm": "bcrypt"}` (`$2a$`, `$2b$`, `$2y$`, cost 4–31) atau `{"algorithm": "argon2id"}` (bagian [Akun dan password](#akun-dan-password)). Password mentah tidak diterima di field mana pun.

Tidak ada di v1 dan ditolak bila dikirim: permission langsung per user, benefit override, data usage, add-on, platform admin, role global baru. Katalog (permission, role sistem, benefit) harus sudah disync lewat endpoint sync sebelum impor.

## Pemeriksaan

Bundle melewati empat tahap. Tahap pertama yang gagal menghentikan proses; di dalam satu tahap semua galat dilaporkan sekaligus.

| Tahap | Memeriksa | Hasil gagal |
|---|---|---|
| Decoder | JSON terbaca, kunci ganda, field tak dikenal, tipe, enum, pola, teks, waktu, batas jumlah | 422 `IMPORT_INVALID` (versi: `IMPORT_SCHEMA_UNSUPPORTED`; body atau jumlah bagian utama di atas batas: 413 `IMPORT_TOO_LARGE`; jumlah bersarang seperti permission per role: `TOO_MANY_ITEMS`) |
| Validator | Rujukan antar-bagian, ref dan code unik, identifier sah dan unik setelah normalisasi, owner aktif, penugasan ke user dan cabang aktif, periode langganan | 422 `IMPORT_INVALID` |
| Platform | Katalog solution, `allowed_scopes`, scope type, plan dan siklus, slug, identifier yang sudah dipakai, kursi, batas cabang, gate, keadaan impor sebelumnya | 422 `IMPORT_INVALID` atau 409 (bagian [Kode galat](#kode-galat)) |
| Apply | Menulis dalam satu transaksi | Rollback penuh |

Bentuk galat 422:

```json
{
  "status": "error",
  "status_code": 422,
  "error_code": "IMPORT_INVALID",
  "errors": [
    { "path": "users[3].email", "code": "IDENTIFIER_DUPLICATE" },
    { "path": "assignments[1].user_ref", "code": "REF_UNKNOWN" }
  ]
}
```

Path memakai titik untuk field dan `[n]` untuk indeks array, diurutkan. Galat tidak pernah memuat nilai identifier atau hash.

### Kode galat

Tingkat request (`error_code`):

| Kode | HTTP | Arti |
|---|---|---|
| `IMPORT_SCHEMA_UNSUPPORTED` | 422 | `schema_version` tidak dikenal |
| `IMPORT_INVALID` | 422 | Ada galat per path di `errors` |
| `IMPORT_TOO_LARGE` | 413 | Melewati batas |
| `IMPORT_IN_PROGRESS` | 409 | Impor company yang sama masih berjalan lebih dari 30 detik |
| `IMPORT_ALREADY_COMPLETED` | 409 | Impor sudah `completed` dan bundle berbeda |
| `IMPORT_STALE` | 409 | `exported_at` lebih tua dari run sebelumnya |
| `IMPORT_PLAN_CHANGED` | 409 | Rencana berbeda dari `expect_plan_fingerprint` |
| `IMPORT_REVERT_BLOCKED` | 409 | Ada aktivitas lain setelah impor |
| `IMPORT_NOT_FOUND` | 404 | Impor tidak ada atau milik solution lain |

Per path (`errors[].code`):

| Kelompok | Kode |
|---|---|
| Bentuk | `FIELD_REQUIRED`, `FIELD_UNKNOWN`, `FIELD_INVALID`, `TOO_FEW_ITEMS`, `TOO_MANY_ITEMS`, `JSON_DUPLICATE_KEY`, `TEXT_INVALID`, `TIME_INVALID` |
| Company tujuan | `TARGET_COMPANY_UNAVAILABLE` |
| Rujukan | `REF_INVALID`, `REF_DUPLICATE`, `REF_UNKNOWN`, `REF_IDENTITY_CHANGED`, `REF_PLATFORM_GONE` (juga sebagai peringatan untuk cabang/role) |
| User | `IDENTIFIER_REQUIRED`, `IDENTIFIER_INVALID`, `IDENTIFIER_DUPLICATE`, `IDENTIFIER_ACCOUNT_CONFLICT`, `PASSWORD_HASH_INVALID`, `PASSWORD_PLAINTEXT_FORBIDDEN`, `OWNER_REQUIRED`, `OWNER_NOT_ACTIVE` |
| Cabang dan role | `BRANCH_CODE_DUPLICATE`, `BRANCH_NOT_ACTIVE`, `ROLE_CODE_DUPLICATE`, `ROLE_FOREIGN`, `PERMISSION_UNKNOWN`, `PERMISSION_DEPRECATED`, `PERMISSION_DUPLICATE`, `SCOPE_NOT_ALLOWED`, `SCOPE_VALUES_INCOMPLETE` |
| Penugasan | `ASSIGNMENT_USER_NOT_ACTIVE`, `ASSIGNMENT_DUPLICATE` |
| Company dan langganan | `SLUG_TAKEN`, `PLAN_UNKNOWN`, `CYCLE_UNKNOWN`, `PERIOD_INVALID`, `SUBSCRIPTION_REQUIRED`, `SUBSCRIPTION_LIVE_EXISTS`, `SEAT_LIMIT_REACHED`, `BRANCH_LIMIT_REACHED` |

Peringatan (tidak menolak, ada di respons sukses): `IMPORT_USER_EXISTING_INVITED`, `IMPORT_BRANCH_MATCHED`, `IMPORT_FIELD_IGNORED`, `IMPORT_PLATFORM_CHANGED_KEPT`, `IMPORT_ENTITY_MISSING_KEPT`.

Kode per path diterjemahkan dengan key `import.<KODE>` di `locales/{en,id}.json`; galat tingkat request memakai kode domain `DOMAIN_SOLUTION_IMPORT_*` yang dipetakan ke `IMPORT_*` di API. Kode di bundle yang ditolak decoder dan validator diperiksa terhadap seluruh fixture (`internal/domain/solutionimport`).

## Akun dan password

| Kasus | Perlakuan |
|---|---|
| Identifier belum ada di platform | Akun baru dibuat dengan hash dari bundle. Hash tetap sah selamanya; kebijakan password berlaku saat user mengganti password berikutnya. Tidak tercatat sebagai perubahan password (`password_history`, `user.sessions_revoked`) |
| `password: null` | Akun dibuat tanpa password. Impor tidak mengirim email apa pun (aktivasi maupun undangan); company atau platform admin mengirim tautan aktivasi lewat jalur yang ada bila perlu |
| Identifier sudah ada | Akun **tidak diubah** (nama, password, identifier lain). Masuk company sebagai `invited` (peringatan `IMPORT_USER_EXISTING_INVITED`) dan harus menerima undangan. `existing_accounts: activate` (platform admin saja) langsung `active`. Bila status di bundle `inactive`, tidak dibuat keanggotaan; ref tetap dicatat (`origin = matched`). Identifier bundle yang menunjuk ke dua akun berbeda ditolak `IDENTIFIER_ACCOUNT_CONFLICT` |
| Tanpa identifier sah | Ditolak. Solution mengisi `username` turunan sebelum ekspor |

**Hash Argon2id.** Untuk solution yang menyimpan password dengan Argon2id (mis. HR System, PHP `PASSWORD_ARGON2ID`). Format PHC `$argon2id$v=19$m=<KiB>,t=<iterasi>,p=<thread>$<salt>$<key>` dengan salt dan key base64 standar tanpa padding (keluaran `golang.org/x/crypto/argon2`, libsodium, PHP). Hanya versi 19 dengan parameter m 8.192–131.072 KiB, t 1–10, p 1–16, salt 8–64 byte, dan key 16–64 byte. Di luar itu ditolak `PASSWORD_HASH_INVALID` (`user/valueobject.ParseArgon2id`). Batas atas memori melindungi login: setiap verifikasi menghitung ulang hash dengan memori sebesar `m`.

Hash Argon2id disimpan apa adanya dan diverifikasi saat login (`crypto.BcryptHasher.Verify` mengenali awalan `$argon2id$`). Hash itu tetap dipakai sampai user mengganti password, dan password baru selalu disimpan bcrypt. Login menerima password maksimal 72 byte (batas bcrypt), jadi password lama yang lebih panjang tidak bisa dipakai dan user perlu reset. Waktu verifikasi Argon2id berbeda dengan bcrypt tiruan untuk identifier yang tidak terdaftar; perbedaan itu dibatasi rate limit login.

## Penerapan

- Satu transaksi dengan urutan kunci: kunci impor (advisory) → katalog solution (`FOR SHARE`) → role `company_admin` → plan (`FOR SHARE`). Urutan tulis: company → baris impor → cabang → role custom + permission → user/member → owner (`company_admin`) → langganan → cabang aktif → penugasan → `external_refs` → run → `company.imported`. Jalan ulang memakai urutan yang sama; perubahan status member yang menghentikan akses dijalankan sesudah owner, dan pencabutan penugasan sebelum penugasan baru (kursi kembali dulu).
- Pemeriksaan terhadap data platform (slug, plan, cycle, permission, role, identifier, gate) dikumpulkan sekaligus sebelum menulis. Galat saat menulis (mis. kursi atau cabang habis) menghentikan impor pada galat pertama, dipetakan ke path bundle, dan seluruh transaksi di-rollback.
- Minimal satu owner harus berakhir `active` (bukan `invited`), selain itu 422 `owners OWNER_NOT_ACTIVE`.
- `company.slug` kosong diturunkan dari nama (huruf ASCII, tanda hubung); bila sudah dipakai diberi akhiran `-2`, `-3`, …. Slug eksplisit yang sudah dipakai ditolak `SLUG_TAKEN`.
- `active_branches` diabaikan dengan peringatan `IMPORT_FIELD_IGNORED` bila solution tidak membatasi cabang.
- Event yang ditulis membawa `origin: "import"` dan `import_id`; ringkasan diaudit sekali lewat `company.imported`.
- Mode `on_prem`: belum ada pemeriksaan lisensi (tabel lisensi belum ada).

## Mode merge

`mode: merge` memasukkan data solution ke company platform yang sudah ada (`target_company_id`), mis. company yang sudah memakai solution A lalu memindahkan data solution B-nya.

| Bagian | Perlakuan |
|---|---|
| Company tujuan | Harus ada, `active`, dan boleh diakses pelaku: token service lewat `AccessPolicy` (pada solution ber-langganan, company harus sudah berlangganan solution ini). Semua penolakan → 422 `target_company_id TARGET_COMPANY_UNAVAILABLE`, tanpa membedakan alasannya. Company tidak diubah: `company.name/slug/timezone` diabaikan (`IMPORT_FIELD_IGNORED` di `company`) |
| Cabang | Dicocokkan lewat `code` dengan cabang company yang tidak terhapus. Yang cocok ditautkan dan tidak pernah diubah, termasuk pada jalan ulang (`IMPORT_BRANCH_MATCHED`, `counts.branches.matched`, aksi `link_existing`). Sisanya dibuat |
| User | Dicocokkan lewat identifier seperti mode `create`. Akun yang sudah menjadi member company (bukan dikeluarkan) ditautkan tanpa mengubah keanggotaannya, dan statusnya tidak disamakan pada jalan ulang. Akun lain masuk sebagai `invited` (`activate`: platform admin saja) |
| Owner | Diabaikan (`IMPORT_FIELD_IGNORED` di `owners`): impor tidak memberi `company_admin` di company yang sudah punya admin. Aturan "minimal satu owner active" tidak berlaku |
| Role custom | Dibuat; code yang sudah dipakai role company → `ROLE_CODE_DUPLICATE` |
| Langganan | Boleh tidak dikirim walau solution ber-langganan. Bila dikirim dan company sudah punya langganan live → `SUBSCRIPTION_LIVE_EXISTS` |
| Impor lain | Satu company hanya punya satu impor live per solution, dari sumber mana pun → 409 |
| Jalan ulang | `mode` dan `target_company_id` tidak boleh berganti (`FIELD_INVALID`); akses pelaku diperiksa ulang |

Pemetaan yang ditautkan dicatat `origin = matched` (company, cabang, user), yang dibuat `origin = created`. Revert merge (F7) hanya membatalkan entitas `created` dan keanggotaan/penugasan baru. Karena entitas yang ditautkan tidak ditulis, solution lain yang dipakai company itu hanya menerima event untuk entitas yang benar-benar baru.

## Idempotensi

- Kunci impor: `(solution, source.instance, company.ref)`. Kunci entitas: `(solution, source.instance, jenis, ref)`. Ref yang sudah dipetakan ke company lain dari instance yang sama ditolak 409, tidak pernah menjadi baris kedua.
- Bundle yang sama persis dengan run terakhir adalah **replay**: tidak ada tulis maupun event, dan respons berisi hasil run terakhir (`replay: true`, 200).
- Bundle yang berbeda selama status `applied` (dan `exported_at` tidak mundur) disamakan per ref dalam satu transaksi: ref baru dibuat, ref lama diperbarui, sisanya tetap. Setiap run dicatat, termasuk run tanpa perubahan; event (termasuk `company.imported`) hanya ditulis bila ada perubahan nyata.
- Ref yang sama dengan identitas berbeda (code cabang, identifier user, code role) ditolak `REF_IDENTITY_CHANGED` untuk seluruh impor.
- Setelah `completed`: bundle identik 200, bundle berbeda 409.
- Retry setelah timeout = kirim ulang bundle yang sama, bukan bundle baru dengan ref lain.

### Yang disamakan pada jalan ulang

| Entitas | Disamakan | Tidak disentuh |
|---|---|---|
| Company | `name`, `timezone` | `slug` (ditentukan sekali di run pertama; slug lain → `IMPORT_FIELD_IGNORED`), status |
| Cabang | `name`, `status`, `timezone` | `code` (identitas) |
| Role custom | `name`, `description`, daftar permission | `code` (identitas) |
| User | status keanggotaan, lewat aturan transisi biasa | Akun (nama, password, identifier); nama berbeda → `IMPORT_FIELD_IGNORED` |
| Owner | Owner baru diberi `company_admin` | Owner yang hilang dari bundle tidak dicabut |
| Langganan | Dibuat bila belum ada dari impor sebelumnya | Langganan yang sudah dibuat impor dikelola platform; perubahan di bundle → `IMPORT_FIELD_IGNORED`. Company yang sudah berlangganan lewat platform → `IMPORT_PLATFORM_CHANGED_KEPT` |
| `active_branches` | Cabang baru diaktifkan | Cabang yang hilang dari daftar tidak dinonaktifkan |
| Penugasan | Milik impor disamakan penuh: baru ditambah, yang hilang dari bundle dicabut | Penugasan dari platform; penugasan milik impor yang sudah dicabut di platform tidak dibuat ulang |

- **Nilai platform menang.** Field hanya ditulis bila nilai platform masih sama dengan nilai yang terakhir diimpor. Bila sudah diubah di platform, nilai platform dipertahankan dengan peringatan `IMPORT_PLATFORM_CHANGED_KEPT`, dan peringatan itu muncul lagi selama bundle membawa nilai yang berbeda.
- **Entitas yang hilang dari bundle** (cabang, role, user) tidak dihapus: dihitung di `counts.<jenis>.missing_kept` dengan peringatan `IMPORT_ENTITY_MISSING_KEPT` di path `branches`, `roles`, atau `users`.
- **Entitas yang dihapus di platform** tidak dihidupkan kembali. Company yang ditutup atau hilang → 422 `company REF_PLATFORM_GONE`. Cabang atau role yang dihapus → peringatan `REF_PLATFORM_GONE` di path entitas itu, dan penugasan baru yang menunjuknya ditolak `REF_PLATFORM_GONE`.
- **Status member.** Transisi yang butuh persetujuan pemilik akun (`invited` → `active`, bergabung ulang setelah dikeluarkan) tidak dilakukan impor → `IMPORT_FIELD_IGNORED`. Perubahan yang menghentikan akses dijalankan sesudah owner baru diberi `company_admin`, sehingga owner bisa dipindah dalam satu run; company tanpa `company_admin` aktif ditolak `OWNER_NOT_ACTIVE` di path member tersebut.
- `counts` pada jalan ulang: `company {updated, unchanged}`, `branches`/`roles {created, updated, unchanged, missing_kept}`, `users {created, linked, updated, unchanged, missing_kept}`, `assignments {created, removed, unchanged}`.

## Siklus hidup

| Status | Arti | Berikutnya |
|---|---|---|
| `applied` | Data tertulis, solution belum memastikan | Jalan ulang, `complete`, `revert` |
| `completed` | Solution sudah pindah; platform sumber kebenaran | — (bundle identik tetap replay, bundle lain 409 `IMPORT_ALREADY_COMPLETED`) |
| `reverted` | Dibatalkan sebelum pindah | — (bundle yang sama berikutnya = impor baru, company baru) |

`complete` (client `org:import` atau platform admin) dan `revert` (platform admin saja) idempotent: memanggil ulang pada status tujuan = 200 tanpa perubahan. Keduanya mengambil kunci impor yang sama dengan apply, jadi tidak berbarengan dengan run untuk company itu. Impor `completed` tidak dapat di-revert, impor `reverted` tidak dapat di-complete (409). Audit: `solution_import.completed`, `solution_import.reverted` (dengan jumlah akibat).

**Penghalang revert.** Revert ditolak 409 `IMPORT_REVERT_BLOCKED` bila company punya event sejak impor dibuat yang tidak memuat `import_id` impor itu, yaitu perubahan dari console, API, impor lain, atau worker (mis. pengingat trial, perpanjangan periode). Perbaikan sesudahnya manual oleh platform admin. Mode merge juga ditolak bila revert akan mengeluarkan `company_admin` aktif terakhir.

**Akibat revert.** Semua lewat jalur biasa (event ber-`origin: import` dan `import_id`, tanpa hard delete):

| Mode | Akibat |
|---|---|
| `create` | Member hasil impor dikeluarkan (role company ikut dicabut), company `closed` (sesi dilepas, langganan live dibatalkan) |
| `merge` | Penugasan milik impor dicabut; keanggotaan yang ditambahkan impor dikeluarkan (member yang sudah ada sebelum impor tidak disentuh); cabang dan role `origin = created` dihapus; langganan yang dibuat impor dibatalkan. Company, cabang, dan akun yang ditautkan tetap |
| Keduanya | Akun yang dibuat impor dinonaktifkan bila tidak punya keanggotaan berlaku di company lain. Pemetaan ref dilepas, kecuali user `origin = created` |

Respons revert pertama membawa `revert_counts` (`members_removed`, `company_closed`, `assignments_removed`, `roles_deleted`, `branches_deleted`, `subscription_canceled`, `users_deactivated`; hanya yang terjadi).

**Impor ulang sesudah revert.** Bundle dengan kunci yang sama menjadi impor baru dan membuat company baru. Slug eksplisit yang sama ditolak `company.slug SLUG_TAKEN` karena masih dipegang company yang ditutup; ganti slug atau biarkan diturunkan dari nama. Akun yang dinonaktifkan revert dipakai kembali bila identifier bundle masih menunjuk akun itu: diaktifkan lagi dan diperlakukan seperti akun yang dibuat impor (dihitung `users.created`, boleh menjadi owner `active`), bukan akun yang sudah ada (`invited`). Pemetaan user yang tidak lagi cocok dilepas.

**Riwayat.** `GET …/imports` (filter `status`, `company_id`) dan `GET …/imports/{id}/refs` (filter `entity_type`; tanpa hash identitas maupun hash field) berpaginasi. Impor yang di-revert hanya menyisakan pemetaan user yang dibuat impor, dan pemetaan itu pindah ke impor baru saat akunnya dipakai kembali.

## Dry run

`POST /solutions/{sid}/imports/dry-run` menjalankan kode apply yang sama di transaksi yang selalu di-rollback, lalu mengembalikan rencana per entitas dan `plan_fingerprint`. Hasilnya sama dengan yang akan dilakukan apply pada keadaan platform saat itu, termasuk pemeriksaan yang butuh DB (slug, akun yang sudah ada, kursi, plan, `REF_IDENTITY_CHANGED`, perubahan di console).

| Aturan | Rincian |
|---|---|
| Tanpa jejak | Tidak ada data, impor, run, `external_refs`, event, maupun audit yang tersimpan. Kunci impor diambil seperti apply; bila apply lain sedang berjalan, dry run menunggu (lewat 30 detik → 409 `IMPORT_IN_PROGRESS`) |
| Keadaan impor | Impor baru, `applied` (selisih jalan ulang), dan `completed` (bundle identik → `replay: true`; berbeda → `valid: false`, `error_code: IMPORT_ALREADY_COMPLETED`) |
| Galat bundle | 200 dengan `valid: false`, `error_code`, dan `errors` (`[{path, code}]` untuk `IMPORT_INVALID`). Juga untuk `IMPORT_STALE` dan konflik ref. Galat lain tetap HTTP: 401/403/404, 400 JSON tidak terbaca, 413, 422 `IMPORT_SCHEMA_UNSUPPORTED`, 409 `IMPORT_IN_PROGRESS` |
| Id | Entitas yang sudah ada memakai id aslinya. Entitas baru bernilai `null` di `plan` dan `refs`; impor baru tidak punya `import_id` / `company_id` |

Respons apply dan dry run sama-sama membawa `plan` dan `plan_fingerprint` (replay dan `GET` tidak):

```json
"plan": {
  "company":  [ { "ref": "12", "action": "update", "platform_id": "…", "fields": ["name"] } ],
  "branches": [
    { "ref": "31", "action": "keep_platform", "platform_id": "…", "kept": ["name"] },
    { "ref": "34", "action": "create", "platform_id": null }
  ],
  "users": [ { "ref": "102", "action": "link_existing", "platform_id": "…", "member_status": "invited" } ],
  "assignments": [ { "ref": "102|r:7|branch=32", "action": "remove", "platform_id": "…" } ],
  "subscription": { "action": "create", "plan_code": "standard" }
}
```

| `action` | Arti |
|---|---|
| `create` | Dibuat |
| `link_existing` | Akun yang sudah ada ditautkan |
| `update` | `fields` ditulis |
| `keep_platform` | Bundle berubah, nilai platform dipertahankan (`kept`); juga untuk langganan yang dikelola platform |
| `unchanged` | Tidak ada perubahan |
| `missing_kept` | Ada di run sebelumnya, hilang dari bundle, tidak dihapus |
| `platform_gone` | Dihapus di platform, tidak dihidupkan kembali |
| `remove` | Penugasan milik impor dicabut |
| `exists` | Penugasan sudah ada dari jalur lain (mis. role turunan `company_admin`), bukan milik impor |
| `none` | Tanpa langganan |

`fields` dan `kept` hanya berisi nama field, tanpa nilai. `plan_fingerprint` = SHA-256 rencana tanpa id platform.

**Mengunci rencana.** `POST /solutions/{sid}/imports?expect_plan_fingerprint=sha256:…` menghitung ulang rencana di dalam transaksi apply. Bila berbeda (keadaan platform berubah sejak dry run), apply dibatalkan dengan 409 `IMPORT_PLAN_CHANGED` dan `errors = {plan_fingerprint, plan}` berisi rencana baru; tidak ada yang ditulis. Adapter solution sebaiknya selalu mengirimnya; tanpa parameter ini apply tetap berjalan. Replay tidak diperiksa (tidak ada yang diterapkan).

## Batas

| Batas | Nilai |
|---|---|
| Ukuran body | 10 MiB |
| `branches` | 1.000 |
| `roles` | 500, permission per role 5.000 |
| `users` | 5.000 |
| `owners` | 100 |
| `assignments` | 20.000 |
| Tunggu kunci impor company | 30 detik |

Angka di atas final setelah uji beban F9 ([Uji kontrak](#uji-kontrak)): bundle di batas penuh selesai sekitar 35 detik. Impor diproses sinkron dalam satu request; tidak ada jalur asinkron di v1.

**Timeout.** Platform tidak memasang batas waktu request. Reverse proxy di depan platform dan klien adapter perlu timeout baca minimal **120 detik** untuk `POST …/imports` dan `POST …/imports/dry-run` (kira-kira 3× waktu terukur). Timeout 60 detik bawaan beberapa proxy memutus impor besar. Bila koneksi terputus setelah commit, kirim ulang bundle yang sama: hasilnya replay.

## Uji kontrak

Uji end-to-end F9 tanpa solution sungguhan: `internal/interfaces/http/handler/api/solution_import_e2e_test.go` (build tag `e2e`) memanggil server lewat HTTP sungguhan memakai klien referensi `internal/testhelper/importclient`. Klien ini bisa dijadikan contoh perilaku adapter: dry run, lalu apply dengan `expect_plan_fingerprint`, lalu simpan `refs` (halaman 500). Saat galat transport, 5xx, atau `IMPORT_IN_PROGRESS`, klien mengirim ulang byte bundle yang sama dengan jeda bertambah.

```bash
go test -tags e2e ./internal/interfaces/http/handler/api/ -run TestImportE2E -v -timeout 30m
IMPORT_E2E_SCALE=small …                  # bundle besar diperkecil (CI)
IMPORT_E2E_SHAPE="cabang,role,user,penugasan" … -run TestImportE2E_LargeBundle   # ukuran lain
```

| # | Skenario | Test | Hasil |
|---|---|---|---|
| F9.1 | Bundle bangkitan di batas: 1.000 cabang, 20 role, 5.000 user, 20.000 penugasan (2,86 MB) | `TestImportE2E_LargeBundle` | Lulus; angka di bawah |
| F9.2 | Dry run → apply → `refs` → `complete` (dua kali, idempotent); user impor login dengan password asli (hash PHP `$2y$`); owner login ke console, `switch-company`, lalu SSO ke solution | `TestImportE2E_FullFlow` | Lulus |
| F9.3 | Koneksi diputus setelah commit → kirim ulang = replay (3 percobaan, satu run). Dua klien bersamaan → 201 + 200 dengan import yang sama. Bundle lama setelah bundle baru → 409 `IMPORT_STALE` | `TestImportE2E_Retry` | Lulus |
| F9.4 | Cabang diubah di console lalu jalan ulang → `keep_platform`. Revert oleh client ditolak, oleh platform admin berhasil, lalu impor ulang memakai kembali akun owner (bisa login). `complete` lalu bundle berbeda → 409; revert setelah `complete` → 409 | `TestImportE2E_Lifecycle` | Lulus |
| F9.5 | Merge dari solution A ke company yang memakai solution B (ber-webhook, sudah punya satu cabang yang sama). Dispatcher hanya mengirim entitas baru ke B: `branch.created` ×2 dan `company_member.added` ×2, semua `origin = import` | `TestImportE2E_MergeWebhooks` | Lulus |

**Angka beban (F9.1).** Diukur di laptop pengembang, PostgreSQL 16 testcontainers, satu request.

| Ukuran (cabang / role / user / penugasan) | Dry run | Apply (= lama kunci impor) | Puncak heap | Replay | Refs |
|---|---|---|---|---|---|
| 1.000 / 20 / 5.000 / 20.000 | 33,5 s | 33,1 s | 93 MiB | 0,46 s | 26.021 baris, 2,8 s |
| 10 / 500 / 1.000 / 4.000 | 7,9 s | 9,3 s | 19 MiB | 0,10 s | 0,2 s |
| 10 / 20 / 2.000 / 8.000 | 12,5 s | 13,2 s | 34 MiB | 0,19 s | 0,5 s |

Biaya per baris: user sekitar 1,8 ms (akun, identifier, keanggotaan, event, audit), penugasan sekitar 1,2 ms, cabang sekitar 2 ms. Sebelum optimasi F9, penugasan sekitar 4 ms dan bundle batas penuh 77 detik: setiap penugasan mengunci dan memuat ulang member, role, gate, kursi, dan permission role. Sekarang hal yang tetap selama transaksi dimuat sekali per run (`authz.ImportAssignState`). Pemeriksaan per penugasan (nilai scope, cabang aktif, izin pelaku, unik, event) tetap dijalankan setiap kali.

Selama apply, request impor lain untuk company yang sama menunggu kunci paling lama 30 detik lalu mendapat `IMPORT_IN_PROGRESS`. Klien mengulang dengan bundle yang sama; setelah run pertama selesai, ulangan itu menjadi replay.

## Hak akses

Scope client `org:import` (tidak termasuk scope bawaan; diberikan platform admin selama masa migrasi) atau platform admin. Token service hanya untuk solution client-nya sendiri. Mode `on_prem` mengikuti aturan lisensi untuk operasi tulis.
