#!/usr/bin/env bash
# Dump the Compose postgres service (or DATABASE_URL) to ./backups/.
# Also remind operators to keep deploy/.env (SECRETS_ENCRYPTION_KEY) and media/ off-box.
#
# Usage (from deploy/):
#   ./backup-postgres.sh                         # docker compose exec postgres pg_dump
#   COMPOSE_FILE=docker-compose.ha.yml ./backup-postgres.sh
#   DATABASE_URL='postgres://…' ./backup-postgres.sh   # external DSN (needs pg_dump locally)
#   KEEP=14 ./backup-postgres.sh                 # retain last N dumps (default 14)
#
# Cron example (daily 03:30 UTC):
#   30 3 * * * cd /path/to/status-omid-dev/deploy && ./backup-postgres.sh >>backups/cron.log 2>&1

set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
cd "$ROOT"

KEEP="${KEEP:-14}"
COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.yml}"
mkdir -p backups

stamp="$(date -u +%Y%m%dT%H%M%SZ)"
archive="backups/status-pg-${stamp}.sql.gz"

echo "Backing up Postgres → $archive"

if [[ -n "${DATABASE_URL:-}" ]] && ! docker compose -f "$COMPOSE_FILE" ps --status running -q postgres >/dev/null 2>&1; then
  # External / unmanaged DSN: require local pg_dump
  if ! command -v pg_dump >/dev/null 2>&1; then
    echo "ERROR: pg_dump not found and Compose postgres is not running" >&2
    exit 1
  fi
  pg_dump --no-owner --format=plain "$DATABASE_URL" | gzip -c >"$archive"
else
  if [[ ! -f "$COMPOSE_FILE" ]]; then
    echo "ERROR: missing $COMPOSE_FILE (set COMPOSE_FILE=…)" >&2
    exit 1
  fi
  cid="$(docker compose -f "$COMPOSE_FILE" ps -q postgres 2>/dev/null || true)"
  if [[ -z "$cid" ]]; then
    echo "ERROR: Compose postgres is not running (file=$COMPOSE_FILE). Start the stack or set DATABASE_URL." >&2
    exit 1
  fi
  docker compose -f "$COMPOSE_FILE" exec -T postgres \
    pg_dump -U status -d status --no-owner --format=plain \
    | gzip -c >"$archive"
fi

# Prune old dumps (status-pg-*.sql.gz only)
shopt -s nullglob
archives=(backups/status-pg-*.sql.gz)
if [[ ${#archives[@]} -gt "$KEEP" ]]; then
  mapfile -t sorted < <(printf '%s\n' "${archives[@]}" | sort -r)
  to_delete=("${sorted[@]:$KEEP}")
  if [[ ${#to_delete[@]} -gt 0 ]]; then
    echo "Pruning ${#to_delete[@]} old dump(s) (KEEP=$KEEP)"
    rm -f "${to_delete[@]}"
  fi
fi

bytes="$(wc -c <"$archive" | tr -d ' ')"
echo "OK: $archive ($bytes bytes)"
echo "Also back up .env / SECRETS_ENCRYPTION_KEY and the status-data media/ volume off-box."
echo "Test a restore periodically (see docs/deploy.md → Backup and restore)."
