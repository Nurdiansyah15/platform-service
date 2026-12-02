# Plan Integrasi Solution HR

Status: **selesai 2026-12-02** (HR P0–P7 selesai) · Disusun 2026-12-02 · Dasar: `main` `80ee0df`

Mendaftarkan HR-SYSTEM (API dan backoffice) sebagai solution pertama yang memakai platform untuk identitas, company, dan otorisasi. Pekerjaan sisi HR ada di plan pasangannya: `HR-SYSTEM-DOCS/integrations/platform/plan.md`. Dokumen ini hanya memuat yang menjadi bagian platform.

## 1. Ruang lingkup

| Masuk | Tidak masuk |
|---|---|
| Pendaftaran solution, client, redirect URI, webhook | Entitlement dan gate langganan HR (sesudah plan ini; lihat [catatan HR](subscription-hr.md)) |
| Sync katalog permission dan role sistem HR | Migrasi data tenant HR lama |
| Login SSO console → backoffice HR | Aplikasi mobile, impersonation |
| Uji E2E di lingkungan HR **platform-dev** | HTTPS dan production |

Tidak ada kode HR di platform. Bila uji menemukan kekurangan platform, perbaikannya dikerjakan di sini sebagai fitur umum solution.

## 2. Lingkungan

| Komponen | Alamat (LAN, HTTP) |
|---|---|
| API platform | `http://192.168.1.29:8080` (`ISSUER_URL` tetap `http://localhost:8080`) |
| Console | `http://192.168.1.29:3331` |
| HR API platform-dev | `http://192.168.1.29:8112` |
| Backoffice HR platform-dev | `http://192.168.1.29:3133` |

Setelan platform yang diperlukan, semuanya sudah dicek kecuali yang bertanda:

- [x] `APP_ENV=development` (webhook `http://` diizinkan)
- [x] `ALLOW_PRIVATE_HTTP_APP_URLS=true` (URL aplikasi dan redirect URI ke IP LAN)
- [x] CORS menerima origin backoffice
- [x] `CONSOLE_URL=http://192.168.1.29:3331`, agar tautan email dapat dibuka dari perangkat lain
- [ ] IP `192.168.1.29` dikunci di router (DHCP reservation)

## 3. Langkah pendaftaran (platform admin, lewat console)

| # | Langkah | Nilai |
|---|---|---|
| 1 | Buat solution | Kode `hr-system`, nama "HR System" |
| 2 | Tautan aplikasi | URL aplikasi `http://192.168.1.29:3133/`; redirect URI `http://192.168.1.29:3133/auth/callback` |
| 3 | Mode akses | `open`; `auto_subscribe` mati |
| 4 | Buat client service | Scope `users:read`, `users:write`, `org:read`, `org:write`, `authz:check`, `roles:write`, `catalog:sync`, `events:read`. Secret langsung ke `.env.platform-dev` HR |
| 5 | Sync katalog | Dijalankan HR (`permissions/sync` dengan grup dan `allowed_scopes`, lalu `roles/sync`) |
| 6 | Webhook | URL `http://192.168.1.29:8112/api/v1/integrations/platform/webhook`; event di plan HR fase P5. Secret ke `.env.platform-dev` HR |

Kode solution `hr-system` menjadi `aud` token, sehingga tidak dapat diubah setelah dipakai.

**Hasil (2026-12-02):** langkah 1–4 dijalankan lewat API dengan akun platform admin. Solution `hr-system` (`5bd09c70-f199-44ae-84cb-ded262c41dce`), `open`, tanpa `auto_subscribe`; client `cli_0cc7acbb67ee41d01a2f4f57` dengan delapan scope di atas, token service berhasil diterbitkan. Secret ditulis langsung ke `.env.platform-dev` HR tanpa ditampilkan. Langkah 5 selesai di P2 (9 grup, 43 permission, 3 role sistem; sync ulang tanpa perubahan); langkah 6 selesai di P5 (14 jenis event; semua pengiriman uji sukses).

## 4. Yang diverifikasi di sisi platform

Kontrak yang dipakai HR dan sudah ada:

| Kebutuhan HR | Endpoint |
|---|---|
| Verifikasi token | JWKS, `GET /auth/me` (memuat `email_verified_at`) |
| Company dan cabang | `GET /companies/{id}`, `GET /companies/{id}/branches` |
| Permission user | `GET /companies/{id}/users/{userId}/effective-permissions` |
| Akun karyawan | `POST /companies/{id}/users` (aktivasi), `POST /companies/{id}/members` (undangan) |
| Katalog | `PUT /solutions/{id}/permissions/sync`, `PUT /solutions/{id}/roles/sync` |
| Sinkron | Webhook dan `GET /events` |

Perubahan platform yang ditemukan selama integrasi:

- [x] **Routing event untuk solution `open`** (2026-12-02). Event company dan user hanya dikirim ke solution yang dilanggan company, sehingga HR (tanpa langganan) tidak menerima event company, cabang, member, maupun user. Kini company juga dianggap memakai solution `open` bila ada member yang memegang role solution itu. Migrasi `add_role_assignments_company_index`.

Yang dicek selama uji E2E dan diperbaiki di platform bila gagal:

- [x] Sesi solution hasil SSO berakhir bersama sesi console: token HR ditolak ±2 detik setelah logout console dan ±1,5 detik setelah ganti password.
- [x] Platform admin hanya dapat membuka HR untuk company tempat ia menjadi member: `POST /auth/authorize` untuk company lain ditolak 403. Dicatat sebagai batasan; dukungan operasional menunggu impersonation.
- [x] Beban validasi: selama ±15 menit seluruh uji, 421 request ke platform (puncak 194/menit, sebagian besar dari skrip uji); dari HR 54 `GET /auth/me` dan 36 `effective-permissions`. Latensi p50 2,8 ms, p95 69 ms.
- [x] Pesan error platform dan HR mengikuti `Accept-Language` (`id`/`en`).

Hasil HR P3 (2026-12-02): login ke solution `hr-system` dengan token platform, pemetaan company → tenant, cabang, keanggotaan, dan grant `company`/`branch` lulus uji E2E tanpa perubahan kode platform. Key HR yang tidak lagi disinkron (`users:*`, `roles:*`, `branch:write`) menjadi `deprecated`, dan role sistem ikut diperbarui oleh `roles/sync`.

Hasil HR P7 (2026-12-02): ketujuh skenario E2E lulus (34/34), regresi P3–P5 lulus, uji UI backoffice 5/5. Satu-satunya temuan ada di HR (cache sesi tidak dibuang saat company ditangguhkan) dan diperbaiki di sana. Tidak ada perubahan kode platform selain routing event di atas; panduan integrasi (halaman "Webhook & event") kini menyebut event yang dipakai untuk membuang cache sesi dan permission. Detail: `HR-SYSTEM-DOCS/integrations/platform/hasil-uji.md`.

## 5. Selesai bila

- Uji E2E di plan HR (fase P7) lulus seluruhnya.
- Tidak ada perubahan kode platform, atau setiap perubahan memiliki test dan dicatat di [roadmap](../roadmap.md).
- Panduan integrasi (`web/content/docs`) diperbarui bila ada langkah yang ternyata kurang jelas.
