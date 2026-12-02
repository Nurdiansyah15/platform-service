# Catatan Integrasi HR terhadap Plan Auth & Authz

Pelengkap [plan platform](auth-authz.md), khusus HR-SYSTEM-API (`development` `b3f5ee5`). Tidak menambah kebutuhan ke platform. Setelah fase A1–B4 selesai, HR dapat mulai pindah.

## Terlalu custom HR: tetap di HR

| Perilaku HR | Alasan tidak masuk platform | Cara di HR |
|---|---|---|
| Scope `self` dan permission `*:self` | Arti "data sendiri" butuh relasi user–karyawan | Permission biasa; backend HR membatasi ke data sendiri |
| Branch aktif di token (`switch-branch`) | Konteks tampilan, bukan hak | Simpan di HR atau header, validasi dengan authz. **Akan diganti** [plan cabang aktif di sesi](branch-session.md) (draf): claim `bid` nullable di token platform |
| `/auth/me/branches`; "semua branch" = grant `branch:read` | Bergantung pada satu kode permission HR | Turunkan dari effective permissions |
| Branch default | Dipakai alur HR, bukan otorisasi | Kolom di salinan `branches` lokal |
| `branch_admin` wajib di branch | Aturan satu role HR | Pasang permission-nya ber-scope `branch` |
| Salinan role per tenant dari `role_templates` | Platform memiliki role sistem yang dipakai bersama | `roles/sync`; variasi company = custom role |
| Scope pada role diabaikan, hanya scope assignment yang dipakai | Platform memakai keduanya | Role yang dipakai se-tenant dan per branch dipecah jadi dua |
| Password sementara | Admin jadi tahu password user | Link sekali pakai |
| Token pemilihan tenant saat login | Platform memakai sesi tanpa `cid` | `GET /auth/companies` + `switch-company` |
| Signup sekaligus membuat tenant | Akun dan company adalah dua langkah | Registrasi lalu onboarding |
| Avatar, `SeedDisplayName`, cek ketersediaan identifier | Kebutuhan form dan profil karyawan | Data HR; identifier bentrok ditangani lewat 409 |
| Role platform staff | Milik operator HR | `is_platform_admin` |

## Pemetaan kontrak

| HR | Platform |
|---|---|
| `ListUserIDsWithPermission` | `permission-holders` |
| `FilterActiveMembers` | Filter `user_ids` + `status` di list member |
| `SeedSystemRoles` | `roles/sync`, setelah permission sync |
| `AssignSystemRole` | `grant_to_company_admin` |
| `CreateUser` | `POST /companies/{id}/users`; bila 409, `POST .../members` |
| `SuspendMember` | Status member `suspended` |
| `TriggerPasswordReset` | Kirim ulang aktivasi atau `password-reset` |
| `MintImpersonationToken` | Impersonation (D1) |
| Kode `module:action` | Tetap; format platform menerima `:` |

## Webhook

Event company dan user hanya dikirim untuk company yang punya subscription HR (boleh plan gratis). Buat subscription itu saat company mulai memakai HR.

## Keputusan milik HR

- Apakah role admin HR ditandai `grant_to_company_admin`, yang juga memberi akses payroll ke `company_admin`.
- Apakah karyawan memakai email atau username.
