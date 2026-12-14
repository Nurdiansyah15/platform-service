# Event & Webhook

Tabel: `events`, `webhook_endpoints`, `webhook_deliveries` ([skema](../reference/database.md)). Panduan untuk solution: [webhook & event](../../web/content/docs/15.webhook.md).

## Alur

1. Usecase menulis event lewat `EventOutbox.Append` dalam transaksi perubahan data. Pemanggilan di luar transaksi ditolak (`ErrOutboxRequiresTx`).
2. Worker membuat satu delivery untuk setiap endpoint yang berhak (*fan-out*).
3. Worker mengklaim delivery yang jatuh tempo, lalu mengirimnya lewat HTTP di luar transaksi.

Klaim memakai `FOR UPDATE SKIP LOCKED` dan lease, sehingga worker aman dijalankan lebih dari satu replika.

## Katalog event

| Grup | Ditulis saat ini | Terdaftar, belum ditulis |
|---|---|---|
| User | `user.updated`, `user.status_changed`, `user.sessions_revoked` | — |
| Company | `company.created`, `.updated`, `company.imported` (ber-`solution_id`: hanya ke solution pengimpor) | `company.deleted` |
| Member | `company_member.added`, `.updated`, `.removed` | — |
| Branch | `branch.created`, `.updated`, `.deleted` | — |
| Cabang solution | `solution_branch.activated`, `.deactivated` (ber-`solution_id`: hanya ke solution itu) | — |
| Subscription | `subscription.created`, `.updated`, `.renewed`, `.plan_changed`, `.status_changed` | — |
| Add-on | `subscription_addon.added`, `.updated`, `.removed` | — |
| Entitlement | `entitlement.changed` (tanpa nilai benefit) | — |
| Role | `role.created`, `.updated`, `.deleted`, `.permissions_changed` | — |
| Assignment | `role_assignment.created`, `.deleted` | — |
| Usage | `usage.limit_reached` | — |
| Lisensi | — | `license.installed`, `.state_changed`, `.expiring` |

Perubahan katalog permission tidak menghasilkan event.

## Routing

| Event | Dikirim ke solution |
|---|---|
| `solution_id` terisi | Solution itu |
| Hanya `company_id` terisi | Yang **dipakai** company, atau yang langganannya berhenti bersamaan dengan event itu |
| Event user (keduanya NULL) | Yang dipakai company tempat user menjadi member aktif |

Company **memakai** solution bila berlangganan (`trialing`, `active`, `past_due`), atau, khusus solution `open`, ada member company yang memegang role solution itu (`companyUsesSolution`). Pada solution ber-gate, role saja tidak cukup.

- Event user wajib memuat `user_id` di payload.
- Aturan ini berada di `eventRoutedToSolution` dan dipakai bersama oleh fan-out dan `GET /events`.
- Event yang terjadi sebelum company mulai memakai solution ikut terkirim setelahnya, selama event terjadi setelah endpoint dibuat dan masih dalam masa simpan. Company yang berhenti memakai solution (role terakhir dicabut tanpa langganan) tidak lagi menerima event, termasuk event pencabutan itu sendiri bila tidak ada pemakaian lain.

## Pengiriman

Body memiliki bentuk yang sama dengan item `GET /events`: `id`, `type`, `company_id`, `solution_id`, `occurred_at`, `data`.

| Header | Isi |
|---|---|
| `X-Platform-Event-Id` | ID event, dipakai sebagai kunci idempotensi |
| `X-Platform-Event-Type` | Jenis event |
| `X-Platform-Timestamp` | Waktu kirim (Unix, detik) |
| `X-Platform-Signature` | `sha256=` + hex HMAC-SHA256 dari `timestamp.body` |

- Pengiriman bersifat at-least-once dan urutannya tidak dijamin. Penerima harus idempotent.
- Respons 2xx dianggap sukses. Selain itu dicoba ulang setelah 30 detik × 2^(n−1), maksimal 6 jam. Percobaan ke-8 yang gagal menjadi `dead`.
- Endpoint hanya menerima event yang terjadi setelah ia dibuat.
- URL wajib `https` di production. Secret (`whsec_…`) dienkripsi AES-256-GCM dan hanya tampil sekali.

`GET /events` menyediakan polling dan replay untuk token service ber-scope `events:read`. Filternya `since`, `event_type`, dan `company_id`, dengan cursor di `meta.next_cursor` dan `limit` 1–200.

## Pengelolaan

Semua khusus platform admin (console: **Solution → Webhook**), kecuali `GET /event-types` yang terbuka untuk token apa pun.

- **Ubah.** Jenis event yang baru dipilih hanya menerima event sejak perubahan (`event_type_since`).
- **Matikan** menghentikan pengiriman. Delivery yang sudah antre dilanjutkan saat diaktifkan lagi, tetapi event yang terjadi selama dimatikan tidak dikirim; ambil lewat `GET /events`.
- **Ganti secret** berlaku seketika. Pengiriman yang ditolak penerima selama pergantian dicoba ulang dengan secret baru.
- **Kirim uji** mengirim `webhook.test` bertanda tangan langsung dari API, juga saat dimatikan, dan tidak masuk riwayat. `solution_id` terisi, `company_id` null.
- **Kirim ulang** (`POST /webhook-deliveries/{id}/retry`) memberi jatah percobaan baru, juga untuk yang sudah sukses. 409 bila masih antre atau endpoint dimatikan.
- **Hapus** bersifat soft delete: secret dibuang, riwayat disimpan, dan pengiriman tersisa dibatalkan.

## Retensi

Worker menghapus event yang lebih tua dari `EVENT_RETENTION` (default 90 hari, sejak `occurred_at`) **bersama** seluruh delivery-nya. Delivery tidak pernah dihapus sendiri, karena fan-out akan membuatnya lagi dan event terkirim ulang. Yang dipertahankan berapa pun umurnya:

- event dengan delivery `pending` atau `failed`, termasuk yang antre pada endpoint yang dimatikan;
- event yang masih harus di-fan-out ke endpoint aktif (`eventAwaitingFanOut`, aturan yang sama dengan fan-out).

Kirim ulang yang bersamaan menang atas penghapusan. Setelah dihapus, event tidak dapat lagi diambil lewat `GET /events` maupun dikirim ulang. Company yang berlangganan setelah masa simpan tidak menerima event lama.

## Payload

| Event | Field penting di `data` |
|---|---|
| `user.*` | `user_id`, `email`, `phone`, `username` (masing-masing boleh null), `name`, `status`, `is_platform_admin`, `updated_at` |
| `user.sessions_revoked` | `user_id`, `session_ids`, `reason`, `revoked_at` |
| `company.*` | `id`, `slug`, `name`, `status`, `timezone`, `updated_at` |
| `company.imported` | `import_id`, `solution_id`, `company_id`, `source_system`, `source_instance`, `company_ref`, `mode`, `run`, `counts`, `occurred_at` |
| `company_member.*` | `company_id`, `user_id`, `status`, `joined_at`. `added` juga dikirim untuk undangan: baca `status`, jangan menganggap `added` = aktif |
| `branch.*` | `id`, `company_id`, `code`, `name`, `status`, `timezone`, `updated_at` |
| `subscription.*` | `id`, `company_id`, `solution_id`, `plan_id`, `status`, `previous_plan_id`, `previous_status`, `updated_at` |
| `subscription_addon.*` | `id`, `subscription_id`, `company_id`, `solution_id`, `addon_id`, `quantity`, `status`, `updated_at` |
| `entitlement.changed` | `company_id`, `solution_id`, `subscription_id` (kosong untuk override), `reason`, `access_mode`, `revision`, `occurred_at` |
| `role.*` | `id`, `solution_id`, `company_id`, `code`, `name`, `is_system`, `updated_at`; `permissions` (`[{code, scope_type}]`) pada `role.permissions_changed` |
| `role_assignment.*` | `id`, `company_id`, `user_id`, `role_id`, `role_code`, `solution_id`, `scope_values`, `scope_labels`, `created_at` |

- Event yang ditulis oleh [impor solution](solution-import.md) membawa tambahan `origin: "import"` dan `import_id` di payload. Field lain tidak berubah; key yang sudah ada tidak ditimpa. Event impor tetap ikut dikirim seperti event biasa, jadi penerima dapat mengabaikan event ber-`origin` yang ia hasilkan sendiri. Jalan ulang hanya menulis event untuk perubahan nyata; replay dan run tanpa perubahan tidak menulis event apa pun, termasuk `company.imported`. Event akibat revert impor (`company.updated` status `closed`, `company_member.removed`, `branch.deleted`, `role.deleted`, `subscription.status_changed`, `user.status_changed`, dst.) juga membawa `origin: "import"` dan `import_id` impor yang dibatalkan.
- Penerima memakai `updated_at`, bila ada, untuk mengabaikan event yang lebih lama.
- `entitlement.changed` dipicu perubahan snapshot, status atau jadwal langganan, override, dan habisnya masa tenggang.
- Spec awal memuat `company.status_changed`; event itu tidak ada di katalog, dan perubahan status company memakai `company.updated`.
- Cursor `GET /events` mengikuti urutan `(occurred_at, id)`.
- Lease klaim delivery default 1 menit. Saat shutdown, worker menyelesaikan siklus yang sedang berjalan.
