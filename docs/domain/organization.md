# Identitas & Organisasi

Tabel: `users`, `companies`, `company_members`, `branches` ([skema](../reference/database.md)). Endpoint: [API](../reference/api.md#user).

## User

- **Identifier login:** email, nomor telepon, dan username. Masing-masing unik di **seluruh platform** (bukan per company) dan minimal satu terisi; keduanya dijaga constraint database. Email dan username disimpan lowercase, telepon disimpan E.164 (`0812…`, `62812…`, dan `+62812…` adalah nomor yang sama; kode negara default `DEFAULT_PHONE_CALLING_CODE`). Username diawali huruf, sehingga tidak bisa menyerupai telepon atau email.
- Telepon dan username tidak diverifikasi dan tidak menjadi jalur pemulihan akun. Password mengikuti [kebijakan](authentication.md#pemulihan-akun) dan disimpan sebagai hash bcrypt (akun hasil impor boleh tetap ber-hash Argon2id sampai password diganti; lihat [impor](solution-import.md#akun-dan-password)).
- Status: `active`, `inactive`, `suspended`. Hanya user `active` yang dapat memakai sesi.
- User dibuat platform admin (`POST /users`) atau oleh pengelola company (`POST /companies/{companyId}/users`), yang sekaligus menjadikannya member.
- User mengubah telepon dan username sendiri lewat `PATCH /users/me`. Email baru membutuhkan password lama dan baru aktif setelah dikonfirmasi lewat tautan ke alamat itu.
- Pengelola company mengubah identifier member lewat `PATCH /companies/{id}/users/{id}/identifiers`, dengan pembatasan target sama seperti [link reset](authentication.md#pemulihan-akun), karena mengganti email setara dengan mengambil alih akun.
- Email berubah → status verifikasi dihapus, semua token dibatalkan, dan alamat lama diberi tahu.
- Mengganti password sendiri wajib menyertakan `current_password`.

## Company

- Entitas tertinggi. Status: `active`, `suspended`, `closed`; tidak memakai soft delete.
- Semua user yang login boleh membuat company. Pembuat yang bukan platform admin otomatis menjadi member aktif dengan role `company_admin`, dalam transaksi yang sama.
- Perubahan status company hanya boleh dilakukan platform admin.
- Company yang tidak `active` tidak memberi hak apa pun: token user ditolak, grant kosong, dan semua sesinya dilepas dari company. Assignment tidak dihapus, sehingga hak kembali saat diaktifkan.
- `timezone` opsional (nama IANA) di company dan branch. Branch tanpa timezone mengikuti company; company tanpa timezone mengikuti default solution. Mengirim `""` mengosongkan nilai.

## Member

- Status: `invited`, `active`, `suspended`, `inactive`. Hanya `active` yang memberi akses.
- Member ditambahkan lewat `user_id`, `email`, `phone`, atau `username` milik user yang sudah ada. Member yang belum `inactive` menghasilkan 409.
- Mengeluarkan member berarti mengubah status menjadi `inactive` dan menghapus seluruh role assignment-nya di company itu. Sesinya dilepas dari company tersebut.
- **Suspend** menghentikan akses dan melepas sesi, tetapi role dipertahankan dan berlaku lagi saat diaktifkan.

### Undangan

- Akun yang sudah ada selalu masuk sebagai `invited`, termasuk saat ditambah token service dan saat bergabung kembali. Hanya platform admin yang boleh langsung `active`.
- Pemilik akun menerima atau menolak lewat `/auth/invitations` (tanpa `cid`), dalam `INVITATION_TTL` (7 hari). Menerima mewajibkan email terverifikasi bila akun punya email dan email aktif: tanpa itu, orang yang membuat akun memakai email orang lain dapat bergabung atas namanya.
- Role boleh disiapkan untuk member `invited`, dan baru berlaku setelah `active`. Menolak atau membatalkan undangan menghapusnya.
- **Undangan tidak memberi kuasa atas akun.** Reset password, aktivasi, dan ubah identifier memerlukan `CompanyMember.ControlsAccount`: member `active`/`suspended`, atau akun yang dibuat company itu sendiri (`created_account`, dilepas saat dikeluarkan).
- Email undangan tidak memuat token dan dibatasi per penerima. Batas terlampaui tidak menggagalkan undangan.

### Perubahan status oleh company

| Dari | Boleh menjadi |
|---|---|
| `active` | `suspended`, `inactive` |
| `suspended` | `active`, `inactive` |
| `invited` | `inactive` (dibatalkan) |
| `inactive` | Hanya lewat undangan baru |

Platform admin dikecualikan dari tabel ini. Selain platform admin, tidak ada yang dapat men-suspend atau mengeluarkan dirinya sendiri (403) atau `company_admin` aktif terakhir (409, `CompanyAdminGranter.EnsureNotLast`). Larangan kedua juga berlaku saat mencabut role. Baris company dikunci, sehingga dua admin yang saling mengeluarkan tetap menyisakan satu.

### Akun baru

`POST /companies/{id}/users` tanpa `password` menghasilkan tautan aktivasi: `link` diserahkan admin dan tampil sekali, `email` dikirim ke pemilik. Berlaku `INVITATION_TTL` dan mengikuti [aturan link reset](authentication.md#pemulihan-akun).

## Branch

- Kode dinormalisasi menjadi huruf besar dan unik per company di antara branch yang belum dihapus.
- Menghapus branch berarti soft delete, disertai penghapusan assignment yang ber-scope branch tersebut.

## Aturan akses

Setiap endpoint per-company melewati `AccessPolicy.EnsureCanAccess`:

| Pemanggil | Syarat |
|---|---|
| Platform admin | Selalu boleh |
| Token service | Scope client mencukupi. Pada solution ber-gate, company harus punya akses langganan ([gate langganan](catalog-subscription.md#gate-langganan)) |
| Token user | `cid` sama dengan `companyId`, user member `active`, **dan** company `active` |

- Token user tanpa `cid` mendapat 403, kecuali di endpoint identitas dan pemilihan company (`/auth/*`, `GET` dan `POST /companies`).
- Resource anak yang diakses lewat ID-nya sendiri, misalnya `/branches/{branchId}`, menghasilkan **404** bila milik company lain, agar keberadaannya tidak bocor.

## Permission platform

Member aktif boleh membaca data company. Untuk **menulis**, token user memerlukan permission di solution console:

| Permission | Mengizinkan |
|---|---|
| `company.manage` | Mengubah nama dan slug company |
| `member.manage` | Membuat user serta menambah, mengubah, dan mengeluarkan member |
| `branch.manage` | Menambah, mengubah, dan menghapus branch |
| `role.manage` | Mengelola custom role dan permission-nya |
| `role.assign` | Memberi dan mencabut role |
| `audit.read` | Melihat [jejak audit](audit.md) company |
| `subscription.manage` | Memilih, mengganti, mengajukan, dan membatalkan [langganan](catalog-subscription.md#langganan-oleh-company) |
| `docs.read` | Membuka dokumentasi integrasi & API reference di console (`/docs`) — **khusus platform** |

- Platform admin dan token service dibebaskan dari pemeriksaan ini. Untuk token service, izin bisnis user ditegakkan oleh backend solution.
- `branch.manage` level branch cukup untuk mengubah atau menghapus branch itu; membuat branch membutuhkan level company.
- **Anti eskalasi:** role milik solution console hanya boleh dikelola atau diberikan oleh pemegang seluruh permission platform pada scope tersebut. Role solution lain mengikuti [anti eskalasi](authorization.md#anti-eskalasi).
- **Permission khusus platform** (`AdminOnly`, saat ini `docs.read`): bukan hak administrasi company. Tidak masuk `company_admin`, tidak dihitung sebagai "seluruh permission platform", dan hanya dapat dipasang ke role / diberikan oleh pemegangnya — dalam praktik platform admin. Pemeriksaan `/docs` dilakukan di UI; konten docs dan `openapi.json` tetap bagian dari bundle statis.
- Katalog permission dan role sistem `company_admin` dipasang seeder `console-solution`.

## Catatan tambahan

- User dapat tidak memiliki password (misalnya diundang); user seperti itu tidak dapat login dengan password.
- Platform admin yang membuat company **tidak** otomatis menjadi member; ia perlu menambah member dan memberi `company_admin`.
- `POST` dan `GET /companies` khusus token user.
- Seeder `platform-admin` idempotent: user yang sudah ada hanya diberi flag admin, password-nya tidak diubah.
- Saat seeder `console-solution` memasang katalog pertama kali, semua member aktif diberi `company_admin` agar perilaku lama tidak berubah. Menjalankannya ulang tidak memberi admin lagi.
