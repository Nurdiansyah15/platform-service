# Gambaran Umum

## Tujuan

Beberapa produk (solution) membutuhkan fungsi yang sama: login, data company dan cabang, paket langganan, serta hak akses. Platform Service menyediakan fungsi tersebut di satu tempat, sehingga setiap solution cukup mengelola data bisnisnya sendiri.

## Komponen

```mermaid
flowchart LR
    U[User] --> C[Console<br/>web/]
    U --> S[Solution<br/>frontend + backend]
    C -->|token user| A[API<br/>cmd/app]
    S -->|token user / service| A
    A --> DB[(PostgreSQL)]
    W[Worker<br/>cmd/worker] --> DB
    W -->|webhook| S
```

| Komponen | Peran |
|---|---|
| API (`cmd/app`) | REST API di `/api/v1` dan penerbit token |
| Worker (`cmd/worker`) | Mengirim event outbox ke webhook solution |
| Migrate (`cmd/migrate`) | Menjalankan migrasi database |
| Seeder (`cmd/seeder`) | Memasang platform admin, solution console, dan permission platform |
| Console (`web/`) | UI company dan platform admin, SSO ke solution, dokumentasi integrasi |

## Istilah

| Istilah | Arti |
|---|---|
| Company | Pelanggan dan entitas tertinggi; pemilik data organisasi |
| Branch | Cabang milik company |
| Member | Keanggotaan user di company |
| Solution | Produk yang memakai platform |
| Console | Solution khusus untuk administrasi platform, sekaligus identity provider SSO |
| Platform admin | User dengan `users.is_platform_admin` |
| Solution client | Kredensial backend solution untuk memperoleh token service |
| Plan, add-on | Paket langganan dan tambahannya |
| Benefit | Kemampuan atau batas yang diberikan plan atau add-on |
| Snapshot | Salinan nilai benefit saat pembelian |
| Entitlement | Hak efektif company, dihitung dari snapshot |
| Permission | Aksi yang dapat diizinkan, didefinisikan per solution |
| Role | Kumpulan permission; global atau custom milik company |
| Scope | Level berlakunya izin: company, branch, atau scope custom |
| Assignment | Pemberian role ke member, beserta nilai scope-nya |
| Outbox | Tabel event yang ditulis dalam transaksi perubahan data |

## Relasi utama

```text
companies ──< company_members >── users
companies ──< branches

solutions ──< plans  ──< plan_benefits  >── benefits
solutions ──< addons ──< addon_benefits >── benefits

companies ──< subscriptions >── plans
subscriptions ──< subscription_addons >── addons
subscriptions ──< subscription_benefit_snapshots >── benefits

solutions ──< permission_groups ──< permissions
solutions ──< solution_scope_types
solutions ──< roles ──< role_permissions >── permissions
companies ──< roles                              (custom role)
company_members ──< user_role_assignments >── roles

users ──< auth_sessions >── solutions
auth_sessions ──< auth_authorization_codes       (SSO)
solutions ──< solution_clients
solutions ──< webhook_endpoints ──< webhook_deliveries >── events

companies ──< usage_records, company_usage >── benefits
```

## Prinsip utama

1. **Entitlement dan permission adalah dua pemeriksaan terpisah.** Entitlement menjawab "apakah company berhak memakai fitur ini", permission menjawab "apakah user boleh melakukan aksi ini". Keduanya ditegakkan di server.
2. **Token tidak memuat permission maupun entitlement**, sehingga perubahan hak berlaku tanpa menunggu token kedaluwarsa.
3. **Snapshot melindungi subscription berjalan** dari perubahan plan dan add-on master.
4. **Database menolak relasi lintas solution** lewat composite FK.
5. **Event ditulis dalam transaksi yang sama** dengan perubahan datanya.

## Status saat ini

- Domain identitas, katalog, subscription, entitlement, otorisasi, dan webhook sudah berjalan, dengan sebagian endpoint pengelolaan yang belum ada (lihat [roadmap](roadmap.md)).
- **Langganan diwajibkan per solution.** Solution `open` (default) dapat dipakai semua company aktif; solution ber-`access_mode = subscription` hanya oleh company yang berlangganan. Lihat [gate langganan](domain/catalog-subscription.md#gate-langganan).
- **Mode `on_prem` belum siap dipakai.** Verifikasi lisensi belum diimplementasikan. Lihat [licensing](domain/licensing.md).
