# Plan Console Dua Bahasa (Indonesia & Inggris)

Status: **selesai 2026-12-15** (I1–I6) · Disusun 2026-12-15 · Dasar: `main` `0508134`

Console (`web/`, backoffice platform admin dan pengelola company) dapat ditampilkan dalam bahasa Indonesia atau Inggris. Bahasa dipilih user dari menu avatar dan halaman login, tersimpan di peramban, dan diteruskan ke API sehingga pesan error dan email ikut memakai bahasa yang sama.

## 1. Kondisi saat ini

| Bagian | Kondisi |
|---|---|
| UI console | Seluruh teks bahasa Indonesia ditulis langsung di 91 file `.vue` dan util (`utils/status.ts`, `utils/audit.ts`, `utils/permissions.ts`, `utils/identifier.ts`, `utils/http.ts`). Belum ada library i18n. |
| Format | `utils/format.ts` dan `utils/catalog.ts` mengunci locale `id-ID` (tanggal, waktu relatif, mata uang). |
| Komponen Nuxt UI | Memakai locale bawaan (Inggris) untuk teks internal komponen (pagination, kalender, dsb.). |
| Request API | `apiFetch` selalu mengirim `Accept-Language: id`. |
| API | Sudah dua bahasa: `middleware/locale.go` (`?lang` → `Accept-Language` → bawaan `en`), `locales/{en,id}.json` (402 key, setara). Pesan error dan validasi diterjemahkan. |
| Email | `mail.Renderer` memakai `MailJob.Locale` dari request pemicu. Email dari worker (pengingat trial) memakai locale konfigurasi. Tidak ada preferensi bahasa per user. |
| Dokumentasi `/docs` | `web/content/docs/*.md` berbahasa Indonesia, khusus platform admin. |

Dengan kata lain, backend sudah siap; pekerjaan utama ada di console.

## 2. Keputusan

| # | Keputusan |
|---|---|
| 1 | Library: `@nuxtjs/i18n` (berbasis `vue-i18n`), strategi `no_prefix`. Console adalah SPA tanpa kebutuhan SEO, sehingga URL tidak diberi awalan bahasa dan route tidak berubah. |
| 2 | Bahasa yang didukung: `id` (bawaan) dan `en`. Bahasa bawaan dapat diganti lewat env `NUXT_PUBLIC_DEFAULT_LOCALE`. |
| 3 | Urutan penentuan bahasa: pilihan tersimpan (cookie `console_locale`) → bahasa peramban → bawaan. |
| 4 | File terjemahan `web/i18n/locales/{id,en}.json`, dimuat lazy. Key bertingkat per area: `common.*`, `nav.*`, `status.*`, `audit.*`, `permission.*`, `auth.*`, `company.*`, `admin.*`, `docs.*`. Setiap key wajib ada di kedua file. |
| 5 | `Accept-Language` pada setiap request mengikuti bahasa aktif. Pesan error API dan email yang dipicu dari console otomatis mengikuti. |
| 6 | Data tidak diterjemahkan: nama solution, plan, add-on, benefit, permission, role, company, dan cabang ditampilkan apa adanya. Yang diterjemahkan hanya teks antarmuka dan label kode tetap (status, aksi audit, scope type bawaan). |
| 7 | Format tanggal, angka, dan waktu relatif memakai locale aktif (`id-ID` / `en-US`). Mata uang tetap mengikuti kode mata uang plan. |
| 8 | Isi dokumentasi `/docs` (`web/content/docs`) tetap berbahasa Indonesia (diputuskan 2026-12-15); hanya kerangka halamannya (navigasi, judul layout) yang diterjemahkan. |
| 9 | Frasa `typeToConfirm` tetap berupa nilai data (slug/kode), tidak diterjemahkan. |
| 10 | Preferensi bahasa per akun (`users.locale`) termasuk dalam plan ini (fase I5, diputuskan 2026-12-15). Fase I1–I4 cukup memakai cookie. |

## 3. Konvensi baru (diperbarui di `CLAUDE.md` §1)

- Teks UI tidak ditulis langsung di template atau script; gunakan `t('key')` / `$t('key')`. Teks di util (`status.ts`, `audit.ts`, dst.) menyimpan key, bukan label.
- Key baru wajib ditambahkan ke `id.json` dan `en.json` dalam perubahan yang sama. Diperiksa oleh skrip paritas (`make dev-web-i18n-check`).
- Pesan validasi `UForm` (`validate`) dan toast memakai key yang sama dengan pola di atas.
- Interpolasi memakai parameter bernama (`t('member.invited', { name })`); jangan menyambung string. Bentuk jamak memakai sintaks plural `vue-i18n` bila perlu.
- Kalimat "UI berbahasa Indonesia" di `CLAUDE.md` diganti menjadi "UI dua bahasa (id bawaan, en)".

## 4. Fase

### I1 — Fondasi
- Pasang `@nuxtjs/i18n`; konfigurasi di `nuxt.config.ts` (`strategy: 'no_prefix'`, `detectBrowserLanguage` dengan cookie `console_locale`, `lazy`, `langDir`).
- `web/i18n/locales/{id,en}.json` berisi key `common.*` awal (Simpan, Batal, Hapus, Cari, dsb.).
- Composable `useAppLocale()` (bukan `useLocale`, yang sudah dipakai Nuxt UI): bahasa aktif, `setLocale` (menyimpan cookie), daftar bahasa. Util membaca bahasa aktif lewat `utils/i18n.ts` (`tr`, `trOr`, `activeLocale`, `intlLocale`), dihubungkan oleh `plugins/locale.ts`.
- `apiFetch`: `Accept-Language` dari bahasa aktif.
- `UApp :locale` memakai locale Nuxt UI (`@nuxt/ui/locale` `id` / `en`) sesuai bahasa aktif.
- `utils/format.ts` dan `utils/catalog.ts`: locale `Intl` dari bahasa aktif.
- Util label: `status.ts`, `audit.ts` (`AUDIT_GROUPS` diganti `auditGroups(admin)`), `permissions.ts`, `identifier.ts`, pesan cadangan di `http.ts` menjadi key terjemahan.
- Pemilih bahasa: submenu "Bahasa" di `UserMenu` dan `LocaleSwitcher` di layout `auth` (halaman login dan sejenisnya, sebelum login).
- `<html lang>` mengikuti bahasa aktif; `titleTemplate` tetap.
- Skrip `web/scripts/i18n-check.ts` (`bun run i18n:check`, `make dev-web-i18n-check`): gagal bila key hanya ada di satu file, placeholder berbeda antarbahasa, ada `@` literal tanpa escape, atau key literal di kode tidak ada.
- Perbarui `CLAUDE.md` §1 sesuai §3.

### I2 — Kerangka dan halaman akun
- Layout `default`, `hub`, `auth`, `docs`; `useCompanyNav` (label menu & breadcrumb).
- Komponen `atoms`, `molecules`, `organisms`, `templates` (termasuk `ConfirmModal`, `SecretModal`, `AppPage`, `CompanyPage`, `SolutionPage`).
- Halaman: `index`, `login`, `register/*`, `forgot-password`, `reset-password`, `verify-email`, `onboarding`, `invitations`, `authorize`, `profile`.
- Brand: `tagline` dan `footer` (`app.config.ts` / `NUXT_PUBLIC_BRAND_*`) tetap satu teks untuk semua bahasa (diputuskan 2026-12-15).

### I3 — Kelola company
- `pages/companies/[companyId]/**`: ringkasan, members, branches, roles, subscriptions, settings.

### I4 — Platform admin
- `pages/admin/**`: companies, solutions (beserta clients, webhooks, permissions, roles, katalog), subscriptions, users.
- Kerangka `pages/docs` (navigasi dan judul), tanpa isi markdown.

### I5 — Preferensi bahasa di akun
Tujuan: email yang tidak dipicu oleh penerimanya sendiri (undangan dari admin, pengingat trial dari worker) memakai bahasa penerima, bukan bahasa pelaku atau konfigurasi.
- Migrasi `add_user_locale`: `users.locale TEXT NULL CHECK (locale IN ('id','en'))`; dicatat di `docs/reference/database.md`.
- `GET /auth/me` mengembalikan `locale`; `PATCH /auth/me` (atau endpoint profil yang sudah ada) menerimanya. Handler test sesuai §9.
- Console: saat login, preferensi akun mengalahkan cookie; mengganti bahasa juga menyimpan ke akun.
- Penyusun `MailJob`: bila penerima punya `locale`, pakai itu (`entity.User.MailLocale`); selain itu bahasa request (atau konfigurasi untuk worker). Berlaku juga untuk email yang dipicu user sendiri (lupa password): pilihan akun menang atas bahasa halaman.
- Mengganti `locale` saja tidak menulis event `user.updated` (bukan data yang dibagikan ke solution); payload event tidak berubah.
- Console hanya menyimpan pilihan yang diganti user secara eksplisit; login pertama tidak menulis preferensi.
- Perbarui `docs/reference/api.md` dan panduan integrasi bila `GET /auth/me` dipakai solution.

### I6 — Verifikasi
- `make dev-web-i18n-check` dan `bun run typecheck` bersih.
- Pencarian sisa teks langsung: grep kata Indonesia umum (`Simpan`, `Batal`, `Hapus`, `berhasil`, `gagal`, ...) di `web/app` tidak lagi menemukan teks UI.
- Penelusuran manual kedua bahasa: login, beranda member, kelola company (member, role, langganan), seluruh menu platform admin, dialog konfirmasi, toast, error validasi dari API, tampilan tanggal dan mata uang.
- Email: undangan, reset password, dan pengingat trial memakai bahasa pilihan penerima; tanpa pilihan, bahasa request.

### Hasil I6 (2026-12-15)
- `make dev-web-i18n-check` lulus (1.540 key; seluruh key literal di kode ada di kedua bahasa). Typecheck bersih (error lama tipe scope di `admin/solutions/[solutionId]/clients.vue` diperbaiki setelahnya).
- Pemindaian sisa teks (kata Indonesia umum, atribut tanpa binding, teks statis di template, kalimat di script) hanya menemukan istilah domain yang sama di kedua bahasa, contoh kode, teks brand, dan konfigurasi Scalar.
- Penelusuran browser kedua bahasa: login (termasuk pesan error API), beranda, kelola company, seluruh menu platform admin, validasi form, dialog konfirmasi, format tanggal (`2 Des 2026` / `Dec 2, 2026`), mata uang (`Rp 10.000` / `IDR 10,000`), bentuk jamak, dan `Accept-Language` setiap request.
- Alur I5: memilih bahasa di profil menyimpan `users.locale` tanpa event `user.updated`; login berikutnya di perangkat ber-cookie lain memakai bahasa akun.
- Email: handler test memastikan undangan, reset password, dan pengingat trial memakai bahasa penerima, serta kembali ke bahasa request bila belum ada pilihan.

## 5. Risiko dan catatan

| Risiko | Penanganan |
|---|---|
| Volume teks besar (± 91 file) memicu key yang tertinggal atau tidak setara | Pengerjaan per fase per folder; skrip paritas; grep sisa teks di I6. |
| Teks Inggris lebih panjang/pendek memecah tata letak | Cek manual tabel, tombol, dan badge di I6. |
| Label yang dibangun dengan penyambungan string | Ubah ke interpolasi bernama saat dipindahkan ke key. |
| Pesan error API tetap bahasa lama setelah ganti bahasa | `Accept-Language` dibaca per request dari bahasa aktif, bukan diset sekali saat start. |
| Cache data yang memuat label (mis. store) tidak ikut berganti | Simpan kode/key di store, terjemahkan saat render. |

## 6. Item terbuka
- **Terjemahan dokumentasi integrasi ke bahasa Inggris** (ditunda, dikerjakan nanti; dicatat 2026-12-15): isi `web/content/docs/*.md` saat ini hanya berbahasa Indonesia (keputusan #8). Rencana: koleksi `@nuxt/content` per bahasa (mis. `content/docs/id`, `content/docs/en`), halaman `/docs` memilih koleksi sesuai bahasa aktif dengan cadangan ke Indonesia bila halaman belum diterjemahkan, dan aturan "ubah endpoint → perbarui docs" di `CLAUDE.md` berlaku untuk kedua bahasa.
- Bahasa tambahan: cukup menambah file locale di console dan di `locales/` API.
