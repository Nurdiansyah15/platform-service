# Plan Integrasi Solution ERP-POS

Status: **disusun 2026-12-03**; sedang dikerjakan (A0–A7, U1–U5 selesai, di-commit per tahap di branch `sync-kmotionhub`; PB1–PB9 selesai di platform branch `feat/solution-branches`, `3192919`…`30f8674`) · Dasar: platform `main` `4dea99b`; ERP-POS API `sync-kmotionhub` `935b6ff`

Mendaftarkan ERP-POS (API Laravel `GLOBAL-ERP-POS-API` dan backoffice Nuxt `GLOBAL-ERP-POS-UI-WEB`, di `/home/yubi/Data/projects/erp-pos/`) sebagai solution kedua sesudah HR. Di ERP-POS, platform disebut **KMotionHub** atau **CMS**, dan saklarnya `USE_CMS`. Dokumen sisi ERP-POS: `GLOBAL-ERP-POS-API/docs/PLATFORM_MIGRATION.md` (yang sudah dibangun) dan `docs/KMOTIONHUB_ONPREM_INIT.md` (desain CMS sebagai sumber kebenaran, mode standalone, dan bug).

Kesimpulan: login, cermin data, permission, dan katalog **tidak butuh perubahan kode platform**; kontraknya sudah ada dan sudah dipakai HR. Satu fitur platform baru dibutuhkan untuk batas plan: **cabang aktif per solution** (PB, bagian 5.1), prasyarat A7.5. Sisanya pekerjaan ERP-POS (bagian 6 dan 7).

## 1. Sejauh mana ERP-POS sekarang

### API (`sync-kmotionhub`)

Branch berisi dua commit integrasi: konsep 2026-11-04 (`651c1d6`) dan dokumen + uji 2026-12-03 (`935b6ff`). Kodenya belum pernah dijalankan terhadap platform sungguhan. Uji hanya memakai platform palsu, dan migrasi kolom `platform_*_id` belum diterapkan di DB mana pun.

| Bagian | Keadaan |
|---|---|
| Saklar `USE_CMS`, `config/platform.php`, `PlatformClient` (token service, cache) | Dibangun |
| Kolom pemetaan `platform_company_id`, `platform_branch_id`, `platform_user_id`, `platform_role_id` | Migrasi ada, belum diterapkan |
| `platform:sync-permissions` (346 permission, kode huruf kecil) | Dibangun, tanpa grup dan `allowed_scopes` |
| Tulis-terus POS → platform: cabang, nama company, role custom, user, penugasan role | Dibangun. Kontrak role dan penugasan **usang** (lihat di bawah) |
| Login: password dicek ke `POST /auth/login` platform, sesinya dicabut, lalu POS menerbitkan JWT sendiri | Dibangun. Ada bug I1 (user nonaktif tetap bisa masuk lewat fallback) |
| `platform:reconcile`, `platform:import` (dry run) | Dibangun, belum diuji |
| SSO, penerima webhook, cek permission dari platform, tampilan read-only | Belum. Hanya desain di `KMOTIONHUB_ONPREM_INIT.md` |

Ketidakcocokan dengan platform yang ditemukan saat menyusun plan ini. Keduanya membuat setiap pembuatan role dan penugasan gagal begitu `USE_CMS=true`:

| # | Kode POS | Kontrak platform sekarang |
|---|---|---|
| M1 | `PUT /companies/{cid}/roles/{rid}/permissions` dengan `{permission_codes: [...]}` (`PlatformRoleService`) | `{permissions: [{code, scope_type}]}`. Body POS ditolak 422 |
| M2 | Penugasan `{role_id, scope_type, scope_id}`, dan daftar penugasan dibandingkan lewat `scope_type`/`scope_id` (`PlatformUserService::syncAssignments`) | Level scope ada di permission role (`role_permissions.scope_type`). Penugasan hanya membawa `scope_values` (`{"branch": "<uuid>"}`), dan respons daftar tidak memuat `scope_type`/`scope_id` |

Dua dokumen ERP-POS juga **berlawanan arah**. `PLATFORM_MIGRATION.md` menjadikan POS sumber data yang menulis ke platform. `KMOTIONHUB_ONPREM_INIT.md` (D8) menjadikan CMS sumber kebenaran: POS hanya mencerminkan data dan mengirim katalog. Plan ini mengikuti D8, pola yang sama dengan HR (keputusan 1).

### UI (`GLOBAL-ERP-POS-UI-WEB`)

Belum ada kode platform sama sekali. Branch yang sebelumnya terpasang (`global-pos-ui-branch`) sudah tertinggal. Pengembangan aktif ada di `testing`, sehingga branch lokal `sync-kmotionhub` dibuat dari `origin/testing` (2026-12-03, belum di-push).

## 2. Keputusan

| # | Keputusan | Alasan |
|---|---|---|
| 1 | Platform adalah sumber kebenaran untuk company, cabang, user, role, permission, penugasan, plan, dan benefit. POS menyimpan cermin baca-saja (`users`, `branches` dengan id lokal) karena 31 migrasi merujuk `users` dan 82 merujuk `branches` | Sama dengan HR dan `KMOTIONHUB_ONPREM_INIT.md` D8. Tulis-terus dua arah tidak dibutuhkan untuk lingkungan kosong |
| 2 | POS hanya **menulis** katalog ke platform: permission (dengan grup dan `allowed_scopes`), role sistem, dan benefit | Pola HR (`make pdev-platform-sync`) |
| 3 | Login lewat SSO console (authorize + PKCE, `POST /auth/token-exchange`). POS memverifikasi token platform, lalu menerbitkan JWT POS sendiri | Aplikasi mobile, KDS, dan print connector tidak berubah di fase ini |
| 4 | Permission dibaca dari `effective-permissions` dengan cache singkat per user, company, dan cabang. Middleware baru menggantikan `permission:`, sehingga kode permission POS tidak berubah | 329 route memakai `permission:` |
| 5 | Kode tulis-terus yang sudah ada tidak dihapus. Kode itu dibekukan untuk impor company lama (fase berikutnya) dan diperbaiki terhadap M1/M2 saat itu | Menghindari kerja ganda sekarang |
| 6 | Mulai dari DB POS **kosong** di stack platform-dev. Migrasi company lama belum masuk lingkup | Permintaan user. Impor butuh `password_hash` (bagian 5) |
| 7 | **On-prem tidak masuk lingkup.** Mode `on_prem` platform (Fase 17) belum siap. Platform berjalan `DEPLOYMENT_MODE=cloud`, dan bagian on-prem/standalone di `KMOTIONHUB_ONPREM_INIT.md` (§2 CMS di LAN klien, §6 init klien baru, §10 standalone S0–S10, K1–K6) tidak dikerjakan | Keputusan user 2026-12-03 |
| 8 | Mode akses solution `open` dulu. Gate langganan dan entitlement menyusul setelah pemetaan plan → benefit diputuskan (Q6 di dokumen ERP-POS) | Sama dengan urutan HR |
| 9 | Subscription dan plan POS **tidak dilengkapi** di ERP-POS. Company yang dikelola CMS memakai plan, langganan, dan entitlement platform. Tabel langganan POS (`plans`, `company_subscriptions`, `plan_permissions`) hanya untuk company yang belum dipindah | Platform sudah punya plan, siklus, trial, add-on, override, gate, dan usage. Keputusan user 2026-12-03 |
| 10 | Pembayaran untuk company yang dikelola CMS dilakukan manual: platform admin mengatur langganan di console, atau company mengajukan plan dan admin menyetujuinya. Midtrans POS disembunyikan untuk company itu. Token service **tidak** diberi hak mengubah langganan | Platform tidak punya billing (disengaja). Keputusan user 2026-12-03 |
| 11 | Batas plan adalah benefit. Fitur dan batas yang hanya dikenal aplikasi (modul ERP, laporan) ditegakkan aplikasi dengan entitlement dari platform | Keputusan user 2026-12-03 |
| 12 | **Resource milik platform dibatasi platform.** Solution menandai benefit yang harus ditegakkan lewat `benefits/sync` (`usage_source` + `enforcement: hard`), sehingga platform tahu, per company, resource apa yang dibatasi dan berapa batasnya. Untuk user sudah ada (kursi, `SEAT_LIMIT_REACHED`). Untuk cabang: **cabang aktif per solution** (PB). Membuat cabang di company tetap bebas (K12), tetapi cabang harus diaktifkan untuk solution, dan aktivasi di atas batas solution itu ditolak | Menutup celah "buat cabang di console". Cabang dipakai bersama, jadi batas per solution, bukan per company. Keputusan user 2026-12-03 |

## 3. Lingkungan

| Komponen | Alamat (LAN, HTTP) |
|---|---|
| API platform | `http://192.168.1.29:8080` |
| Console | `http://192.168.1.29:3331` |
| API ERP-POS platform-dev (nginx) | `http://192.168.1.29:8170` |
| UI ERP-POS platform-dev | `http://192.168.1.29:5101` |
| WebSocket ERP-POS platform-dev | `192.168.1.29:6103` |
| MySQL ERP-POS platform-dev | `127.0.0.1:3317` (DB `erp_pos_pdev`, kosong) |

Stack platform-dev ERP-POS berjalan berdampingan dengan dev utama dari folder yang sama. Project, container, network (`erp-pos-pdev-network`), dan volume DB-nya terpisah.

| Repo | File | Perintah |
|---|---|---|
| API | `docker-compose.platform-dev.yml`, `.env.platform-dev.example` → `.env.platform-dev` (di-ignore), `Makefile` (`pdev-*`) | `make pdev-up`, `make pdev-init`, `make pdev-migrate-seed` |
| UI | `docker-compose.platform-dev.yml`, `.env.platform-dev.example` → `.env.platform-dev` (di-ignore) | `docker compose -f docker-compose.platform-dev.yml up -d --build`, setelah stack API berjalan |

Laravel membaca `.env.platform-dev` karena container memasang `APP_ENV=platform-dev`. Container PHP berjalan dengan UID host, sehingga `vendor/` dan `storage/` tetap milik user host. UI memanggil `/backoffice/**` lewat proxy Nitro ke container `erp-pos-pdev-nginx`.

Setelan platform yang sudah ada sejak HR: `ALLOW_PRIVATE_HTTP_APP_URLS=true` dan `APP_ENV=development`. Satu setelan perlu dicek:

- [ ] CORS platform menerima origin `http://192.168.1.29:5101`. Dibutuhkan bila UI memanggil `POST /auth/token-exchange` langsung dari browser; tidak perlu bila tukar kode dilakukan API POS (U1)

## 4. Langkah pendaftaran (platform admin, lewat console)

| # | Langkah | Nilai |
|---|---|---|
| 1 | Buat solution | Kode `pos`, nama "ERP POS" (kode menjadi `aud` token, tidak dapat diubah setelah dipakai) |
| 2 | Tautan aplikasi | URL aplikasi `http://192.168.1.29:5101/`; redirect URI `http://192.168.1.29:5101/auth/callback` |
| 3 | Mode akses | `open`; `auto_subscribe` mati |
| 4 | Buat client service | Scope `org:read`, `users:read`, `authz:check`, `catalog:sync`, `events:read`, `entitlements:read`. Secret langsung ke `.env.platform-dev` API. Scope tulis (`org:write`, `users:write`, `roles:write`) baru ditambahkan untuk impor company lama |
| 5 | Sync katalog | Dijalankan POS (A2): `permissions/sync`, `roles/sync`, lalu `benefits/sync` |
| 6 | Company uji | Buat di console: company, dua cabang, user owner (`company_admin`) dan kasir, role POS ber-scope cabang. Di POS tidak perlu apa-apa: company dibuat saat pertama dibuka dari console (A4) |
| 7 | Webhook | URL `http://192.168.1.29:8170/api/platform/webhook` (A4); event di bagian 6. Secret ke `PLATFORM_WEBHOOK_SECRET` |

## 5. Yang dibutuhkan dari platform

**Login, cermin data, permission, katalog: tidak ada perubahan kode.** Kontrak yang dipakai, semuanya sudah dipakai HR (perubahan untuk batas cabang di 5.1):

| Kebutuhan POS | Endpoint |
|---|---|
| Token service | `POST /oauth/token` (`client_credentials`) |
| Login SSO | Console `/authorize`, `POST /auth/token-exchange`, JWKS, `GET /auth/me` (`cid`, `bid`) |
| Cermin company, cabang, user | `GET /companies/{id}`, `GET /companies/{id}/branches`, `GET /companies/{id}/members` |
| Permission | `GET /companies/{id}/users/{userId}/effective-permissions`, `POST /authz/check` |
| Katalog | `PUT /solutions/{id}/permissions/sync`, `roles/sync`, `benefits/sync` |
| Entitlement | `GET /companies/{id}/solutions/{sid}/entitlements` |
| Sinkron | Webhook dan `GET /events` |

Yang perlu diperhatikan POS:

- Event company, cabang, dan member hanya dikirim ke solution `open` bila company sudah memegang role solution itu (perubahan routing HR). Event sebelum penugasan role POS pertama tidak terkirim. POS menyusulnya dengan membaca company dan cabang lewat API saat company ditautkan (A4).
- Platform admin hanya dapat membuka POS lewat SSO untuk company tempat ia menjadi member. Ini batasan yang sama dengan HR dan menunggu impersonation.

Daftar "yang harus dikirim platform" di `PLATFORM_MIGRATION.md` §10, dinilai ulang dengan keputusan 1:

| Permintaan ERP-POS | Status |
|---|---|
| Endpoint provisioning company dengan token service | Tidak dibutuhkan: company dibuat di console |
| Token per company | Tidak dibutuhkan: token service sudah dibatasi solution dan gate company |
| Ubah password, nama, email user dengan token service | Tidak dibutuhkan: diubah di platform. Identifier sudah tersedia (`PATCH /companies/{id}/users/{userId}/identifiers`, `users:write`) |
| Ubah status company dengan token service | Tidak dibutuhkan: hanya platform admin (disengaja) |
| Ubah langganan dengan token service (P4 di `KMOTIONHUB_ONPREM_INIT.md`) | Tidak dibutuhkan: pembayaran manual lewat console (keputusan 10) |
| Batas cabang ditegakkan platform | **Dibutuhkan**, dalam bentuk cabang aktif per solution (PB, keputusan 12) |
| Bentuk daftar penugasan (`scope_type`, `scope_id`) | Kontraknya `scope_values`; POS yang menyesuaikan (M2) |

### 5.1 PB — cabang aktif per solution

Satu-satunya perubahan platform untuk integrasi ini. Pola mengikuti kursi (`SeatGuard`): batas per solution, ditegakkan di semua jalur, hanya pada solution `access_mode = subscription`. Desain di bawah adalah usulan; detail dikunci saat dikerjakan (plan tersendiri bila membesar).

| # | Bagian | Usulan |
|---|---|---|
| PB1 | Penanda | Kolom `benefits.enforcement` (`report` default \| `hard`), diisi lewat `benefits/sync` dan console. `hard` hanya sah untuk `usage_source` platform. Solution dengan benefit `platform.branches` + `hard` disebut **berbatas cabang**. Solution lain (HR sekarang) tidak berubah: semua cabang company dianggap aktif **Selesai** (`3192919`): `hard` hanya untuk `platform.branches` (kursi `platform.members` sudah selalu ditegakkan). Berbatas cabang = `access_mode subscription` + benefit hard active |
| PB2 | Data | Tabel `solution_branches` (`company_id`, `solution_id`, `branch_id`, `activated_at`, `activated_by`), `UNIQUE (solution_id, branch_id)`, FK ke `branches`. Cabang yang dihapus ikut nonaktif. Untuk solution berbatas cabang, `used` benefit `platform.branches` = jumlah cabang aktif untuk solution itu, bukan seluruh cabang company **Selesai** (`3192919`): PK `(solution_id, branch_id)`, FK komposit `(branch_id, company_id)` |
| PB3 | API | `GET /companies/{id}/solutions/{sid}/branches` (cabang + `active`; user member, service `org:read`). `PUT …/branches/{branchId}` aktifkan, `DELETE …/branches/{branchId}` nonaktifkan (user `branch.manage`, platform admin; service `org:write`). Melewati batas → 409 `BRANCH_LIMIT_REACHED`. Kunci per company + solution seperti kursi **Selesai** (`6308bcf`): `error_code` `BRANCH_LIMIT_REACHED`; solution tidak berbatas → 409 `DOMAIN_SOLUTION_BRANCHES_NOT_LIMITED`; cabang `inactive` → 422 |
| PB4 | Otomatis | Cabang baru otomatis aktif untuk solution berbatas cabang yang masih punya sisa. Saat company pertama kali berlangganan (atau solution pertama kali ditandai `hard`), cabang tertua diaktifkan sampai batas **Selesai** (`6308bcf`): juga saat `access_mode` menjadi `subscription`. Kenaikan plan tidak mengaktifkan otomatis |
| PB5 | Turun plan | Tidak ada penonaktifan otomatis: cabang aktif tetap aktif, aktivasi baru ditolak sampai `used ≤ limit`, dan console meminta admin memilih cabang yang dinonaktifkan. *Dikonfirmasi saat desain:* apakah aplikasi boleh tetap memakai kelebihan cabang selama masa itu **Selesai**: diputuskan tetap jalan (2026-12-03); console menampilkan peringatan |
| PB6 | Konsistensi | Untuk solution berbatas cabang: penugasan role dengan `scope_values.branch` ke cabang nonaktif ditolak 422; `GET /auth/branches` dan `switch-branch` / SSO dengan token solution hanya menerima cabang aktif (`bid` dikosongkan bila cabangnya dinonaktifkan) **Selesai** (`646729c`): lewat `SessionBranchReader.ActiveBranches(company, solution)`; token ber-`bid` cabang nonaktif ditolak 401, refresh melepas |
| PB7 | Event & audit | `solution_branch.activated` / `.deactivated` (payload `company_id`, `solution_id`, `branch_id`), di-route ke solution itu, dicatat di katalog `GET /event-types` dan audit **Selesai** (`3192919`): ditambah `activated_at`, `activated_by` |
| PB8 | Console | Halaman kelola company: tab per solution "Cabang aktif" (sisa kuota, aktifkan/nonaktifkan). Platform admin melihatnya di halaman company **Selesai** (`b723d6c`): kartu "Cabang aktif" di halaman langganan company per solution (bukan tab), plus pilihan penegakan di form benefit |
| PB9 | Docs & test | Handler test (`Unauthenticated`, `Forbidden`, `NotFound`, batas 409, sukses), test jalur penugasan dan sesi, `docs/domain/entitlement-usage.md`, `docs/reference/{api,database}.md`, panduan `web/content/docs` (langganan & entitlement, cabang), roadmap. K12 di [plan subscription](subscription.md) diperbarui: pembuatan cabang tetap bebas, pemakaian per solution dibatasi **Selesai** (`6308bcf`, `646729c`, `30f8674`) |

Calon pekerjaan platform di fase berikutnya, **tidak dikerjakan sebelum dibutuhkan**:

| # | Perubahan | Dibutuhkan saat |
|---|---|---|
| PL1 | `password_hash` (bcrypt `$2y$`) pada `POST /companies/{id}/users`. Dokumen ERP-POS menyebutnya selesai di branch platform `to-pos-sync-changes`, tetapi branch itu **tidak ada** di repo ini (lokal maupun `origin`) | Impor company POS lama tanpa reset password |
| PL2 | Sync plan dengan token service (`PUT /solutions/{id}/plans/sync`) | Tidak direncanakan: plan dibuat di console (A7.2). Dibuka lagi hanya bila plan harus dikelola dari kode |
| PL3 | Impersonation platform admin | Dukungan operasional ke company yang bukan miliknya |

## 6. Pekerjaan di ERP-POS API (`sync-kmotionhub`)

| # | Pekerjaan | Rincian |
|---|---|---|
| A0 | Stack platform-dev | **Selesai 2026-12-03** (API `23b29bd`, UI `0efcb69`): `make pdev-up`, `pdev-init`, `pdev-migrate-seed`. Uji `platform:check` setelah langkah 4 |
| A1 | Bug sebelum `USE_CMS=true` | **Kode selesai 2026-12-03** (`1314bc2`; test DB menunggu migrasi). Temuan: login backoffice sudah menolak 403, tetapi **login mobile** (`AuthMobileController`) hanya memeriksa hash POS, sehingga user yang dinonaktifkan atau diganti password-nya di platform tetap masuk. Perbaikan I1: `PlatformClient::verifyPassword` mengembalikan `PlatformLoginResult` (401 salah password, 403 akun nonaktif, 429 dibatasi); fallback ke hash POS hanya saat platform tidak terjangkau atau 5xx (`PlatformException::isOutage`); 4xx lain (solution tak dikenal) = 503 `PLATFORM_LOGIN_MISCONFIGURED`; login backoffice, KDS, dan mobile memakai aturan yang sama. Perbaikan I4: ganti password sendiri, ganti email di profil (email = login platform), dan lupa/reset password lewat OTP ditolak 409 `MANAGED_BY_CMS` untuk user yang dikelola CMS. Test: `tests/Feature/Platform/PlatformLoginCheckTest.php` (12, lulus, tanpa DB), `PlatformManagedAccountTest.php` (13, butuh DB). Jalur admin (SuperAdmin, Yubi `UserController`) masuk A6 |
| A2 | Katalog | **Kode selesai 2026-12-03** (`b3abd53`; test DB menunggu migrasi). `platform:sync` = `platform:sync-permissions` lalu `platform:sync-roles` (`--dry-run`; `make pdev-platform-sync`). Grup dari `config/platform_catalog.php`: resource = nama tanpa aksi (`CREATE_ITEM`, `ITEM_VIEW` → `ITEM`) dipetakan ke Master Data, POS, Penjualan, Pembelian, Persediaan, Akuntansi, Laporan, Pengaturan; yang belum terpetakan masuk "Lainnya" dan dilaporkan command (289 nama dari seeder dan migrasi terpetakan semua). Grup Pengaturan `allowed_scopes: [company]`. Role sistem: koreksi, POS hanya punya "Company Admin" (Manager/Cashier dikomentari di seeder; Super Admin dan Admin Assistant milik Yubi), jadi `roles/sync` mengirim satu role `pos_admin` (seluruh permission, scope company, `grant_to_company_admin`). `platform:sync-benefits` menyusul A7. Test: `PlatformCatalogGroupingTest` (20, lulus, tanpa DB), `PlatformCatalogSyncTest` (7, butuh DB) |
| A3 | Login SSO | **Kode selesai 2026-12-03** (`d9d5da6`; migrasi `platform_sessions` dan test DB menunggu). `POST /backoffice/auth/platform/exchange {code, code_verifier, redirect_uri}` (publik, `throttle:platform-sso`, 404 bila `USE_CMS` mati atau server Local): `redirect_uri` wajib ada di `PLATFORM_SSO_REDIRECT_URIS` (422); kode ditukar (`/auth/token-exchange`, tolak = 401 `SSO_INVALID_GRANT`); token diverifikasi JWKS (`PlatformTokenVerifier`, firebase/php-jwt: RS256, `iss` = `PLATFORM_ISSUER`, `aud` memuat `pos`, `typ=user`, leeway; kid baru → ambil ulang maks. sekali per menit); `GET /auth/me`. Pemetaan: `cid` kosong 409 `SSO_COMPANY_REQUIRED`, company belum ditautkan 403 `SSO_COMPANY_NOT_LINKED`; `sub` → `users.platform_user_id`, bila belum ada ditautkan ke user company yang sama dengan email sama, bila tidak ada dibuat user POS (password acak, cabang dari `bid` bila terpetakan, **tanpa role POS sampai A5**); email/ID dipakai company atau user lain 409 `SSO_ACCOUNT_CONFLICT`; user POS nonaktif 403. Respons sama dengan login. Sesi platform disimpan di `platform_sessions` (token terenkripsi `APP_KEY`, diikat ke `jti` JWT POS); logout POS mengakhiri sesi platform (refresh dulu bila access token kedaluwarsa, gagal tidak menghalangi logout); setiap penolakan setelah tukar kode mengakhiri sesi platform. Cermin cabang dan pencabutan dari platform (`user.sessions_revoked`) di A4/A6. Test: `PlatformTokenVerifierTest` (16, lulus, tanpa DB), `PlatformSsoExchangeTest` (16, butuh DB) |
| A4 | Tautan company dan cermin | **Kode selesai 2026-12-03** (`3979fda`; test DB menunggu migrasi `platform_events`). Company dibuat di console saja: saat member pertama kali membuka POS dari console, POS membuat company-nya dari platform (`PlatformCompanyProvisioner`, API `8dd6359`: nama, semua cabang dan member, data bawaan `CompanyDefaults` yang sama dengan registrasi; tanpa cabang aktif 409 `SSO_COMPANY_NO_BRANCH`, tidak aktif 403 `SSO_COMPANY_INACTIVE`). Untuk company yang sudah ada di POS sebelum KMotionHub: `platform:link-company {pos_company} {platform_company_id}` (`--dry-run`) menautkan lalu menyalin company, semua cabang, dan semua member (cabang bernama sama dan user ber-email sama di company itu ditautkan, baris POS tanpa pasangan hanya dilaporkan); `platform:mirror [company]` menyalin ulang. Penerima `POST /api/platform/webhook` (HMAC `timestamp.body` + toleransi waktu, simpan sekali per id di `platform_events`, job `ProcessPlatformEvent` dengan jeda `PLATFORM_EVENT_DELAY` agar tidak bentrok dengan tulis-terus POS) dan `platform:events-catch-up` (terjadwal 5 menit; `GET /events?since=` event terbaru dikurangi tumpang-tindih 10 menit, lalu mengulang event `pending`/`failed`; cursor platform tidak disimpan karena formatnya tidak terdokumentasi). Event diterapkan dari keadaan terkini yang dibaca ulang lewat API: company (nama, `is_active`), cabang (`inactive`/hapus = soft delete), member (`active` = user POS tanpa role sampai A5, status lain = nonaktif), `user.*` lewat member, `user.sessions_revoked` menandai sesi SSO dicabut (penolakan token POS di A6), `role*`/`role_assignment.*` dan `subscription*`/`entitlement.changed` menaikkan versi cache `authz`/`entitlement` (`PlatformCacheVersion`, dipakai A5/A7). Konflik yang butuh admin (email dipakai company lain) = `ignored` dengan alasan. Scope client bertambah `users:read`, `events:read`. Test: `PlatformWebhookSignatureTest` (7, lulus, tanpa DB), `PlatformEventsTest` (24, butuh DB) |
| A5 | Permission dari platform | **Kode selesai 2026-12-03** (API `1a222bd`, UI `d1bdb14`). Tidak ada middleware baru: titik ubahnya `User::canAccessPermission()` (dipakai `permission:` di semua route dan sebagian besar cek di kode). Untuk user yang dikelola CMS (`platform_user_id`, company tertaut, `USE_CMS`, Cloud) jawabannya dari `GET /companies/{cid}/users/{uid}/effective-permissions` (token service, scope `authz:check`; `PlatformPermissions`, `PlatformGrants`): grant company berlaku di mana saja, grant cabang hanya di cabang user (`users.branch_id`; login SSO mengisinya dari `bid` sesi). `canAccessAllBranches` = `VIEW_BRANCH` level company. `hasRole('Company Admin')` = memegang role platform `pos_admin` (`platform_catalog.role_names`); `Cashier` tidak dipetakan (role custom company), jadi larangan void dari aplikasi POS untuk kasir tidak berlaku bagi user CMS. Cache 5 menit dengan kunci versi `authz` (event A4 langsung membuangnya); platform mati = salinan terakhir (1 hari), tanpa salinan = 503. `POST /authz/check` untuk aksi sensitif tidak dipakai: POS tidak punya permission void/refund tersendiri. Plan POS tidak berlaku bagi user CMS selama mode `open` (keputusan 8): `CheckErpAccess` dan blok DELETE-tanpa-plan dilewati; payload login, profil, dan `/subscriptions/permissions` mengirim daftar platform sebagai `permissions` dan `plan_permissions`, langganan `{plan_name: KMotionHub, web_access: true}`. UI memakai `user.permissions` untuk akun platform. Test: `PlatformPermissionsTest` (10, lulus, tanpa DB) |
| A6 | Sesi dan read-only | **Kode selesai 2026-12-03** (`0809512`; migrasi `users.tokens_valid_after` dan test DB menunggu). Middleware `Authenticate` (semua `auth:api`) menjawab 401 `SESSION_ENDED` dengan `reason`: `inactive` (akun nonaktif, termasuk member yang dikeluarkan lewat cermin A4; I2), `revoked` (token terbit sebelum `users.tokens_valid_after`; diisi saat akun dinonaktifkan sehingga mengaktifkan lagi tidak menghidupkan token lama, I3), `platform_session_revoked` (token dari SSO yang sesi platformnya dicabut). `user.sessions_revoked` beralasan `logout_all`, `password_changed`, `password_reset`, `refresh_token_reuse` mengisi `tokens_valid_after = revoked_at`; `logout`/`session_revoked` hanya mengakhiri token SSO sesi itu. Middleware `cms.readonly:<resource>` untuk company tertaut: user (backoffice, mobile, Yubi, Super Admin) dan role semua tulis 409 `MANAGED_BY_CMS`; `roles-legacy` ditutup seluruhnya; cabang: buat, hapus, ganti nama, dan `is_active`/`status`/`company_id` ditolak, rincian (telepon, email, alamat, jam buka, tipe POS) tetap bisa diubah karena cabang cermin dibuat tanpa telepon/email. Password dan email sudah di A1. Belum: ubah company (Yubi, Super Admin) belum read-only; token login password tidak ikut berakhir pada logout satu sesi console. Test: `PlatformSessionGuardTest` (12, butuh DB), +1 di `PlatformEventsTest` |
| A7 | Plan dan entitlement (keputusan 9–11) | **Kode selesai 2026-12-03** (API `ae34272`; A7.2 `9fdc311`; A7.5 API `fa3122d` `81dcff6`, UI `b8f81f8`; A7.7 `f880cb1`; menjalankan A7.2 dan A7.7 langkah operasional). Rincian di bagian 6.1 |
| A8 | Uji | **Dijalankan lewat API 2026-12-03** (hasil di `docs/PLATFORM_E2E.md`, API `a0f388b`): skenario 1–6 dan 8 lulus, 7 dilewati (container platform-service dipakai bersama stack HR), bagian UI browser belum. Perbaikan yang muncul: `fillEmptyBranch` (`114e308`), waktu UTC dari platform disimpan bergeser 7 jam (`0fb5e79`), `Handler::render` dan `PlatformMirror` (`1cebda2`). Temuan terbuka: nama cabang POS wajib unik lintas company (cermin "Pusat" bisa bentrok), registrasi POS mewajibkan `phone`/`address`, pesan "Branch created" saat update. Runbook siap sejak `a7cc445`. Feature test dengan platform palsu ada untuk A1–A7 (`tests/Feature/Platform`, sebagian butuh migrasi). Temuan saat menyiapkan: solution `pos` belum terdaftar di platform-dev (tanpa client, webhook, benefit), `USE_CMS=false`, `PLATFORM_CLIENT_*` dan `PLATFORM_WEBHOOK_SECRET` kosong, stack POS platform-dev mati. Skenario 8 bagian cabang menunggu PB |

### 6.1 A7 — plan dan entitlement

Kondisi sekarang: plan Free, Standard, dan Pro di-seed (`PlanSeeder`, kolom JSON `features`, harga di kode) dan dicek di beberapa tempat. `CheckErpAccess` membandingkan nama plan `'Pro'` dan harga `499000`. `CheckPlanFeature` membaca `features` atau `plan_permissions`. `CheckSubscription` menghitung kedaluwarsa sendiri. `CheckPlanAccess` kosong. Batas cabang dicek `SubscriptionService::canAddBranch` di `System/BranchController`.

| # | Langkah | Rincian |
|---|---|---|
| A7.1 | Katalog benefit | **Selesai.** Diputuskan user 2026-12-03 ("dari selisih plan"): boolean `advanced_master_data` (31 permission tambah/ubah master data lanjutan), `payment_gateway` (3), `erp_access` (62 permission ERP + semua route `erp.access`), `web_access`; string `reports` `basic`/`advanced`/`full` (`advanced`: laporan opening dan sales order); integer `max_branches` (`platform.branches`, gauge), `max_users` (`platform.members`, gauge). Daftar diturunkan dari `PlanPermissionSeeder` (yang ditambah Standard ke Free dan Pro ke Standard); permission user, cabang, role tidak digerbangi karena dikelola platform. `custom_roles`, `permission_management`, `custom_promo_and_discounts` dibuang (role di platform, promo tidak pernah digerbangi). `config/platform_benefits.php`, `platform:sync-benefits` (ikut `platform:sync`), versi = hash definisi |
| A7.2 | Plan di console | **Selesai 2026-12-03** (API `9fdc311`; dijalankan di platform-dev 2026-12-03): `php artisan platform:setup-plans --email=<platform admin>` (login console, password ditanya, logout di akhir; `--dry-run`; aman diulang, plan dicari lewat code) membuat/memperbarui Free, Standard, Pro dari `config/platform_plans.php`. Siklus dan harga dari plan POS lama (`PlanSeeder`): bulanan 0 / 299.000 / 499.000, 3, 6, 12 bulan diskon 5, 10, 15 %. Free plan default dan satu-satunya `self_service` (platform tidak menerima pembayaran; Standard/Pro lewat pengajuan). Setelah dibuat, plan dikelola di console; perubahan nilai sampai ke langganan berjalan hanya lewat "Terapkan ke langganan". Nilai benefit: Free (`reports` basic, `max_branches` 1, `max_users` 1), Standard (+`advanced_master_data`, `payment_gateway`, `web_access`, `reports` advanced, `max_branches` 2, `max_users` -1), Pro (+`erp_access`, `reports` full, `max_branches` -1) |
| A7.3 | Satu gate entitlement | **Selesai**, tanpa middleware baru: `PlatformEntitlements` (cache dengan versi `entitlement` dan `next_change_at`, salinan terakhir saat platform mati, tanpa salinan 503) dipakai di `User::canAccessPermission`, `posPermissions` (daftar UI), `CheckErpAccess` (`erp_access`), payload langganan (`web_access`, `access_mode`, `benefits`), dan `verifyLogin` (akses `none` → 403). Hanya ditegakkan bila solution `pos` ber-`access_mode = subscription` (dibaca dari `GET /solutions/{id}`, cache 5 menit); mode `open` tidak membaca entitlement sama sekali. `read_only` = hanya `VIEW_*`. `CheckPlanFeature`, `CheckSubscription`, `CheckPlanAccess`, `hasFeatureAccess` ternyata tidak dipakai route mana pun, jadi tidak diganti |
| A7.4 | `plan_permissions` | **Selesai.** Hak efektif = grant role platform ∧ modul permission dibuka entitlement (`PlatformEntitlementSet::permits`). UI tidak diubah: daftar `permissions`/`plan_permissions` dari API sudah terfilter, jadi menu modul tertutup ikut hilang (sisa U5) |
| A7.5 | Batas cabang (setelah PB) | Benefit `max_branches` disync dengan `usage_source = platform.branches` dan `enforcement = hard`. POS hanya memakai cabang yang aktif untuk solution `pos` (`GET …/solutions/{sid}/branches`, event `solution_branch.*`); cabang lain tidak muncul di POS dan transaksinya ditolak. Tidak ada logika "N cabang pertama" di POS. `canAddBranch` tetap untuk company yang belum dipindah **Selesai 2026-12-03** (API `fa3122d`, `81dcff6`; UI `b8f81f8`): `PlatformSolutionBranches` (cache versi `branches`, gagal terbuka saat platform tidak tersedia, salinan terakhir sehari); `allowedBranchIds` dipersempit ke cabang aktif; tulis di cabang nonaktif 403 `BRANCH_NOT_ACTIVE`; login/profil memuat `branch_active` dan UI menampilkan peringatan. Cabang user tidak dipindah otomatis. Test DB menunggu migrasi POS |
| A7.6 | Pembayaran | **Selesai di U5**: Midtrans plan POS 409 `MANAGED_BY_CMS`, halaman langganan hanya baca dengan tombol ke console |
| A7.7 | Gate | **Kode pendukung selesai 2026-12-03** (API `f880cb1`); pengalihan mode tetap langkah operasional, setelah A7.2 dan uji: `access_mode` solution `pos` → `subscription`. POS membacanya dalam 5 menit. `php artisan platform:check --gate` memeriksa kesiapan: scope client (`config('platform.scopes')`, termasuk `entitlements:read` dan `org:read`), plan default, `max_branches` `hard`, dan setiap company tertaut ber-akses `full` (yang belum didaftarkan lewat *Daftarkan company* di console). Lalu *Wajibkan langganan* di console; kembali ke `open` memulihkan semuanya. Runbook di `docs/PLATFORM_MIGRATION.md` POS |

Ditunda: perbaikan M1/M2 pada kode tulis-terus dan `platform:import --apply`, mengikuti keputusan impor company lama. Mode `standalone` (S0–S10) dan perubahan K-Motion (K1–K6) di luar lingkup (keputusan 7).

## 7. Pekerjaan di ERP-POS UI (`sync-kmotionhub`)

| # | Pekerjaan | Rincian |
|---|---|---|
| U0 | Stack platform-dev | **Selesai 2026-12-03** (file belum di-commit): `docker-compose.platform-dev.yml`, `.env.platform-dev`. `nuxt.config.ts` perlu membaca `PLATFORM_*` ke `runtimeConfig.public` (U1) |
| U1 | Login SSO | **Selesai 2026-12-03** (commit UI `8792548`; build lulus, belum diuji E2E). Tombol "Sign in with KMotionHub" di `/login` saat `PLATFORM_SSO_ENABLED=true`: `composables/usePlatformSso.ts` membuat `code_verifier` dan `state` (sessionStorage tab), `code_challenge` S256 (`utils/pkce.ts`, SHA-256 JS murni bila `crypto.subtle` tidak ada di http LAN), lalu ke `${PLATFORM_CONSOLE_URL}/authorize?solution=pos&redirect_uri=…`. `/auth/callback` (publik di middleware) mencocokkan `state`, mengirim kode ke A3, menerapkan aturan Free plan yang sama, lalu menyimpan sesi seperti login biasa; kode yang ditolak (`SSO_INVALID_GRANT`) menampilkan tombol ulangi. Dibuka dari launcher (`launch_url?company_id=`) tanpa sesi POS: middleware meneruskan `company_id` ke `/login`, yang langsung memulai SSO untuk company itu. `PLATFORM_SSO_REDIRECT_URI` kosong = `<origin>/auth/callback`. Launcher saat sudah login (UI `7ad270e`): company sama → parameter `company_id` dibuang; company lain (atau sesi tanpa company) → `/auth/switch` logout lewat `auth.logout` (ditahan bila ada data offline belum terkirim atau offline), lalu SSO ke company itu |
| U2 | Logout dan sesi | **Selesai 2026-12-03** (commit UI `f45f037`; build lulus, belum diuji E2E). Logout POS mengakhiri sesi platform lewat A3 (sesi console tetap, jadi tombol KMotionHub berikutnya langsung masuk lagi). Respons 401 pada request bersesi → `/login?session=ended` dengan pesan "Your session has ended"; 401 dari login password atau tukar kode SSO tidak menghapus sesi, sehingga `/auth/callback` bisa menampilkan errornya. Menu user punya "Back to KMotionHub" (`PLATFORM_CONSOLE_URL`) untuk akun yang dikelola platform (`user.platform_user_id`; tidak untuk admin Yubi atau impersonasi). Pencabutan dari platform (`user.sessions_revoked`, logout console) membuat token POS ditolak sejak A6 (401 `SESSION_ENDED` → `/login?session=ended`) |
| U3 | Read-only | **Selesai 2026-12-03** (UI `061d942`, API `ac2b66a`; build lulus, belum diuji E2E). Payload login dan `/auth/profile` membawa `user.managed_by_cms` (aturan sama dengan `cms.readonly` A6). UI: `authStore.managedByCms` membuat izin `CREATE/EDIT/DELETE_USER`, `CREATE/EDIT/DELETE_PERMISSION`, `CREATE/DELETE_BRANCH` dianggap tidak dimiliki, sehingga tombol tambah/ubah/hapus user dan role serta tambah cabang tersembunyi (`utils/cmsManaged.ts`, pola sama dengan server Local). Banner "Managed in KMotionHub" (UI berbahasa Inggris) di halaman user, role, cabang dengan tombol ke console `/companies/{platform_company_id}/members|roles|branches`. Form cabang mengunci nama (rincian tetap bisa diubah, sesuai A6). Akun KMotionHub: email di pengaturan akun hanya baca, ganti password diganti tautan ke console `/profile` |
| U4 | Cabang aktif | **Selesai 2026-12-03** (API `4682b14`, UI `2c09824`; build lulus, test DB menunggu migrasi). Temuan: UI POS tidak punya pemilih cabang global; cabang dipilih lewat daftar `active_branches` dan filter yang dibuka `canAccessAllBranches`, ganti cabang lewat `POST /users/change-branch`. Untuk user yang dikelola CMS: sesi console dengan `bid` (disimpan di `platform_sessions.platform_branch_id`, dicari dari `jti` token) mengunci user ke cabang itu (`canAccessAllBranches` = false, daftar dan ganti cabang hanya cabang itu); tanpa kunci, `VIEW_BRANCH` level company = semua cabang, selain itu cabang yang punya grant + cabang saat ini (`User::allowedBranchIds`). `change-branch` kini menolak cabang company lain untuk semua user (celah lama: hanya `exists:branches,id`). Payload login/profil mengirim `can_access_all_branches` dan `branch_locked`; UI memakai nilai server dan menampilkan ikon kunci di samping nama cabang. Test: 4 skenario di `PlatformSessionGuardTest` |
| U5 | Langganan | **Selesai 2026-12-03** (API `253f81d`, UI `10272ca`, `b8f81f8`; build lulus, test DB menunggu migrasi). `GET /backoffice/platform/subscription` membaca subscription (plan, status, periode, perubahan terjadwal), pengajuan plan yang menunggu, dan pemakaian per benefit dari platform (token service, scope baru `entitlements:read`; cache 1 menit dengan versi `entitlement`). Halaman "Subscriptions & Plan" untuk company tertaut menampilkannya hanya baca dengan tombol "Change plan in KMotionHub" ke console `/companies/{cid}/subscriptions/{solutionId}`; menu tampil untuk semua user company tertaut, "Renewal History" disembunyikan. Bayar, upgrade, perpanjang, dan batal plan POS (Midtrans) 409 `MANAGED_BY_CMS`; menutup/cek order lama tetap boleh. Pembayaran Midtrans untuk transaksi penjualan tidak terpengaruh. Menu modul yang benefitnya tidak aktif hilang lewat daftar permission terfilter (A7.4). Kartu "Active branches" (benefit `enforcement = hard`) menautkan ke kartu "Cabang aktif" di halaman console yang sama. Selama mode `open` tanpa plan, halaman menampilkan "belum ada plan" |

## 8. Uji E2E (platform-dev)

1. Login SSO dari console ke POS: owner dan kasir masuk ke company dan cabang yang benar.
2. Permission: kasir dengan role ber-scope cabang hanya melihat data cabangnya. Mencabut role di console menghilangkan akses paling lambat setelah TTL cache, dan segera bila event sampai.
3. User dinonaktifkan atau dikeluarkan di console: request POS berikutnya ditolak (I1–I3).
4. Ganti password atau logout semua di console: token POS yang terbit sebelumnya ditolak.
5. Cabang baru, cabang diganti nama, dan cabang dihapus di console sampai ke cermin POS, termasuk lewat `GET /events` setelah POS dimatikan sebentar.
6. Sync katalog diulang tanpa perubahan (`changed=false`). Menghapus satu permission di POS membuatnya `deprecated` di platform.
7. Platform mati: login SSO gagal dengan pesan jelas. User yang sudah login tetap bekerja sampai cache permission habis.
8. Plan: company Standard tidak dapat membuka modul ERP; dinaikkan ke Pro di console, modul terbuka setelah event `entitlement.changed`. Pada Standard (batas 2), cabang ketiga yang dibuat di console tidak otomatis aktif untuk POS; mengaktifkannya ditolak 409 `BRANCH_LIMIT_REACHED`; HR tetap melihat cabang itu.

## 9. Selesai bila

- A1–A6, A8, dan U1–U4 selesai (A7 dan U5 setelah Q6 diputuskan; A7.5 setelah PB), dan skenario bagian 8 lulus.
- PB selesai dengan test, dokumentasi, dan catatan di [roadmap](../roadmap.md). Perubahan platform lain yang ditemukan saat uji juga memiliki test dan dicatat di roadmap.
- Panduan integrasi (`web/content/docs`) diperbarui bila ada langkah yang ternyata kurang jelas.
