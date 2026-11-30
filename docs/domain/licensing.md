# Licensing On-Prem

> **Status: rancangan.** Tabel, verifikasi license, dan endpoint license belum diimplementasikan. Mode `on_prem` belum boleh dipakai untuk instalasi pelanggan. Pekerjaannya ada di [roadmap](../roadmap.md).

## Yang sudah berjalan

- `DEPLOYMENT_MODE` (`cloud` atau `on_prem`) dibaca dan divalidasi dari konfigurasi.
- Guard `LicenseManaged()` mengembalikan 403 `LICENSE_MANAGED` di `on_prem` untuk operasi tulis solution, plan, add-on, benefit, dan subscription. Endpoint yang terkena ditandai di [API](../reference/api.md).
- Guard `OnPremOnly()` dan `CloudOnly()` tersedia (404), tetapi belum dipakai endpoint mana pun.
- Pembatasan `POST /companies` terhadap license **belum** ada.

Bagian berikut adalah rancangan yang dituju.

## Prinsip

| Aspek | `cloud` | `on_prem` |
|---|---|---|
| Sumber entitlement | `subscription_benefit_snapshots` | **License file bertanda tangan** (diverifikasi saat load & berkala) |
| Kelola plan, add-on, benefit, subscription | Lewat API | **Dinonaktifkan** — hanya berubah lewat license baru |
| Public key verifikasi license | — | **Ditanam di binary**, bukan di DB / config yang bisa diedit |
| Limit usage | `company_usage` | Gauge dihitung dari data nyata (mis. `COUNT` user aktif); counter dari `usage_records` lokal |
| Laporan usage ke vendor | — | Lewat check-in online atau file offline |

Tabel `plans`, `plan_benefits`, `subscriptions`, dan snapshot di mode `on_prem` hanya cerminan informasi. Mengubahnya langsung di DB **tidak** memengaruhi entitlement.

`deployment_mode` dibaca dari konfigurasi build/runtime dan dicatat di `installations`. Mode `on_prem` tidak bisa diubah ke `cloud` lewat API.

## Rancangan tabel

### `installations`

Satu baris per instalasi.

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | UUID | PK — installation ID, dikirim ke vendor untuk menerbitkan license |
| `deployment_mode` | VARCHAR(30) | NOT NULL, CHECK enum |
| `fingerprint` | TEXT | NOT NULL — hash identitas server (mis. machine ID, hostname, MAC) |
| `license_state` | VARCHAR(30) | NOT NULL, default `'invalid'`, CHECK enum |
| `last_seen_at` | TIMESTAMPTZ | NOT NULL — waktu tertinggi yang pernah tercatat, untuk deteksi mundur jam |
| `last_seen_hmac` | TEXT | NOT NULL — HMAC atas `last_seen_at` agar tidak bisa diedit diam-diam |
| `created_at` | TIMESTAMPTZ | NOT NULL, default `NOW()` |
| `updated_at` | TIMESTAMPTZ | NOT NULL, default `NOW()` |

### `licenses`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | UUID | PK |
| `license_id` | VARCHAR(100) | NOT NULL, UNIQUE — ID dari vendor |
| `installation_id` | UUID | NOT NULL, FK → `installations(id)` |
| `customer_name` | VARCHAR(255) | NOT NULL |
| `payload` | JSONB | NOT NULL — isi license (lihat struktur di bawah) |
| `signature` | TEXT | NOT NULL — tanda tangan vendor atas `payload` |
| `key_id` | VARCHAR(100) | NOT NULL — kid public key vendor yang dipakai |
| `issued_at` | TIMESTAMPTZ | NOT NULL |
| `valid_from` | TIMESTAMPTZ | NOT NULL |
| `valid_until` | TIMESTAMPTZ | NOT NULL |
| `grace_until` | TIMESTAMPTZ | NOT NULL |
| `status` | VARCHAR(30) | NOT NULL, CHECK enum |
| `installed_by` | UUID | NULL, FK → `users(id)` |
| `installed_at` | TIMESTAMPTZ | NOT NULL, default `NOW()` |

- **UNIQUE (partial):** `(installation_id) WHERE status = 'active'`
- Kolom selain `payload` dan `signature` hanya salinan untuk query; nilai yang dipakai selalu dari `payload` yang lolos verifikasi.

**Struktur `payload`:**

```json
{
  "license_id": "LIC-2026-0001",
  "installation_id": "uuid",
  "fingerprint": "sha256:...",
  "customer": { "name": "PT Contoh", "code": "contoh" },
  "issued_at": "2026-10-01T00:00:00Z",
  "valid_from": "2026-10-01T00:00:00Z",
  "valid_until": "2026-10-31T23:59:59Z",
  "grace_days": 14,
  "limits": { "max_companies": 1 },
  "companies": [
    {
      "slug": "contoh",
      "solutions": [
        {
          "code": "easy-hr",
          "plan": "pro",
          "addons": [{ "code": "payroll", "quantity": 1 }],
          "benefits": {
            "max_employees": 200,
            "payroll_module": true
          }
        }
      ]
    }
  ]
}
```

### `license_checkins`

| Kolom | Tipe | Constraint |
|---|---|---|
| `id` | UUID | PK |
| `license_id` | UUID | NOT NULL, FK → `licenses(id)` |
| `channel` | VARCHAR(30) | NOT NULL, CHECK enum |
| `usage_payload` | JSONB | NOT NULL — ringkasan usage yang dilaporkan |
| `status` | VARCHAR(30) | NOT NULL, CHECK enum |
| `response_code` | INTEGER | — |
| `error` | TEXT | — |
| `server_time` | TIMESTAMPTZ | — waktu dari vendor (pembanding jam lokal) |
| `created_at` | TIMESTAMPTZ | NOT NULL, default `NOW()` |

## Siklus License

1. **Instalasi:** platform membuat `installations` dan menampilkan installation ID + fingerprint.
2. **Aktivasi:** online — platform mengirim ke license server vendor dan menerima license. Offline — admin mengirim installation ID ke vendor, lalu upload file license.
3. **Check-in berkala** (mis. harian): kirim usage, terima license perpanjangan (masa berlaku pendek, mis. 30 hari) + `server_time`.
4. **Offline / air-gapped:** ekspor laporan usage sebagai file, kirim ke vendor, upload license perpanjangan.

## State & Penegakan

| `license_state` | Kondisi | Perilaku |
|---|---|---|
| `valid` | Signature valid, fingerprint cocok, `now ≤ valid_until` | Normal |
| `grace` | `valid_until < now ≤ grace_until` | Normal + peringatan di UI dan response |
| `read_only` | `now > grace_until`, atau limit `max_companies` terlampaui | Baca & ekspor boleh; semua operasi tulis ke data bisnis ditolak |
| `invalid` | Signature tidak valid, fingerprint tidak cocok, license untuk instalasi lain, atau terdeteksi jam mundur | Sama dengan `read_only` + peringatan keras; login admin tetap bisa untuk upload license |

**Pemeriksaan:**
- Verifikasi signature saat startup, saat upload license, dan berkala (mis. tiap jam). Hasil disimpan di memori, bukan hanya di DB.
- **Deteksi jam mundur:** jika `now < installations.last_seen_at` melebihi toleransi (mis. 1 jam), atau HMAC `last_seen_at` tidak cocok → `invalid`.
- **Limit benefit:** benefit `gauge` dihitung dari data nyata saat dicek; benefit `counter` dari `usage_records` lokal.
- **Limit terlampaui** (mis. jumlah karyawan > `max_employees`): penambahan diblokir, data lama tetap bisa diakses dan diubah.
- **Cek berlapis:** solution SDK ikut memverifikasi license (via `GET /license/raw` + public key yang ditanam di SDK), tidak hanya mengandalkan respons platform.

## Endpoint terdampak

**Endpoint yang dinonaktifkan di `on_prem`** (respons `403`, kode `LICENSE_MANAGED`):

| Grup | Endpoint |
|---|---|
| Solution Catalog | `POST /solutions`, `PATCH /solutions/{solutionId}` |
| Plans | `POST /solutions/{solutionId}/plans`, `PATCH`/`DELETE /plans/{planId}`, semua `PUT`/`DELETE /plans/{planId}/benefits...` |
| Add-ons | `POST /solutions/{solutionId}/addons`, `PATCH`/`DELETE /addons/{addonId}`, semua `PUT`/`DELETE /addons/{addonId}/benefits...` |
| Benefits | `POST /solutions/{solutionId}/benefits`, `PATCH /benefits/{benefitId}` |
| Subscription | `POST /companies/{companyId}/subscriptions`, `PATCH /subscriptions/{subscriptionId}`, `change-plan`, `cancel`, `reactivate` |
| Subscription Add-ons | `POST`, `PATCH`, `DELETE /subscriptions/{subscriptionId}/addons...` |
| Company | `POST /companies` — hanya diizinkan untuk company yang tercantum di license dan dalam batas `max_companies` |

Daftar di atas adalah target rancangan. Yang endpoint-nya sudah ada ditandai LM di [API](../reference/api.md). Operasi tulis katalog dan subscription dibungkus `LicenseManaged()`. `POST /companies` hanya diizinkan untuk company yang tercantum di license dan dalam batas `max_companies`. Endpoint license menghasilkan 404 di mode `cloud`.

## Rancangan endpoint license

| Method | Path | Catatan |
|---|---|---|
| GET | `/installation` | Installation ID, fingerprint, deployment mode |
| GET | `/license` | License aktif, `license_state`, sisa hari, limit vs pemakaian |
| POST | `/license` | Upload file license (admin); diverifikasi sebelum disimpan |
| GET | `/license/raw` | Payload + signature license aktif, untuk verifikasi oleh solution SDK |
| GET | `/license/history` | Riwayat license |
| POST | `/license/activate` | Aktivasi online ke license server vendor |
| POST | `/license/checkin` | Picu check-in online manual |
| GET | `/license/usage-report` | Ekspor laporan usage (mode offline) |
| GET | `/license/checkins` | Riwayat check-in |

Token service membaca license dengan scope `license:read`. Entitlement di `on_prem` berasal dari license, dan responsnya memuat `license_state`.

## Nilai enum

| Kolom | Nilai |
|---|---|
| `installations.deployment_mode` | `cloud`, `on_prem` |
| `installations.license_state` | `valid`, `grace`, `read_only`, `invalid` |
| `licenses.status` | `active`, `superseded`, `expired`, `invalid` |
| `license_checkins.channel` | `online`, `offline_file` |
| `license_checkins.status` | `success`, `failed` |

## Arahan implementasi dan test

- `LicenseVerifier` memakai public key vendor yang di-embed dengan `//go:embed`. State di-cache di memori dan diverifikasi ulang berkala.
- `ReadOnlyGuard` menolak operasi tulis saat `read_only` atau `invalid`.
- Check-in berkala dijalankan di `cmd/worker`.
- `license_handler_test.go` memakai server `testOnPremSrv` (`MustStartTestServer(WithDeploymentMode("on_prem"))`) dengan database terpisah di container yang sama, dan license fixture (`testhelper/fixtures.go`) yang ditandatangani test key. Skenario: `cloud` 404; signature invalid 422; fingerprint berbeda menjadi `invalid`; `POST /solutions/{id}/plans` 403 `LICENSE_MANAGED`; `grace` normal dengan peringatan; `read_only` menolak tulis.

## Distribusi

Mode `on_prem` dikirim sebagai binary / container image (bukan source code); untuk bahasa interpreted gunakan obfuscation. Penegakan teknis dilengkapi kontrak lisensi (hak audit, kewajiban laporan usage, sanksi).
