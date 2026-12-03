# Plan Entitlement HR dari Platform

Status: **selesai 2026-12-02** (sisi platform; HR masih menyisakan penegakan kuota cabang) · Disusun 2026-12-02 · Dasar: `main` `1bde182`

Lanjutan [integrasi HR](hr-integration.md). Hak fitur dan kuota HR dibaca dari langganan company di platform, dan HR tidak lagi membuat langganan sendiri. Pekerjaan sisi HR ada di plan pasangannya: `HR-SYSTEM-DOCS/integrations/platform/plan-entitlement.md`. Dokumen ini hanya memuat bagian platform. Pemetaan kemampuan HR terhadap fitur subscription platform sudah ada di [catatan subscription HR](subscription-hr.md).

## 1. Ruang lingkup

| Masuk | Tidak masuk |
|---|---|
| Katalog benefit HR lewat `benefits/sync` | Migrasi langganan dan tenant HR lama (tidak ada impor, tidak ada mode banding) |
| Plan HR di platform (Free, Starter, Pro, Enterprise) beserta siklus dan trial | Billing, invoice, dan pembayaran (tetap ditunda di platform) |
| Entitlement dan laporan pemakaian HR lewat API platform | Harga khusus Enterprise sebagai perhitungan |
| Gate langganan HR (`access_mode = subscription`, `auto_subscribe`) | Dev utama dan staging HR (tetap memakai langganan lokal) |
| Uji E2E di platform-dev HR | HTTPS dan production |

Tidak ada migrasi data: platform-dev HR sudah dimulai dari data kosong (keputusan K2 plan integrasi). Karena itu langkah 2–4 di [urutan pindah](subscription-hr.md#urutan-pindah) (mode banding dan impor) tidak dipakai.

## 2. Pemetaan benefit

Kode benefit HR dipakai apa adanya, sehingga gate di HR tidak berubah.

| Kode | Arti | `value_type` | Agregasi | `metering` | `usage_source` |
|---|---|---|---|---|---|
| `core_hr` | Core HR | `boolean` | `any_true` | `none` | — |
| `attendance` | Absensi | `boolean` | `any_true` | `none` | — |
| `attendance.overtime` | Lembur | `boolean` | `any_true` | `none` | — |
| `leave` | Cuti | `boolean` | `any_true` | `none` | — |
| `payroll` | Payroll | `boolean` | `any_true` | `none` | — |
| `max_employees` | Karyawan aktif | `integer` | `sum` | `gauge` | `reported` |
| `max_devices` | Mesin absensi | `integer` | `sum` | `gauge` | `reported` |
| `max_branches` | Cabang | `integer` | `sum` | `gauge` | `platform.branches` (`enforcement: hard`) |
| `max_users` | Akun pengguna | `integer` | `sum` | `gauge` | `platform.members` |

- `max_users` memakai kursi platform: role HR **pertama** untuk seorang user ditolak 409 `SEAT_LIMIT_REACHED` bila batas terlampaui. Hitungannya member yang tidak dikeluarkan (termasuk undangan) dan memegang role HR. Ini sedikit berbeda dari hitungan HR sekarang (akun aktif); perbedaannya diterima.
- `max_branches` ditegakkan platform sebagai **cabang aktif per solution** (`enforcement: hard`, sama dengan POS): pembuatan cabang tetap bebas (K12), company memilih di console cabang mana yang aktif untuk HR sampai batas plan. HR hanya memakai cabang aktif: cabang lain dicerminkan nonaktif, dan karyawan tidak dapat ditempatkan di sana (422 `BRANCH_NOT_ACTIVE`). Karyawan yang sudah ada di cabang yang kemudian dinonaktifkan tetap di sana.

## 3. Plan

Diisi platform admin di console, menyalin katalog HR. Harga hanya informasi katalog.

| Plan | Publik | `self_service` | Default | Trial | Harga | Benefit |
|---|---|---|---|---|---|---|
| Free | Ya | Ya | **Ya** | — | `flat` 0 | `core_hr`; karyawan 15, cabang 1, akun 3, mesin 0 |
| Starter | Ya | Ya | — | 14 hari | `per_unit` 15.000 per karyawan | + `attendance`, `attendance.overtime`, `leave`; karyawan 50, cabang 3, mesin 2, akun 10 |
| Pro | Ya | Ya | — | 14 hari | `per_unit` 35.000 per karyawan | Semua fitur; karyawan 500, cabang 10, mesin 10, akun 50 |
| Enterprise | Tidak | — | — | — | `custom` | Semua fitur, semua kuota `-1` |

Siklus setiap plan: `monthly` (1 bulan), `quarterly` (3 bulan, diskon 5%), `annual` (12 bulan, diskon 15%). Harga per siklus dihitung dari tarif bulanan HR.

## 4. Langkah di platform

| # | Langkah | Oleh | Kapan |
|---|---|---|---|
| 1 | Tambah scope client HR: `entitlements:read`, `usage:write` | Platform admin | Awal |
| 2 | Sync benefit | HR (`platform-sync`) | Setelah HR fase E1 |
| 3 | Isi plan §3, Free sebagai default | Platform admin | Setelah langkah 2 |
| 4 | Tambah event webhook HR: `entitlement.changed`, `subscription.*`, `usage.limit_reached` | Platform admin | Awal |
| 5 | Ubah solution HR ke `access_mode = subscription` dan nyalakan `auto_subscribe` | Platform admin | Setelah HR fase E4 |

**Hasil (2026-12-02):** langkah 1 dan 4 selesai lewat API (scope client menjadi 10, webhook HR 21 jenis event). Langkah 2: sync HR membuat 9 benefit, sync ulang tanpa perubahan. Langkah 3: empat plan §3 dibuat beserta siklus dan nilai benefit. Langkah 5 (setelah HR E4): `gate-preview` melaporkan 14 company pemakai, 9 tanpa langganan; ke-9 didaftarkan ke Free lewat `enroll`, lalu `access_mode = subscription` dan `auto_subscribe` dinyalakan tanpa company terblokir.

Setelah langkah 5:

- Company yang belum pernah berlangganan otomatis mendapat Free saat login, `authorize`, atau `switch-company`. Company uji dari plan integrasi ikut mendapat Free saat dibuka lagi.
- Event company hanya dikirim ke HR untuk company yang berlangganan. Aturan member pemegang role untuk solution `open` tidak lagi dipakai HR.
- Pemilik company mengganti plan sendiri di console (`/companies/{id}/subscriptions`, permission `subscription.manage`). Plan Enterprise dipasang platform admin.

## 5. Yang diverifikasi di sisi platform

Kontrak yang dipakai HR dan sudah ada:

| Kebutuhan HR | Endpoint / fitur |
|---|---|
| Katalog benefit | `PUT /solutions/{id}/benefits/sync` |
| Hak company | `GET /companies/{cid}/solutions/{sid}/entitlements` (`ETag`, `revision`, `next_change_at`) |
| Pemakaian | `PUT .../usage/{benefitCode}` (gauge, `idempotency_key`) |
| Invalidasi cache | Webhook `entitlement.changed` |
| Kursi | `SeatGuard` pada pemberian role |
| Gate | `Gate.Ensure` (403 `SUBSCRIPTION_REQUIRED`) saat login, `authorize`, `switch-company` |

Yang dicek selama uji E2E dan diperbaiki di platform bila gagal:

- [x] `auto_subscribe` berjalan di ketiga jalur masuk (login satu company, SSO dari console, ganti company) — E6.
- [x] Penolakan kursi lewat token service mengembalikan kode yang dapat dipetakan HR (2026-12-02, ditemukan di E2). Sebelumnya batas kursi dan role ganda sama-sama `ERR_CONFLICT`; kini batas kursi memakai `error_code` `SEAT_LIMIT_REACHED` (409). Test `TestSeats_EnforcedOnEveryPath`, `TestRoleAssignment_Success_AndDuplicate`.
- [x] `entitlement.changed` sampai ke HR untuk ganti plan, override, dan langganan berakhir; perubahan karena waktu (override berakhir, tenggang habis) juga terbaca HR lewat `next_change_at` tanpa menunggu event — E6.
- [x] Console menampilkan pemakaian `max_employees` dan `max_devices` hasil laporan HR — E3, E6.
- [x] Berlangganan dan ganti plan `self_service` dari console untuk solution HR — E2–E6. Pengajuan plan Enterprise memakai alur umum console (tidak diuji khusus untuk HR).

Hasil HR E6 (2026-12-02): 34/34 dan seluruh regresi lulus; detail di `HR-SYSTEM-DOCS/integrations/platform/hasil-uji-entitlement.md`. Perubahan kode platform hanya `SEAT_LIMIT_REACHED` (tercatat di roadmap).

## 6. Selesai bila

- Uji E2E di plan HR (fase E6) lulus seluruhnya.
- Tidak ada perubahan kode platform, atau setiap perubahan memiliki test dan dicatat di [roadmap](../roadmap.md).
- Panduan integrasi (`web/content/docs`) diperbarui bila ada langkah entitlement yang ternyata kurang jelas.
