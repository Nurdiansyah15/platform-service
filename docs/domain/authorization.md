# Otorisasi

Tabel: `permissions`, `permission_groups`, `solution_scope_types`, `roles`, `role_permissions`, `user_role_assignments` ([skema](../reference/database.md)). Panduan untuk solution: [sync permission](../../web/content/docs/09.permission-sync.md), [role](../../web/content/docs/11.role.md), [authz](../../web/content/docs/12.authz.md).

## Model

```text
permission ──> role (+ scope_type) ──> assignment (+ scope_values) ──> member
```

- **Permission** mendefinisikan aksi dan tidak menyimpan scope.
- **Role** memilih permission dan menentukan level berlakunya lewat `role_permissions.scope_type`.
- **Assignment** memberi role ke member dan mengisi nilai scope, misalnya branch mana.

Contoh: role "Supervisor" memuat `leave.approve` ber-scope `department`. Assignment-nya menyimpan `scope_values: {"department": "42"}`.

## Katalog

Katalog terdiri atas permission, permission group, dan scope type. Setiap entri memiliki `source`:

| | `sync` | `manual` |
|---|---|---|
| Dibuat oleh | Backend solution lewat `PUT .../permissions/sync` | Platform admin |
| Diubah di platform | Tidak (409) | Ya |
| Disentuh sync | Ya | Tidak |

- Entri katalog tidak pernah dihapus, hanya menjadi `deprecated`.
- Sync bersifat replace-all dan idempotent: `version` yang sama tidak mengubah apa pun. Baris solution dikunci selama sync.
- Code `manual` yang muncul di katalog sync menyebabkan **seluruh** sync ditolak 409.
- Permission `deprecated` tidak dapat ditambahkan ke role, tetapi yang sudah terpasang tetap berlaku.
- Scope type `deprecated` tidak dapat dipakai assignment baru, tetapi assignment lama tetap dievaluasi.

**Permission group** boleh bertingkat maksimal tiga level tanpa siklus. Satu permission hanya masuk satu group, yaitu group modul pemilik datanya.

**`allowed_scopes`** (opsional, per permission) membatasi level tempat permission boleh dipasang di role: `company`, `branch`, atau scope type solution. Kosong berarti semua level.

- Katalog sync hanya boleh merujuk scope type yang ada setelah sync; scope type manual boleh walau `deprecated`, agar admin platform tidak menggagalkan deploy. Permission manual hanya boleh menambahkan scope type aktif. Selain itu 422 (`DOMAIN_PERMISSION_SCOPE_UNKNOWN`).
- Ditegakkan saat permission role disimpan, termasuk sync role sistem: 422 `DOMAIN_ROLE_PERMISSION_SCOPE_NOT_ALLOWED`. Role yang terlanjur melanggar tetap berlaku sampai disimpan lagi.

**Scope type** `company` dan `branch` selalu tersedia dan tidak disimpan. Scope custom memiliki induk `company` atau `branch`; nilainya milik solution dan tidak disimpan sebagai data master di platform.

## Role

| Jenis | `company_id` | `is_system` | Pengelola |
|---|---|---|---|
| Sistem | NULL | TRUE | Solution lewat `roles/sync` (console: seeder); tidak dapat diubah lewat API |
| Global | NULL | FALSE | Platform admin |
| Custom | Terisi | FALSE | Company pemilik (`role.manage`) |

- Custom role hanya terlihat dan dapat diberikan di company pemiliknya.
- Permission dipasang memakai code, dengan `scope_type` opsional (default `company`), dan selalu replace-all.
- Scope type baru ditolak 409 (`DOMAIN_ROLE_SCOPE_IN_USE`) bila role sudah diberikan dan ada assignment tanpa nilainya. Baris role dikunci saat mengubah permission dan saat memberi role.
- Menghapus role berarti soft delete disertai penghapusan assignment-nya.

### Sync role sistem

`PUT /solutions/{solutionId}/roles/sync` mengganti seluruh role sistem solution, idempotent per `version`, dalam satu transaksi. Dipanggil setelah sync permission.

- Code yang bentrok dengan role global manual, scope baru pada role terpakai, atau role terhapus yang masih diberikan menolak **seluruh** sync (409). Solution console ditolak 403.
- `grant_to_company_admin`: paling banyak satu role, seluruh permission-nya ber-scope company. Role diberikan bersama `company_admin` (saat company dibuat maupun diberikan manual) bila solution `active`. Saat pertama ditandai, role juga diberikan ke semua pemegang `company_admin` yang ada, sekali saja (`company_admin_granted_at`). Mencabut `company_admin` tidak mencabut role turunannya.
- Pemberian `company_admin` dan sync role diserialkan lewat kunci baris role `company_admin` (`CompanyAdminGranter`). Sync selalu menguncinya sebelum role lain.

## Assignment

- Role boleh diberikan ke member `invited` dan `suspended`, tetapi hanya member `active` yang mendapat hak.
- `company_admin` aktif terakhir tidak dapat dicabut (409), kecuali oleh platform admin.
- `scope_values` wajib berisi tepat satu nilai untuk setiap scope type non-company yang dipakai role. Kunci lain ditolak 422.
- Nilai `branch` harus branch milik company dan belum dihapus. Nilai scope custom berupa string bebas milik solution.
- Role yang sama dengan nilai berbeda menjadi assignment terpisah; kombinasi yang sama persis menghasilkan 409.
- `scope_labels` opsional, hanya untuk tampilan.

Pemberi role membutuhkan `role.assign`. Level branch cukup bila **seluruh** permission role ber-scope branch; selain itu dibutuhkan level company. Role milik console memiliki [batasan tambahan](organization.md#permission-platform).

### Anti eskalasi

Token user hanya boleh memberikan hak yang ia pegang sendiri (`CompanyAdminPolicy.EnsureCanGrant`); melanggar berarti 403 `DOMAIN_AUTHZ_GRANT_NOT_HELD`.

| Operasi | Yang diperiksa |
|---|---|
| Memberi role (satuan, bulk, ganti seluruhnya) | Setiap permission role, pada scope assignment itu |
| Mengisi permission custom role | Permission yang ditambah atau berubah level, pada level **company**. Menyempitkan dari company, mengurangi, dan yang tidak berubah tidak diperiksa |
| Mencabut role | Cukup `role.assign` (role console tetap mengikuti batasan tambahan) |

- Mengambil alih akun setara dengan memberi hak: link reset, aktivasi, dan perubahan identifier member mewajibkan pelaku memegang seluruh hak target ([detail](authentication.md#pemulihan-akun)).
- Dikecualikan: platform admin, token service, dan pemegang seluruh permission platform pada scope pemberian.
- Permission `deprecated` yang masih terpasang ikut diperiksa karena tetap memberi hak.
- Scope custom hanya tercakup grant level company atau grant dengan nilai yang sama: platform tidak mengetahui induk cabangnya.
- Token service tidak dibatasi, sehingga solution wajib memeriksa sendiri hak pengguna yang memicu pemberian role.

**Bulk** (`POST .../role-assignments/bulk`): satu role untuk maks 200 user. Role, scope, dan izin diperiksa di depan; setelah itu tiap user diproses dalam transaksi sendiri dengan status `assigned`, `revoked`, `unchanged`, atau `failed` beserta `error_code`. `revoke` tanpa `scope_values` mencabut role itu di semua scope.

**Ganti seluruhnya** (`PUT .../users/{userId}/role-assignments`): hanya untuk satu solution, atomik. Assignment dengan role dan nilai scope yang sama dipertahankan beserta labelnya. Izin diperiksa untuk setiap penambahan dan pencabutan.

**Ubah scope** (`PATCH /role-assignments/{id}`): mengganti `scope_values` / `scope_labels`. Assignment lama dicabut dan yang baru dibuat dengan **ID baru** dalam satu transaksi, dengan event `role_assignment.deleted` + `.created`. Hak pelaku diperiksa untuk nilai lama dan baru, dan anti eskalasi berlaku. Tanpa perubahan, assignment tetap dan tidak ada event. Pencabutan dan perubahan diserialkan lewat kunci baris member.

## Evaluasi

| Grant | Memenuhi cek |
|---|---|
| `company` | Company itu beserta seluruh branch dan scope custom di dalamnya |
| `branch` | Branch itu, dan scope custom berinduk branch bila `parent_id` menyebut branch itu |
| Custom | Hanya scope type dan nilai yang sama persis |

Cek level company hanya dipenuhi grant level company. Respons memuat `allowed` dan `granted_by` (code role).

| Pemanggil `authz/check` | Aturan |
|---|---|
| Token service (`authz:check`) | Wajib mengisi `company_id` dan `user_id`; solution = milik client |
| Token user | Hanya dirinya sendiri pada `cid`; solution = `aud` |

- `allowed: false` bila member atau company tidak aktif, role dihapus, atau permission tidak diberikan maupun tidak dikenal.
- `check-batch` menerima 1–100 cek. Satu scope yang tidak valid menolak seluruh request (422).
- `effective-permissions` mewajibkan `solution_id` untuk token user.

### Pemegang permission

`GET /companies/{companyId}/permission-holders` mengembalikan member `active` yang lolos `Evaluate` untuk permission dan scope yang diminta; hasilnya identik dengan authz check per user. Dipakai memilih penerima notifikasi, bukan untuk keputusan akses.

## Catatan tambahan

- Body pemasangan permission role: `permissions: [{code, scope_type}]`.
- Menghapus branch ikut menghapus assignment yang memakai branch itu.
- Aturan spec "company wajib subscribe solution" untuk custom role dan assignment mengikuti [GATE-SUBSCRIPTION](catalog-subscription.md#gate-subscription).
- Versi katalog tersimpan di `solutions.permission_catalog_version`. Sync dianjurkan dipanggil saat deploy solution.
- Filter `group` pada list permission mencakup subgrup.
