#!/usr/bin/env bash
# Nightly Postgres backup for Pocket: one compressed custom-format dump per
# run, written atomically, checked, and pruned after RETENTION_DAYS.
#
# Config (from the environment, normally /etc/pocket/backup.env):
#   DATABASE_URL     postgres://user:pass@host:5432/pocket?sslmode=disable  (required)
#   BACKUP_DIR       where dumps go               (default /var/backups/pocket)
#   RETENTION_DAYS   delete dumps older than this (default 14)
#
# Restore steps are in ops/backup/README.md.
set -euo pipefail

: "${DATABASE_URL:?DATABASE_URL is not set}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/pocket}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"

case "$RETENTION_DAYS" in
  ''|*[!0-9]*) echo "RETENTION_DAYS must be a whole number, got '$RETENTION_DAYS'" >&2; exit 1 ;;
esac
if [ "$RETENTION_DAYS" -lt 1 ]; then
  echo "RETENTION_DAYS must be at least 1" >&2; exit 1
fi

umask 077
mkdir -p "$BACKUP_DIR"

stamp="$(date -u +%Y%m%dT%H%M%SZ)"
final="$BACKUP_DIR/pocket-$stamp.dump"
partial="$final.partial"
trap 'rm -f -- "$partial"' EXIT

# Custom format (-Fc) is compressed and lets pg_restore pick tables, run in
# parallel and recreate objects cleanly.
pg_dump --format=custom --no-owner --no-privileges --file="$partial" "$DATABASE_URL"

# A dump pg_restore can't list is not a backup.
pg_restore --list "$partial" > /dev/null

mv -- "$partial" "$final"
trap - EXIT
echo "backup written: $final ($(du -h -- "$final" | cut -f1))"

# Prune old dumps, but never the newest one, whatever its age.
find "$BACKUP_DIR" -maxdepth 1 -type f -name 'pocket-*.dump' -mtime "+$RETENTION_DAYS" \
  ! -samefile "$final" -print -delete
