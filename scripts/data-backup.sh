#!/usr/bin/env bash
# Backup logis database sebuah stack (dev/prod) ke satu arsip tar.gz yang portabel.
#
# Isi arsip:
#   manifest.json   metadata (env asal, waktu, migrasi terakhir, commit)
#   db.dump         pg_dump format custom (--no-owner --no-acl)
#
# Backup berjalan ONLINE (stack tidak dihentikan); pg_dump konsisten per snapshot.
# Keystore JWT dan secret .env.prod TIDAK ikut: keduanya dicadangkan backup infra (terenkripsi).
#
# Pemakaian:
#   scripts/data-backup.sh <dev|prod> [--out DIR] [--keep N] [--label LABEL]
#
#   --out DIR      direktori tujuan arsip (default: ./backups)
#   --keep N       simpan hanya N arsip terbaru dengan label yang sama untuk target ini
#   --label LABEL  label di nama file (default: data). Arsip berlabel lain tidak ikut --keep.

source "$(dirname "${BASH_SOURCE[0]}")/data-common.sh"

[ $# -ge 1 ] || die "pemakaian: $0 <dev|prod> [--out DIR] [--keep N] [--label LABEL]"
resolve_target "$1"; shift

OUT_DIR="$ROOT_DIR/backups"
KEEP=0
LABEL="data"
while [ $# -gt 0 ]; do
	case "$1" in
		--out) OUT_DIR="$2"; shift 2 ;;
		--keep) KEEP="$2"; shift 2 ;;
		--label) LABEL="$2"; shift 2 ;;
		*) die "opsi tidak dikenal: $1" ;;
	esac
done
case "$KEEP" in ''|*[!0-9]*) die "--keep harus angka" ;; esac
case "$LABEL" in ''|*[!a-z0-9-]*) die "--label hanya huruf kecil, angka, dan '-'" ;; esac

mkdir -p "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd)"
TS="$(date -u +%Y%m%dT%H%M%SZ)"
PREFIX="platform-${TARGET}-${LABEL}"
ARCHIVE="$OUT_DIR/${PREFIX}-${TS}.tar.gz"

# Work dir di dalam OUT_DIR (bukan /tmp): satu filesystem dengan arsip akhir.
WORK="$(mktemp -d "$OUT_DIR/.work-${TARGET}.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

ensure_postgres

log "Dump database '$DB_NAME'"
pg_exec pg_dump -U "$DB_USER" -d "$DB_NAME" -Fc --no-owner --no-acl > "$WORK/db.dump"
[ -s "$WORK/db.dump" ] || die "db.dump kosong"

# Riwayat migrasi internal/migrator (tabel migrations): versi terakhir + jumlah file.
MIGRATION="$(pg_exec psql -U "$DB_USER" -d "$DB_NAME" -At -F' ' \
	-c 'SELECT COALESCE(MAX(version)::text, $$-$$), COUNT(*) FROM migrations' 2>/dev/null || true)"
MIGRATION_VERSION="${MIGRATION%% *}"
MIGRATION_COUNT="${MIGRATION##* }"
GIT_COMMIT="$(git -C "$ROOT_DIR" rev-parse --short HEAD 2>/dev/null || echo unknown)"

cat > "$WORK/manifest.json" <<EOF
{
  "format": "platform-logical-backup/v1",
  "source_env": "$TARGET",
  "created_at": "$TS",
  "git_commit": "$GIT_COMMIT",
  "db": {
    "name": "$DB_NAME",
    "migration_version": "${MIGRATION_VERSION:-unknown}",
    "migration_count": "${MIGRATION_COUNT:-unknown}"
  }
}
EOF

log "Tulis arsip $ARCHIVE"
# Arsip berisi seluruh DB (termasuk data user) — batasi aksesnya sejak dibuat.
(umask 077 && tar -czf "$ARCHIVE.part" -C "$WORK" manifest.json db.dump && mv "$ARCHIVE.part" "$ARCHIVE")
(cd "$OUT_DIR" && sha256sum "$(basename "$ARCHIVE")" > "$(basename "$ARCHIVE").sha256")
chown_to_caller "$ARCHIVE" "$ARCHIVE.sha256"

if [ "$KEEP" -gt 0 ]; then
	# Nama file memuat timestamp UTC, jadi urutan alfabetis = urutan waktu.
	mapfile -t old < <(ls -1 "$OUT_DIR/$PREFIX"-*.tar.gz 2>/dev/null | sort -r | tail -n +"$((KEEP + 1))")
	for f in "${old[@]}"; do
		log "Hapus arsip lama: $(basename "$f")"
		rm -f "$f" "$f.sha256"
	done
fi

log "Selesai: $ARCHIVE ($(du -h "$ARCHIVE" | cut -f1); migrasi ${MIGRATION_VERSION:-?}, ${MIGRATION_COUNT:-?} file)"
