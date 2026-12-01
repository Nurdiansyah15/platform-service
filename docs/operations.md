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

`Dockerfile` menyediakan target `app`, `worker`, `migrate`, dan `seeder`. Image untuk console belum ada di sana; console dibangun sebagai SPA dengan `make dev-web-build`.

Urutan rilis:

1. Cadangkan database.
2. Jalankan `migrate up`.
3. Jalankan seeder `console-solution` (idempotent), agar permission platform dan `company_admin` mutakhir.
4. Rilis `app` dan `worker`, lalu periksa `/healthz`.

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
