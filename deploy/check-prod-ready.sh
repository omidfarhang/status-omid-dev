#!/usr/bin/env bash
# Validate deploy/.env against the single-node production go-live checklist.
# Usage (from deploy/): ./check-prod-ready.sh [.env]
# Exit 0 only when required checks pass. Warnings do not fail the script unless
# --strict is passed (then SETUP_TOKEN empty also fails).

set -euo pipefail

STRICT=0
ENV_FILE=".env"

usage() {
  cat <<'EOF'
Usage: ./check-prod-ready.sh [--strict] [.env]

Checks IMAGE_TAG pin, SECRETS_ENCRYPTION_KEY, PUBLIC_URL https, loopback
publish in docker-compose.yml, and (with --strict) SETUP_TOKEN.

Optional: if the stack is up, probes loopback GET /healthz.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --strict) STRICT=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) ENV_FILE="$1"; shift ;;
  esac
done

ROOT="$(cd "$(dirname "$0")" && pwd)"

# Resolve env path before cd so callers can pass repo-relative paths.
if [[ "$ENV_FILE" != /* ]]; then
  if [[ -f "$ENV_FILE" ]]; then
    ENV_FILE="$(cd "$(dirname "$ENV_FILE")" && pwd)/$(basename "$ENV_FILE")"
  elif [[ -f "$ROOT/$ENV_FILE" ]]; then
    ENV_FILE="$ROOT/$ENV_FILE"
  fi
fi

cd "$ROOT"

if [[ ! -f "$ENV_FILE" ]]; then
  echo "FAIL: missing $ENV_FILE (copy .env.example → .env and fill production values)"
  exit 1
fi

# shellcheck disable=SC1090
set -a
# shellcheck source=/dev/null
source "$ENV_FILE"
set +a

fail=0
warn=0

pass() { echo "OK:   $*"; }
warn_msg() { echo "WARN: $*"; warn=$((warn + 1)); }
fail_msg() { echo "FAIL: $*"; fail=$((fail + 1)); }

# 1. Pin IMAGE_TAG
tag="${IMAGE_TAG:-}"
if [[ -z "$tag" ]]; then
  fail_msg "IMAGE_TAG is unset (Compose would fall back to floating 'latest')"
elif [[ "$tag" == "latest" || "$tag" == "beta" ]]; then
  fail_msg "IMAGE_TAG=$tag is floating — pin a release tag (e.g. v1.3.0) or CI short SHA"
else
  pass "IMAGE_TAG=$tag (pinned)"
fi

# 2. SECRETS_ENCRYPTION_KEY (KEK)
kek="${SECRETS_ENCRYPTION_KEY:-}"
if [[ -z "$kek" ]]; then
  fail_msg "SECRETS_ENCRYPTION_KEY is empty — generate with: openssl rand -base64 32"
else
  if decoded="$(printf '%s' "$kek" | base64 -d 2>/dev/null | wc -c | tr -d ' ')"; then
    if [[ "$decoded" -eq 32 ]]; then
      pass "SECRETS_ENCRYPTION_KEY is set (32-byte key)"
    else
      fail_msg "SECRETS_ENCRYPTION_KEY decodes to $decoded bytes (need 32)"
    fi
  else
    fail_msg "SECRETS_ENCRYPTION_KEY is not valid base64"
  fi
fi

# 3. SETUP_TOKEN
setup="${SETUP_TOKEN:-}"
if [[ -z "$setup" ]]; then
  msg="SETUP_TOKEN is unset — required if /admin/setup is reachable before first admin exists"
  if [[ "$STRICT" -eq 1 ]]; then
    fail_msg "$msg"
  else
    warn_msg "$msg (pass --strict to require it)"
  fi
else
  pass "SETUP_TOKEN is set"
fi

# 4. PUBLIC_URL https + loopback publish
pub="${PUBLIC_URL:-}"
case "$pub" in
  https://*) pass "PUBLIC_URL=$pub" ;;
  http://*)
    fail_msg "PUBLIC_URL=$pub is http — production should use https behind host TLS"
    ;;
  *)
    fail_msg "PUBLIC_URL is missing or not an http(s) URL"
    ;;
esac

if grep -qE '127\.0\.0\.1:\$\{APP_PORT' docker-compose.yml 2>/dev/null; then
  pass "docker-compose.yml publishes on 127.0.0.1 (loopback + host nginx TLS)"
else
  fail_msg "docker-compose.yml does not bind 127.0.0.1:\${APP_PORT} — do not expose the app port publicly"
fi

# 5 / 6. Soft reminders (operator must schedule backups + external monitor)
pass "Reminder: schedule ./backup-status-data.sh (and back up .env / KEK); test a restore once"
pass "Reminder: external uptime on /healthz and the public status URL (outside this host)"

# Optional live probe
port="${APP_PORT:-8080}"
if command -v curl >/dev/null 2>&1; then
  if code="$(curl -sS -o /tmp/status-healthz.$$ -w '%{http_code}' --connect-timeout 2 "http://127.0.0.1:${port}/healthz" 2>/dev/null || true)"; then
    if [[ "$code" == "200" ]]; then
      if grep -q '"db":"ok"' /tmp/status-healthz.$$ 2>/dev/null; then
        pass "Loopback /healthz → 200 and db=ok"
      else
        warn_msg "Loopback /healthz → $code but body missing db=ok (see /tmp/status-healthz.$$)"
      fi
    elif [[ -n "$code" && "$code" != "000" ]]; then
      warn_msg "Loopback /healthz → HTTP $code (stack may be down or still starting)"
    else
      warn_msg "Could not reach http://127.0.0.1:${port}/healthz (is compose up?)"
    fi
  fi
  rm -f /tmp/status-healthz.$$
fi

echo
if [[ "$fail" -gt 0 ]]; then
  echo "Production checklist: $fail failure(s), $warn warning(s). Fix FAILs before go-live."
  exit 1
fi
echo "Production checklist: required checks passed ($warn warning(s))."
exit 0
