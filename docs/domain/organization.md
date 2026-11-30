# Identitas & Organisasi

Tabel: `users`, `companies`, `company_members`, `branches` ([skema](../reference/database.md)). Endpoint: [API](../reference/api.md#user).

## User

- **Identifier login:** email, nomor telepon, dan username. Masing-masing unik di **seluruh platform** (bukan per company) dan minimal satu terisi; keduanya dijaga constraint database. Email dan username disimpan lowercase, telepon disimpan E.164 (`0812…`, `62812…`, dan `+62812…` adalah nomor yang sama; kode negara default `DEFAULT_PHONE_CALLING_CODE`). Username diawali huruf, sehingga tidak bisa menyerupai telepon atau email.
- Telepon dan username tidak diverifikasi dan tidak menjadi jalur pemulihan akun. Password mengikuti [kebijakan](authentication.md#pemulihan-akun) dan disimpan sebagai hash bcrypt.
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

- Status: `invited`, `active`, `inactive`.
- Member ditambahkan lewat `user_id` atau `email` milik user yang sudah ada. Member `inactive` diaktifkan ulang; member yang masih `active` atau `invited` menghasilkan 409.
- Mengeluarkan member berarti mengubah status menjadi `inactive` dan menghapus seluruh role assignment-nya di company itu. Sesinya dilepas dari company tersebut.

## Branch

- Kode dinormalisasi menjadi huruf besar dan unik per company di antara branch yang belum dihapus.
- Menghapus branch berarti soft delete, disertai penghapusan assignment yang ber-scope branch tersebut.

## Aturan akses

Setiap endpoint per-company melewati `AccessPolicy.EnsureCanAccess`:

| Pemanggil | Syarat |
|---|---|
| Platform admin | Selalu boleh |
| Token service | Scope client mencukupi. Syarat subscription [sedang nonaktif](catalog-subscription.md#gate-subscription) |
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

- Platform admin dan token service dibebaskan dari pemeriksaan ini. Untuk token service, izin bisnis user ditegakkan oleh backend solution.
- `branch.manage` level branch cukup untuk mengubah atau menghapus branch itu; membuat branch membutuhkan level company.
- **Anti eskalasi:** role milik solution console hanya boleh dikelola atau diberikan oleh pemegang seluruh permission platform pada scope tersebut.
- Katalog permission dan role sistem `company_admin` dipasang seeder `console-solution`.

## Catatan tambahan

- User dapat tidak memiliki password (misalnya diundang); user seperti itu tidak dapat login dengan password.
- Platform admin yang membuat company **tidak** otomatis menjadi member; ia perlu menambah member dan memberi `company_admin`.
- `POST` dan `GET /companies` khusus token user.
- Seeder `platform-admin` idempotent: user yang sudah ada hanya diberi flag admin, password-nya tidak diubah.
- Saat seeder `console-solution` memasang katalog pertama kali, semua member aktif diberi `company_admin` agar perilaku lama tidak berubah. Menjalankannya ulang tidak memberi admin lagi.
