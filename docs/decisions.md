# Keputusan Desain

Keputusan yang **masih berlaku** dan tidak langsung terbaca dari kode. Kolom fase merujuk tahap pengerjaan awal, yang juga disebut di komentar kode.

## Identitas dan akses

| Fase | Keputusan | Alasan atau dampak |
|---|---|---|
| — | Company adalah entitas tertinggi, menggantikan tenant | Scope bawaan cukup `company` dan `branch` |
| 0 | Platform admin ditandai `users.is_platform_admin` | Tidak bergantung pada role milik solution |
| 3 | Setiap request memvalidasi token ke database | Pencabutan langsung berlaku; biayanya beberapa query per request |
| 3 | Email tidak terdaftar dan password salah tidak dibedakan | Mencegah enumerasi akun |
| 4 | Scope token service diiris dengan scope client terkini | Pengurangan scope langsung berlaku |
| 5 | Semua user login boleh membuat company | Onboarding mandiri |
| 5 | Endpoint per-company mewajibkan `cid` dan member aktif | Satu token hanya bekerja pada satu company |
| L1 | Console menjadi identity provider SSO dengan kode + PKCE | Token console tidak pernah berpindah ke solution |
| L2 | Operasi tulis company memerlukan permission platform (2026-10-30) | Menggantikan keputusan Fase 15 bahwa semua member aktif boleh mengelola |
| L2 | Role console hanya dikelola pemegang seluruh permission platform | Anti eskalasi hak |
| C3 | Pendaftaran mandiri baru membuat akun saat tautan email dipakai (2026-12-01) | Email orang lain tidak dapat diduduki, dan onboarding company tidak terganggu |
| C3 | Pendaftaran tidak membatalkan tautan sebelumnya (2026-12-01) | Orang lain tidak dapat membatalkan tautan pemilik email |
| C3 | Introspeksi hanya untuk token user milik solution client (2026-12-01) | Solution tidak dapat memeriksa token solution lain |
| C3 | Redirect ke skema aplikasi native memerlukan konfirmasi user (2026-12-01) | Aplikasi lain dapat mendaftarkan skema yang sama |
| C1 | Audit ditulis dengan membungkus event outbox (2026-12-01) | Perubahan yang menulis event tidak dapat lupa diaudit |
| C1 | Identitas platform admin disamarkan di log company (2026-12-01) | Company tahu ada campur tangan platform tanpa data pribadi stafnya |
| C1 | Nilai identifier dan input login gagal tidak dicatat (2026-12-01) | Password yang salah kolom akan tersimpan selamanya |
| B4 | Akun yang sudah ada harus menerima undangan, juga dari token service (2026-11-30) | Company tidak dapat mengambil akun orang tanpa persetujuan |
| B4 | Undangan yang belum diterima tidak memberi hak reset/identifier (2026-11-30) | Sebelumnya mengundang lalu membuat link reset cukup untuk mengambil alih akun |
| B4 | Menerima undangan mewajibkan email terverifikasi (2026-11-30) | Akun yang dibuat memakai email orang lain tidak dapat bergabung atas namanya |
| B4 | `company_admin` aktif terakhir dilindungi dengan kunci baris company (2026-11-30) | Company tidak kehilangan pengelola |
| B3 | Email, telepon, username unik di seluruh platform; minimal satu terisi (2026-11-30) | Akun tanpa email didukung; login tidak ambigu tanpa menyebut company |
| B3 | Pencarian telepon hanya cocok persis, dan nomor tidak ditampilkan di kandidat member (2026-11-30) | Nomor tidak dapat ditelusuri company lain |
| B3 | Ganti email oleh admin company dibatasi seperti link reset (2026-11-30) | Setara dengan mengambil alih akun |
| B2 | Akun lupa password dicari di worker, bukan di request (2026-11-30) | Waktu respons tidak membocorkan keberadaan akun |
| B2 | Reset oleh admin berupa link sekali pakai yang aturannya diperiksa lagi saat dipakai (2026-11-30) | Admin tidak tahu password; company tidak dapat mengambil alih akun yang kemudian dipakai company lain |
| B2 | Kebijakan password global lewat config (2026-11-30) | Satu akun dipakai lintas solution |
| B1 | Rate limit dan lockout di PostgreSQL (2026-11-30) | Tanpa Redis; hanya endpoint auth yang dibatasi |
| B1 | Lockout di tabel sendiri dan dihitung sebelum password diperiksa (2026-11-30) | `users.updated_at` tidak berubah, akun ada dan tidak ada diperlakukan sama, tebakan paralel tidak lolos |
| B1 | Batas per IP longgar, per identifier ketat (2026-11-30) | Satu kantor atau backend solution berbagi satu IP |
| A1 | Sesi dilepas dari company, bukan dicabut (2026-11-30) | User tetap login dan dapat memilih company lain |

## Katalog, subscription, entitlement

| Fase | Keputusan | Alasan atau dampak |
|---|---|---|
| 7 | Kombinasi `value_type`, agregasi, dan metering dibatasi | Menolak benefit yang tidak dapat dihitung |
| 8 | Harga memakai string NUMERIC tanpa float | Menghindari galat pembulatan |
| 10 | Maksimal satu subscription live per company per solution | Entitlement tidak ambigu |
| 10 | Subscription dikelola platform admin | Belum ada integrasi pembayaran |
| 10 | Snapshot subscription yang dibatalkan dipertahankan | Histori |
| 11 | `company_usage.last_occurred_at` ditambahkan | Laporan gauge basi tidak menimpa nilai baru |
| 12 | `-1` berarti unlimited | Tidak perlu tipe nilai tambahan |
| 12 | `override`: add-on terakhir dipasang menang | Hasil deterministik |
| S1 | Akses langganan dihitung saat dibaca, bukan dari status saja (2026-12-01) | Proses latar yang terlambat tidak memberi akses berlebih |
| S1 | `past_due` mendapat masa tenggang lalu baca saja (2026-12-01) | Sebelumnya hak langsung kosong, sehingga solution tidak dapat menyediakan mode baca |
| S2 | Siklus dan harga terpisah dari plan; siklus hanya dinonaktifkan, masanya tidak dapat diubah (2026-12-01) | Periode langganan dihitung dari siklus; satu plan cukup untuk beberapa masa |
| S2 | Sync benefit boleh men-deprecate benefit yang masih dipakai plan; admin tidak (2026-12-01) | Deploy solution tidak tertahan; hak langganan berjalan tetap dari snapshot |
| S2 | Benefit plan baru sampai ke langganan berjalan hanya lewat `apply`, dengan `dry_run` (2026-12-01) | Pengurangan hak selalu disengaja dan terlihat dampaknya |
| S3 | Trial habis tanpa pilihan plan memberi `read_only`, bukan `full`, sampai worker memprosesnya (2026-12-01) | Worker yang mati tidak memperpanjang trial; jedanya paling lama satu menit |
| S3 | Plan terjadwal mengalahkan `auto_renew = false`, dan pembatalan terjadwal mengalahkan keduanya (2026-12-01) | Perintah yang lebih baru dan lebih tegas yang berlaku |
| S3 | Jeda dicatat di subscription (`paused_at`), bukan dihitung dari riwayat status company (2026-12-01) | Satu kolom cukup untuk worker, akses, dan penggeseran |
| S3 | Siklus langganan tidak berjalan di on-prem (2026-12-01) | Masa berlaku di sana ditentukan license |
| S4 | `ETag` terpisah dari `revision` (2026-12-01) | Respons memuat pemakaian; memakai `revision` sebagai ETag akan mengirim 304 dengan pemakaian basi |
| S4 | Cek kuota tidak memesan kuota (2026-12-01) | Pemesanan memerlukan pelepasan dan kedaluwarsa; batas keras tetap ditegakkan pemilik data |
| S4 | Batas pengguna memakai advisory lock sebelum kunci role (2026-12-01) | Satu urutan kunci untuk semua jalur; tanpa deadlock dan tanpa kursi berlebih |
| S4 | `solutions.access_mode` dibuat lebih awal, tanpa API (2026-12-01) | Penegakan kursi memerlukannya; pengubahannya menunggu gate S6 |
| S5 | Company memakai endpoint sendiri, terpisah dari endpoint platform admin (2026-12-01) | Batasan company (self-service, tanpa force, batal di akhir periode) tidak dapat terlewati lewat field request |
| S5 | Pengajuan yang gagal dipasang tetap menunggu (2026-12-01) | Admin dapat memperbaiki sebabnya lalu menyetujui lagi |
| S5 | Plan default otomatis tanpa trial, di transaksi terpisah dari sesi (2026-12-01) | Jatah trial tidak habis tanpa dipilih; urutan kunci sesi tidak terbalik |
| S6 | Gate per solution, satu penentu (`Gate`); hanya akses `none` yang ditolak (2026-12-01) | Solution dapat menyediakan mode baca; console tidak pernah terkunci |
| S6 | Tukar kode SSO yang terkena gate tetap `INVALID_GRANT` (2026-12-01) | Semua kegagalan tukar kode seragam; alasannya sudah terlihat di `authorize` |
| S6 | Pendaftaran massal melewati company yang pernah berlangganan (2026-12-01) | Pengulangan tidak menghidupkan langganan yang sengaja dihentikan |
| S6 | Penolakan gate tidak dicatat sebagai `access.denied` (2026-12-01) | Bukan percobaan akses tanpa izin |
| HR | Solution `open` menerima event company yang memegang role-nya, tanpa langganan (2026-12-02) | Solution tanpa langganan (HR fase awal) tetap dapat menyinkronkan company, cabang, dan member; solution ber-gate tetap mewajibkan langganan |
| S7 | Delivery hanya dihapus bersama event-nya (2026-12-01) | Fan-out menganggap delivery yang hilang belum dibuat, sehingga event terkirim ulang |
| S7 | Event yang belum di-fan-out tidak dihapus (2026-12-01) | Worker yang lama mati tidak menghilangkan event |
| S6 | Gate tidak membuang role maupun sesi (2026-12-01) | Mematikan gate memulihkan keadaan |

## Otorisasi

| Fase | Keputusan | Alasan atau dampak |
|---|---|---|
| 13 | Permission hilang dari sync menjadi `deprecated` | Role lama tidak rusak |
| 14 | Permission role dipasang dengan code dan replace-all | Idempotent, mudah dipakai solution |
| L6 | Scope berada di `role_permissions`, nilainya di assignment (2026-11-24) | Satu role dapat memuat permission dengan level berbeda |
| C2 | Token user hanya memberi hak yang ia pegang, kecuali pemegang seluruh permission platform (2026-12-01) | `role.assign`/`role.manage` saja tidak lagi cukup untuk menaikkan hak sendiri |
| C2 | Link reset, aktivasi, dan ubah identifier menuntut seluruh hak target (2026-12-01) | Tanpa itu anti eskalasi dapat diputari dengan mengambil alih akun |
| C2 | Array Postgres dibaca lewat `to_jsonb`, bukan `pgtype.Map` bersama (2026-12-01) | `pgtype.Map` tidak aman dipakai antar goroutine |
| C2 | Pengisian permission role diperiksa pada level company (2026-12-01) | Role dapat dipegang orang lain di cabang mana pun |
| C2 | `allowed_scopes` tidak mengubah role yang sudah ada (2026-12-01) | Perubahan katalog tidak mencabut hak diam-diam |
| C4 | `PATCH` assignment membuat ID baru (2026-12-01) | Event deleted dan created yang tiba terbalik tidak saling membatalkan |
| A2 | Role sistem solution di-sync replace-all; role yang masih dipakai tidak dapat dihapus (2026-11-30) | User tidak kehilangan hak karena deploy |
| A2 | `grant_to_company_admin` dipilih solution dan hanya di-backfill sekali (2026-11-30) | Pencabutan manual tidak dibatalkan sync berikutnya |
| A2 | `permission-holders` memakai `Evaluate` yang sama dengan authz check (2026-11-30) | Hasil keduanya selalu sejalan |
| A1 | Scope baru pada role yang sudah diberikan ditolak (2026-11-30) | Grant tidak hilang diam-diam |
| L6 | Katalog memiliki `source` `sync` dan `manual` (2026-11-24) | Sync tidak menimpa entri buatan admin |
| L6 | Satu permission hanya satu group; group maksimal tiga level (2026-11-24) | Kepemilikan mengikuti modul pemilik data |

## Impor solution

| Fase | Keputusan | Alasan atau dampak |
|---|---|---|
| F0 | Company standalone pindah lewat satu bundle per company dengan skema berversi yang ketat (2026-12-14) | Platform pasti tahu bentuk data yang diterima; satu tempat validasi, satu transaksi |
| F0 | Rujukan di bundle memakai ref lokal solution, dikunci bersama `source.instance` (2026-12-14) | Impor ulang tidak membuat data dobel; id dua server sumber tidak bentrok |
| F0 | Hash bcrypt hasil impor sah selamanya, tanpa wajib ganti password (2026-12-14) | User pindah tanpa gangguan; kebijakan password berlaku saat ganti berikutnya |
| F0 | Akun yang sudah ada masuk sebagai `invited`; `activate` hanya platform admin (2026-12-14) | Sejalan dengan B4: token service tidak dapat mengambil akun orang |
| F0 | User tanpa identifier sah ditolak; solution yang mengisi username (2026-12-14) | Aturan pembuatan nama tetap di solution yang mengenal datanya |
| F0 | Impor sinkron dengan batas ukuran, tanpa job asinkron di v1 (2026-12-14) | Cukup untuk ukuran company yang diketahui; asinkron dibuat bila ada yang butuh |
| F0 | Revert ditolak bila sudah ada aktivitas lain setelah impor (2026-12-14) | Revert tidak menghapus data yang sudah dipakai |
| F3 | Impor tidak mengirim email aktivasi maupun undangan (2026-12-14) | Pindah sistem tidak membanjiri user dengan email; aktivasi dikirim lewat jalur biasa bila perlu |
| F3 | Akun lama yang `inactive` di bundle tidak dibuatkan keanggotaan, ref tetap dicatat (2026-12-14) | Tidak menambah akses yang tidak dipakai; jalan ulang tetap mengenali user itu |
| F3 | Minimal satu owner berakhir `active` (2026-12-14) | Company hasil impor selalu punya admin yang bisa masuk |
| F3 | Slug kosong diturunkan dari nama dengan akhiran `-n` (2026-12-14) | Solution tanpa konsep slug tetap bisa impor tanpa bentrok |
| F4 | Jalan ulang tidak mengubah akun user; hanya status keanggotaan yang disamakan (2026-12-14) | Sesudah dibuat, akun milik user; nama yang diubah user tidak ditimpa sumber |
| F4 | Owner, `active_branches`, dan langganan hanya ditambah/dibuat oleh impor, tidak dicabut (2026-12-14) | Pencabutan hak admin, cabang, atau langganan terlalu berisiko dilakukan otomatis; dikelola lewat console |
| F4 | Penugasan milik impor disamakan penuh, tetapi yang sudah dicabut di platform tidak dibuat ulang (2026-12-14) | Bundle pemilik penugasan yang dibuatnya; keputusan platform tetap menang |
| F4 | Status member hanya lewat transisi biasa, tanpa override (2026-12-14) | Impor tidak dapat mengaktifkan undangan atau memasukkan kembali member tanpa persetujuan pemilik akun |
| F5 | Dry run menjalankan kode apply yang sama di transaksi yang selalu di-rollback (2026-12-14) | Hasil dry run tidak bisa menyimpang dari apply; tidak ada validator kedua yang harus dijaga sejalan |
| F5 | `expect_plan_fingerprint` lewat query parameter, bukan isi bundle (2026-12-14) | Bundle tetap data murni; hash bundle (replay) tidak dipengaruhi parameter kendali |
| F5 | Dry run tidak diaudit (2026-12-14) | Tidak mengubah data, sama dengan operasi baca lain |
| F6 | Merge tidak memberi `company_admin` ke owner bundle (2026-12-14) | Company tujuan sudah punya admin; token impor solution tidak boleh menjadi jalan mengambil alih company |
| F6 | Cabang dan member yang ditautkan merge tidak pernah diubah impor, termasuk pada jalan ulang (2026-12-14) | Data itu milik company dan solution lain yang sudah memakainya |
| F6 | Semua penolakan company tujuan memakai satu kode `TARGET_COMPANY_UNAVAILABLE` (2026-12-14) | Keberadaan dan status company lain tidak bocor lewat galat |
| F7 | Penghalang revert dihitung dari event company sejak impor dibuat, bukan sejak run terakhir (2026-12-14) | Perubahan console di antara run juga akan dibuang revert; lebih aman ditolak dan diperbaiki manual |
| F7 | Revert menyimpan pemetaan user yang dibuat impor; impor ulang memakai kembali akunnya (2026-12-14) | Tanpa itu akun yang dinonaktifkan dikenali sebagai akun yang sudah ada dan owner menjadi `invited`, sehingga "revert lalu impor ulang" tidak mungkin berhasil |
| F7 | Revert merge hanya mencabut yang ditambahkan impor; mengeluarkan `company_admin` aktif terakhir ditolak (2026-12-14) | Company tujuan tetap hidup dan milik pelanggan |
| F9 | Batas impor tetap (1.000 cabang, 5.000 user, 20.000 penugasan), diproses sinkron; timeout proxy/klien ≥ 120 detik (2026-12-14) | Bundle batas penuh selesai sekitar 35 detik setelah optimasi; jalur asinkron belum diperlukan |
| F9 | Impor menerima hash Argon2id (PHC v19, parameter dibatasi) selain bcrypt; disimpan apa adanya dan diverifikasi saat login, password baru tetap bcrypt (2026-12-14) | HR menyimpan Argon2id; tanpa ini semua user HR harus reset. Batas memori melindungi login dari hash berbiaya besar |
| F9 | Pemberian role saat impor memuat hal yang tetap selama transaksi sekali per run (`ImportAssignState`) (2026-12-14) | Kunci member/role dipegang sampai commit, jadi hasilnya tidak berubah; penugasan turun dari sekitar 4 ms menjadi 1,2 ms tanpa melewati pemeriksaan per penugasan |

## Event dan teknis

| Fase | Keputusan | Alasan atau dampak |
|---|---|---|
| 0 | Outbox menolak penulisan di luar transaksi | Event tidak mungkin terpisah dari perubahan data |
| 2 | Private key diakses lewat port bergaya KMS | Implementasi dapat diganti tanpa mengubah usecase |
| 16 | Aturan routing dipakai bersama fan-out dan `GET /events` | Keduanya selalu konsisten |
| C4 | Jenis event baru dan endpoint yang diaktifkan lagi tidak menerima event lama (2026-12-01) | Penerima tidak dibanjiri; yang terlewat diambil lewat `GET /events` |
| C4 | Secret webhook langsung berganti tanpa masa tumpang tindih (2026-12-01) | Retry otomatis menutup jeda pergantian |
| C4 | Error pengiriman tidak memuat URL (2026-12-01) | Path dan query URL webhook sering berisi token |
| 16 | Secret webhook dienkripsi, bukan di-hash | Diperlukan kembali untuk membuat HMAC |
| — | Migrator internal menggantikan golang-migrate (2026-11-24) | Migrasi dari branch lain dengan timestamp lebih tua tetap dijalankan |
