# Plan: Melengkapi Auth & Authz Platform

Status: **A1, A2, B1–B4, dan C1–C4 selesai (signing key & KMS ditunda) (2026-12-01)**; fase lain belum dikerjakan · Disusun 2026-11-30 · Dasar: `main` `56a462c`

## 1. Tujuan

Platform menjadi penyedia identitas dan otorisasi yang lengkap bagi **aplikasi (solution) apa pun**, sehingga aplikasi baru tidak perlu membangun login, akun, membership, dan role sendiri.

Suatu kemampuan masuk plan ini bila memenuhi ketiganya:

1. **Umum:** berguna bagi dua jenis aplikasi atau lebih (mis. HR, POS, CRM).
2. **Netral:** platform tidak perlu mengenal kode permission, role, atau data milik aplikasi.
3. **Pusat:** tidak aman atau tidak mungkin dikerjakan masing-masing aplikasi.

Selain itu tetap di aplikasi. Perbedaan antaraplikasi dinyatakan lewat katalog, scope type custom, atau konfigurasi solution, bukan percabangan kode platform.

Di luar plan ini: billing, subscription, entitlement, dan profil domain aplikasi. Pemetaan untuk HR ada di [catatan terpisah](auth-authz-hr.md).

### Urutan pengerjaan

| Fase | Isi | Prioritas | Bergantung pada |
|---|---|---|---|
| [A1](#a1--perbaikan-authz) | Perbaikan celah authz | P0 | — |
| [A2](#a2--otorisasi-untuk-solution) | Pemegang permission, role sistem, bulk, timezone | P0 | A1 |
| [B1](#b1--keamanan-login--sesi) | Rate limit, lockout, reuse token, kelola sesi | P0 | — |
| [B2](#b2--email--reset-password) | Email, token verifikasi, reset dan kebijakan password | P0 | B1 |
| [B3](#b3--identifier-login) | Login username/telepon, email opsional | P0 | B2 |
| [B4](#b4--membership--undangan) | Undangan, aktivasi akun, suspend member | P0 | B2 |
| [C1](#c1--audit-log) | Audit log | P1 | — (dicatat dari semua fase) |
| [C2](#c2--pengetatan-role) | Anti eskalasi, `allowed_scopes` | P1 | A2 |
| [C3](#c3--kenyamanan--mobile) | Registrasi mandiri, SSO mobile, introspeksi | P1 | B2, B3 |
| [C4](#c4--kelengkapan-spec) | Endpoint spec awal yang belum ada: assignment, katalog, signing key, webhook | P1 | — |
| [D1](#d1--impersonation) | Impersonation support | P2 | B1, C1 |

Solution dapat mengandalkan platform sepenuhnya setelah **A1–B4** selesai. A dan B dapat dikerjakan paralel. Bila C1 dikerjakan lebih awal, pencatatan audit tidak perlu disusulkan ke fase lain.

## 2. Posisi saat ini

### Sudah memadai, tidak diubah

Login dan sesi per solution, JWT RS256 + JWKS, refresh ber-rotasi, SSO PKCE, switch company, client credentials, permission sync, role global dan custom, `scope_values`, authz check dan check-batch, effective permissions.

### Kemampuan yang belum ada

| Kemampuan | Sekarang | Dibutuhkan untuk | Fase |
|---|---|---|---|
| Daftar pemegang permission | Tidak ada | Notifikasi, approval, penugasan | A2 |
| Role sistem dari solution | Hanya console | Role bawaan tiap aplikasi | A2 |
| Role awal bagi admin company | Hanya `company_admin` console | Aplikasi langsung dapat dipakai | A2 |
| Assignment massal dan ganti seluruhnya | Tidak ada | Onboarding banyak user | A2 |
| Timezone company/branch | Tidak ada | Tanggal dan jadwal yang konsisten | A2 |
| Rate limit dan lockout | Tidak ada | Keamanan semua aplikasi | B1 |
| Deteksi reuse refresh token, kelola sesi | Tidak ada | Keamanan semua aplikasi | B1 |
| Lupa dan reset password, verifikasi email | Hanya reset oleh platform admin | Pemulihan akun | B2 |
| Login username/telepon | Email wajib | Pekerja lapangan, kasir, karyawan | B3 |
| Persetujuan undangan, suspend | Langsung `active`; nonaktif menghapus role | Akun lintas company | B4 |
| Audit log | Tidak ada | Kepatuhan | C1 |
| Batas scope per permission | Tidak ada | Katalog yang tidak bisa salah pasang | C2 |
| Registrasi mandiri, SSO mobile, introspeksi | Tidak ada | Aplikasi publik dan mobile | C3 |
| Impersonation | Tidak ada | Support | D1 |

### Celah platform yang ditemukan

1. Company `suspended`/`closed` tetap mendapat hak di authz check dan `AccessPolicy`.
2. Sesi ber-`cid` tetap valid setelah member dikeluarkan. `/auth/me` dan endpoint tanpa `AccessPolicy` tetap memuat company itu.
3. Mengubah `scope_type` permission pada role yang sudah diberikan membuat grant hilang **diam-diam**.
4. ~~Event company tidak terkirim ke solution tanpa subscription~~ — bukan celah, melainkan aturan spec yang dipertahankan (K9).
5. Reset dan ganti password tidak mencabut sesi.
6. Gin mempercayai semua proxy, sehingga `ClientIP()` dapat dipalsukan. Rate limit per IP tidak berguna sebelum ini diperbaiki.
7. Pemegang `role.assign` dapat memberi role solution yang lebih kuat dari miliknya. *(ditutup C2)*

## 3. Keputusan rancangan

| # | Keputusan | Alasan |
|---|---|---|
| K1 | Model scope tidak berubah: `role_permissions.scope_type` + `scope_values` | Sudah mencakup company, branch, dan scope custom milik solution |
| K2 | Kepemilikan data ("data sendiri") ditegakkan solution, bukan lewat scope `self` | Platform tidak mengetahui pemilik data aplikasi |
| K3 | Permission `deprecated` yang terpasang **tetap** memberi hak | Keputusan lama; melindungi rolling deploy. Solution cukup berhenti mengeceknya |
| K4 | Rate limit dan lockout memakai PostgreSQL | Platform tidak memakai Redis; hanya endpoint auth yang dibatasi |
| K5 | Email lewat antrean terenkripsi + worker, bukan langsung dari usecase | Ikut transaksi, dapat diulang, dan waktu respons tidak membocorkan keberadaan akun |
| K6 | Reset admin menghasilkan **link sekali pakai**, bukan password sementara | Admin tidak pernah tahu password; tidak perlu `must_change_password`. Link dapat diserahkan langsung ke user tanpa email |
| K7 | Token hanya memuat company aktif, tanpa konteks aplikasi lain (branch, outlet, proyek) | Konteks tampilan milik solution; hak diperiksa lewat scope |
| K8 | Hash tetap bcrypt | Tidak ada kebutuhan impor hash dari sistem lain |
| K9 | Routing event tetap berbasis subscription walau GATE-SUBSCRIPTION nonaktif | Aturan spec; data company tidak tersebar ke solution yang tidak dipakai. Company yang memakai solution perlu subscription agar event-nya terkirim |
| K10 | Platform tidak memuat kode role/permission solution selain console | Aplikasi baru cukup sync katalog, tanpa perubahan platform |
| K11 | Kebijakan keamanan (password, lockout, rate limit) berlaku global lewat config | Satu akun dipakai lintas aplikasi; kebijakan terlemah menjadi celah semuanya |

## 4. Fase A — Authz

### A1 — Perbaikan authz

Selesai 2026-11-30, tanpa tabel baru.

- [x] **Status company dicek.** `effectiveGrants` dan `CompanyAdminPolicy` mengosongkan grant bila company tidak `active`. `AccessPolicy` menolak token user non-admin dengan 403 `DOMAIN_COMPANY_NOT_ACTIVE`; token service tidak dibatasi agar solution dapat menyinkronkan status. Grant dikosongkan di satu tempat, yaitu query `Grants`.
- [x] **Sesi dilepas dari company.** Saat member tidak lagi `active`, `auth_sessions.company_id` sesinya di company itu menjadi NULL dalam transaksi yang sama. Saat company tidak lagi `active`, hal yang sama berlaku bagi semua sesinya. Token lama ditolak (401); refresh menghasilkan token tanpa `cid` agar user dapat memilih company lain. Rotasi token membandingkan `company_id` (compare-and-swap) dan setiap request ber-`cid` memeriksa akses (satu query), sehingga login/switch yang bersamaan tidak lolos. Kode SSO yang belum ditukar sudah diperiksa ulang di `ExchangeCode`.
- [x] **Cegah grant hilang.** Perubahan permission role ditolak 409 `DOMAIN_ROLE_SCOPE_IN_USE` bila ada assignment yang belum punya nilai untuk scope type baru. Baris role dikunci (`FOR UPDATE`) saat mengubah permission **dan** saat assign, agar keduanya tidak saling mendahului.
- ~~Routing webhook tanpa subscription~~ — sempat dikerjakan, lalu **dikembalikan** ke aturan spec pada 2026-11-30 (K9).
- [x] **Event `company.created`** ditulis saat company dibuat (juga menutup item roadmap L2).

Test yang perilakunya berubah dan sudah disesuaikan: `TestRefresh_RejectedAfterMembershipInactive`, `TestRefresh_RejectedAfterCompanySuspended`, `TestAuthzCheck_RoleChangedAfterAssignment`, `TestCompany_Get_Forbidden_InactiveMember`.

**Selesai bila:** company suspended → `allowed: false`; member dikeluarkan → token lama 401, refresh berhasil tanpa `cid`.

### A2 — Otorisasi untuk solution

Selesai 2026-11-30.

#### Pemegang permission

`GET /companies/{companyId}/permission-holders?permission=&scope_type=&scope_id=&parent_id=&page=&limit=` · `authz:check`

- Mengembalikan member `active` (`user_id`, `name`, `granted_by`) pada solution milik client.
- Hasilnya **wajib sama** dengan `authz/check`: ambil grant permission itu se-company dalam satu query, lalu `authzservice.Evaluate` per user. Jangan menulis ulang aturan hierarki di SQL.
- Scope `branch` = pemegang level company + pemegang di branch itu. Scope custom mengikuti induknya.
- Untuk memilih penerima notifikasi, bukan untuk keputusan akses.
- [x] `GET /companies/{companyId}/members` menerima filter `user_ids` (maks 100).

#### Sync role sistem

`PUT /solutions/{solutionId}/roles/sync` · `catalog:sync` (juga menutup item roadmap L6)

```json
{
  "version": "2026.12.1",
  "roles": [{
    "code": "app_admin", "name": "App Admin",
    "grant_to_company_admin": true,
    "permissions": [{"code": "orders:read", "scope_type": "company"}]
  }]
}
```

- Replace-all role `is_system`, idempotent lewat `version`, dan baris solution dikunci seperti permission sync. Kode yang bentrok dengan role global manual → 409.
- Role hilang dari katalog: dihapus (soft delete) bila tanpa assignment; bila masih dipakai, seluruh sync ditolak 409.
- Aturan A1 tentang scope terpakai berlaku; satu pelanggaran menolak seluruh sync.
- `grant_to_company_admin` **opsional dan dipilih setiap solution** (default `false`). Tanpa penanda itu, admin aplikasi ditunjuk lewat assignment biasa. Role yang ditandai hanya boleh memuat permission level company, dan hanya satu per solution. Solution console ditolak: role-nya dimiliki seeder.
- **Pemberian otomatis:** saat seseorang menerima `company_admin`, role tersebut dari semua solution aktif ikut diberikan dalam transaksi yang sama. Sync yang pertama kali menandai role juga memberikannya ke semua pemegang `company_admin` yang ada. Sync berikutnya tidak memberi ulang, agar pencabutan manual tidak dibatalkan.
- Titik pemberian otomatis diberi penanda GATE-SUBSCRIPTION beserta kode siap pakai. Saat gate aktif, role hanya untuk solution yang dilanggan dan menyusul saat company berlangganan.

#### Assignment massal

- [x] `POST /companies/{companyId}/role-assignments/bulk`: satu role + `scope_values`, maks 200 user, `operation: assign|revoke`. Hasil per user; satu kegagalan tidak membatalkan lainnya. Assignment yang sudah ada dihitung berhasil.
- [x] `PUT /companies/{companyId}/users/{userId}/role-assignments?solution_id=`: ganti seluruh role user **pada satu solution**, atomik. Hak pemberi diperiksa untuk setiap assignment yang ditambah maupun dicabut.

Keduanya memakai pemeriksaan dan event yang sama dengan `AssignRole`/`RevokeAssignment`.

#### Data organisasi minimum

- [x] `companies.timezone`, `branches.timezone`: IANA, nullable, divalidasi `time.LoadLocation` (sertakan `time/tzdata` di binary). Branch NULL → company → default milik solution.
- [x] `GET /branches/{branchId}`; field baru masuk payload event company dan branch.

| Migrasi | Isi |
|---|---|
| `add_role_company_admin_grant` | `roles.grant_to_company_admin`, `roles.company_admin_granted_at`; `solutions.role_catalog_version` |
| `add_company_branch_timezone` | `companies.timezone`, `branches.timezone` |

**Selesai bila:** hasil `permission-holders` cocok dengan `check` pada table-driven test (company, branch, custom, parent branch), dan pembuat company langsung punya role dari **dua solution uji** yang menandainya, dan tidak dari solution yang tidak menandainya.

## 5. Fase B — Auth

### B1 — Keamanan login & sesi

Selesai 2026-11-30. Berbeda dari rencana: lockout di tabel `login_guards` (bukan kolom `users`) dan dicatat sebelum password diperiksa; batas per IP lebih longgar dari 10/menit karena IP sering dipakai bersama; `/oauth/token` dibatasi per IP saja, karena batas per client memungkinkan orang lain memblokir client.

- [x] **Trusted proxy.** `TRUSTED_PROXIES` → `SetTrustedProxies`, default tidak mempercayai siapa pun. Dikerjakan sebelum rate limit.
- [x] **Rate limit.** Port `RateLimiter`, implementasi PostgreSQL dengan upsert atomik (fixed window), ditulis di luar transaksi bisnis. Berlaku di login, refresh, token-exchange, `/oauth/token`, dan endpoint B2/C3. Respons 429 + `Retry-After`. Default 10 per menit; kunci per IP **dan** per identifier/client (disimpan sebagai hash). Solution yang meneruskan login lewat backend berbagi satu IP, sehingga batas IP-nya dapat diatur terpisah lewat config.
- [x] **Lockout.** 5 kegagalan → terkunci 15 menit. Penghitung naik atomik dan tersimpan walau login gagal. Selama terkunci, respons **sama** dengan kredensial salah, password benar pun ditolak, dan percobaan baru tidak memperpanjang kunci. Login berhasil atau reset password menghapusnya. Berlaku juga pada pemeriksaan `current_password`.
- [x] **Reuse refresh token.** Hash token lama disimpan di `auth_refresh_token_history`. Dipakai lagi lebih dari 30 detik setelah rotasi → sesi dan turunannya dicabut, lalu 401 seperti biasa. Dalam 30 detik → 401 tanpa pencabutan (dua tab refresh bersamaan). Switch company ikut mencatat.
- [x] **Cabut sesi saat password berubah.** Ganti sendiri: semua sesi lain dicabut, kecuali sesi ini dan induknya. Reset (token atau admin): semua sesi.
- [x] `GET /auth/sessions`, `DELETE /auth/sessions/{sessionId}` (milik sendiri; lainnya 404), `POST /auth/logout-all`. Pencabutan selalu mencakup sesi turunan.
- [x] Event `user.sessions_revoked` (`user_id`, `session_ids`, `reason`) agar solution dapat mengakhiri sesi lokal dan token perangkatnya. Daftarkan di `webhook/constant.EventTypes`. Mengikuti routing event user, jadi hanya sampai ke solution yang dilanggan.
- [x] Worker membersihkan counter kedaluwarsa dan riwayat token dari sesi yang sudah berakhir.

| Migrasi | Isi |
|---|---|
| `create_rate_limit_counters` | `key_hash`, `window_start`, `count`, `expires_at` |
| `create_login_guards` | `key_hash`, `failed_count`, `locked_until`, `updated_at` |
| `create_auth_refresh_token_history` | `token_hash` PK, `session_id`, `rotated_at` |

### B2 — Email & reset password

Selesai 2026-11-30. Tambahan dari rencana: akun lupa password dicari di worker; aturan link diperiksa lagi saat dipakai; perubahan user dikunci agar tidak saling menimpa; urutan kunci user → sesi.

#### Fondasi

- [x] Port `Mailer`, adapter SMTP dan log (khusus non-production). Config `SMTP_*`, `MAIL_FROM`, `CONSOLE_URL`. Production menolak start bila SMTP kosong, kecuali `MAIL_ENABLED=false` (on-prem tanpa email).
- [x] `email_outbox`: payload dienkripsi AES dengan key sendiri (`MAIL_SECRET_KEY`), dihapus setelah terkirim atau gagal permanen. Worker mengirim dengan lease dan retry seperti webhook. Test memakai fake mailer. Siklus email dan webhook dijalankan terpisah agar yang satu tidak menahan yang lain.
- [x] `user_tokens`: `purpose` (`password_reset`, `activation`, `email_verification`), hash SHA-256, kedaluwarsa, sekali pakai. Token baru membatalkan token lama dengan purpose sama. Konsumsi dilakukan atomik (`UPDATE ... WHERE used_at IS NULL`).
- [x] Link selalu menuju `CONSOLE_URL` dan membawa token di **fragment** URL, agar tidak masuk log server atau referer. Alamat tujuan tidak pernah diambil dari request; `solution` opsional hanya menentukan tombol kembali ke `launch_url` terdaftar dan nama aplikasi di email.

#### Endpoint

| Endpoint | Akses | Perilaku |
|---|---|---|
| `POST /auth/password/forgot` | Publik | Selalu 202. Hanya membuat baris antrean bila akun aktif dan punya email |
| `POST /auth/password/reset` | Publik (token) | Menyetel password, mencabut semua sesi, membuka lockout. Token dari email juga menandai email terverifikasi |
| `GET /auth/password/policy` | Publik | Aturan untuk form |
| `POST /auth/email/verify` | Publik (token) | Menandai email terverifikasi |
| `POST /users/me/email/verification` | User | Kirim ulang verifikasi |
| `POST /companies/{companyId}/users/{userId}/password-reset` | `member.manage` / `users:write` | Mengembalikan link sekali pakai (K6), atau mengirim email dengan `delivery: email` |

Pembatasan reset oleh company:

- Target wajib member company itu; selainnya 404.
- Ditolak 403 bila target **platform admin**, atau member (aktif maupun diundang) di company lain. Satu company tidak boleh mengambil alih akun yang dipakai pihak lain.
- Pelaku bertoken user tidak boleh me-reset pemegang `company_admin` kecuali memegang seluruh permission platform.
- Dengan `delivery: email`, batas "company lain" tidak berlaku karena link hanya sampai ke pemilik email. Email harus sudah terverifikasi.
- Token service tunduk pada aturan target yang sama.

#### Kebijakan password

Minimal `PASSWORD_MIN_LENGTH` (usulan 12) dan maksimal 72 byte; gabungan huruf dan angka/simbol, kecuali frasa ≥ 20 karakter. Tidak boleh sama dengan password sekarang dan `PASSWORD_HISTORY_COUNT` terakhir (usulan 5). Satu domain service dipakai create, ganti, dan reset. Berlaku untuk password baru; login lama tidak terganggu. Password contoh di test, seeder, dan form web perlu disesuaikan.

| Migrasi | Isi |
|---|---|
| `create_user_tokens` | Token beserta `delivered_via` dan `email` tujuan |
| `create_email_outbox` | Antrean email terenkripsi |
| `create_user_password_history` | Hash password lama |
| `add_user_email_verified_at` | Akun lama dianggap terverifikasi: **tidak** |

UI console: halaman lupa password, reset, verifikasi; tombol reset di halaman member.

### B3 — Identifier login

Selesai 2026-11-30. Berbeda dari rencana: config bernama `DEFAULT_PHONE_CALLING_CODE` (kode angka); lupa password menerima identifier apa pun, tetapi tautan selalu ke email akun.

Keputusan 2026-11-30: **email, nomor telepon, dan username** adalah identifier login. Masing-masing unik di seluruh platform (satu nilai = satu akun), bukan per company.

- [x] `users.phone` (E.164, unik) dan `users.username` (huruf kecil, unik; `^[a-z][a-z0-9._-]{2,49}$`). Username wajib diawali huruf dan tanpa `@`, sehingga tidak mungkin menyerupai telepon atau email milik orang lain. `users.email` tetap unik.
- [x] **Minimal satu identifier terisi** (diputuskan 2026-11-30); `users.email` menjadi nullable dengan CHECK.
- [x] Telepon dinormalkan ke E.164 sebelum disimpan dan dicari; format lokal (`0812...`) memakai `DEFAULT_PHONE_COUNTRY` (usulan `ID`). `0812...`, `62812...`, dan `+62812...` adalah akun yang sama.
- [x] Login menerima `identifier`; `email` tetap diterima untuk kompatibilitas, dan tepat satu wajib diisi. Mengandung `@` → email; diawali `+` atau angka → telepon; selainnya → username. Pesan, waktu respons (hash dummy), dan rate limit seragam.
- [x] Keunikan dijaga unique index di database, bukan hanya pengecekan usecase. Bentrok → 409 per field (email, telepon, atau username).
- [x] Pembuatan user company menerima `email`, `username`, `phone` (minimal satu).
- [x] `PATCH /users/me` dapat mengubah username dan telepon. Email baru disimpan di token verifikasi dan aktif setelah dikonfirmasi; wajib `current_password`. Alamat lama diberi tahu.
- [x] `PATCH /companies/{companyId}/users/{userId}/identifiers` (`member.manage` / `users:write`), dengan pembatasan target yang sama seperti reset. Mengganti email menghapus status verifikasi dan membatalkan token yang masih hidup.
- [x] Seluruh pemakai `email` diperiksa: DTO member dan user, pencarian, event `user.*`, seeder, UI (`UserPicker`, tabel member, profil). `email` di respons menjadi nullable: **breaking change** bagi solution.

Telepon dan username tidak diverifikasi dan tidak dapat dipakai memulihkan akun. User tanpa email memakai link reset dari admin.

Migrasi: `add_user_identifiers`. `down` gagal dengan pesan jelas bila ada user tanpa email, bukan menghapus data.

### B4 — Membership & undangan

| Kondisi | Sekarang | Menjadi |
|---|---|---|
| Menambah akun yang sudah ada | Langsung `active` | `invited`, aktif setelah diterima user |
| Membuat akun baru | Password wajib | Password opsional; tanpa password menghasilkan link aktivasi |
| Platform admin menambah member | `active` | Tetap dapat `active` langsung |
| Pembuat company | `active` | Tetap |
| Token service | Bebas menentukan status | Sama seperti token user |

- [x] `GET /auth/invitations`, `POST /auth/invitations/{companyId}/accept|decline`: user, tanpa `cid`. Undangan kedaluwarsa (`INVITATION_TTL`, default 7 hari) tidak dapat diterima.
- [x] `POST /companies/{companyId}/members/{userId}/invitation/resend`. Untuk akun yang belum punya password, yang dikirim adalah aktivasi.
- [x] Email undangan bila target punya email. Undangan tetap muncul di console tanpa email.
- [x] Role boleh diberikan ke member `invited`, tetapi baru berlaku setelah `active` (`effectiveGrants` sudah menjaminnya). Menolak atau membatalkan undangan menghapus assignment-nya.
- [x] Status `suspended`: akses berhenti dan sesi dilepas, tetapi role **dipertahankan**. Dapat diaktifkan kembali. `inactive` tetap berarti dikeluarkan beserta role-nya.
- [x] Tidak dapat men-suspend/mengeluarkan diri sendiri, atau `company_admin` aktif terakhir (kecuali oleh platform admin). Aturan yang sama berlaku saat mencabut role, dengan mengunci baris company agar dua permintaan bersamaan tidak lolos.
- [x] Member `suspended` tidak dapat diaktifkan lewat menerima undangan atau tambah member; hanya lewat perubahan status.
- [x] Event: `company_member.added` saat diundang (payload memuat status) dan `company_member.updated` pada perubahan berikutnya. **Solution harus membaca status, bukan menganggap `added` = aktif.**

Ditambahkan saat pengerjaan:

- [x] Undangan yang belum diterima tidak memberi hak reset, aktivasi, atau ubah identifier (`ControlsAccount`). Sebelumnya mengundang lalu membuat link reset cukup untuk mengambil alih akun.
- [x] Menerima undangan mewajibkan email terverifikasi, bila akun punya email dan email aktif.
- [x] Undangan kedaluwarsa dari company lain tidak menghalangi link reset.

Migrasi: `add_member_invitation_and_suspend` (CHECK status; `invited_by`, `invited_at`, `invitation_expires_at`, `created_account`). `down` gagal dengan pesan jelas bila ada member `suspended`.

**Selesai bila (Fase B):** user tanpa email dapat dibuat, diaktivasi lewat link, login dengan username, lupa password lewat admin, dikunci setelah 5 kegagalan, di-suspend, dan dipulihkan dengan role yang sama.

## 6. Fase C dan D

### C1 — Audit log

- [x] Tabel `audit_logs`: `actor_type`, `actor_id`, `company_id`, `solution_id`, `action`, `target_type`, `target_id`, `metadata`, `ip`, `user_agent`, `created_at`. Hanya INSERT; trigger menolak UPDATE, DELETE hanya lewat job retensi (default 1 tahun).
- [x] Perubahan data dicatat dalam transaksi yang sama. Kegagalan login dan penolakan dicatat terpisah, tanpa menggagalkan respons.
- [x] Cakupan: login (berhasil/gagal/terkunci), reuse token, pencabutan sesi, password, identifier, undangan, member, role, permission role, assignment, client. Impersonation menyusul di D1. Password, token, dan identifier percobaan login gagal tidak pernah dicatat.
- [x] `GET /companies/{companyId}/audit-logs` (`audit.read`), `GET /admin/audit-logs` (platform admin), beserta halaman console.

> **Urutan deploy:** menambah `audit.read` ke `PlatformPermissions` membuat `EnsurePlatformRoleControl` menuntut permission itu. Seeder `console-solution` harus dijalankan sebelum kode baru menerima trafik; bila tidak, `company_admin` sementara kehilangan kontrol role.

Ditambahkan saat pengerjaan: solution dan webhook ikut dicatat; identitas platform admin disamarkan di log company. Detail di [domain/audit.md](../domain/audit.md).

Migrasi: `create_audit_logs`.

### C2 — Pengetatan role

Selesai 2026-12-01.

- [x] **Anti eskalasi.** Token user hanya boleh memberi role, atau mengisi permission role, yang permission-nya juga ia pegang pada scope yang mencakup. Pemegang seluruh permission platform dikecualikan, dan token service tetap bebas. Mencabut hanya perlu `role.assign`.
- [x] Menambah permission ke role custom diperiksa pada level company, karena role itu mungkin sudah dipegang orang lain di branch mana pun.
- [x] **`allowed_scopes`** opsional per permission di sync dan CRUD manual (kosong = semua). Ditegakkan `ResolvePermissions`. Permission yang sudah terpasang di luar batas tidak diubah, tetapi ditolak saat role disimpan lagi. Contoh: `settings:manage` hanya `company`, `cash_drawer:open` hanya `branch` atau scope custom `register`.

- [x] Yang diperiksa saat mengisi role hanya permission yang ditambah atau berubah level; menyempitkan dari company dan mengurangi tetap boleh. Scope custom dianggap tercakup hanya oleh grant level company atau bernilai sama, karena induk cabangnya tidak diketahui platform.

- [x] Link reset, aktivasi, dan ubah identifier oleh company mewajibkan pelaku memegang seluruh hak target, diperiksa lagi saat link dipakai. Token service hanya untuk hak solution-nya sendiri.

Migrasi: `add_permission_allowed_scopes`, `add_user_token_issuer`.

### C3 — Kenyamanan & mobile

Selesai 2026-12-01.

- [x] **Registrasi mandiri** `POST /auth/register` (`REGISTRATION_ENABLED`, default mati; mati total di on-prem). Respons selalu 202: email baru menerima tautan, email terdaftar menerima pemberitahuan. **Akun baru dibuat saat tautan dipakai** (`POST /auth/register/complete`: nama dan password), bukan saat mendaftar, agar email orang lain tidak dapat diduduki. Password ditentukan saat itu, sehingga pendaftar tidak dapat memasang password pada email orang lain. Setelah aktif, user membuat company lewat onboarding yang ada.
- [x] **SSO mobile.** `redirect_uris` menerima skema reverse-domain (mis. `id.contoh.app:/callback`), wajib memuat titik, dengan daftar skema terlarang (`javascript`, `data`, `file`, `intent`). Cocok persis dan PKCE S256 tetap wajib. Pastikan skema ini tidak masuk allowlist CORS.
- [x] **Company terakhir**: `users.last_company_id` diisi saat switch, dikembalikan sebagai saran di `GET /auth/companies`.
- [x] **Introspeksi** `POST /oauth/introspect` (kredensial client, RFC 7662, tanpa envelope). Client hanya dapat memeriksa token user dengan `aud` solution-nya; lainnya `active: false`. Untuk operasi sensitif yang tidak boleh menunggu `exp`.
- [x] `GET /.well-known/openid-configuration`.
- [x] Console meminta konfirmasi sebelum mengirim kode ke skema aplikasi native (RFC 8252 §8.6), karena aplikasi lain dapat mendaftarkan skema yang sama.

Migrasi: `add_last_company_and_email_registrations`.

### C4 — Kelengkapan spec

Endpoint dan pekerjaan spec awal yang belum ada. Selesai 2026-12-01 **kecuali signing key dan `KeyStore` production**, yang ditunda (keputusan 2026-12-01).

- [x] `PATCH /role-assignments/{assignmentId}`: ubah `scope_values`/`scope_labels`; izin diperiksa untuk nilai lama dan baru, event `role_assignment.deleted` + `.created`. Assignment hasil perubahan ber-ID baru, agar dua event itu aman walau tiba tidak berurutan.
- [x] `GET /companies/{companyId}/roles/{roleId}/permissions`.
- [x] `GET /solutions/{solutionId}/catalog-version`: versi katalog permission dan role.
- [ ] `GET /admin/signing-keys`, `POST /admin/signing-keys/rotate` (platform admin); key lama `retiring` sampai token terakhirnya kedaluwarsa. Worker mengubahnya menjadi `retired`. **Ditunda.**
- [ ] `KeyStore` production (KMS atau Vault). Menunggu pilihan penyedia. **Ditunda.**
- [x] Pengelolaan webhook: list/detail/ubah/hapus, rotate secret, kirim uji, riwayat dan retry delivery, `GET /event-types`. Diperlukan sebelum solution mengandalkan event B1 dan B4.

Migrasi: `add_webhook_management`.

### D1 — Impersonation

**Ditunda** (keputusan 2026-12-01).

- [ ] `POST /admin/impersonations` (platform admin; `company_id`, `user_id`, `solution`, `scope: read_only|full`, `reason` wajib), maks 30 menit, tanpa refresh token. Target tidak boleh platform admin, dan solution tujuan tidak boleh console serta harus mengaktifkan `supports_impersonation` (default mati), karena solution ikut menegakkan `act_scope`.
- [ ] Sesi menyimpan `impersonator_user_id` dan scope; token memuat `act` dan `act_scope`. Hak mengikuti **target**. Validasi per request juga memeriksa pelaku masih platform admin aktif.
- [ ] Platform menolak operasi tulis untuk `read_only`, dan menolak perubahan password, identifier, undangan, sesi, serta SSO untuk semua scope. Solution menegakkan `act_scope` sendiri.
- [ ] Dapat diakhiri lebih awal; mulai dan berakhir tercatat di audit dan event. Audit operasi menyimpan pelaku asli.

### Aturan on-prem

Berlaku untuk semua fase, mengikuti [licensing](../domain/licensing.md). `ReadOnlyGuard` sendiri dikerjakan di Fase 17.

| Operasi | Saat license `read_only` / `invalid` |
|---|---|
| Login, refresh, logout, switch company, SSO, kelola sesi sendiri | **Boleh**; admin harus dapat masuk untuk mengunggah license |
| Lockout, rate limit, riwayat token, audit | **Boleh**; bukan data bisnis |
| Lupa/reset/ganti password sendiri, verifikasi email, aktivasi akun | **Boleh** |
| Member, undangan, identifier oleh admin, branch, role, assignment | Ditolak |
| `permissions/sync`, `roles/sync` | Ditolak |

- Menambah member yang melewati limit license ditolak; data lama tetap dapat diubah. Limit diperiksa saat member menjadi `active`, termasuk saat menerima undangan.
- Registrasi mandiri mati. Email opsional (`MAIL_ENABLED=false`); link reset dan aktivasi diserahkan admin.
- Impersonation mati secara default di `on_prem`, karena platform admin adalah pihak pelanggan. Diaktifkan lewat config; audit tetap wajib.

### Penyimpangan dari spec awal

| Spec awal | Menjadi | Fase | Alasan |
|---|---|---|---|
| Refresh ditolak bila member/company tidak aktif | Berhasil tanpa `cid` | A1 | User dapat memilih company lain tanpa login ulang |
| Satu `permission_catalog_version` untuk semua sync | `role_catalog_version` terpisah | A2 | Bila versinya sama, sync role terlewat setelah sync permission |
| `users.email` wajib | Boleh kosong | B3 | Akun tanpa email; diputuskan 2026-11-30 |
| Status member `invited`, `active`, `inactive` | Tambah `suspended` | B4 | Menghentikan akses tanpa menghapus role |
| `token_endpoint` OIDC menukar authorization code | Hanya client_credentials; kode SSO lewat `token_exchange_endpoint` | C3 | Endpoint tukar kode berformat JSON sejak awal |
| Claim token user | Tambah `act`, `act_scope` | D1 | Solution perlu mengenali impersonation |

## 7. Aturan pengerjaan

- Mengikuti [CLAUDE.md](../../CLAUDE.md): migrasi dibuat dengan `make dev-migrate-create`, usecase per domain, dan handler test untuk setiap endpoint (401/403/422/404/409/sukses).
- Satu fase = satu atau beberapa PR yang masing-masing lolos `make dev-test` dan `make dev-lint`.
- Setiap fase memperbarui `docs/domain/*`, `docs/reference/api.md`, `docs/reference/database.md`, `docs/decisions.md`, swagger, dan `web/content/docs/`, lalu menandai `[x]` di sini dan di [roadmap](../roadmap.md).
- Kunci error dan teks email masuk `locales/id.json` dan `locales/en.json`.
- Waktu pada test kedaluwarsa/lockout memakai clock yang dapat diganti, bukan `sleep`.

### Test lintas fase yang wajib ada

| Skenario | Fase |
|---|---|
| Dua refresh bersamaan: satu berhasil, sesi tidak tercabut | B1 |
| Login gagal paralel: penghitung tidak kehilangan hitungan | B1 |
| Token reset dipakai dua kali bersamaan: hanya satu berhasil | B2 |
| Respons forgot/register/login identik untuk akun ada dan tidak ada | B2, B3, C3 |
| Company A tidak dapat me-reset akun yang juga member company B | B2 |
| Ubah scope role bersamaan dengan assign: tidak ada grant yang hilang | A1 |
| Dua `company_admin` saling mengeluarkan: satu tetap tersisa | B4 |
| `permission-holders` = `authz/check` untuk setiap member | A2 |

### Breaking change

| Perubahan | Fase | Terdampak |
|---|---|---|
| Member/company nonaktif: 403 → 401, refresh tanpa `cid` | A1 | Solution, console |
| Password minimal 12 | B2 | Form, seeder, test |
| `email` nullable | B3 | Semua solution |
| Menambah akun yang ada menghasilkan `invited` | B4 | Solution, console |

## 8. Uji kenetralan

Plan dianggap platform-sentris bila terbukti di test:

- Dua solution berbeda (satu ber-scope `branch`, satu ber-scope custom) menjalankan alur sync → role → assign → check → holders tanpa perubahan kode platform.
- Client satu solution tidak dapat membaca pemegang, role, atau assignment solution lain.
- Tidak ada kode permission, role, atau nama aplikasi di kode platform selain console.

## 9. Keputusan yang diperlukan

Plan ini memakai usulan berikut sampai diputuskan lain.

| # | Pertanyaan | Usulan | Dampak bila berbeda |
|---|---|---|---|
| 1 | ~~Identifier login?~~ | **Diputuskan:** email, telepon, username; masing-masing unik di seluruh platform | — |
| 1b | ~~Identifier mana yang wajib diisi?~~ | **Diputuskan:** minimal satu dari ketiganya | — |
| 2 | Akun yang sudah ada wajib menerima undangan? | Ya | Bila tidak, B4 menyusut ke aktivasi dan suspend |
| 3 | ~~Minimal password global 12?~~ | Diterapkan (`PASSWORD_MIN_LENGTH`) | Hanya mengubah config |
| 4 | Registrasi mandiri dibuka? | Dibangun, default mati | Bila tidak perlu, hapus dari C3 |
| 5 | Penyedia SMTP | Belum ditentukan | Menghambat B2 di production saja |
