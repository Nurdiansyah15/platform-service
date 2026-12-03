# Catatan Integrasi HR terhadap Plan Subscription

Pelengkap [plan platform](subscription.md), khusus HR-SYSTEM-API (`development` `bf23949`). Tidak menambah kebutuhan ke platform. HR dapat membaca entitlement dari platform setelah S4, dan memindahkan langganan setelah S5.

## Kesesuaian

| Kemampuan HR | Platform | Fase |
|---|---|---|
| Benefit `feature` | `boolean`, `any_true` | Ada |
| Benefit `quota`, `-1` tanpa batas | `integer`, `gauge`, `override` | Ada |
| Kode `attendance.overtime` | Kode berjenjang | S2 |
| Katalog benefit dari seeder | `benefits/sync` | S2 |
| Plan Free/Starter/Pro/Enterprise, publik, unggulan, urutan, default | Atribut plan | S2 |
| Siklus bulanan, triwulanan, tahunan | `plan_cycles` | S2 |
| Trial, pilih plan saat trial, batalkan pilihan | Trial | S3 |
| Trial habis → plan default | Sama | S3 |
| Downgrade di akhir periode, dapat dibatalkan | Perubahan terjadwal | S3 |
| Pemakaian harus muat di plan baru | Sama | S3 |
| Perpanjangan menyegarkan snapshot | Sama | S3 |
| Jeda saat suspend manual | Geser akhir periode | S3 |
| Peringatan trial akan berakhir | Email | S3 |
| Override per tenant beserta masa berlaku | Override | S4 |
| `access_mode` `full`/`read_only`/`none` | Sama | S1, S4 |
| `POST /entitlement/check` | `entitlements/check` | S4 |
| `max_users` (aktif + undangan) | Seat, `platform.members` | S4 |
| Self-service ganti plan | Langganan company | S5 |
| Daftar langganan lintas tenant | UI platform admin | S5 |

## Berbeda, perlu disesuaikan di HR

| Perilaku HR | Platform | Yang dilakukan HR |
|---|---|---|
| Override berupa satu kumpulan; yang terbaru menggantikan semuanya | Satu per benefit | Pecah saat impor |
| Downgrade ditentukan dari harga per bulan | Ditentukan dari benefit yang berkurang | Tidak ada; hasilnya dapat berbeda |
| Kuota 0 = tidak termasuk | Batas 0 | Perlakukan sama: penambahan ditolak |
| `max_branches` menolak pembuatan cabang | Pembuatan cabang tidak dibatasi (K12); batasnya **cabang aktif per solution** (`enforcement: hard`), dipilih di console | HR mengirim `max_branches` ber-`enforcement: hard`; cabang yang tidak aktif untuk HR dicerminkan nonaktif, dan penempatan karyawan di cabang nonaktif ditolak 422 `BRANCH_NOT_ACTIVE`. Model yang sama dengan POS (menggantikan hitungan "cabang berisi karyawan" di HR, 2026-12-03) |
| `max_employees`, `max_devices` dihitung lokal | Ditegakkan solution | Tetap lokal; kirim laporan `gauge` setelah perubahan agar console menampilkan pemakaian |
| Masa tenggang dari config billing | Config platform | Pakai `access_mode`, jangan menghitung sendiri |
| Status tenant `trial`, `past_due`, `expired` | Status company dan subscription terpisah | Turunkan dari entitlement |

## Tetap di HR atau ditunda

| Bagian HR | Alasan |
|---|---|
| Invoice, pembayaran manual, dunning, prorata, webhook pembayaran | Billing dan payment ditunda |
| Jumlah seat PEPM dan `min_seats` untuk harga | Perhitungan tagihan; ditunda bersama billing |
| Harga khusus Enterprise | Disimpan sebagai `custom_price`, tidak dihitung |
| Common code, default HR (cuti, payroll, kode), setelan karyawan | Data HR |
| Sesi support dan impersonation | Impersonation (D1) ditunda |
| Ringkasan operasional (jumlah tenant, dsb.) | Dashboard masing-masing |

## Pemetaan kontrak

`entitlementgate` HR sudah menjadi satu pintu (`Resolver.ResolveEntitlement`), sehingga yang diganti cukup implementasinya. Middleware dan pemeriksaan kuota tidak berubah.

| HR | Platform |
|---|---|
| `ResolveEntitlement` | `GET .../entitlements` dengan `ETag`, di-cache |
| `IsFeatureEnabled` | Dari cache yang sama |
| `EnsureQuota` | Hitung lokal terhadap `limit` dari cache |
| Invalidasi cache | Webhook `entitlement.changed`, ditambah `next_change_at` |
| `ProvisionTrialSubscription` | Tidak dipanggil lagi; langganan dibuat di platform |
| `InitializeEntitlement` | Dihapus |
| `SUBSCRIPTION_INACTIVE`, `SUBSCRIPTION_READ_ONLY`, `FEATURE_NOT_IN_PLAN`, `LIMIT_EXCEEDED` | Tetap; diturunkan dari `access_mode` dan benefit |

Bila platform tidak dapat dihubungi, HR memakai cache terakhir **paling lama sampai `next_change_at`**. Tanpa cache, tolak operasi tulis dan jangan menganggap akses penuh.

## Urutan pindah

1. HR menyinkronkan benefit lewat `benefits/sync`; platform admin mengisi plan.
2. Adapter `Resolver` ke platform, di balik config, dengan mode banding: hasil platform dibandingkan dengan hasil HR dan perbedaannya dicatat, tetapi hasil HR yang dipakai.
3. Impor langganan berjalan (plan, siklus, periode, akhir trial, harga khusus, override).
4. Mode banding tanpa perbedaan, lalu adapter dipakai.
5. Hapus pembuatan langganan dari provisioning tenant, termasuk `provision_platform_tenant` di branch integrasi.
6. Platform admin menyalakan gate HR.
7. Halaman plan, langganan, dan override di backoffice diganti tautan ke console.

Untuk platform-dev HR yang dimulai dari data kosong, urutan ini dijalankan tanpa langkah 2–4 (mode banding dan impor); lihat [plan entitlement HR](hr-entitlement.md).

Branch `platform-service-integration-1` belum menyentuh entitlement: tenant hasil provisioning platform masih dibuatkan langganan lokal.

## Keputusan milik HR

- Apakah langganan lokal lama tetap disimpan sebagai riwayat setelah pindah.
- Batas cabang: ditegakkan per karyawan, atau dilepas dari plan.
- Siapa yang mengisi harga katalog selama billing masih di HR.
