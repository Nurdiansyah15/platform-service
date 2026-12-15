# Console (Nuxt 4 SPA) untuk produksi.
# `nuxt build` menghasilkan server Nitro (.output) yang dijalankan Bun. Konfigurasi
# NUXT_PUBLIC_* (API base, brand, bahasa bawaan) dibaca saat runtime dari env container,
# jadi satu image dipakai untuk semua lingkungan tanpa build ulang.

# ── Build stage ───────────────────────────────────────────────────────────────
FROM oven/bun:1.3.12 AS builder

WORKDIR /build
COPY package.json bun.lock ./
# postinstall (nuxt prepare) butuh source; dijalankan oleh `nuxt build` di bawah.
RUN bun install --frozen-lockfile --ignore-scripts

COPY . .
RUN bun --bun run build

# ── Runtime image ─────────────────────────────────────────────────────────────
FROM oven/bun:1.3.12-slim AS web

WORKDIR /app
# @nuxt/content menulis database SQLite ke .data saat start → direktori kerja milik user bun.
COPY --from=builder --chown=bun:bun /build/.output ./.output
RUN mkdir -p .data && chown bun:bun /app /app/.data

ENV NODE_ENV=production \
    HOST=0.0.0.0 \
    PORT=3000
USER bun
EXPOSE 3000
# Image slim tidak memuat wget/curl; cek memakai fetch bawaan Bun.
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD bun -e "const r = await fetch('http://127.0.0.1:3000/'); process.exit(r.ok ? 0 : 1)"
CMD ["bun", ".output/server/index.mjs"]
