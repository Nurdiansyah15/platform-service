#!/usr/bin/env bash
# Helper bersama untuk data-backup.sh dan data-restore.sh. Jangan dijalankan langsung.
#
# Target:
#   dev  -> docker-compose.dev.yml  + .env
#   prod -> docker-compose.prod.yml + .env.prod
#
# Backup bersifat LOGIS (pg_dump), bukan salinan folder data PostgreSQL, sehingga arsip dari
# target mana pun dapat di-restore ke target mana pun tanpa bergantung pada password DB,
# named volume vs bind mount, atau UID file.
#
# Data yang TIDAK ada di arsip ini dan harus cocok dengan DB yang di-restore:
#   - keystore JWT (PROD_DATA_DIR/keys)         → backup infra (terenkripsi)
#   - WEBHOOK_SECRET_KEY & MAIL_SECRET_KEY      → .env.prod di backup infra

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

die() { echo "ERROR: $*" >&2; exit 1; }
log() { echo "==> $*"; }

resolve_target() {
	local target="$1" compose_file
	case "$target" in
		dev)
			ENV_FILE="$ROOT_DIR/.env"
			compose_file="$ROOT_DIR/docker-compose.dev.yml"
			;;
		prod)
			ENV_FILE="$ROOT_DIR/.env.prod"
			compose_file="$ROOT_DIR/docker-compose.prod.yml"
			;;
		*) die "target harus 'dev' atau 'prod' (dapat: '$target')" ;;
	esac
	TARGET="$target"
	[ -f "$ENV_FILE" ] || die "$ENV_FILE belum ada"
	COMPOSE=(docker compose --env-file "$ENV_FILE" -f "$compose_file")

	# Default sama dengan default di file compose.
	DB_USER="$(env_get DB_USER platform)"
	DB_NAME="$(env_get DB_NAME platform)"
}

# env_get VAR DEFAULT — baca satu variabel dari ENV_FILE tanpa men-source seluruh file.
env_get() {
	local raw
	raw="$(grep -E "^$1=" "$ENV_FILE" | tail -n1 | cut -d= -f2- || true)"
	raw="${raw%%[[:space:]]#*}"; raw="${raw%"${raw##*[![:space:]]}"}"
	raw="${raw%\"}"; raw="${raw#\"}"; raw="${raw%\'}"; raw="${raw#\'}"
	echo "${raw:-$2}"
}

service_running() {
	"${COMPOSE[@]}" ps --status running --services 2>/dev/null | grep -qx "$1"
}

# Nyalakan postgres (no-op bila sudah jalan). Service lain tidak disentuh.
ensure_postgres() {
	log "Pastikan postgres berjalan"
	"${COMPOSE[@]}" up -d --wait postgres
}

# psql / pg_* di dalam container postgres — lewat socket lokal (trust), tanpa password.
pg_exec() {
	"${COMPOSE[@]}" exec -T postgres "$@"
}

# Kembalikan kepemilikan file ke user asli bila dijalankan lewat sudo (mis. alias make=sudo make).
chown_to_caller() {
	if [ "$(id -u)" -eq 0 ] && [ -n "${SUDO_UID:-}" ]; then
		chown "$SUDO_UID:${SUDO_GID:-$SUDO_UID}" "$@"
	fi
}
