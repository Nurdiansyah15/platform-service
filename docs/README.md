# Dokumentasi Platform Service

Platform Service adalah layanan pusat untuk identitas, company, katalog solution, subscription, entitlement, dan otorisasi. Dokumen di folder ini ditujukan bagi developer yang mengembangkan atau mengoperasikan platform.

Developer solution yang ingin **berintegrasi** dengan platform sebaiknya mulai dari [panduan integrasi](../web/content/docs/01.index.md), yang juga tampil di console pada `/docs`.

## Mulai dari sini

1. [Gambaran umum](overview.md): tujuan sistem, istilah, komponen, dan relasi data.
2. [Operasional](operations.md): menjalankan secara lokal, konfigurasi, dan deployment.
3. [CLAUDE.md](../CLAUDE.md): arsitektur kode, konvensi, dan aturan test. Wajib dibaca sebelum mengubah kode.

## Domain

| Dokumen | Isi |
|---|---|
| [Jejak audit](domain/audit.md) | Apa yang dicatat, siapa yang melihat, retensi |
| [Identitas & organisasi](domain/organization.md) | User, company, member, branch, permission administrasi company |
| [Autentikasi & token](domain/authentication.md) | Sesi, SSO, solution client, claim token, signing key |
| [Katalog & subscription](domain/catalog-subscription.md) | Solution, plan, add-on, benefit, subscription, snapshot |
| [Entitlement & usage](domain/entitlement-usage.md) | Perhitungan hak pakai dan pelaporan pemakaian |
| [Otorisasi](domain/authorization.md) | Permission, role, scope, assignment, authz check |
| [Event & webhook](domain/events-webhooks.md) | Outbox, katalog event, routing, pengiriman |
| [Licensing on-prem](domain/licensing.md) | Rancangan lisensi; sebagian besar **belum diimplementasikan** |
| [Impor dari solution standalone](domain/solution-import.md) | Kontrak bundle impor company, pemeriksaan, idempotensi, mode `create`/`merge`, dry run, `complete`/`revert` |

## Referensi

| Dokumen | Isi |
|---|---|
| [API](reference/api.md) | Seluruh endpoint, akses, dan status implementasi |
| [Database](reference/database.md) | Tabel, constraint, index, dan soft delete |
| [OpenAPI](swagger/swagger.yaml) | Skema request dan response, hasil `make dev-swagger` |
| [Keputusan desain](decisions.md) | Keputusan yang berlaku beserta alasannya |
| [Roadmap](roadmap.md) | Seluruh fase: yang selesai dan yang belum |
| [Plan auth & authz](plan/auth-authz.md) | Rencana melengkapi auth dan authz untuk semua solution; A1–C4 selesai, sisanya ditunda. Pemetaan HR: [catatan](plan/auth-authz-hr.md) |
| [Plan subscription & entitlement](plan/subscription.md) | Rencana mengaktifkan plan dan langganan company, tanpa billing dan payment; S1–S7 selesai. Pemetaan HR: [catatan](plan/subscription-hr.md) |
| [Plan integrasi solution HR](plan/hr-integration.md) | Mendaftarkan HR-SYSTEM sebagai solution pertama: solution, client, katalog, SSO, uji E2E; selesai |
| [Plan entitlement HR](plan/hr-entitlement.md) | Hak fitur dan kuota HR dari langganan platform: benefit, plan, gate; selesai |
| [Plan impor solution standalone](plan/solution-import.md) | Kontrak dan fase F0–F9 untuk memindah company dari solution standalone ke platform; F0–F9 selesai |
| [Handoff impor ERP-POS](handoff/import-erp-pos.md) · [Handoff impor HR](handoff/import-hr-system.md) | Untuk tim solution: pemetaan data lokal ke bundle impor, alur per company, pekerjaan dan keputusan terbuka di sisi solution |
| [Plan cabang aktif di sesi](plan/branch-session.md) | Claim `bid` nullable, `switch-branch`, kunci cabang opsional; selesai |
| [Plan console dua bahasa](plan/console-i18n.md) | Console id/en dengan `@nuxtjs/i18n`, bahasa diteruskan ke API dan email; fase I1–I6, selesai |
| [Riwayat](history.md) | Changelog spec dan daftar catatan lama yang sudah diganti |

## Sumber kebenaran

Bila dokumen berbeda dengan implementasi, sumber berikut yang berlaku, dan dokumennya harus diperbaiki:

| Hal | Sumber |
|---|---|
| Skema database | `internal/migrations/*.up.sql` |
| Daftar endpoint dan guard | `internal/interfaces/http/router/` |
| Format request dan response | Anotasi swag, yang menghasilkan `docs/swagger/` |
| Konfigurasi | `internal/config/config.go` dan `.env.example` |
| Pesan error | `locales/id.json` dan `locales/en.json` |

## Memperbarui dokumentasi

| Perubahan | Yang diperbarui |
|---|---|
| Endpoint baru atau berubah | `reference/api.md`, lalu `make dev-swagger` |
| Migrasi | `reference/database.md` |
| Aturan bisnis | Dokumen domain terkait |
| Keputusan desain | `decisions.md` |
| Item roadmap selesai | Tandai `[x]` di `roadmap.md`; jangan dihapus |
| Perilaku endpoint yang dipakai solution | Juga `web/content/docs/` |

## Rujukan `spec §` di kode

Komentar kode dan migrasi masih memakai nomor bagian spec lama (`central-saas-platform-spec.md`). Komentar di migrasi **tidak boleh** disunting hanya untuk mengganti rujukan, karena checksum file akan berubah dan migrator menandainya `changed`. Gunakan padanan berikut:

| Rujukan | Dokumen |
|---|---|
| §1 | [Gambaran umum](overview.md) |
| §2.0, §2.11, §2.12, §2.13 | [Database](reference/database.md) |
| §2.1, §3.2, §3.3 | [Identitas & organisasi](domain/organization.md) |
| §2.2–§2.5, §3.4–§3.9 | [Katalog & subscription](domain/catalog-subscription.md) |
| §2.6, §3.11–§3.15, §3.20 | [Otorisasi](domain/authorization.md) |
| §2.7, §2.8, §3.1, §3.16, §3.17 | [Autentikasi & token](domain/authentication.md) |
| §2.9, §3.18 | [Event & webhook](domain/events-webhooks.md) |
| §2.10, §3.10, §3.19 | [Entitlement & usage](domain/entitlement-usage.md) |
| §2.14, §3.21 | [Licensing on-prem](domain/licensing.md) |
| §3 (daftar endpoint), §4 | [API](reference/api.md) |
| §5 | [Gambaran umum](overview.md#prinsip-utama) |
| §8.x | [CLAUDE.md](../CLAUDE.md), bagian 8 |
| "Fase N" | [Roadmap](roadmap.md) dan [keputusan desain](decisions.md) |
