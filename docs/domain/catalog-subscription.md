# Katalog & Subscription

Tabel: `solutions`, `plans`, `addons`, `benefits`, `plan_benefits`, `addon_benefits`, `subscriptions`, `subscription_addons`, `subscription_benefit_snapshots` ([skema](../reference/database.md)).

## Solution

- `code` unik, tidak dapat diubah, dan menjadi `aud` token user. Status: `active`, `inactive`.
- Solution `inactive` dan isi katalognya hanya terlihat oleh platform admin; pemanggil lain mendapat 404.
- Solution milik sesi yang sedang dipakai tidak dapat dinonaktifkan.
- `launch_url`, `icon_url`, dan `redirect_uris` dipakai untuk menu aplikasi dan [SSO](authentication.md#sso-console-ke-solution). Origin dari URL tersebut otomatis diizinkan CORS selama solution `active`.

## Plan dan add-on

- Harga bertipe `NUMERIC(18,2)`. Request menerima angka atau string dengan maksimal dua desimal; respons selalu string, misalnya `"150000.00"`.
- `billing_cycle`: `monthly` atau `yearly`. Mata uang default IDR.
- Non-admin hanya melihat plan dan add-on yang `is_active`.
- `PUT .../benefits` mengganti seluruh isi dalam satu transaksi; array kosong menghapus semuanya.

## Benefit

| Atribut | Aturan |
|---|---|
| `value_type` | `boolean`, `integer`, `decimal`, `string`, `json` |
| `aggregation_strategy` | Boolean: `any_true`, `override`. Angka: `sum`, `max`, `min`, `override`. String dan JSON: `override` |
| `metering` | `none`, `counter`, `gauge`. Selain `none` hanya untuk benefit angka |
| `usage_reset` | `never`, `billing_period`, `monthly`. Selain `never` hanya untuk `counter` |

Nilai benefit angka wajib ≥ 0, kecuali `-1` yang berarti **unlimited**. Nilai di plan dan add-on divalidasi terhadap `value_type`, dan benefit harus milik solution yang sama.

## Subscription

| Status | Live | Usable |
|---|---|---|
| `trialing` | Ya | Ya |
| `active` | Ya | Ya |
| `past_due` | Ya | Tidak |
| `canceled` | Tidak | Tidak |
| `expired` | Tidak | Tidak |

- Maksimal satu subscription *live* per company per solution, dijaga partial unique index.
- Subscription dikelola platform admin. Belum ada integrasi pembayaran maupun proses otomatis untuk `past_due` dan `expired`.
- Setiap perubahan subscription memuat dan mengunci barisnya di dalam transaksi (`SubscriptionUseCase.withSubscription`). Pembuatan mengunci baris company.
- Akhir periode adalah tanggal mulai ditambah satu bulan atau satu tahun, dijepit ke akhir bulan (31 Januari menjadi 28 Februari).
- Add-on yang dibatalkan lalu dipasang lagi mengaktifkan ulang baris lamanya.

## Snapshot

Snapshot menyimpan nilai benefit saat pembelian. Entitlement **selalu** dihitung dari snapshot, bukan dari plan atau add-on master.

| Kejadian | Aksi |
|---|---|
| Subscription dibuat | Salin benefit plan |
| Plan diganti | Hapus snapshot plan lama, salin plan baru |
| Add-on dipasang | Salin benefit add-on |
| Add-on dibatalkan | Hapus snapshot add-on (endpoint-nya [belum tersedia](../roadmap.md)) |
| Subscription dibatalkan | Snapshot dipertahankan sebagai histori |

## GATE-SUBSCRIPTION

**Nonaktif sementara.** Syarat "company berlangganan solution" di-comment di kode, sehingga semua company aktif dapat memakai semua solution. Cari `GATE-SUBSCRIPTION` untuk menemukan seluruh titiknya, termasuk test.

> **Jangan dinyalakan dengan membuka komentar.** Console ikut dianggap wajib dilanggan, sehingga user tidak dapat memilih company. Rencana penggantinya ada di [plan subscription](../plan/subscription.md).

| Titik | Perilaku saat diaktifkan |
|---|---|
| `AccessPolicy` (token service), termasuk laporan usage | Hanya company yang berlangganan solution client |
| `ListSelectableCompanies`, `SwitchCompany` | Hanya company dengan subscription usable |
| `Authorize`, `Apps` (SSO) | Hanya solution yang dilanggan company |
| `CreateForCompany` (custom role) | Ditolak tanpa subscription usable |
| `AssignRole` | Ditolak tanpa subscription usable |
| `effectiveGrants` (authz) | Tidak ada izin tanpa subscription usable |
| `CompanyAdminGranter`, `SubscriptionUseCase.Create` | Role turunan `company_admin` hanya untuk solution yang dilanggan, menyusul saat company berlangganan |
| `PermissionHolders` | Kosong tanpa subscription usable |

Routing event company dan user, entitlement, serta periode usage `billing_period` **tetap** berbasis subscription. Akibatnya company tanpa subscription dapat memakai solution, tetapi event company dan user-nya tidak sampai ke solution itu.

## Catatan tambahan

- Perubahan plan dan add-on master tidak menghasilkan event.
- Nilai benefit `integer` harus bulat; nilai `json` harus object atau array.
- Harga ditolak bila memakai notasi eksponen.
- Validasi nilai plan dan add-on dilakukan `benefit/service.AssignmentValidator`; pembentukan snapshot oleh `SnapshotBuilder`.
- CORS untuk origin solution di-cache 30 detik dan langsung disegarkan saat solution diubah.
