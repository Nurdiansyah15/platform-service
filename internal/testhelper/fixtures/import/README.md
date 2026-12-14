# Fixture bundle impor v1

Contoh bundle untuk kontrak [impor solution](../../../../docs/domain/solution-import.md), skema di
[`docs/reference/import-bundle.v1.schema.json`](../../../../docs/reference/import-bundle.v1.schema.json).

- `valid/*.json`: harus lolos skema, decoder, dan validator tanpa galat.
- `invalid/*.json`: masing-masing memuat tepat satu kesalahan. `manifest.json` mencatat tahap, path, dan kode
  galat yang diharapkan. Test validator (F1) dan handler (F3) membaca manifest ini, jadi fixture baru cukup
  ditambahkan di sana.

| Tahap | Ditolak oleh | Catatan |
|---|---|---|
| `schema` | JSON Schema dan decoder platform | JSON Schema kadang menunjuk objek induk; decoder platform wajib memberi `path` persis seperti di manifest |
| `decoder` | Decoder platform saja | Lolos JSON Schema: kunci ganda (`duplicate_key.json` sengaja bukan JSON yang dibaca sama oleh semua parser), NUL, karakter kontrol, teks kosong setelah trim |
| `validator` | Validator murni platform (tanpa DB) | Lolos skema dan decoder: rujukan antar-bagian, duplikat setelah normalisasi, status yang tidak cocok |

Galat yang butuh keadaan platform (permission tidak ada di katalog, plan tidak dikenal, identifier sudah dipakai,
batas kursi) tidak punya fixture di sini; diuji di handler test.

Normalisasi telepon memakai kode negara `62` (config test). `phone_duplicate_normalized.json` bergantung padanya.

Password uji (hanya untuk test, bukan data nyata):

| Hash | Password |
|---|---|
| `$2y$10$GfTi7kfP…` (dibuat `password_hash()` PHP) | `Rahasia-Impor-1` |
| `$2a$10$V0MNTZwy…` | `Rahasia-Impor-2` |
| `$2b$04$5KHQmteN…` | `Rahasia-Impor-3` |
| `$argon2id$v=19$m=65536,t=3,p=2$ztt2…` (Go `x/crypto/argon2`, format HR) | `Rahasia-Impor-4` |
