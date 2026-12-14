# Jejak audit

Tabel: `audit_logs` ([skema](../reference/database.md#audit_logs)). Endpoint: [API](../reference/api.md#audit).

## Isi catatan

- Pelaku: `user`, `admin` (platform admin), `service` (client), `system` (worker, seeder), atau `anonymous` (belum login).
- Pelaku, IP, user agent, dan ID request dibawa lewat `context` (`app/audit`), diisi middleware. Usecase tidak meneruskannya.
- **Password, token, secret, dan nilai identifier tidak pernah dicatat**, termasuk identifier yang diketik saat login gagal: user sering salah mengetik password di kolom itu. Perubahan identifier hanya mencatat nama field-nya, dan webhook hanya host-nya.

## Cara mencatat

| Jenis | Cara |
|---|---|
| Perubahan yang menulis event | Otomatis oleh `usecase/audit.Outbox`, di transaksi yang sama. Nama aksi = nama event |
| Perubahan tanpa event (login, password, client, solution, webhook, `complete`/`revert` impor solution) | `AuditLog.Record`, di transaksi yang sama. Gagal mencatat = perubahan dibatalkan |
| Kegagalan dan penolakan | `AuditLog.RecordDetached`, di luar transaksi. Gagal mencatat hanya masuk log aplikasi |

Event baru wajib dipetakan di `entryOf` atau didaftarkan di `skipped`; `TestOutbox_EveryEventMapped` gagal bila terlewat. Kode aksi tanpa event ada di `domain/audit/constant`.

`access.denied` dicatat untuk operasi tulis yang ditolak 403 (bukan GET, bukan `LICENSE_MANAGED`), maksimal 60 per pelaku per jam. Company-nya diambil dari token, bukan path, agar orang luar tidak dapat menulis ke log company lain.

## Siapa melihat apa

| Pembaca | Melihat |
|---|---|
| Member dengan `audit.read` | Catatan milik company-nya. Identitas, IP, dan perangkat platform admin disamarkan, juga terhadap filter |
| Platform admin | Semua, termasuk login gagal dan aksi tingkat akun (tanpa company) |
| Token service | Tidak ada |

Login gagal dan ganti password lewat profil tidak masuk log company, karena satu akun dapat menjadi member banyak company.

## Hanya tambah

Trigger menolak `UPDATE`, `TRUNCATE`, dan `DELETE`. Job retensi (worker, `AUDIT_RETENTION`, default 1 tahun) menghapus dengan `SET LOCAL platform.audit_retention`, dan itu pun tidak berlaku untuk catatan di bawah 30 hari. Pemilik tabel tetap dapat mematikan trigger; untuk jaminan lebih kuat, pakai role DB aplikasi yang bukan pemilik tabel.

Tanpa FK, agar catatan bertahan melewati data yang dirujuknya. Nama pelaku dan target diambil saat dibaca.
