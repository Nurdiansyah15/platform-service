# Operasional

## Menjalankan secara lokal

Prasyarat: Docker dengan Compose, dan `make`.

```bash
cp .env.example .env      # sesuaikan bila perlu
make dev-up               # postgres, migrasi, API, worker, console
make dev-seed             # platform admin dan solution console
```

| Layanan | Alamat |
|---|---|
| API | `http://localhost:8080` (`APP_PORT`) |
| Health check | `http://localhost:8080/healthz` |
| Console | `http://localhost:3331` (`WEB_PORT` dari `.env.example`; tanpa `.env`: 3000) |
| PostgreSQL | `localhost:5442` (`DB_PORT`) |

Login console memakai `PLATFORM_ADMIN_EMAIL` dan `PLATFORM_ADMIN_PASSWORD`. Daftar lengkap perintah: `make help`.

## Perintah harian

| Kebutuhan | Perintah |
|---|---|
| Muat ulang kode | `make dev-restart` |
| Log | `make dev-logs SVC=app` |
| Migrasi | `make dev-migrate CMD=up` (`down`, `"down 2"`, `status`, `fresh`) |
| Buat migrasi | `make dev-migrate-create NAME=create_x` |
| Seeder | `make dev-seed ONLY=console-solution` |
| Test | `make dev-test`, `make dev-test-handler RUN=TestCompany` |
| Lint | `make dev-lint` |
| OpenAPI | `make dev-swagger` |

> `CMD=fresh` menghapus **seluruh data**. Hanya untuk development.

## Konfigurasi

| Variabel | Default | Keterangan |
|---|---|---|
| `APP_ENV` | `development` | `production` mengaktifkan validasi ketat |
| `APP_PORT` | `8080` | |
| `LOG_FORMAT` | kosong | `json` atau `text`; kosong: JSON di production |
| `LOCALES_DIR` | `locales` | |
| `APP_SHUTDOWN_TIMEOUT` | `15s` | |
| `DEPLOYMENT_MODE` | `cloud` | `on_prem` [belum siap](domain/licensing.md) |
| `ISSUER_URL` | `http://localhost:8080` | Claim `iss`; wajib URL publik di production |
| `CORS_ALLOW_ORIGINS` | `*` | Diset kosong: hanya origin solution aktif |
| `ALLOW_PRIVATE_HTTP_APP_URLS` | `false` | Izinkan HTTP ke IP privat; hanya development |
| `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASS`, `DB_NAME`, `DB_SSLMODE` | lihat `.env.example` | Koneksi PostgreSQL |
| `DB_MAX_OPEN_CONNS`, `DB_MAX_IDLE_CONNS`, `DB_CONN_MAX_LIFETIME` | `25`, `5`, `5m` | Pool |
| `ACCESS_TOKEN_TTL` | `15m` | |
| `REFRESH_TOKEN_TTL` | `720h` | |
| `TRUSTED_PROXIES` | kosong | IP/CIDR reverse proxy, dipisah koma. **Wajib** bila API di belakang proxy |
| `LOCKOUT_MAX_ATTEMPTS`, `LOCKOUT_DURATION` | `5`, `15m` | [Lockout](domain/authentication.md#perlindungan-login) |
| `PASSWORD_MIN_LENGTH`, `PASSWORD_HISTORY_COUNT` | `12`, `5` | Untuk password baru |
| `CONSOLE_URL` | `http://localhost:3000` | Alamat console; tujuan link di email. Wajib https di production |
| `DEFAULT_PHONE_CALLING_CODE` | `62` | Kode negara untuk nomor tanpa kode negara. **Jangan diubah** setelah ada data |
| `SUBSCRIPTION_GRACE`, `SUBSCRIPTION_READ_ONLY` | `168h`, `720h` | Harus sama di API dan worker. Langganan `past_due`, sejak akhir periode: akses penuh, lalu baca saja, lalu tanpa akses |
| `AUDIT_RETENTION` | `8760h` | Masa simpan jejak audit; minimal `720h`, `0` = selamanya. Dijalankan worker |
| `EVENT_RETENTION` | `2160h` | Masa simpan event dan [riwayat webhook](domain/events-webhooks.md#retensi); minimal `720h`, `0` = selamanya. Dijalankan worker |
| `USAGE_RECORD_RETENTION` | `9600h` | Masa simpan catatan laporan pemakaian beserta [idempotency_key](domain/entitlement-usage.md#idempotensi)-nya; minimal `720h`, `0` = selamanya. Dijalankan worker |
| `INVITATION_TTL` | `168h` | Umur undangan member dan tautan aktivasi |
| `RESET_TOKEN_TTL`, `RESET_LINK_TTL` | `30m`, `24h` | Umur token lewat email dan link dari admin |
| `MAIL_ENABLED` | `true` | `false` untuk instalasi tanpa SMTP |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_TLS`, `SMTP_TIMEOUT` | —, `587`, —, —, `starttls`, `20s` | `SMTP_TLS`: `starttls`, `tls`, atau `none`. Tanpa host di development, email ditulis ke log worker |
| `MAIL_FROM` | — | Wajib di production |
| `MAIL_SECRET_KEY` | — | AES-256 base64 (32 byte) untuk antrean email; wajib di production. Harus sama di API dan worker |
| `RATE_LIMIT_RECOVERY_PER_IP`, `RATE_LIMIT_RECOVERY_PER_IDENTIFIER` | `60`, `5` | Per jendela; per jam |
| `REGISTRATION_ENABLED` | `false` | Pendaftaran mandiri; membutuhkan `MAIL_ENABLED=true`, selalu mati di on-prem. Harus sama di API dan worker |
| `RATE_LIMIT_INTROSPECT_PER_IP` | `6000` | Per jendela; `0` = tidak dibatasi |
| `RATE_LIMIT_WINDOW` | `1m` | |
| `RATE_LIMIT_LOGIN_PER_IDENTIFIER`, `RATE_LIMIT_LOGIN_PER_IP`, `RATE_LIMIT_TOKEN_PER_IP` | `10`, `60`, `600` | Per jendela; `0` = tidak dibatasi |
| `KEYSTORE_DIR` | `data/keys` | Private key JWT |
| `WEBHOOK_SECRET_KEY` | kosong | AES-256 base64 (32 byte); **wajib** di production |
| `WEBHOOK_POLL_INTERVAL`, `WEBHOOK_TIMEOUT`, `WEBHOOK_BATCH_SIZE` | `2s`, `10s`, `50` | Worker |
| `CONSOLE_SOLUTION_CODE` | `platform-console` | Solution identity provider |
| `CONSOLE_SOLUTION_NAME` | — | Dipakai seeder |
| `PLATFORM_ADMIN_EMAIL`, `_NAME`, `_PASSWORD` | lihat `.env.example` | Dipakai seeder |
| `NUXT_PUBLIC_API_BASE` | `http://localhost:8080` | URL API untuk console |
| `NUXT_PUBLIC_DEFAULT_SOLUTION` | `platform-console` | Samakan dengan `CONSOLE_SOLUTION_CODE` |
| `NUXT_PUBLIC_ALLOW_PRIVATE_HTTP_APP_URLS` | `false` | Samakan dengan variabel API |

## Migrasi

- Setiap file yang diterapkan dicatat di tabel `migrations` beserta checksum. `up` menjalankan semua file yang belum tercatat, termasuk yang timestamp-nya lebih tua.
- Satu file adalah satu transaksi. Jangan memakai statement seperti `CREATE INDEX CONCURRENTLY`.
- `down [N]` membalik N migrasi terakhir menurut urutan penerapan.
- Jangan menyunting migrasi yang sudah diterapkan; statusnya menjadi `changed` dan tidak dijalankan ulang.

## Deployment

`Dockerfile` menyediakan target `app`, `worker`, `migrate`, dan `seeder`. Console memiliki image tersendiri (`web/Dockerfile`): hasil `nuxt build` dijalankan sebagai server Nitro di Bun, sehingga variabel `NUXT_PUBLIC_*` dibaca saat runtime tanpa build ulang.

### Arsitektur produksi

Seluruh stack berjalan di satu server melalui `docker-compose.prod.yml` dengan konfigurasi dari `.env.prod` (salinan `.env.prod.example`). Image dibangun di server tersebut; tidak ada registry.

| Service | Port | Keterangan |
|---|---|---|
| `postgres` | `127.0.0.1:DB_EXPOSE_PORT` | Data di `PROD_DATA_DIR/postgres` |
| `app` | `APP_EXPOSE_PORT` | API; keystore JWT di `PROD_DATA_DIR/keys` |
| `worker` | — | Webhook, email, siklus langganan, retensi; keystore yang sama |
| `web` | `WEB_EXPOSE_PORT` | Console; hanya menerima variabel `NUXT_PUBLIC_*` |
| `migrate`, `seeder` | — | Profile `tooling`, dijalankan sekali pakai |

Tidak ada reverse proxy di dalam compose; API dan console dipublikasikan langsung. HTTPS tetap wajib disediakan di depan server (misalnya Cloudflare Tunnel), karena `CONSOLE_URL` harus https di production.

### Instalasi awal

```bash
cp .env.prod.example .env.prod && chmod 600 .env.prod   # isi seluruh nilai
make prod-up                          # membuat direktori data, build, dan menjalankan stack
make prod-migrate
make prod-seed                        # console-solution
make prod-seed NAME=platform-admin    # sekali; ganti password setelah login pertama
```

Direktori `PROD_DATA_DIR/keys` dimiliki UID `10001` (user image app) dengan mode `700`; `make prod-init-dirs` mengaturnya tanpa sudo.

### Rilis (Jenkins)

`Jenkinsfile` harus dijalankan oleh agent di server produksi (pipeline memakai `agent any`, sehingga node Jenkins yang menjalankannya harus server tersebut):

1. Memperbarui kode (`git reset --hard origin/main`).
2. Membangun image (`make prod-build`). Kegagalan di tahap ini tidak menyentuh database maupun container yang berjalan.
3. Mencadangkan database (`make prod-backup`).
4. Menjalankan `make prod-migrate` dan seeder `console-solution` (idempotent), agar permission platform dan `company_admin` mutakhir.
5. Membuat ulang `app`, `worker`, dan `web` (`make prod-deploy`), lalu memeriksa `/healthz`.

Migrasi tidak dibatalkan otomatis saat rilis gagal; pemulihan data dilakukan dengan `make prod-restore` memakai arsip yang dibuat pada langkah 3. `make prod-migrate` menolak `CMD=fresh` dan meminta konfirmasi untuk `down`.

Credential Jenkins: `github-pat` (username with password: username GitHub dan Personal Access Token dengan akses baca ke repo), `PLATFORM_PROJECT_DIR`, `FTP_HOST`, `FTP_PORT`, `FTP_USER`, `FTP_PASS`, `PLATFORM_FTP_REMOTE_DIR`, dan `PLATFORM_INFRA_BACKUP_PASSPHRASE`.

### Pencadangan

| Job | Jadwal | Isi | Tujuan FTP |
|---|---|---|---|
| `backup.Jenkinsfile` | Harian ± 02.00 WIB | `pg_dump` + manifest (`scripts/data-backup.sh`) | `<remote>/data` |
| `infra-backup.Jenkinsfile` | Mingguan, Minggu ± 03.00 WIB | Arsip terenkripsi GPG: `.env.prod` (seluruh secret), keystore JWT, konfigurasi tunnel, Jenkins; serta arsip image non-build (`docker save`) | `<remote>/infra` |

Database menyimpan data yang hanya dapat dibaca dengan keystore JWT, `WEBHOOK_SECRET_KEY`, dan `MAIL_SECRET_KEY`. Pemulihan database karena itu harus disertai arsip infra yang sesuai. Jalankan job infra secara manual setelah mengubah `.env.prod` atau merotasi signing key. Passphrase arsip infra wajib disimpan juga di luar Jenkins (password manager tim), karena data Jenkins sendiri berada di dalam arsip tersebut.

Pemulihan:

1. Dekripsi arsip infra (`gpg -d ... | tar xzf -`), lalu salin `.env.prod` ke direktori repo dan `keys/` ke `PROD_DATA_DIR/keys` (`chown 10001:10001`, `chmod 700`).
2. Bila registry tidak tersedia, muat image: `gunzip -c platform-infra-images-*.tar.gz | docker load`.
3. `make prod-up`, lalu `make prod-restore FILE=backups/platform-prod-data-<UTC>.tar.gz`. Script memverifikasi checksum, meminta konfirmasi, mencadangkan kondisi saat ini (`pre-restore`), menghentikan `app`/`worker` selama restore, lalu menjalankannya kembali.
4. Jalankan `make prod-migrate` bila arsip lebih lama dari kode.

Arsip data bersifat logis sehingga dapat dipulihkan ke lingkungan lain, misalnya `make dev-restore FILE=...`.

Sebelum production:

- [ ] `APP_ENV=production`
- [ ] `ISSUER_URL` berupa URL HTTPS publik
- [ ] `CONSOLE_URL`, `SMTP_*`, `MAIL_FROM`, dan `MAIL_SECRET_KEY` diisi, atau `MAIL_ENABLED=false`. Diperiksa saat start oleh API, worker, migrate, dan seeder
- [ ] SPF dan DKIM domain `MAIL_FROM` benar, agar email tidak masuk spam
- [ ] `TRUSTED_PROXIES` diisi bila API di belakang reverse proxy atau load balancer, dan hanya memuat alamat proxy itu
- [ ] `WEBHOOK_SECRET_KEY` diisi dan disimpan aman; menggantinya membuat secret webhook lama tidak dapat didekripsi
- [ ] `KEYSTORE_DIR` di volume persisten yang tercadangkan dan dipakai bersama semua replika API
- [ ] `CORS_ALLOW_ORIGINS` tidak memakai `*`
- [ ] `ALLOW_PRIVATE_HTTP_APP_URLS=false`
- [ ] Password platform admin bawaan diganti
- [ ] Solution console memiliki URL aplikasi bila origin console tidak ada di `CORS_ALLOW_ORIGINS`

## CI

`.github/workflows/ci.yml` menjalankan lint, build, vet, dan seluruh test pada push ke `main` dan setiap pull request. Test memakai testcontainers, sehingga membutuhkan Docker.
