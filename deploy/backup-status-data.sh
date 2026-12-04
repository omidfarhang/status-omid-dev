#!/usr/bin/env bash
# Backup the Compose status-data volume (SQLite DB + media/) to ./backups/.
# Also remind operators to keep deploy/.env (SECRETS_ENCRYPTION_KEY) off-box.
#
# Usage (from deploy/):
#   ./backup-status-data.sh              # stop server briefly for a consistent tar
#   ./backup-status-data.sh --online     # no stop; uses sqlite3 .backup when available
#   KEEP=14 ./backup-status-data.sh      # retain last N archives (default 14)
#
# Cron example (daily 03:15 UTC, after cd to deploy/):
#   15 3 * * * cd /path/to/status-omid-dev/deploy && ./backup-status-data.sh >>backups/cron.log 2>&1

set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

ONLINE=0
if [[ "${1:-}" == "--online" ]]; then
  ONLINE=1
elif [[ -n "${1:-}" ]]; then
  echo "Usage: $0 [--online]" >&2
  exit 2
fi

KEEP="${KEEP:-14}"
mkdir -p backups

stamp="$(date -u +%Y%m%dT%H%M%SZ)"
archive="backups/status-data-${stamp}.tar.gz"

VOL="$(docker volume ls -q --filter name=status-data | head -1 || true)"
if [[ -z "$VOL" ]]; then
  echo "ERROR: no Docker volume matching name=status-data (is the stack created?)" >&2
  exit 1
fi

echo "Backing up volume $VOL → $archive"

if [[ "$ONLINE" -eq 0 ]]; then
  docker compose stop server
  cleanup() { docker compose start server; }
  trap cleanup EXIT

  docker run --rm \
    -v "$VOL":/data:ro \
    -v "$ROOT/backups:/backups" \
    alpine:3.20 \
    tar czf "/backups/$(basename "$archive")" -C /data .
else
  # Online: consistent DB via sqlite3 .backup, then tar db copy + media/
  tmp="backups/.online-${stamp}"
  mkdir -p "$tmp"
  docker run --rm \
    -v "$VOL":/data:ro \
    -v "$ROOT/$tmp:/out" \
    alpine:3.20 \
    sh -ec 'apk add --no-cache sqlite >/dev/null
      sqlite3 /data/status.db ".backup /out/status.db"
      if [ -d /data/media ]; then cp -a /data/media /out/media; fi'
  tar czf "$archive" -C "$tmp" .
  rm -rf "$tmp"
fi

# Prune old archives (status-data-*.tar.gz only)
shopt -s nullglob
archives=(backups/status-data-*.tar.gz)
if [[ ${#archives[@]} -gt "$KEEP" ]]; then
  # Sort by name (UTC stamps) descending; drop oldest beyond KEEP
  mapfile -t sorted < <(printf '%s\n' "${archives[@]}" | sort -r)
  to_delete=("${sorted[@]:$KEEP}")
  if [[ ${#to_delete[@]} -gt 0 ]]; then
    echo "Pruning ${#to_delete[@]} old archive(s) (KEEP=$KEEP)"
    rm -f "${to_delete[@]}"
  fi
fi

bytes="$(wc -c <"$archive" | tr -d ' ')"
echo "OK: $archive ($bytes bytes)"
echo "Also back up .env / SECRETS_ENCRYPTION_KEY off-box — the DB alone is not enough if the KEK is lost."
echo "Test a restore periodically (see docs/deploy.md → Backup and restore)."
