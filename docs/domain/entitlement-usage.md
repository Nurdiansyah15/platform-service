# Entitlement & Usage

Tabel: `usage_records`, `company_usage`, `company_benefit_overrides`, serta snapshot dari [subscription](catalog-subscription.md#snapshot). Panduan untuk solution: [langganan & entitlement](../../web/content/docs/13.langganan-entitlement.md), [laporan pemakaian](../../web/content/docs/14.usage.md).

## Perhitungan entitlement

Sumbernya adalah snapshot subscription *live* yang masih memberi [akses](#akses): snapshot plan ditambah snapshot add-on yang masih `active`. Perhitungan dilakukan `entitlement/service.Calculate` dengan `big.Rat`, tanpa float.

| Strategi | Hasil | Nilai `-1` (unlimited) |
|---|---|---|
| `sum` | Plan + Σ(add-on × quantity) | Hasil menjadi unlimited |
| `max` | Nilai tertinggi; quantity tidak dikalikan | Hasil menjadi unlimited |
| `min` | Nilai terendah; quantity tidak dikalikan | Diabaikan, kecuali semuanya unlimited |
| `any_true` | OR seluruh nilai | — |
| `override` | Add-on aktif yang terakhir dipasang; tanpa add-on memakai plan | Berlaku apa adanya |

- Benefit unlimited dilaporkan sebagai `unlimited: true` dan `limit: null`.
- Tanpa akses, seluruh benefit dikembalikan dengan `granted: false`. `subscription` bernilai `null` bila company tidak punya subscription live.
- Benefit yang di-meter memuat `limit`, `used`, `remaining`, `limit_reached`, serta periodenya. `remaining = max(limit − used, 0)`.
- Platform tidak memblokir aksi di solution. Solution yang menegakkan batas.

## Akses

`access_mode` di respons entitlement dihitung `subscription/service.AccessRules` dari subscription, status company, dan waktu saat dibaca, sehingga tidak bergantung pada proses latar.

| Keadaan | `access_mode` |
|---|---|
| Tidak berlangganan, `canceled`, `expired`, atau company `closed` | `none` |
| `active` dengan perpanjangan otomatis, atau dengan plan terjadwal | `full` |
| `cancel_at_period_end`, sampai akhir periode / setelahnya | `full` / `none` |
| `trialing`, sampai akhir trial | `full` |
| `trialing` lewat waktu: plan sudah dipilih / belum | `full` / `read_only` sampai worker memprosesnya |
| `active` tanpa `auto_renew` lewat periode | Sama dengan `past_due` |
| `past_due`, kurang dari `SUBSCRIPTION_GRACE` sejak akhir periode | `full` |
| `past_due`, kurang dari `SUBSCRIPTION_READ_ONLY` sejak akhir periode | `read_only` |
| `past_due` sesudahnya | `none` |
| Company `suspended` | Paling tinggi `read_only` |

Benefit tetap dilaporkan pada `read_only`; solution menolak operasi tulis. Aturan akhir periode ada di [katalog & subscription](catalog-subscription.md#akhir-periode).

## Override

Penyesuaian nilai satu benefit untuk satu company, dikelola platform admin dengan alasan wajib dan masa berlaku opsional. Menggantikan **hasil akhir** (setelah agregasi plan dan add-on), termasuk bila lebih kecil. Satu per benefit per company; memasang lagi menggantikan yang lama.

- Masa berlaku diperiksa saat dibaca, sehingga hak kembali tanpa proses apa pun.
- Tidak memberi hak bila akses `none`.
- Benefit yang di-override dilewati saat ganti plan dan `apply` menentukan hak yang berkurang.
- Perhitungan dengan override selalu lewat `Source.Entitlement`; jangan memanggil `Calculate` langsung untuk hak company.

## Revision dan cache

`revision` adalah sidik dari semua yang menentukan hak: tingkat akses dan tanggalnya, langganan, serta nilai setiap benefit. Pemakaian tidak memengaruhinya. Dihitung `usecase/entitlement.Evaluator`, dipakai bersama respons dan event.

`GET .../entitlements` mengirim `ETag` dari seluruh isi, termasuk pemakaian, karena respons memuat `used`. `If-None-Match` yang cocok menghasilkan 304.

`entitlement.changed` memuat `access_mode` dan `revision` sesudah perubahan, diisi `entitlement.Outbox` di transaksi yang sama. Datanya harus sudah disimpan sebelum `Append`. Worker menulisnya juga untuk hak yang berubah hanya karena waktu: tenggang habis (`grace_ended`) dan override berakhir (`override_expired`), masing-masing sekali.

`next_change_at` adalah perubahan terdekat karena waktu. Solution yang menyimpan cache wajib membaca ulang pada saat itu.

## Cek kuota

`POST .../entitlements/check` memeriksa beberapa benefit sekaligus. Hanya membaca, **tidak memesan kuota**: dua pemeriksaan bersamaan dapat sama-sama lolos.

`adding` default 1. Tanpa `current` dipakai pemakaian terakhir; untuk sumber platform `current` diabaikan. Alasan pertama yang cocok dipakai.

| `reason` | Keadaan |
|---|---|
| `no_subscription` | Akses `none` |
| `read_only` | Akses `read_only` |
| `not_included` | Tidak diberikan, atau fitur bernilai `false` |
| `limit_exceeded` | `current + adding` melebihi batas |

## Sumber pemakaian

| `usage_source` | `used` berasal dari |
|---|---|
| `reported` | Laporan solution |
| `platform.members` | Member yang tidak dikeluarkan (termasuk undangan) dan memegang minimal satu role solution |
| `platform.branches` | Cabang company yang belum dihapus. Bila benefit ber-`enforcement: hard` dan solution ber-`access_mode = subscription`: hanya cabang yang **aktif di solution** ([cabang aktif solution](#cabang-aktif-solution)) |

Sumber platform hanya untuk benefit `integer` ber-`gauge`, dihitung langsung saat dibaca, dan laporan solution ditolak 422. Tidak dapat diubah setelah dibuat.

`enforcement` (`report` default | `hard`) menentukan apakah platform menegakkan batasnya. `hard` hanya untuk `platform.branches` (422 `DOMAIN_BENEFIT_ENFORCEMENT_INVALID` untuk yang lain); kursi `platform.members` selalu ditegakkan di solution ber-gate. Berbeda dengan `usage_source`, `enforcement` boleh diubah, baik lewat sync maupun console (benefit manual).

### Batas pengguna

Pada solution ber-`access_mode = subscription`, role **pertama** untuk seorang user ditolak 409 dengan `error_code` `SEAT_LIMIT_REACHED` (pesan `DOMAIN_SEAT_LIMIT_REACHED`) bila melewati batas `platform.members` (`entitlement.SeatGuard`). Kode tersendiri ini membedakannya dari `ERR_CONFLICT` lain, mis. role yang sudah dimiliki. Berlaku di semua jalur: satuan, bulk, ganti seluruhnya, dan token service.

- Dijaga advisory lock per company + solution, diambil **sebelum** kunci role.
- User yang sudah menempati kursi bebas menambah, mengganti, dan mengubah role, walau batas sudah terlampaui.
- Benefit kursi yang tidak diberikan plan berarti batas nol. Akses `none` tidak diperiksa di sini.
- Role turunan `company_admin` dihitung, tetapi tidak pernah ditolak.
- Solution `open` hanya melaporkan. `access_mode` belum dapat diubah lewat API sampai [S6](../plan/subscription.md#s6--gate-per-solution).

### Cabang aktif solution

Membuat cabang di company selalu bebas, karena cabang dipakai bersama semua solution. Yang dibatasi adalah cabang yang **dipakai** satu solution. Solution **ber-batas cabang** = `access_mode = subscription` dan punya benefit `platform.branches` ber-`enforcement: hard` yang active (`entitlement.BranchGuard`, tabel `solution_branches`, baris ada = aktif). Solution lain memakai seluruh cabang company.

- `GET /companies/{cid}/solutions/{sid}/branches` menampilkan cabang company beserta `active` dan `limited`. `PUT .../{branchId}` mengaktifkan, `DELETE` menonaktifkan. Melewati batas: 409 `error_code` `BRANCH_LIMIT_REACHED` (pesan `DOMAIN_BRANCH_LIMIT_REACHED`). Solution tidak ber-batas: 409 `DOMAIN_SOLUTION_BRANCHES_NOT_LIMITED`. Cabang ber-status `inactive` tidak dapat diaktifkan (422 `DOMAIN_BRANCH_INACTIVE`).
- Akses: baca untuk member aktif dan token service milik solution (`org:read`); tulis butuh `branch.manage` pada cabang itu, atau token service milik solution (`org:write`). Platform admin bebas.
- Batas = nilai benefit hard (beberapa benefit hard: yang terkecil). Benefit yang tidak diberikan plan dan akses `none` berarti tanpa ruang. Dijaga advisory lock `branches:` per company + solution.
- Aktivasi otomatis oleh sistem (`activated_by` kosong): cabang baru (status `active`) selama ada ruang; langganan baru; solution mulai ber-batas (`access_mode` menjadi `subscription`, atau benefit hard pertama lewat sync / console). Dua yang terakhir mengisi cabang tertua sampai batas.
- **Batas turun tidak menonaktifkan cabang.** Cabang yang sudah aktif tetap berjalan; aktivasi baru ditolak sampai jumlahnya di bawah batas. Console menampilkan peringatan.
- Cabang dihapus dilepas dari semua solution (tanpa event tersendiri; `branch.deleted` sudah cukup).
- Sesi solution ber-batas cabang hanya memakai cabang aktif: `/auth/branches`, `switch-branch`, validasi ulang token, refresh, dan tukar kode SSO. Cabang dinonaktifkan: token ber-`bid` cabang itu ditolak 401 dan refresh melepasnya.
- Role assignment ber-scope cabang yang tidak aktif di solution role-nya ditolak 422 `DOMAIN_BRANCH_NOT_ACTIVE_FOR_SOLUTION`. Assignment lama tidak dihapus.
- Event `solution_branch.activated` / `.deactivated` (hanya ke solution itu), diaudit.

## Pelaporan usage

Hanya token service ber-scope `usage:write` untuk solution miliknya.

| `metering` | Endpoint | Efek |
|---|---|---|
| `counter` | `POST .../usage` (delta > 0) | `used = used + quantity`, upsert atomik |
| `gauge` | `PUT .../usage/{benefitCode}` (absolute ≥ 0) | `used = quantity`; laporan yang lebih lama dari `last_occurred_at` diabaikan |
| `none` | — | Laporan ditolak |

Koreksi dengan delta negatif tidak didukung.

### Periode

| `usage_reset` | Periode |
|---|---|
| `never` | Tetap, mulai 1970-01-01 tanpa akhir |
| `monthly` | Bulan kalender UTC |
| `billing_period` | Periode subscription live; tanpa subscription atau tanggal periode memakai bulan kalender UTC |

### Idempotensi

Setiap laporan wajib membawa `idempotency_key`, unik per solution.

| Kondisi | Respons |
|---|---|
| Key baru | 201 untuk `POST`; laporan diterapkan |
| Key sama, payload sama | 200 dengan `replayed: true`; tidak diterapkan ulang |
| Key sama, payload berbeda | 409 |

Key dijamin selama `USAGE_RECORD_RETENTION` (default 400 hari, sejak laporan diterima). Setelah itu catatannya dihapus dan key yang sama dianggap laporan baru; total di `company_usage` tidak berubah.

Event `usage.limit_reached` ditulis hanya saat pemakaian **melewati** batas, yaitu sebelumnya di bawah limit dan sekarang mencapai atau melampauinya. Nilai sebelum dan sesudah dibaca di bawah kunci baris yang sama, sehingga laporan paralel menghasilkan tepat satu event.

## Arti metering

| `metering` | Arti | Contoh |
|---|---|---|
| `none` | Tidak diukur: fitur on/off atau nilai statis | `export_pdf = true` |
| `counter` | Bertambah lewat laporan delta | Jumlah transaksi, API call |
| `gauge` | Nilai absolut terkini; tidak di-reset | Karyawan aktif, storage terpakai |

`quantity` bertipe `NUMERIC(18,4)` dan menerima angka atau string. Satu laporan menyimpan record dan memperbarui `company_usage` dalam satu transaksi. Di `on_prem`, entitlement dirancang berasal dari [license](licensing.md).
