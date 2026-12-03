# Plan Subscription & Entitlement

Status: **disetujui 2026-12-01; S1–S7 selesai** · Disusun 2026-12-01 · Dasar: `feat/auth-authz-platform` `c72fdec`

Menyempurnakan plan, subscription, dan entitlement yang sekarang disembunyikan ([gate langganan](../domain/catalog-subscription.md#gate-langganan)) sampai **company berlangganan plan dan aksesnya mengikuti plan itu**. Berlaku untuk semua solution. Kebutuhan HR-SYSTEM dipakai sebagai penguji kelengkapan; yang khusus HR ada di [catatan integrasi HR](subscription-hr.md).

## 1. Ringkasan

| Fase | Isi | Prioritas | Bergantung |
|---|---|---|---|
| [S1](#s1--perbaikan-dasar) | Bug, status akses, kunci baris | P0 | — |
| [S2](#s2--katalog) | Plan, siklus, benefit, sync benefit, UI katalog | P0 | — |
| [S3](#s3--siklus-hidup-subscription) | Trial, perpanjangan, ganti plan terjadwal, add-on, jeda | P0 | S1, S2 |
| [S4](#s4--entitlement--usage) | Override, cek kuota, usage, seat, cache | P0 | S1 |
| [S5](#s5--company-berlangganan) | Company memilih plan sendiri, UI console | P1 | S3, S4 |
| [S6](#s6--gate-per-solution) | Gate per solution, pendaftaran company lama | P1 | S1–S5 |
| [S7](#s7--pemeliharaan) | Retensi event, delivery, dan usage | P2 | — |

S1 dan S2 dapat paralel. Solution dapat mulai membaca entitlement dari platform setelah **S4**, sebelum gate dinyalakan.

### Di luar cakupan

- **Billing dan payment:** invoice, pembayaran, prorata, kredit, pajak, dunning, dan suspend karena menunggak. Harga hanya informasi katalog. Keputusan 2026-12-01.
- On-prem dan license (Fase 17), signing key, KMS, dan impersonation (ditunda).

Rancangan ini menyiapkan tempat untuk billing, tetapi tidak satu pun fase bergantung padanya.

## 2. Posisi saat ini

### Sudah ada

Katalog plan/add-on/benefit, snapshot benefit, subscription (buat, ganti plan, batal, add-on), perhitungan entitlement, pelaporan usage idempotent, event, dan routing webhook. Semuanya hanya lewat API dan sebagian besar khusus platform admin. **Console tidak memiliki halaman untuk satu pun fitur ini.**

### Cacat yang ditemukan

Kolom bukti: **uji** = dijalankan pada salinan kode dengan database sekali pakai; **kode** = dibaca dari kode.

| # | Cacat | Bukti | Fase |
|---|---|---|---|
| 1 | Menyalakan gate dengan membuka komentar **mengunci semua user biasa dari console**: daftar company kosong, `switch-company` 403, dan hak console kosong, karena console juga dianggap wajib dilanggan | uji | S6 |
| 2 | `cancel` bersamaan dengan `change-plan`: keduanya 200, tetapi subscription **hidup lagi**. Terjadi 59 dari 60 percobaan. Baris dimuat di luar transaksi lalu ditimpa tanpa kunci | uji | S1 |
| 3 | Subscription yang periodenya sudah lewat 60 hari tetap `active` dan memberi hak penuh. Tidak ada proses yang menutup periode | uji | S3 |
| 4 | `past_due` langsung mengosongkan seluruh entitlement. Tidak ada masa tenggang maupun mode baca saja | uji | S1 |
| 5 | Pemasangan add-on memeriksa status tanpa kunci, sehingga dapat terpasang pada subscription yang baru dibatalkan | kode | S1 |
| 6 | Laporan usage `billing_period` menghasilkan 500 tanpa subscription usable | kode, [tercatat](../roadmap.md#bug-diketahui) | S1 |
| 7 | `usage.limit_reached` membandingkan nilai sebelum laporan tanpa kunci, sehingga dapat terkirim ganda atau terlewat | kode | S4 |
| 8 | Gate lama memakai "usable". Company `past_due` akan kehilangan akses baca, padahal solution memerlukannya untuk mode baca saja | kode | S6 |
| 9 | Gate lama tidak mencakup jalur yang ditambahkan sesudahnya: refresh, tukar kode SSO, validasi token, introspeksi, dan ubah assignment | kode | S6 |
| 10 | Entitlement tidak dapat dibaca token service tanpa subscription. Solution tidak dapat membedakan "belum berlangganan" dari "dilarang" | kode | S6 |
| 11 | Company `closed` tidak membatalkan subscription | kode | S3 |

### Kemampuan yang kurang

| Kemampuan | Sekarang | Fase |
|---|---|---|
| Ubah, arsip, dan detail plan/add-on/benefit | Hanya buat dan list | S2 |
| Siklus selain bulanan dan tahunan | Satu plan satu siklus | S2 |
| Plan default, urutan tampil, tidak publik | Tidak ada | S2 |
| Benefit dari katalog solution (sync) | Dibuat manual satu per satu | S2 |
| Kode benefit berjenjang (`attendance.overtime`) | Titik ditolak | S2 |
| Trial otomatis dan akhirnya | Status `trialing` tanpa tanggal akhir | S3 |
| Perpanjangan periode | Tidak ada | S3 |
| Downgrade di akhir periode | Ganti plan selalu seketika | S3 |
| Ubah dan lepas add-on, aktifkan lagi | Tidak ada | S3 |
| Penyesuaian benefit per company | Tidak ada | S4 |
| Cek kuota beserta jumlah yang akan ditambah | Tidak ada | S4 |
| Batas jumlah pengguna per solution | Tidak ada | S4 |
| Company berlangganan sendiri | Hanya platform admin | S5 |

## 3. Keputusan rancangan

| # | Keputusan | Alasan |
|---|---|---|
| K1 | Gate diatur **per solution** lewat `solutions.access_mode` (`open` / `subscription`), bukan komentar kode. Default `open` | Solution dipindah satu per satu dan dapat dibalik tanpa deploy |
| K2 | Solution console selalu `open`, dijaga CHECK/usecase | Cacat 1 |
| K3 | Akses dinyatakan sebagai `access_mode` entitlement: `full`, `read_only`, `none` | Solution cukup memahami tiga keadaan, bukan seluruh status subscription |
| K4 | Akses **dihitung saat dibaca** dari status dan tanggal, bukan hanya dari kolom status | Worker yang terlambat tidak memberi akses gratis |
| K5 | Gate platform hanya menolak `none`. Larangan menulis pada `read_only` ditegakkan solution | Platform tidak mengetahui operasi mana yang menulis data solution |
| K6 | Selama billing mati, subscription **diperpanjang otomatis tanpa tagihan**, kecuali `auto_renew = false` (mis. kontrak bertanggal) | Company tidak terkunci hanya karena periode habis, sementara tidak ada cara membayar |
| K7 | Self-service hanya untuk plan bertanda `self_service`. Plan lain dipasang platform admin | Tanpa pembayaran, plan berbayar tidak boleh dipilih bebas |
| K8 | Trial sekali per company per solution, dicatat permanen | Mencegah trial berulang dengan batal lalu langganan lagi |
| K9 | Snapshot tetap sumber entitlement; diperbarui saat ganti plan, **perpanjangan**, atau perintah eksplisit | Perubahan plan tidak mengubah hak di tengah periode |
| K10 | Override ditambahkan di atas snapshot, per benefit, dengan alasan dan masa berlaku | Kesepakatan khusus tanpa membuat plan baru |
| K11 | Batas yang datanya milik solution (karyawan, mesin) ditegakkan solution. Batas pengguna ditegakkan platform **saat role diberikan** | Role per solution ada di platform, jadi jumlah pengguna satu solution dapat dihitung tepat |
| K12 | Membuat cabang **tidak** dibatasi platform. Benefit `platform.branches` ber-`enforcement: hard` membatasi cabang yang **dipakai** satu solution ([cabang aktif solution](../domain/entitlement-usage.md#cabang-aktif-solution), 2026-12-03) | Cabang dipakai bersama semua solution; plan satu solution tidak boleh menghalangi solution lain |
| K13 | Kelebihan batas setelah downgrade tidak menghapus data; hanya penambahan yang ditolak | Tidak ada kehilangan data |
| K14 | Harga disimpan sebagai informasi (`flat`, `per_unit`, `custom`), tanpa perhitungan | Cakupan berhenti sebelum billing |
| K15 | Tidak ada kode benefit atau nama aplikasi di kode platform | Netral; diuji seperti [plan auth](auth-authz.md#8-uji-kenetralan) |

## 4. Model akses

```
tidak ada subscription, canceled, expired, company closed  → none
company suspended                                           → read_only (user tetap ditolak, aturan A1)
sekarang > akhir periode + masa tenggang                    → read_only, lalu none setelah expired
past_due dalam masa tenggang                                → full
trialing / active                                           → full
```

Aturan teratas yang cocok dipakai.

| Waktu relatif terhadap akhir periode (`auto_renew = false`) | Status | Akses |
|---|---|---|
| Sebelum | `active` | `full` |
| Lewat, dalam masa tenggang (`SUBSCRIPTION_GRACE`, 7 hari) | `past_due` | `full` |
| Lewat masa tenggang, sampai 30 hari **sejak akhir periode** (`SUBSCRIPTION_READ_ONLY`) | `past_due` | `read_only` |
| Setelahnya | `expired` | `none` |

`FindUsable`/`HasUsable` diganti satu pintu `subscription/service.Access`, dipakai gate, entitlement, dan routing. Benefit tetap dilaporkan pada `read_only`, dan kosong pada `none`.

## 5. Fase

### S1 — Perbaikan dasar

Selesai 2026-12-01.

- [x] **Kunci baris.** `FindByIDForUpdate` di dalam transaksi untuk ganti plan, batal, dan add-on. Urutan kunci: company → subscription → add-on. Menutup cacat 2 dan 5.
- [x] **`subscription/service.AccessRules`**: menghitung `access_mode` dan `next_change_at` dari subscription, status company, dan waktu. Fungsi murni, table-driven test.
- [x] `Resolver` memakai subscription live, bukan usable, sehingga benefit tetap terlihat pada `past_due`.
- [x] Laporan usage tanpa subscription tidak lagi 500: periode jatuh ke bulan kalender. Penolakan untuk solution ber-gate menyusul di S6, karena sampai saat itu semua solution `open`.
- [x] Nilai entitlement tidak berubah bagi solution yang berjalan sekarang, kecuali penambahan field `access_mode`.

- [x] Pembuatan subscription mengunci company, sehingga company yang disuspend atau ditutup bersamaan tidak lolos.

Subscription `active` yang periodenya lewat tetap `full` sampai S3 menyediakan perpanjangan (cacat 3 baru tertutup di sana). Bila dibatasi sekarang, langganan yang berjalan akan terkunci.

Tanpa migrasi.

### S2 — Katalog

Selesai 2026-12-01.

- [x] **Siklus plan.** Tabel `plan_cycles` (`plan_id`, `code`, `months`, `price`, `is_active`). Satu plan dapat bulanan, triwulanan, dan tahunan. `plans.price`/`billing_cycle` dipindah ke siklus; migrasi menyalin data lama. Siklus yang dilepas hanya dinonaktifkan, karena masih dirujuk subscription.
- [x] **Atribut plan:** `price_model` (`flat`, `per_unit`, `custom`), `unit_benefit_id` (untuk `per_unit`), `trial_days`, `is_public`, `self_service`, `is_default` (maks. satu per solution, partial unique), `sort_order`, `is_featured`.
- [x] `GET/PATCH/DELETE /plans/{id}` dan `/addons/{id}`; hapus = arsip, ditolak 409 bila masih dipakai subscription live, atau masih menjadi plan default.
- [x] `PUT/DELETE /plans/{id}/benefits/{benefitId}`, sama untuk add-on.
- [x] `PATCH /benefits/{id}`; `code`, `value_type`, dan `metering` tidak dapat diubah. Nonaktif = `deprecated`, ditolak bila dipakai plan aktif.
- [x] **Kode benefit berjenjang**: pola `^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`. Pola lama tetap sah.
- [x] **Grup dan urutan benefit** (`group_name`, `sort_order`), hanya tampilan.
- [x] **`PUT /solutions/{id}/benefits/sync`** (`catalog:sync`): replace-all, idempotent per `version`, `source` `sync|manual`, yang hilang menjadi `deprecated`. Aturannya sama dengan permission sync. Nilai per plan **tidak** ikut sync; itu keputusan bisnis.
- [x] **Benefit baru pada langganan berjalan**: `POST /plans/{id}/apply` menyegarkan snapshot semua subscription live plan itu, dengan `dry_run` yang melaporkan siapa yang haknya berkurang.
- [x] **Audit** untuk seluruh perubahan katalog (belum tercatat sejak C1).
- [x] **UI console (platform admin):** tab Plan, Add-on, dan Benefit di halaman solution, dengan matriks plan × benefit.

Migrasi: `create_plan_cycles`, `add_plan_attributes`, `add_benefit_source`.

### S3 — Siklus hidup subscription

Selesai 2026-12-01. Tambahan di luar rencana: `paused_at` dan `anchor_day`, `GET`/`PATCH /subscriptions/{id}`, event `subscription.updated` dan `.renewed`. "Benefit yang di-override dilewati" pada pemeriksaan pemakaian menyusul bersama override (S4).

- [x] **Kolom baru:** `plan_cycle_id`, `trial_ends_at`, `convert_after_trial`, `auto_renew`, `pending_plan_id`, `pending_cycle_id`, `canceled_at`, `cancel_at_period_end`, `custom_price`, `note`.
- [x] **Trial.** Dimulai dari `trial_days` plan, sekali per company per solution (tabel `subscription_trials`, K8). Memilih plan saat trial mempertahankan tanggal akhirnya. Saat berakhir: plan yang dipilih, lalu plan default, lalu `expired`.
- [x] **Perpanjangan** (`cmd/worker`): periode baru menyambung dari akhir periode lama tanpa celah, menerapkan perubahan terjadwal, dan menyegarkan snapshot. Satu transaksi per subscription dengan `FOR UPDATE SKIP LOCKED`, aman multi-replika, dan dapat mengejar beberapa periode sekaligus.
- [x] **Ganti plan:** `effective` = `now` atau `period_end`. Default: `now` bila tidak ada benefit yang berkurang, selain itu `period_end`. Dibandingkan dari **benefit**, bukan harga. `POST .../scheduled-change/cancel` membatalkannya.
- [x] **Pemakaian harus muat.** Pindah ke plan yang batasnya di bawah pemakaian ditolak 409 beserta daftar benefitnya, kecuali `force` oleh platform admin. Benefit yang di-override dilewati. Tidak berlaku untuk akhir trial (K13).
- [x] **Batal:** seketika atau di akhir periode. `POST .../reactivate` selama masih live, atau membuat subscription baru bila tidak.
- [x] **Add-on:** `PATCH` jumlah, `DELETE`; keduanya mengganti snapshot dan menulis `subscription_addon.updated`/`.removed`. Add-on dibawa saat perpanjangan.
- [x] **Jeda.** Saat company diaktifkan kembali dari `suspended`, akhir periode yang masih berjalan digeser selama masa jeda.
- [x] Company `closed` membatalkan seluruh subscription dalam transaksi yang sama (cacat 11).
- [x] **Impor:** platform admin dapat membuat subscription dengan tanggal periode, akhir trial, dan harga khusus, untuk memindahkan pelanggan dari sistem lama.
- [x] **Pemberitahuan** trial akan berakhir (7 dan 1 hari) lewat `MailQueue` ke pemegang `company.manage`, sekali per tanggal akhir.
- [x] **Audit** untuk semua perubahan, termasuk yang dilakukan worker (pelaku `system`).

Migrasi: `extend_subscriptions`, `create_subscription_trials`.

### S4 — Entitlement & usage

Selesai 2026-12-01. Berbeda dari rencana: `ETag` mencakup pemakaian dan terpisah dari `revision`; kolom `solutions.access_mode` dibuat di sini (tanpa API) karena penegakan kursi memerlukannya. UI override menyusul di S5.

- [x] **Respons entitlement** ditambah `access_mode`, `grace_ends_at`, `trial_ends_at`, `next_change_at`, dan `revision`. `revision` berubah setiap kali hasil dapat berubah, dan dipakai sebagai `ETag` (`If-None-Match` → 304).
- [x] **`entitlement.changed`** memuat `access_mode` dan `revision`, ditulis juga saat trial berakhir, tenggang habis, override berubah, dan add-on berubah.
- [x] **Override** (`company_benefit_overrides`): `company_id`, `benefit_id`, `value`, `reason` wajib, `expires_at`. Satu yang berlaku per benefit per company. Override menggantikan hasil akhir benefit, setelah agregasi plan dan add-on. CRUD platform admin, diaudit.
- [x] **`POST /companies/{id}/solutions/{id}/entitlements/check`** (batch): `benefit`, `adding`, dan opsional `current`. Tanpa `current` memakai usage terakhir. Hasil per item: `allowed`, `limit`, `would_be`, dan alasan (`no_subscription`, `read_only`, `not_included`, `limit_exceeded`). Hanya membaca, bukan memesan kuota.
- [x] **Baca usage:** `GET .../usage` dan `.../usage/{benefitCode}`.
- [x] **`usage.limit_reached`** dihitung dari nilai sebelum dan sesudah yang dikembalikan statement upsert yang sama (cacat 7).
- [x] **Sumber usage platform.** `benefits.usage_source` (`reported` default, `platform.members`, `platform.branches`). Untuk sumber platform, laporan solution ditolak dan `used` dihitung langsung dari data.
- [x] **Seat** (`platform.members`): member yang tidak dikeluarkan dan memegang minimal satu role solution itu, termasuk undangan. Pemberian role **pertama** yang melewati batas ditolak 409 `DOMAIN_SEAT_LIMIT_REACHED`, di semua jalur (satuan, bulk, ganti seluruhnya, token service), dengan kunci per company + solution. Role turunan `company_admin` dihitung, tetapi tidak pernah ditolak.
- [x] Batas ditegakkan hanya pada solution ber-`access_mode = subscription`. Pada `open`, seat dilaporkan saja.

Migrasi: `create_company_benefit_overrides`, `add_benefit_usage_source`.

### S5 — Company berlangganan

Selesai 2026-12-01. Berbeda dari rencana: plan default otomatis dipasang di transaksinya sendiri sebelum `authorize`/`switch-company` (urutan kunci), dan belum terpicu dari login langsung ke solution dengan satu company; itu bagian S6.

Permission platform baru **`subscription.manage`**, masuk `company_admin`. Membaca terbuka untuk member aktif.

> Permission platform baru menambah syarat "pemegang seluruh permission platform". Seperti pada C1, seeder console wajib dijalankan sebelum kode baru menerima trafik, dan role custom yang lengkap perlu ditambah permission ini.

- [x] `GET /companies/{id}/solutions/{id}/plans`: plan publik yang dapat dipilih company, beserta yang tidak muat dan alasannya.
- [x] `POST /companies/{id}/solutions/{id}/subscribe`: hanya plan `self_service`. Trial dimulai bila tersedia. Idempotent: plan yang sama mengembalikan subscription yang ada.
- [x] Ganti plan, batal di akhir periode, batalkan perubahan terjadwal, dan pilih plan saat trial oleh company, dengan aturan S3 tanpa `force`.
- [x] **Permintaan plan** untuk plan yang bukan `self_service`: company mengajukan, platform admin menyetujui (memasang plan) atau menolak dengan alasan. Maksimal satu yang menunggu per company per solution.
- [x] **Plan default otomatis** (`solutions.auto_subscribe`, default mati): saat user pertama membuka solution ber-gate dan company belum pernah berlangganan, plan default dipasang di dalam transaksi `authorize`/`switch-company`. Company yang pernah membatalkan **tidak** dipasang otomatis.
- [x] Role `grant_to_company_admin` diberikan saat berlangganan (`GrantForSubscription`), dalam transaksi yang sama.
- [x] **UI console:** halaman **Langganan** di company (plan aktif, akhir trial, pemakaian terhadap batas, pilih plan, pengajuan), dan launcher yang menampilkan solution yang belum dilanggan.
- [x] **UI platform admin:** daftar langganan lintas company, detail, override, pengajuan, dan impor.

Migrasi: `create_plan_requests`, `add_solution_auto_subscribe`.

### S6 — Gate per solution

Selesai 2026-12-01. Berbeda dari rencana: `ExchangeCode` tetap `INVALID_GRANT`; routing webhook tetap berbasis langganan live (selisihnya dengan akses `none` hanya sampai worker memproses); pendaftaran melewati company yang pernah berlangganan.

- [x] `solutions.access_mode` (K1, K2), diubah platform admin, diaudit, dan ditolak bila solution belum punya plan default aktif.
- [x] **Satu pintu** `subscription/service.Gate.Ensure(companyID, solutionID)`. Seluruh komentar `GATE-SUBSCRIPTION` dihapus, beserta test yang dikomentari dihidupkan lagi.

| Titik | Saat solution ber-gate dan akses `none` |
|---|---|
| `ListSelectableCompanies`, `SwitchCompany`, login satu company | Company tetap **tampil** dengan `subscription_required: true`; tidak dapat dipilih (403 `SUBSCRIPTION_REQUIRED`) |
| `Authorize`, `ExchangeCode` | 403; console menawarkan halaman Langganan |
| `Apps` | Tampil dengan penanda belum berlangganan |
| Refresh, validasi token, introspeksi | Sesi dilepas dari company, seperti company tidak aktif (A1) |
| `effectiveGrants`, `PermissionHolders` | Kosong |
| `AssignRole`, bulk, ganti, ubah assignment, custom role | 403 |
| Token service: `AccessPolicy` | 403, **kecuali** endpoint entitlement, langganan, dan company, agar solution dapat mengetahui alasannya (cacat 10) |
| Mencabut role, mengeluarkan member, menghapus custom role | **Tetap boleh**; pembersihan tidak boleh terhalang |
| Routing webhook | Solution ber-gate: company dengan akses `full`/`read_only`, ditambah event yang mengakhiri akses. Solution `open`: tidak berubah |

- [x] **Sesi console tidak pernah terkena gate** (K2), dengan test untuk setiap titik di atas.
- [x] **Pendaftaran company lama.** `POST /solutions/{id}/enroll` dengan `plan_id` dan `dry_run`: membuat subscription bagi company aktif yang sudah memakai solution (ada role atau sesi) tetapi belum berlangganan. Idempotent dan dapat diulang.
- [x] **Pemeriksaan sebelum menyalakan:** `GET /solutions/{id}/gate-preview` melaporkan company yang akan kehilangan akses. Mengubah ke `subscription` saat masih ada memerlukan `confirm: true`.
- [x] Gate membaca satu query berindeks. Validasi token tidak boleh bertambah lebih dari satu query.

Kolom `solutions.access_mode` sudah ada sejak S4.

### S7 — Pemeliharaan

Selesai 2026-12-01. Event yang belum di-fan-out juga dipertahankan.

- [x] Retensi `events` dan `webhook_deliveries` (`EVENT_RETENTION`, default 90 hari). Event yang delivery-nya belum selesai tidak dihapus.
- [x] Retensi `usage_records` (`USAGE_RECORD_RETENTION`, default 400 hari). `company_usage` disimpan. Kunci idempotensi yang lebih tua dari masa simpan tidak lagi dijamin.

Migrasi: `add_usage_records_created_at_index`.

## 6. Keamanan & konkurensi

- Semua perubahan subscription mengunci barisnya; pembuatan dijaga `uq_subscriptions_live_company_solution`.
- Self-service memeriksa ulang di dalam transaksi bahwa plan masih aktif, publik, dan `self_service`.
- Company tidak dapat membaca plan tidak publik, override milik company lain, atau catatan internal.
- Token service hanya melihat entitlement solution-nya, dan tidak dapat mengubah langganan.
- Seat dan trial dijaga kunci atau unique constraint, bukan baca lalu tulis.
- Perhitungan waktu memakai clock yang dapat diganti; test tidak memakai `sleep`.

## 7. Test wajib

| Skenario | Fase |
|---|---|
| Batal dan ganti plan bersamaan: hasil akhir selalu `canceled` bila batal dilaporkan berhasil | S1 |
| Batas setiap keadaan akses, tepat di detik perpindahannya | S1 |
| Dua worker memperpanjang subscription yang sama: satu periode, satu event | S3 |
| Worker mati tiga periode lalu menyala: periode tersambung tanpa celah | S3 |
| Batal lalu langganan lagi: trial tidak terulang, termasuk dua permintaan bersamaan | S3 |
| Dua admin memberi role saat seat tersisa satu: tepat satu berhasil | S4 |
| `entitlements/check` = hasil `GET entitlements` untuk semua kombinasi | S4 |
| Override kedaluwarsa: hak kembali tanpa proses apa pun | S4 |
| Gate menyala: console tetap dapat login, memilih company, dan mengelola member | S6 |
| Gate menyala lalu dimatikan: keadaan kembali seperti semula | S6 |
| Setiap titik gate diuji `full`, `read_only`, dan `none` | S6 |
| Dua solution, satu ber-gate satu `open`: tidak saling memengaruhi | S6 |

Setiap fase juga melewati uji mutasi seperti fase auth.

## 8. Breaking change

| Perubahan | Fase | Terdampak |
|---|---|---|
| `plans.price` dan `billing_cycle` pindah ke `cycles[]` | S2 | API plan (belum ada pemakai di console) |
| `change-plan` yang mengurangi hak menjadi terjadwal; `trialing` memerlukan `trial_days` atau `trial_ends_at` | S3 | Pemanggil API langganan |
| `past_due` memberi benefit dan `access_mode` | S1 | Pembaca entitlement |
| Permission platform `subscription.manage` | S5 | Role custom console yang lengkap |
| Company tanpa langganan kehilangan akses | S6 | Hanya solution yang gate-nya dinyalakan |

## 9. Urutan menyalakan satu solution

1. Sync benefit, lalu isi plan dan plan default.
2. Solution membaca `access_mode` dan entitlement, dan menegakkan batasnya.
3. `enroll` dengan `dry_run`, periksa, lalu jalankan.
4. `gate-preview` harus kosong.
5. Ubah `access_mode` ke `subscription`. Bila ada masalah, kembalikan ke `open`.

## 10. Keputusan

Diputuskan 2026-12-01: seluruh usulan dipakai.

| # | Pertanyaan | Diputuskan | Dampak bila berbeda |
|---|---|---|---|
| 1 | Selama billing mati, periode habis diapakan? | Diperpanjang otomatis gratis (K6) | Bila tidak, company turun ke `read_only` dan admin harus memperpanjang manual |
| 2 | Plan berbayar boleh dipilih company sendiri? | Tidak; lewat pengajuan yang disetujui admin (K7) | Bila boleh, siapa pun dapat memakai plan termahal tanpa membayar |
| 3 | Trial habis tanpa memilih plan? | Turun ke plan default | Bila tidak ada plan default: `expired` |
| 4 | Jumlah cabang dibatasi platform? | Tidak, dilaporkan saja (K12) | Bila ya, perlu aturan saat beberapa solution memiliki batas berbeda |
| 5 | Masa tenggang dan baca saja | 7 dan 30 hari | Hanya config |
| 6 | Company baru otomatis mendapat plan default? | Mati; diatur per solution | Hanya mengubah `auto_subscribe` |
