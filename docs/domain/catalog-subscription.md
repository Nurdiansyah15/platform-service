# Katalog & Subscription

Tabel: `solutions`, `plans`, `plan_cycles`, `addons`, `benefits`, `plan_benefits`, `addon_benefits`, `subscriptions`, `subscription_trials`, `subscription_trial_reminders`, `subscription_addons`, `subscription_benefit_snapshots` ([skema](../reference/database.md)). Panduan untuk solution: [langganan & entitlement](../../web/content/docs/13.langganan-entitlement.md).

## Solution

- `code` unik, tidak dapat diubah, dan menjadi `aud` token user. Status: `active`, `inactive`.
- Solution `inactive` dan isi katalognya hanya terlihat oleh platform admin; pemanggil lain mendapat 404.
- Solution milik sesi yang sedang dipakai tidak dapat dinonaktifkan.
- `launch_url`, `icon_url`, dan `redirect_uris` dipakai untuk menu aplikasi dan [SSO](authentication.md#sso-console-ke-solution). Origin dari URL tersebut otomatis diizinkan CORS selama solution `active`.

## Plan dan add-on

- Harga bertipe `NUMERIC(18,2)`. Request menerima angka atau string dengan maksimal dua desimal; respons selalu string, misalnya `"150000.00"`.
- Satu plan memiliki satu atau lebih **siklus** (`cycles[]`: `code`, `months`, `price`, `is_active`). Siklus yang tidak disebut saat `PATCH` dinonaktifkan, bukan dihapus. `months` siklus yang ada tidak dapat diubah; buat kode baru. Minimal satu siklus aktif.
- Add-on memakai satu harga dan `billing_cycle` (`monthly`, `yearly`). Mata uang default IDR.
- Harga adalah informasi katalog; platform tidak menghitung tagihan. `price_model`: `flat`, `per_unit` (wajib `unit_benefit_id`, benefit angka aktif), `custom`.
- `is_default` maksimal satu per solution. Menetapkannya memindahkan tanda dari plan lain. Plan default harus aktif dan tidak dapat diarsipkan.
- `self_service` hanya untuk plan `is_public`. `self_service` menentukan plan yang dapat [dipilih company sendiri](#langganan-oleh-company).
- Non-admin hanya melihat plan dan add-on yang `is_active`, beserta siklus yang aktif. Plan tidak publik hanya terlihat oleh platform admin dan token service solution pemiliknya.
- `DELETE` mengarsipkan; ditolak 409 selama dipakai subscription live. Pembuatan subscription menahan baris plan (`FOR SHARE`), sehingga arsip bersamaan tidak lolos.
- `PUT`/`DELETE .../benefits/{benefitId}` mengubah satu nilai.
- `PUT .../benefits` mengganti seluruh isi dalam satu transaksi; array kosong menghapus semuanya.

## Benefit

| Atribut | Aturan |
|---|---|
| `value_type` | `boolean`, `integer`, `decimal`, `string`, `json` |
| `aggregation_strategy` | Boolean: `any_true`, `override`. Angka: `sum`, `max`, `min`, `override`. String dan JSON: `override` |
| `metering` | `none`, `counter`, `gauge`. Selain `none` hanya untuk benefit angka |
| `usage_reset` | `never`, `billing_period`, `monthly`. Selain `never` hanya untuk `counter` |

Kode boleh berjenjang dengan titik (`attendance.overtime`). `code`, `value_type`, dan `metering` tidak dapat diubah. Perubahan `aggregation_strategy` dan `usage_reset` **langsung berlaku** untuk subscription berjalan, karena keduanya dibaca dari master. `group_name` dan `sort_order` hanya tampilan.

| Sumber | Dikelola oleh | Aturan |
|---|---|---|
| `manual` | Platform admin (`POST`, `PATCH`) | Tidak disentuh sync |
| `sync` | Solution (`PUT /solutions/{id}/benefits/sync`, `catalog:sync`) | Hanya dapat dilihat di console; `PATCH` ditolak 409 |

- Sync bersifat replace-all dan idempotent per `version` (`solutions.benefit_catalog_version`). Yang hilang menjadi `deprecated`. Ditolak 409 bila memuat kode benefit manual, atau mengubah `value_type`/`metering`. Nilai per plan tidak ikut sync.
- Benefit `deprecated` tidak dapat dipasang baru, tetapi yang sudah terpasang dan haknya di langganan berjalan tetap ada. Men-deprecate secara manual ditolak selama dipakai plan atau add-on aktif. Lewat sync **tidak** ditolak, agar deploy solution tidak tertahan.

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
- Subscription dikelola platform admin, atau [company sendiri](#langganan-oleh-company) untuk plan `self_service`. Belum ada integrasi pembayaran.
- Setiap perubahan subscription memuat dan mengunci barisnya di dalam transaksi (`SubscriptionUseCase.withSubscription`). Pembuatan mengunci baris company.
- Siklus dipilih lewat `cycle`; kosong berarti siklus aktif terpendek. Kodenya disimpan di `billing_cycle`. Ganti siklus pada plan yang sama memakai `change-plan`.
- Akhir periode adalah tanggal mulai ditambah `months` siklus. Tanggalnya mengikuti `anchor_day`, dijepit ke akhir bulan: 31 Januari, 28 Februari, 31 Maret.
- Harga khusus (`custom_price`) menggantikan harga siklus sampai plan-nya diganti. `note` hanya terlihat platform admin, dan tidak masuk event maupun audit.
- Impor: `current_period_start`, `current_period_end`, `trial_ends_at`, dan `custom_price` dapat diisi saat membuat. `trial_ends_at` pada status `active` berarti trial sudah terpakai.
- Add-on yang dibatalkan lalu dipasang lagi mengaktifkan ulang baris lamanya.

### Akhir periode

Diproses `cmd/worker` setiap menit (`subscription.Lifecycle.RunDue`), hanya di `cloud`. Satu transaksi per subscription dengan `FOR UPDATE SKIP LOCKED`, sehingga aman multi-replika. Yang gagal dilewati dan dicoba lagi di siklus berikutnya. Bila worker sempat mati, beberapa periode dikejar sekaligus dan menghasilkan satu event.

Aturan teratas yang cocok dipakai.

| Keadaan di akhir periode | Hasil |
|---|---|
| `cancel_at_period_end` | `canceled` |
| Trial tanpa pilihan plan | `active` di plan default; tanpa plan default `expired` |
| Ada plan terjadwal | `active` di plan itu |
| Trial dengan pilihan plan | `active` di plan itu |
| `auto_renew = false` | `past_due`, lalu `expired` setelah `SUBSCRIPTION_READ_ONLY` |
| Lainnya | Periode baru dengan plan dan siklus yang sama, dengan harga siklus terkini |

- Periode baru selalu menyambung dari akhir periode lama.
- Plan atau siklus yang sudah nonaktif tetap diperpanjang. Plan yang masih dipakai atau dijadwalkan tidak dapat diarsipkan.

### Trial

- Dimulai dengan `status: trialing`. Lamanya `trial_days` plan, atau `trial_ends_at`. Periode berjalan sama dengan masa trial.
- Sekali per company per solution, dijaga primary key `subscription_trials` dan tidak terhapus oleh pembatalan.
- `change-plan` saat trial langsung berlaku, mempertahankan tanggal akhir, dan menetapkan `convert_after_trial`. Memilih plan yang sama berarti menerimanya.
- Pemegang `company.manage` dengan email terverifikasi diberi tahu 7 dan 1 hari sebelum trial berakhir, sekali per tanggal akhir.

### Ganti plan

- `effective`: `now` atau `period_end`. Kosong berarti `now` bila tidak ada hak yang berkurang (termasuk add-on), selain itu `period_end`. Dibandingkan dari benefit, bukan harga.
- `now` memulai periode baru dan mencabut semua jadwal. `period_end` hanya untuk `active`; memilih lagi menggantikan yang lama, dan `scheduled-change/cancel` membatalkannya.
- Ditolak 409 bila pemakaian benefit yang berkurang melebihi batas barunya, beserta daftarnya di `errors.benefits`. `force` melewatinya. Pemakaian yang mulai dari nol saat perubahan berlaku tidak diperiksa. Akhir trial dan perpanjangan tidak pernah ditolak.

### Batal dan aktifkan lagi

- `cancel` seketika, atau `at_period_end`. `reactivate` mencabut pembatalan terjadwal, atau melanjutkan `past_due` dengan periode yang disambung sampai melewati sekarang. Subscription yang sudah berakhir tidak dapat dihidupkan; buat yang baru.

### Langganan oleh company

Endpoint `/companies/{companyId}/solutions/{solutionId}/...`. Membaca terbuka untuk member aktif; menulis memerlukan permission platform `subscription.manage` di level company. Token service hanya dapat membaca keadaan langganan solution-nya.

| Kemampuan | Aturan |
|---|---|
| `GET plans` | Plan publik yang aktif, beserta `action`: `current`, `subscribe`, `change`, `request`, atau `unavailable` (pemakaian tidak muat, lihat `exceeds`) |
| `POST subscribe` | Hanya plan `self_service`. Trial dimulai bila tersedia dan berakhir menjadi plan itu. Idempotent untuk plan yang sama (200) |
| `subscription/change-plan` | Aturan [ganti plan](#ganti-plan), hanya ke plan `self_service`, tanpa `force` |
| `subscription/cancel`, `/resume` | Batal selalu di akhir periode; `past_due` hanya dilanjutkan platform admin |
| `POST plan-requests` | Plan publik yang bukan `self_service`. Maksimal satu yang menunggu per company per solution (partial unique index) |

Plan diperiksa ulang di dalam transaksi dengan baris plan ditahan. Plan tidak publik dan plan solution lain dilaporkan sama dengan plan yang tidak ada.

**Pengajuan** diputuskan platform admin. `approve` memasang plan dalam transaksi yang sama: langganan baru, atau ganti plan. Bila tidak dapat dipasang (mis. pemakaian tidak muat), pengajuan tetap menunggu. `reject` wajib beralasan, dan alasannya terlihat company.

**Plan default otomatis.** `solutions.auto_subscribe` pada solution ber-`access_mode = subscription`: saat login dengan satu company, `authorize`, atau `switch-company`, company yang **belum pernah** berlangganan dipasangi plan default tanpa trial. Berjalan di transaksinya sendiri sebelum sesi diubah, karena urutan kuncinya (role, company) berbeda dari urutan kunci sesi (user).

**Role turunan.** Setiap langganan baru, dari jalur mana pun, memberi role `grant_to_company_admin` solution itu ke semua pemegang `company_admin` dalam transaksi yang sama (`GrantForSubscription`). Urutan kunci: role `company_admin`, company, subscription, plan.

### Status company

Diterapkan dalam transaksi yang sama dengan perubahan status (`Lifecycle.CompanyStatusChanged`), setelah baris company dikunci.

| Status baru | Subscription live |
|---|---|
| `suspended` | Dijeda (`paused_at`): tidak diproses worker, akses paling tinggi `read_only` |
| `active` | Dilanjutkan; akhir periode yang belum lewat saat dijeda digeser selama jeda |
| `closed` | `canceled`; tidak hidup lagi bila company dibuka kembali |

## Snapshot

Snapshot menyimpan nilai benefit saat pembelian. Entitlement **selalu** dihitung dari snapshot, bukan dari plan atau add-on master.

| Kejadian | Aksi |
|---|---|
| Subscription dibuat | Salin benefit plan |
| `POST /plans/{id}/apply` | Salin ulang benefit plan ke semua subscription live plan itu |
| Plan diganti | Hapus snapshot plan lama, salin plan baru |
| Add-on dipasang | Salin benefit add-on |
| Jumlah add-on diubah | Salin ulang benefit add-on |
| Add-on dilepas | Hapus snapshot add-on |
| Periode diperpanjang, trial berakhir, `past_due` diaktifkan lagi | Salin ulang benefit plan dan semua add-on aktif |
| Subscription dibatalkan | Snapshot dipertahankan sebagai histori |

`POST /plans/{id}/apply` memproses tiap subscription dalam transaksinya sendiri dan melewati yang sudah sama, sehingga aman diulang. Harga, periode, dan add-on tidak berubah. Dengan `dry_run`, hanya melaporkan jumlah yang berubah dan company yang haknya berkurang (`entitlement/service.IsReduced`, dihitung termasuk add-on). Yang berubah menghasilkan `entitlement.changed` dengan `reason = plan_applied`.

## Gate langganan

`solutions.access_mode` menentukan apakah company wajib berlangganan untuk memakai solution: `open` (default) atau `subscription`. Penentunya satu: `subscription/service.Gate`, yang membaca langganan live dan menghitungnya dengan `AccessRules`. Yang ditolak hanya akses `none`; `full` dan `read_only` lolos. Solution console tidak pernah terkena gate, baik di usecase pengubah mode maupun di `Gate`.

| Titik | Solution ber-gate dan akses `none` |
|---|---|
| `GET /auth/companies`, `/auth/apps` | Tetap tampil, `subscription_required: true`; kecuali company yang akan dipasangi plan default saat membuka |
| `switch-company`, `authorize` | 403 `SUBSCRIPTION_REQUIRED` |
| Login dengan satu company | Berhasil tanpa `cid` |
| Tukar kode SSO | `INVALID_GRANT`, sama dengan kegagalan lain |
| Validasi token dan introspeksi | Token ber-`cid` tidak berlaku |
| Refresh | Berhasil; sesi dilepas dari company |
| `authz/check`, effective permissions, `permission-holders` | Kosong |
| Assign, bulk assign, ganti, ubah assignment; membuat dan mengubah custom role | 403 `SUBSCRIPTION_REQUIRED`, termasuk platform admin |
| Token service (`AccessPolicy`) | 403 (404 untuk resource lewat ID), kecuali `GET` company, langganan, entitlement, dan usage |
| Mencabut role, mengeluarkan atau menangguhkan member, menghapus custom role | Tetap boleh (`Accessor.WithoutGate`) |
| Role `grant_to_company_admin` | Dilewati; menyusul saat berlangganan (`GrantForSubscription`) atau saat mode menjadi `open` (`BackfillSolution`) |

Validasi token bertambah paling banyak satu query, dan hanya untuk solution ber-gate. Role, sesi, dan langganan tidak diubah oleh gate, sehingga mengembalikan mode ke `open` memulihkan semuanya.

**Menyalakan.** `PUT /solutions/{id}/access-mode` memerlukan plan default, dan `confirm: true` bila `GET /solutions/{id}/gate-preview` masih melaporkan company. Yang dilaporkan: company aktif yang memakai solution (ada role, atau sesi aktif) dan aksesnya `none`. Katalog solution dikunci selama pemeriksaan. Perubahan diaudit (`solution.access_mode_changed`).

**Pendaftaran company lama.** `POST /solutions/{id}/enroll` (`plan_id`, `dry_run`) memasang plan, tanpa trial, pada company pemakai yang **belum pernah** berlangganan. Yang pernah berhenti dilewati karena mungkin disengaja. Tiap company diproses dalam transaksi sendiri, diaudit per company, dan dapat diulang; yang gagal dilaporkan.

Routing event company dan user mengikuti [aturan memakai solution](events-webhooks.md): langganan live, atau khusus solution `open` member yang memegang role solution itu. Pada solution ber-gate, langganan yang masa baca sajanya habis masih menerima event sampai worker menandainya `expired`.

## Catatan tambahan

- Perubahan plan, add-on, dan benefit master tidak menghasilkan event, tetapi diaudit (`plan.*`, `addon.*`, `benefit.*`).
- Perubahan katalog mengunci baris solution lewat `SolutionRepository.LockCatalog` (`FOR NO KEY UPDATE`, tidak menghalangi pembuatan subscription), lalu baris plan atau add-on.
- Nilai benefit `integer` harus bulat; nilai `json` harus object atau array.
- Harga ditolak bila memakai notasi eksponen.
- Validasi nilai plan dan add-on dilakukan `benefit/service.AssignmentValidator`; pembentukan snapshot oleh `SnapshotBuilder`.
- CORS untuk origin solution di-cache 30 detik dan langsung disegarkan saat solution diubah.
