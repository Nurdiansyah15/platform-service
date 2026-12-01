# Entitlement & Usage

Tabel: `usage_records`, `company_usage`, serta snapshot dari [subscription](catalog-subscription.md#snapshot).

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

Event `usage.limit_reached` ditulis hanya saat pemakaian **melewati** batas, yaitu sebelumnya di bawah limit dan sekarang mencapai atau melampauinya.

## Arti metering

| `metering` | Arti | Contoh |
|---|---|---|
| `none` | Tidak diukur: fitur on/off atau nilai statis | `export_pdf = true` |
| `counter` | Bertambah lewat laporan delta | Jumlah transaksi, API call |
| `gauge` | Nilai absolut terkini; tidak di-reset | Karyawan aktif, storage terpakai |

`quantity` bertipe `NUMERIC(18,4)` dan menerima angka atau string. Satu laporan menyimpan record dan memperbarui `company_usage` dalam satu transaksi. Di `on_prem`, entitlement dirancang berasal dari [license](licensing.md).
