#!/usr/bin/env bash
# Restore arsip hasil data-backup.sh ke stack dev/prod. Env asal arsip boleh berbeda dengan
# target (mis. arsip prod -> dev): database dipetakan ke DB_NAME target dan objeknya dibuat ulang
# dengan owner DB_USER target.
#
# Langkah: verifikasi checksum & isi arsip -> konfirmasi -> backup pengaman kondisi target saat
# ini (label pre-restore) -> stop app/worker -> DROP + CREATE database lalu pg_restore ->
# start ulang app/worker.
#
# PENTING: database menyimpan kunci publik JWT, secret webhook terenkripsi, dan antrean email
# terenkripsi. Agar tetap berfungsi setelah restore, target harus memakai keystore
# (PROD_DATA_DIR/keys), WEBHOOK_SECRET_KEY, dan MAIL_SECRET_KEY yang sama dengan sumber arsip
# (dipulihkan dari backup infra).
#
# Pemakaian:
#   scripts/data-restore.sh <dev|prod> <arsip.tar.gz> [--yes] [--no-safety-backup]
#
#   --yes                lewati konfirmasi interaktif
#   --no-safety-backup   jangan buat backup pre-restore dari target sebelum ditimpa

source "$(dirname "${BASH_SOURCE[0]}")/data-common.sh"

[ $# -ge 2 ] || die "pemakaian: $0 <dev|prod> <arsip.tar.gz> [--yes] [--no-safety-backup]"
resolve_target "$1"
[ -f "$2" ] || die "arsip tidak ditemukan: $2"
ARCHIVE="$(cd "$(dirname "$2")" && pwd)/$(basename "$2")"
shift 2

ASSUME_YES=0
SAFETY_BACKUP=1
while [ $# -gt 0 ]; do
	case "$1" in
		--yes) ASSUME_YES=1; shift ;;
		--no-safety-backup) SAFETY_BACKUP=0; shift ;;
		*) die "opsi tidak dikenal: $1" ;;
	esac
done

if [ -f "$ARCHIVE.sha256" ]; then
	log "Verifikasi checksum"
	(cd "$(dirname "$ARCHIVE")" && sha256sum -c "$(basename "$ARCHIVE").sha256") || die "checksum tidak cocok"
else
	echo "PERINGATAN: $ARCHIVE.sha256 tidak ada, checksum dilewati"
fi

BACKUP_DIR="$ROOT_DIR/backups"
mkdir -p "$BACKUP_DIR"
WORK="$(mktemp -d "$BACKUP_DIR/.work-restore-${TARGET}.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT

log "Extract arsip"
tar -xzf "$ARCHIVE" -C "$WORK" || die "arsip rusak / tidak dapat dibaca"
[ -f "$WORK/manifest.json" ] && [ -s "$WORK/db.dump" ] \
	|| die "arsip tidak berisi manifest.json/db.dump — bukan hasil data-backup.sh?"

manifest_get() { grep -E "\"$1\"" "$WORK/manifest.json" | head -n1 | sed -E 's/.*: *"?([^",]*)"?,?$/\1/'; }
SRC_ENV="$(manifest_get source_env)"

echo
echo "Arsip     : $ARCHIVE"
echo "Asal      : env=$SRC_ENV, dibuat=$(manifest_get created_at), migrasi=$(manifest_get migration_version), commit=$(manifest_get git_commit)"
echo "Target    : $TARGET (DB '$DB_NAME')"
[ "$SAFETY_BACKUP" -eq 1 ] && echo "Pengaman  : kondisi $TARGET saat ini dicadangkan dulu ke backups/platform-$TARGET-pre-restore-*.tar.gz"
if [ -n "$SRC_ENV" ] && [ "$SRC_ENV" != "$TARGET" ]; then
	echo "CATATAN   : arsip dari env '$SRC_ENV' dipasang di '$TARGET'. Login dan webhook hanya berfungsi bila"
	echo "            keystore JWT, WEBHOOK_SECRET_KEY, dan MAIL_SECRET_KEY target sama dengan '$SRC_ENV'."
fi
echo
if [ "$ASSUME_YES" -eq 0 ]; then
	read -r -p "Data $TARGET akan DITIMPA. Ketik '$TARGET' untuk lanjut: " ans
	[ "$ans" = "$TARGET" ] || die "dibatalkan"
fi

ensure_postgres

if [ "$SAFETY_BACKUP" -eq 1 ]; then
	log "Backup pengaman kondisi $TARGET saat ini"
	"$ROOT_DIR/scripts/data-backup.sh" "$TARGET" --out "$BACKUP_DIR" --label pre-restore
fi

# Hentikan app/worker agar tidak ada tulisan ke DB selama restore.
STOPPED=()
for svc in app worker; do
	if service_running "$svc"; then STOPPED+=("$svc"); fi
done
on_exit() {
	local code=$?
	rm -rf "$WORK"
	if [ "${#STOPPED[@]}" -gt 0 ]; then
		log "Start ulang ${STOPPED[*]}"
		"${COMPOSE[@]}" start "${STOPPED[@]}" || true
	fi
	if [ "$code" -ne 0 ]; then
		echo "ERROR: restore gagal di tengah jalan — data $TARGET mungkin belum lengkap." >&2
		[ "$SAFETY_BACKUP" -eq 1 ] && echo "       Rollback: scripts/data-restore.sh $TARGET $(ls -1t "$BACKUP_DIR"/platform-"$TARGET"-pre-restore-*.tar.gz 2>/dev/null | head -n1) --no-safety-backup" >&2
	fi
}
trap on_exit EXIT
if [ "${#STOPPED[@]}" -gt 0 ]; then
	log "Stop ${STOPPED[*]}"
	"${COMPOSE[@]}" stop "${STOPPED[@]}"
fi

log "Buat ulang database '$DB_NAME'"
# Lewat stdin agar :"db" di-quote oleh psql.
printf 'DROP DATABASE IF EXISTS :"db" WITH (FORCE);\nCREATE DATABASE :"db" OWNER :"owner";\n' \
	| pg_exec psql -U "$DB_USER" -d postgres -v ON_ERROR_STOP=1 -v db="$DB_NAME" -v owner="$DB_USER" -q

log "pg_restore db.dump -> '$DB_NAME'"
pg_exec pg_restore -U "$DB_USER" -d "$DB_NAME" --no-owner --no-acl --exit-on-error --single-transaction \
	< "$WORK/db.dump"

log "Restore selesai. Jalankan migrasi bila arsip lebih lama dari kode: make ${TARGET}-migrate"
