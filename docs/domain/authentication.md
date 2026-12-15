# Autentikasi & Token

Tabel: `auth_sessions`, `auth_authorization_codes`, `signing_keys`, `solution_clients` ([skema](../reference/database.md)). Panduan untuk solution: [token](../../web/content/docs/05.token.md), [login](../../web/content/docs/07.login-user.md), [SSO](../../web/content/docs/08.sso-console.md), [token service](../../web/content/docs/06.service-token.md).

## Jenis token

Access token berupa JWT RS256, default berlaku 15 menit (`ACCESS_TOKEN_TTL`). Header memuat `kid`.

| Claim | Token user | Token service |
|---|---|---|
| `iss` | `ISSUER_URL` | `ISSUER_URL` |
| `sub` | `users.id` | `solution_clients.client_id` |
| `aud` | `solutions.code` | `platform` |
| `typ` | `user` | `service` |
| `cid` | Company aktif, boleh kosong | — |
| `bid` | Cabang aktif, boleh kosong (= seluruh company); hanya bersama `cid` | — |
| `sid` | `auth_sessions.id` | — |
| `sol` | — | `solutions.id` |
| `scope` | — | Daftar scope dipisah spasi |
| `iat`, `exp`, `jti` | Standar JWT | Standar JWT |

Claim hanya titik awal. **Platform memvalidasi ulang setiap request ke database:**

- Token user: sesi aktif, user dan solution `active`, `cid` dan `bid` sama dengan sesi, member dan company pada `cid` masih `active`, serta cabang `bid` masih boleh dipilih user ([cabang aktif](#cabang-aktif)). Status platform admin selalu dibaca dari database.
- Token service: client dan solution `active`, `sol` cocok, dan scope diiris dengan scope client terkini. Pencabutan client atau pengurangan scope karenanya langsung berlaku.

Solution yang memverifikasi JWT secara lokal lewat JWKS tidak melakukan validasi database ini. Di sana, token yang sudah terbit tetap lolos sampai `exp`.

## Sesi user

Satu baris `auth_sessions` mewakili satu login user pada satu solution.

1. `POST /auth/login` memeriksa kredensial dan membuat sesi. Bila hanya ada satu company yang dapat dipilih, `cid` langsung terisi.
2. `GET /auth/companies` lalu `POST /auth/switch-company` memilih company. Token baru diterbitkan dan access token lama ditolak platform.
3. Opsional: `GET /auth/branches` lalu `POST /auth/switch-branch` mengunci sesi ke satu cabang ([cabang aktif](#cabang-aktif)).
4. `POST /auth/refresh` merotasi refresh token.
5. `POST /auth/logout` mencabut sesi beserta sesi turunan SSO-nya.

Aturan keamanan:

- Email tidak terdaftar dan password salah menghasilkan pesan yang sama. Status akun diperiksa setelah password benar.
- Refresh token acak 256 bit, hanya disimpan sebagai hash SHA-256, dan dirotasi secara compare-and-swap. Masa berlakunya diperpanjang setiap rotasi (default 720 jam).
- Refresh ditolak bila sesi dicabut atau kedaluwarsa, atau user maupun solution tidak aktif.
- Bila member atau company pada `cid` tidak lagi `active`, sesi **dilepas dari company** (`company_id` NULL): access token lama ditolak 401, dan refresh menghasilkan token tanpa `cid`. Menjadi member lagi tidak menghidupkan token lama yang sudah dilepas.
- **Pemakaian ulang refresh token.** Token lama yang dipakai lagi lebih dari 30 detik setelah rotasi dianggap dicuri: sesi dan turunannya dicabut. Dalam 30 detik hanya permintaan itu yang ditolak (dua tab refresh bersamaan).
- **Password berubah mencabut sesi.** Ganti sendiri: semua sesi lain, kecuali sesi ini dan induknya. Reset admin: semua sesi. Login dan tukar kode SSO mengunci baris user atau sesi induk, sehingga permintaan yang sedang berjalan tidak lolos dari pencabutan.
- `POST /auth/logout-all`, `GET /auth/sessions`, dan `DELETE /auth/sessions/{id}` mengelola sesi sendiri. Setiap pencabutan menulis `user.sessions_revoked`.

## Perlindungan login

**Lockout.** Setelah `LOCKOUT_MAX_ATTEMPTS` percobaan tanpa keberhasilan (default 5), pemeriksaan password terkunci selama `LOCKOUT_DURATION` (15 menit).

- Percobaan dicatat **sebelum** password diperiksa, sehingga tebakan paralel tidak dapat melampaui batas.
- Respons saat terkunci sama dengan password salah, dan percobaan selama terkunci tidak memperpanjang kunci.
- Identifier yang tidak terdaftar memiliki penghitung sendiri, agar langkah dan waktu responsnya sama.
- Berlaku juga untuk `current_password`. Login berhasil dan reset admin menghapusnya; kegagalan yang lebih lama dari `LOCKOUT_DURATION` tidak dihitung.

**Rate limit** (PostgreSQL, fixed window `RATE_LIMIT_WINDOW`), respons 429 dengan `Retry-After`:

| Batas | Default per menit | Berlaku di |
|---|---|---|
| Per identifier | 10 | `/auth/login` |
| Per IP | 60 | `/auth/login` |
| Per IP | 600 | `/auth/refresh` dan `/auth/token-exchange` (bersama), `/oauth/token` (terpisah) |

Batas IP sengaja longgar, karena satu kantor di balik NAT atau backend solution yang meneruskan login berbagi satu IP. IPv6 dihitung per `/64`. Nilai `0` mematikan batas.

`X-Forwarded-For` hanya dipercaya dari `TRUSTED_PROXIES`. **Di belakang reverse proxy variabel ini wajib diisi**; bila tidak, semua klien berbagi satu IP dan satu penghitung.

Worker membersihkan penghitung kedaluwarsa dan riwayat token setiap 10 menit.

## Identifier login

`POST /auth/login` menerima `identifier` (atau `email`, nama lama; isi salah satu). Jenisnya ditentukan dari bentuknya: mengandung `@` → email; diawali `+`, `(`, atau angka → telepon; selainnya → username. Semua normalisasi dan pencarian lewat `user/service.Identifiers`.

Penghitung rate limit memakai bentuk baku identifier, dan lockout dihitung per **akun**, sehingga variasi penulisan atau berganti identifier tidak menambah kesempatan menebak.

Ganti email sendiri memakai token `email_change`. Alamat yang sudah dimiliki akun lain mendapat respons yang sama tetapi tidak dikirimi apa pun, agar tidak dapat dipakai memeriksa email terdaftar; bentrok yang baru terjadi kemudian ditolak 409 saat konfirmasi.

## Pemulihan akun

**Kebijakan password** (`user/service.PasswordPolicy`, dipakai lewat `usecase/password.Manager`): minimal `PASSWORD_MIN_LENGTH` (12) karakter, maksimal 72 byte, gabungan huruf dan angka/simbol kecuali frasa ≥ 20 karakter, dan tidak sama dengan password sekarang maupun `PASSWORD_HISTORY_COUNT` (5) terakhir. Hanya berlaku untuk password baru.

**Lupa password.** Identifier apa pun boleh dipakai; tautan selalu dikirim ke email akun. Request hanya menaruh pekerjaan ke antrean; akun dicari oleh worker. Langkah, respons (202), dan waktunya sama untuk akun yang ada maupun tidak.

**Token** (`user_tokens`): 256 bit, hanya hash yang disimpan, sekali pakai, satu token hidup per tujuan. Token dari email berlaku `RESET_TOKEN_TTL` (30 menit), link dari admin `RESET_LINK_TTL` (24 jam), dan aktivasi `INVITATION_TTL` (7 hari). Semua token dibatalkan saat password atau email berubah. Password yang melanggar aturan tidak menghanguskan token.

Link selalu menuju `CONSOLE_URL` (tidak pernah dari request) dan membawa token di fragment URL. Halaman verifikasi membutuhkan klik, agar pemindai tautan di server email tidak menghabiskan token.

**Reset** mencabut semua sesi, membuka lockout, dan membatalkan token lain. Token dari email juga menandai email terverifikasi; link dari admin tidak.

**Reset oleh company** (`POST /companies/{id}/users/{id}/password-reset`). Admin tidak pernah mengetahui password.

| Target | `link` | `email` |
|---|---|---|
| Platform admin, diri sendiri, akun tidak aktif | 403 | 403 |
| Baru diundang, akunnya tidak dibuat company ini | 403 | 403 |
| Member (`active`, `suspended`, atau undangan yang belum kedaluwarsa) di company lain | 403 | Boleh |
| Pemegang role console | Hanya pemegang seluruh permission platform; token service 403 | Boleh |
| Memegang hak yang tidak dipegang pelaku (solution mana pun, pada scope-nya) | Hanya platform admin dan pemegang seluruh permission platform. Token service dianggap memegang hak solution-nya sendiri saja | Boleh |
| Email belum terverifikasi | Boleh | 422 |

Aturan untuk link **diperiksa lagi saat dipakai**: link hangus bila pemilik akun bergabung ke company lain, dikeluarkan, naik menjadi pemegang role console/platform admin, atau memegang hak yang tidak (lagi) dipegang penerbit. Penerbit disimpan di `user_tokens.issued_by_user_id`; link dari platform admin atau pemegang seluruh permission platform tidak hangus karena hak target bertambah. Aturan yang sama berlaku untuk tautan aktivasi dan perubahan identifier. Reset memegang kunci baris user, sehingga membership baru menunggu.

**Bahasa email** mengikuti `users.locale` penerima bila terisi (`entity.User.MailLocale`); selain itu bahasa request pemicunya (`Accept-Language`), atau bahasa konfigurasi untuk email dari worker (pengingat trial). Pendaftaran belum punya akun, jadi memakai bahasa request. User mengatur `locale` lewat `PATCH /users/me`; console menyimpannya saat bahasa diganti.

**Email** dikirim worker dari `email_outbox` (isi terenkripsi, dihapus setelah selesai), maksimal 6 percobaan. Email kedaluwarsa tidak dikirim. Tanpa `SMTP_HOST` di luar production, email ditulis ke log worker. `MAIL_ENABLED=false` mematikan email; link dari admin tetap bisa.

Urutan kunci di semua alur: **user → sesi**. Perubahan user selalu lewat `FindByIDForUpdate`, agar penyimpanan profil tidak menimpa password baru.

## Pendaftaran mandiri

Mati secara default (`REGISTRATION_ENABLED`), dan selalu mati di on-prem atau bila email dimatikan. `GET /auth/password/policy` memuat `registration_open`.

1. `POST /auth/register` `{email, solution?}` menaruh pekerjaan ke antrean. Respons (202) dan waktunya sama untuk email terdaftar maupun tidak; batasnya sama dengan lupa password.
2. Worker mengirim tautan (24 jam) ke email baru, atau pemberitahuan tanpa token ke pemilik akun aktif.
3. `POST /auth/register/complete` `{token, name, password}` membuat akun dengan email terverifikasi. Setelah masuk, user membuat company lewat onboarding.

Akun baru ada setelah langkah 3. Tautan lama tidak dibatalkan oleh pendaftaran berikutnya, dan semuanya hangus begitu satu dipakai. Bila akun dengan email itu sudah dibuat pihak lain di antaranya, hasilnya 409.

## Introspeksi token

`POST /oauth/introspect` (RFC 7662, kredensial client) memeriksa token user langsung ke database: sesi, user, solution, dan membership masih berlaku. Dipakai untuk operasi sensitif yang tidak boleh menunggu `exp`. Token solution lain, token service, dan token tidak sah dijawab `{"active": false}` tanpa alasan. Gangguan database menghasilkan 500, bukan `active: false`.

## Cabang aktif

Sesi dapat membawa satu cabang aktif (`auth_sessions.branch_id`, claim `bid`), sejajar dengan company aktif. Kosong berarti seluruh company, dan selalu boleh. Memilih cabang **mengunci** sesi ke cabang itu: solution mempersempit data ke cabang tersebut. Cabang aktif hanya konteks sesi, bukan hak: `authz/check` dan effective permissions tidak berubah.

| User | Cabang yang boleh dipilih |
|---|---|
| Platform admin, pemegang `company_admin`, atau pemegang role solution sesi dengan assignment level company | Semua cabang aktif company |
| Pemegang role solution sesi dengan assignment ber-scope cabang | Cabang pada `scope_values.branch` assignment-nya |
| Lainnya | Hanya kosong |

- Aturan di satu tempat: `authsession/service.BranchSelection`, dengan data dari `port.SessionBranchReader`. Dipakai `GET /auth/branches`, `switch-branch`, validasi ulang token, refresh, dan SSO.
- `POST /auth/switch-branch` (`branch_id` atau `null`) merotasi refresh token di sesi yang sama dan menerbitkan token baru; token lama ditolak. Cabang yang tidak boleh dipilih: 403 `DOMAIN_AUTH_BRANCH_NOT_SELECTABLE`; tanpa company aktif: 403 `AUTH_COMPANY_NOT_SELECTED`.
- Ganti company dan pelepasan company mengosongkan cabang.
- Cabang dihapus atau dinonaktifkan, atau hak user di cabang itu dicabut: token ber-`bid` ditolak 401, dan refresh berikutnya melepas sesi dari cabang (token tanpa `bid`).
- Solution ber-batas cabang ([cabang aktif solution](entitlement-usage.md#cabang-aktif-solution)): "cabang aktif company" hanya cabang yang aktif di solution sesi (`SessionBranchReader.ActiveBranches`). Cabang dinonaktifkan di solution diperlakukan sama dengan cabang dihapus.
- FK komposit `(branch_id, company_id)` ke `branches (id, company_id)` menjamin cabang milik company sesi.
- Tidak diaudit, sama dengan ganti company.

## SSO console ke solution

Memakai authorization code dan PKCE (S256).

```mermaid
sequenceDiagram
    participant S as Solution
    participant C as Console
    participant A as API
    S->>C: buka /authorize (code_challenge, state)
    C->>A: POST /auth/authorize (sesi console)
    A-->>C: redirect_to + code
    C-->>S: redirect ke redirect_uri
    S->>A: POST /auth/token-exchange (code, code_verifier)
    A-->>S: access token + refresh token
```

- Hanya sesi solution `CONSOLE_SOLUTION_CODE` yang boleh memanggil authorize.
- `redirect_uris` menerima https, atau skema aplikasi native reverse-domain (`id.contoh.app:/callback`) yang wajib memuat titik. Skema native tidak masuk allowlist CORS, dan console meminta konfirmasi user sebelum mengirim kode ke sana.
- `redirect_uri` harus persis sama dengan salah satu `solutions.redirect_uris`.
- Kode berlaku 60 detik, sekali pakai, dan disimpan sebagai hash.
- Saat penukaran, sesi console, user, solution, dan membership diperiksa ulang. Semua kegagalan menghasilkan `INVALID_GRANT` yang sama.
- Sesi hasil tukar menyimpan `parent_session_id`, sehingga ikut dicabut saat logout console.
- Company sesi ditentukan berurutan: company yang diminta, company aktif console, lalu satu-satunya company yang dapat dipilih.
- Cabang aktif console ikut ke solution bila company-nya sama dan cabang itu boleh dipilih di solution tujuan; selain itu sesi solution mulai dari seluruh company.
- `GET /auth/apps` menyediakan daftar solution untuk menu aplikasi.

Token console tidak boleh diteruskan ke solution lewat URL.

## Solution client

Kredensial service-to-service untuk OAuth2 client credentials (`POST /oauth/token`, RFC 6749 §4.4).

- `client_id` berupa `cli_` diikuti 24 karakter heksadesimal. Secret acak 256 bit, disimpan sebagai hash SHA-256, dan hanya tampil sekali saat dibuat atau dirotasi.
- Kredensial dikirim lewat HTTP Basic **atau** body, tidak boleh keduanya. Respons mengikuti format OAuth2 tanpa envelope.
- Pesan error tidak membedakan client yang tidak ada dan secret yang salah.

| Scope | Akses |
|---|---|
| `users:read` | Baca company dan member |
| `users:write` | Kelola user dan member company |
| `org:read` | Baca branch |
| `org:write` | Ubah company, kelola branch |
| `authz:check` | Authz check dan effective permissions |
| `roles:write` | Baca dan kelola custom role serta role assignment |
| `entitlements:read` | Baca subscription dan entitlement |
| `usage:write` | Laporkan usage |
| `catalog:sync` | Sinkronisasi katalog permission |
| `events:read` | Polling event |
| `license:read` | Disiapkan untuk endpoint lisensi yang belum ada |

## Signing key

- Private key tidak disimpan di database; `signing_keys.private_key_ref` menunjuk ke key store. Implementasi yang tersedia adalah file (`KEYSTORE_DIR`) dan memori (khusus test).
- Hanya satu key boleh berstatus `active`. API membuatnya saat startup bila belum ada.
- Status: `active` → `retiring` (masih dipublikasikan) → `retired`. Endpoint rotasi [belum tersedia](../roadmap.md).
- Public key dipublikasikan di `GET /.well-known/jwks.json` dengan cache 5 menit.

## Detail implementasi

- Rantai pemeriksaan JWT mengunci `alg` ke RS256 dan memeriksa `iss`, `exp`, `iat`, `typ`, serta `aud`, dengan toleransi jam 30 detik.
- `jwttoken.KeyRing` menyimpan cache signer dan public key per `kid` selama 1 menit, sehingga perubahan status key terlihat paling lambat setelah itu.
- Format `kid`: `YYYYMMDD-xxxxxxxx`. `FileKeyStore` menyimpan PKCS#8 PEM dengan mode 0600, direferensikan sebagai `file:<uuid>.pem`.
- `EnsureActiveKey` aman dijalankan banyak instance bersamaan; partial unique index menolak key `active` kedua.
- Key `retiring` dipertahankan di JWKS sampai semua token yang ditandatanganinya kedaluwarsa, lalu menjadi `retired`.
- Login untuk email tidak terdaftar tetap menjalankan bcrypt tiruan agar waktu responsnya setara.
- Verifikasi menerima hash bcrypt dan hash Argon2id hasil [impor solution](solution-import.md#akun-dan-password); hash baru selalu bcrypt.
- Secret client dan PKCE dibandingkan secara constant-time.
- `ResolveUserPrincipal` menjalankan tiga query per request, ditambah satu bila ada `cid`; dapat digabung bila perlu optimasi.
- Parameter `scope` di `POST /oauth/token` opsional dan harus subset scope client.
- Merotasi secret client yang sudah dicabut menghasilkan 409.
- Platform admin dapat login lewat solution aktif mana pun.
- `cid` kosong di endpoint per-company menghasilkan 403 `AUTH_COMPANY_NOT_SELECTED`.
