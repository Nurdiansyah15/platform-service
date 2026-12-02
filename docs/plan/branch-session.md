# Plan Cabang Aktif di Sesi

Status: **draf, menunggu persetujuan** · Disusun 2026-12-02 · Dasar: `main` `16d733d`

Sesi user dapat membawa satu cabang aktif, sejajar dengan company aktif (`cid`). Kosong berarti seluruh company (untuk admin cabang: seluruh cabang miliknya). Memilih cabang tertentu **mengunci** sesi ke cabang itu: solution mempersempit data ke cabang tersebut. Pasangan sisi HR: `HR-SYSTEM-DOCS/integrations/platform/plan-cabang-aktif.md`.

Menggantikan keputusan di [catatan auth & authz HR](auth-authz-hr.md) bahwa cabang aktif hanya konteks tampilan yang disimpan solution.

## 1. Keputusan

| # | Keputusan |
|---|---|
| 1 | Cabang aktif adalah konteks sesi, bukan hak. Hak tetap dari role assignment; `authz/check` dan effective permissions tidak berubah. |
| 2 | Kosong (`null`) selalu boleh dan menjadi bawaan. Tidak ada penguncian otomatis, termasuk untuk admin cabang. |
| 3 | Sesi terkunci hanya saat user memilih satu cabang (`switch-branch`). |
| 4 | SSO console → solution meneruskan cabang aktif sesi console. |

## 2. Model

| Bagian | Isi |
|---|---|
| `auth_sessions.branch_id` | Nullable, FK ke `branches`; hanya boleh terisi bila `company_id` terisi. Ganti company mengosongkannya. |
| `auth_authorization_codes.branch_id` | Cabang sesi console saat `authorize`, dipakai sesi hasil tukar kode. |
| Claim `bid` | Di token user; tidak ada bila kosong. Dicocokkan dengan sesi seperti `cid`. |
| `GET /auth/me` | `session.branch_id` (nullable). |

## 3. Siapa boleh memilih cabang apa

Cabang harus aktif (belum dihapus) dan milik company aktif sesi.

| User | Boleh memilih |
|---|---|
| Platform admin, pemegang `company_admin`, atau pemegang role solution sesi dengan assignment level company | Semua cabang company |
| Pemegang role solution sesi dengan assignment ber-scope cabang | Cabang pada `scope_values.branch` assignment-nya |
| Lainnya | Hanya `null` |

Untuk sesi console, "role solution sesi" adalah role solution console (permission platform). `GET /auth/branches` mengembalikan daftar yang boleh dipilih beserta `all_branches`.

## 4. Fase

### B1 — Skema dan domain
- Migrasi `add_session_branch`: `auth_sessions.branch_id`, `auth_authorization_codes.branch_id`, CHECK branch hanya dengan company, index.
- `entity.AuthSession.SwitchBranch` (rotasi refresh token seperti `SwitchCompany`), `SwitchCompany` mengosongkan cabang.
- Domain service `BranchSelection` untuk aturan §3 (satu tempat, dipakai switch, daftar, dan validasi ulang).

### B2 — Endpoint dan token
- `POST /auth/switch-branch` (`branch_id` atau `null`) → token baru di sesi yang sama; 403 `BRANCH_NOT_SELECTABLE`.
- `GET /auth/branches`.
- `issueTokens` menulis `bid`; `Refresh` mempertahankan cabang.
- `ResolveUserPrincipal`: `bid` harus sama dengan sesi; bila cabang dihapus atau user kehilangan haknya di cabang itu, sesi dilepas dari cabang (seperti `DetachCompany`) dan token ditolak, sehingga refresh berikutnya kembali ke kosong.
- `authorize` menyimpan cabang sesi console; `token-exchange` memasangnya pada sesi solution bila tetap boleh dipilih di solution itu (selain itu kosong).
- Event: `user.sessions_revoked` tidak berubah; tidak ada event baru.
- Audit `auth.branch_switched`.

### B3 — Console
- Pemilih cabang di navbar console (di samping company), dengan "Semua cabang".
- Panduan integrasi (`web/content/docs`): claim `bid`, `switch-branch`, `GET /auth/branches`, dan saran solution mempersempit data dengan `bid`.

### B4 — Uji
Handler test per endpoint (401, 403, 404, 422, sukses), test validasi ulang token, SSO meneruskan cabang, dan cabang dihapus.

## 5. Selesai bila

- Test hijau dan HR fase C3 (plan pasangan) lulus.
- `docs/domain/authentication.md`, `docs/reference/api.md`, `docs/reference/database.md`, roadmap, dan panduan integrasi diperbarui.
