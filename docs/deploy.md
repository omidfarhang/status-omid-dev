# Build and deploy — Status

Operations guide for Status **1.7.3** (control plane and agents).

**Pipeline:** GitHub Actions builds images → GHCR → server `docker compose pull && up -d` → host nginx terminates TLS.

## Goals

| Goal | Approach |
|------|----------|
| No compile-on-server for production | Pull pre-built images |
| Main Compose on the control-plane host | [`deploy/docker-compose.yml`](../deploy/docker-compose.yml) |
| Optional agent Compose on remote hosts | [`deploy/agent/docker-compose.yml`](../deploy/agent/docker-compose.yml) |
| Publish HTTP only on localhost | `127.0.0.1:${APP_PORT:-8080}` |
| TLS at host nginx (main) | [`docs/nginx-reverse-proxy.conf.example`](nginx-reverse-proxy.conf.example) |
| TLS at host nginx (agent control) | [`docs/nginx-agent-control.conf.example`](nginx-agent-control.conf.example) |
| Optional fail2ban | [`docs/fail2ban/`](fail2ban/README.md) |
| Images on GHCR | `ghcr.io/omidfarhang/status-omid-dev/{server,agent}` |
| Deploy command | `git pull && docker compose pull && docker compose up -d` |

## Public hostname

Production origin: **`https://status.omid.dev`**. Override via `PUBLIC_URL` in `.env`.

## Main server (control plane)

### Compose

From the `deploy/` directory (or with `-f deploy/docker-compose.yml`):

| Service | Role |
|---------|------|
| `server` | API, WebSocket `/agent/ws`, admin UI, main status page |
| `postgres` | Optional (`--profile postgres`); shared store when `DATABASE_URL` points at it |

Default: **SQLite on the `status-data` named volume**. Publish **only** the app HTTP port to the host loopback:

```text
127.0.0.1:${APP_PORT:-8080} → container :8080
```

Do **not** put Caddy/Traefik TLS inside this app’s Compose. Host nginx terminates HTTPS for `status.omid.dev` and proxies to `APP_PORT`, including **WebSocket** upgrade headers for `/agent/ws`.

### CI → GHCR

Workflow: [`.github/workflows/ci.yml`](../.github/workflows/ci.yml)

- On push to `master`: build/push `beta` (+ short SHA)
- On tags `v*`: build/push `latest` + the version tag (e.g. `v1.7.3`) (+ short SHA)
- Pull requests run tests only (no push).
- Prefer **public** GHCR packages so the server can pull without a registry token. If private: `echo $TOKEN | docker login ghcr.io -u USER --password-stdin`.
- **Pin `IMAGE_TAG` in production** to a release tag (e.g. `v1.7.3`) or a short SHA. Floating `latest` / `beta` is fine for casual tracking; Compose falls back to `latest` only when unset.

Dockerfiles:

- [`deploy/Dockerfile.server`](../deploy/Dockerfile.server) — Node builds SPA → Go embeds `internal/ui/dist` → `status-server`
- [`deploy/agent/Dockerfile`](../deploy/agent/Dockerfile) — Go `status-agent` (optional status-page port 8090)

### Server deploy steps

**First time**

```bash
cd deploy
cp .env.example .env
# Complete the go-live checklist below, then:
./check-prod-ready.sh --strict
docker compose pull
docker compose up -d
# Point host nginx at 127.0.0.1:$APP_PORT — see nginx-reverse-proxy.conf.example
```

**After a release** — set `IMAGE_TAG` to the new version (or SHA), wait for Actions to finish, then:

```bash
cd deploy
git pull && docker compose pull && docker compose up -d
```

Compose marks `server` healthy only when `GET /healthz` reports `"db":"ok"`. Check with `docker compose ps`.

**Rollback** — re-pin `IMAGE_TAG` to the previous known-good tag (or SHA), then pull and recreate:

```bash
cd deploy
# e.g. IMAGE_TAG was v1.7.3 → set back to v1.7.2 in .env
# IMAGE_TAG=v1.5.7
docker compose pull && docker compose up -d
# HA: docker compose -f docker-compose.ha.yml pull && docker compose -f docker-compose.ha.yml up -d
```

Schema migrations are additive; rolling back the image does not undo DB columns. If a release required a one-way data change, restore from backup instead (see [Backup and restore](#backup-and-restore)).

### Go-live checklist (required)

Complete **all** of these before treating a single-node install as production. Skipping any of them is the main prod risk.

Run the automated gates from `deploy/` after filling `.env`:

```bash
./check-prod-ready.sh --strict   # fails if IMAGE_TAG floats, KEK empty, SETUP_TOKEN empty, etc.
```

| # | Must-do | How |
|---|---------|-----|
| 1 | **Pin images** | Set `IMAGE_TAG` to a release tag (e.g. `v1.7.3`) or CI short SHA — not floating `latest`/`beta` |
| 2 | **Encrypt secrets at rest** | `SECRETS_ENCRYPTION_KEY=$(openssl rand -base64 32)` in `.env`. Required when `PUBLIC_URL` is https (or `PRODUCTION=true`) — the process will not start without it; **back the key up with the DB** |
| 3 | **First-boot gate** | `SETUP_TOKEN=$(openssl rand -hex 24)` before first boot if `/admin/setup` is reachable; enter the same value on the setup form |
| 4 | **Loopback + TLS** | Keep Compose publish on `127.0.0.1:$APP_PORT`; terminate HTTPS at host nginx ([`nginx-reverse-proxy.conf.example`](nginx-reverse-proxy.conf.example)) |
| 5 | **Schedule backups** | SQLite: cron [`./backup-status-data.sh`](../deploy/backup-status-data.sh). Postgres: [`./backup-postgres.sh`](../deploy/backup-postgres.sh) plus media/`status-data`. Copy `.env` / KEK off-box; **test a restore once** — see [Backup and restore](#backup-and-restore) |
| 6 | **External monitor** | Probe `GET /healthz` and the public status URL from **outside** this host — see [External monitoring](#external-monitoring) |

Public origin: `PUBLIC_URL=https://…` (Secure cookies forced when the URL is https).
### Env

See [`deploy/.env.example`](../deploy/.env.example):

| Variable | Purpose |
|----------|---------|
| `APP_PORT` | Host port published to loopback (default `8080`) |
| `IMAGE_TAG` | GHCR tag: pin a version/`sha` in production; `latest` (tagged releases) or `beta` (`master`) for non-prod tracking. Compose default when unset: `latest` |
| `PUBLIC_URL` | `https://status.omid.dev` |
| `COOKIE_SECURE` | Session cookie `Secure` flag. When `PUBLIC_URL` is `https`, Secure is forced on if unset; `COOKIE_SECURE=false` is rejected (fail-closed). Use `false` only with an `http` `PUBLIC_URL` (local HTTP). |
| `SETUP_TOKEN` | Optional; when set, required to create the first admin |
| `SECRETS_ENCRYPTION_KEY` | **Required** when `PUBLIC_URL` is `https` or `PRODUCTION=true` (startup fails closed if empty). 32-byte KEK (`openssl rand -base64 32`) to envelope-encrypt TOTP secrets, agent `token_secret`, SSO credentials (OIDC client secret / SAML SP private key), and alert channel secrets (SMTP password, sensitive webhook headers, Telegram bot token, Slack/Discord/Teams webhook URLs, PagerDuty/Opsgenie keys, Pushover/ntfy tokens) at rest. All HA replicas must share the same key. Losing the key makes encrypted fields unreadable — back it up with the DB. Leave unset only for local/dev `http` (plaintext). |
| `PRODUCTION` | Optional; when `true`/`1`/`yes`, requires `SECRETS_ENCRYPTION_KEY` even with an `http` `PUBLIC_URL`. Prefer setting `PUBLIC_URL` to `https` instead. |
| `TRUSTED_PROXIES` | Comma-separated CIDRs (or bare IPs) of reverse proxies allowed to set `X-Forwarded-*` / `X-Real-IP`. Used for client IP (rate limits, logs), HSTS (`X-Forwarded-Proto`), and custom status-page host (`X-Forwarded-Host`). Default when unset: loopback + RFC1918 (`127.0.0.0/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`) so host nginx → Compose works. Set `none` to ignore all forwarded headers. Tighten if the app port is reachable beyond your edge proxy. |
| `RETENTION_DAYS` | Retention for raw results, `alert_events`, and resolved incidents (default `30`) |
| `DATA_DIR` / `DATABASE_URL` | Default SQLite at `/data/status.db`; set `postgres://…` (or `postgresql://…`) for Postgres. Prefer `sslmode=require` for external/managed Postgres; use `sslmode=disable` only for the in-Compose `postgres` service (no TLS). |
| `POSTGRES_PASSWORD` | **Required** when using the Compose `postgres` service / HA stack (no weak default). Generate a long random value. |
| `HA_ENABLED` | `true` for multi-replica main (Postgres required) |
| `INSTANCE_ID` | Optional replica identity (default: hostname) |

#### Choosing SQLite vs Postgres

| Use | When |
|-----|------|
| **SQLite (default)** | Single-node install, smallest footprint, no extra service |
| **Postgres** | Networked DB, or **required** for multi-replica HA (`HA_ENABLED`) |

Postgres via Compose:

```bash
cd deploy
# In .env: POSTGRES_PASSWORD=$(openssl rand -hex 24) and
# DATABASE_URL=postgres://status:${POSTGRES_PASSWORD}@postgres:5432/status?sslmode=disable
# (bundled postgres has no TLS). External/prod DSN example:
# DATABASE_URL=postgres://status:…@db.example:5432/status?sslmode=require
docker compose --profile postgres up -d
```

There is no automatic SQLite→Postgres data migration; pick the store before production data accumulates, or dump/restore yourself.

Open `/admin` on your control-plane URL to reach setup, sign-in, or the dashboard. Public status pages have no admin link.

On first boot, `/admin` redirects to `/admin/setup` (no pre-seeded password in Compose). Only one first admin can be created (atomic under concurrent requests). For internet-facing first boot, set `SETUP_TOKEN` in `.env` and enter the same value on the setup form; leave it unset for trusted local installs.

### High availability (multiple main replicas)

Requires **Postgres**. SQLite is rejected when `HA_ENABLED=true`.

| Concern | Behavior |
|---------|----------|
| Store | Shared Postgres (`DATABASE_URL`) |
| Media | Shared `status-data` volume at `/data` on every replica (`/data/media` branding uploads). Without it, logos/favicons uploaded on one replica are missing on the other. |
| Singleton workers | Postgres advisory-lock leader election; only the leader runs local checker, offline sweeper, retention prune, session cleanup |
| Sessions | Already in the DB — any replica can authenticate the same cookie (sticky sessions optional) |
| OIDC login | State/nonce rows live in Postgres (`oidc_login_states`) so IdP callbacks need not stick to the replica that started login |
| Secrets key | Same `SECRETS_ENCRYPTION_KEY` on every replica (required if any replica encrypts at rest) |
| Agent WebSocket | Each replica has its own hub; config mutations `NOTIFY` peers so every hub can push snapshots |
| Health | `GET /healthz` (or `/api/health`) pings the DB and returns `instance_id`, `leader`, `ha_enabled`, `db`; Compose `healthcheck` on each replica |

Compose example with two replicas:

```bash
cd deploy
# .env must set POSTGRES_PASSWORD and
# DATABASE_URL=postgres://status:…@postgres:5432/status?sslmode=disable
# (in-compose DB). For managed Postgres use sslmode=require.
# HA_ENABLED is forced true in docker-compose.ha.yml
docker compose -f docker-compose.ha.yml up -d
```

Replicas publish `127.0.0.1:8081` and `:8082` by default (`APP_PORT_1` / `APP_PORT_2`). Point host nginx at both — see [`docs/nginx-ha.conf.example`](nginx-ha.conf.example) (`ip_hash` keeps long-lived `/agent/ws` on one backend).

Env extras: `HA_ENABLED`, optional `INSTANCE_ID` (defaults to hostname).

**Do not** enable HA with SQLite or run two processes against the same SQLite file.

Leader election needs a **session-stable** Postgres connection (direct or session pooling). Transaction-mode PgBouncer can silently break advisory locks — use a direct DSN for HA replicas.

This Compose file is **process redundancy on one host** (two app containers + one Postgres). It is not multi-AZ HA: there is a single `status-pg` volume and no automatic DB failover.

### Nginx

Ship examples:

- Single node: [`docs/nginx-reverse-proxy.conf.example`](nginx-reverse-proxy.conf.example)
- HA: [`docs/nginx-ha.conf.example`](nginx-ha.conf.example)

- `upstream` → `127.0.0.1:8080` (or `APP_PORT`); HA uses multiple loopback ports
- `server_name status.omid.dev`
- Let’s Encrypt paths (commented placeholders)
- `proxy_http_version 1.1` + `Upgrade` / `Connection` for `/agent/ws`
- Long `proxy_read_timeout` for agent sockets
- Optional `limit_req` on `/api/public/` (zone `status_public_api`) as edge defense in depth; the Go app also rate-limits `/api/public/status` per IP — comment out `limit_req` if many clients share one egress IP
- Optional `limit_req` on `/api/login` and `/api/setup` (zone `status_auth`) as edge defense in depth; the Go app also rate-limits auth at 20/min/IP and locks accounts after repeated password failures
- Security headers on the HTTPS `server`: HSTS, CSP, `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, `Permissions-Policy` (the Go app also sets these for defense in depth; HSTS at nginx is authoritative at the edge)

### Fail2ban (optional)

Host fail2ban is optional defense in depth for internet-facing admin login. Prefer a jail on the **nginx access log** matching `POST /api/login` and `/api/setup` with status `401`/`403`/`429` — see [`docs/fail2ban/`](fail2ban/README.md). Do not ban on generic `/api/*` 401s (stale sessions) or public-status 429s. For vulnerability-scanner noise (`/.env`, `/wp-admin`, …), enable a stock nginx bot/search jail alongside the Status auth jail. If you filter Docker `auth_fail` lines instead, keep `TRUSTED_PROXIES` correct so the logged IP is the client, not loopback.

## Backup and restore

The default single-node store lives in the Docker named volume **`status-data`**, mounted at `/data` in the server container. That directory holds:

| Path | Contents |
|------|----------|
| `/data/status.db` (+ `-wal` / `-shm` if present) | SQLite database (checks, results, incidents, sessions, encrypted secrets, …) |
| `/data/media/` | Uploaded branding assets (`POST /api/media`) |

Also back up **`deploy/.env`** (or wherever you keep secrets): `SECRETS_ENCRYPTION_KEY`, `SETUP_TOKEN`, `POSTGRES_PASSWORD`, etc. The DB alone is not enough if the encryption key is lost.

| Store | What to back up |
|-------|-----------------|
| **SQLite** | `status-data` volume (DB + `media/`) via [`backup-status-data.sh`](../deploy/backup-status-data.sh) |
| **Postgres** | `pg_dump` via [`backup-postgres.sh`](../deploy/backup-postgres.sh) **plus** the `status-data` media tree (HA and single-node Postgres still store uploads under `/data/media`) |

### Backup (SQLite volume)

Prefer the helper (brief downtime for a consistent tar; prunes local archives to `KEEP`, default 14):

```bash
cd deploy
./backup-status-data.sh              # stop server → tar status-data → start server
# ./backup-status-data.sh --online   # no stop; sqlite3 .backup + media/
```

**Schedule it** (example: daily 03:15 UTC). Copy archives and `.env` off-box.

```cron
15 3 * * * cd /path/to/status-omid-dev/deploy && ./backup-status-data.sh >>backups/cron.log 2>&1
```

Manual equivalent of the default (offline) path:

```bash
cd deploy
mkdir -p backups
docker compose stop server

# Named volume is usually <compose-project>_status-data (confirm: docker volume ls)
VOL="$(docker volume ls -q --filter name=status-data | head -1)"
docker run --rm \
  -v "$VOL":/data:ro \
  -v "$(pwd)/backups:/backups" \
  alpine:3.20 \
  tar czf "/backups/status-data-$(date -u +%Y%m%dT%H%M%SZ).tar.gz" -C /data .

docker compose start server
```

Do not rely on a raw `cp` of `status.db` while the server is writing. Keep several dated archives off-box (object storage, another host). **Test a restore once** before go-live and periodically after.
### Restore (SQLite volume)

```bash
cd deploy
docker compose stop server

# Replace volume contents from an archive (destructive to current data)
RESTORE=./backups/status-data-YYYYMMDDThhmmssZ.tar.gz
VOL="$(docker volume ls -q --filter name=status-data | head -1)"
docker run --rm \
  -v "$VOL":/data \
  -v "$(pwd)/backups:/backups:ro" \
  alpine:3.20 \
  sh -c "rm -rf /data/..?* /data/.[!.]* /data/* 2>/dev/null; tar xzf /backups/$(basename "$RESTORE") -C /data"

# Ensure .env still has the same SECRETS_ENCRYPTION_KEY used when the backup was taken
docker compose start server
```

Confirm `GET /healthz` and the admin UI after restore. Agents re-sync over WS/HTTP; local agent DBs only need restore if you care about unacked offline results on that host.

### Backup (Postgres)

Prefer the helper (logical dump; prunes local archives to `KEEP`, default 14):

```bash
cd deploy
./backup-postgres.sh
# HA stack:
# COMPOSE_FILE=docker-compose.ha.yml ./backup-postgres.sh
# External managed DB (needs local pg_dump):
# DATABASE_URL='postgres://status:…@db.example:5432/status?sslmode=require' ./backup-postgres.sh
```

**Schedule it** (example: daily 03:30 UTC). Copy dumps, `.env`, and media off-box.

```cron
30 3 * * * cd /path/to/status-omid-dev/deploy && ./backup-postgres.sh >>backups/cron.log 2>&1
```

Manual equivalent against the Compose `postgres` service:

```bash
cd deploy
mkdir -p backups
docker compose --profile postgres exec -T postgres \
  pg_dump -U status -d status --no-owner --format=plain \
  | gzip -c >"backups/status-pg-$(date -u +%Y%m%dT%H%M%SZ).sql.gz"
# HA: docker compose -f docker-compose.ha.yml exec -T postgres …
```

Also archive media (Postgres does not store uploads):

```bash
VOL="$(docker volume ls -q --filter name=status-data | head -1)"
docker run --rm -v "$VOL":/data:ro -v "$(pwd)/backups:/backups" alpine:3.20 \
  tar czf "/backups/status-media-$(date -u +%Y%m%dT%H%M%SZ).tar.gz" -C /data media
```

Do **not** treat a raw copy of the `status-pg` data directory as a consistent backup while Postgres is running. Prefer `pg_dump` (or a filesystem snapshot with Postgres stopped / `pg_basebackup`).

### Restore (Postgres)

```bash
cd deploy
# Stop app containers so nothing writes during restore
docker compose --profile postgres stop server
# HA: docker compose -f docker-compose.ha.yml stop server1 server2

DUMP=./backups/status-pg-YYYYMMDDThhmmssZ.sql.gz
gunzip -c "$DUMP" | docker compose --profile postgres exec -T postgres \
  psql -U status -d status -v ON_ERROR_STOP=1
# HA: pipe into: docker compose -f docker-compose.ha.yml exec -T postgres psql …

# Optional: restore media into status-data (destructive to current /data/media)
# MEDIA=./backups/status-media-YYYYMMDDThhmmssZ.tar.gz
# VOL="$(docker volume ls -q --filter name=status-data | head -1)"
# docker run --rm -v "$VOL":/data -v "$(pwd)/backups:/backups:ro" alpine:3.20 \
#   sh -c 'rm -rf /data/media; tar xzf /backups/'"$(basename "$MEDIA")"' -C /data'

# Ensure .env still has the same SECRETS_ENCRYPTION_KEY and POSTGRES_PASSWORD
docker compose --profile postgres start server
# HA: docker compose -f docker-compose.ha.yml start server1 server2
```

For an **external** DSN, restore with local `psql` instead of `docker compose exec` (same dump file; use `sslmode=require` in the URL). Confirm `GET /healthz` afterward.

### External monitoring

`/healthz` is a **readiness** probe: it pings the database and returns HA leader metadata (`ok`, `db`, `leader`, `instance_id`). HTTP 503 means the process is up but the DB is unreachable. It is not a substitute for watching the public product.

From a checker **outside** this deployment (UptimeRobot, a second Status, cron + curl, etc.):

1. `https://status.omid.dev/healthz` — expect HTTP 200 and `"db":"ok"`
2. `https://status.omid.dev/` (or your public status page URL) — expect HTTP 200 and a sane body

Verify from another host once after go-live:

```bash
curl -fsS https://status.omid.dev/healthz | grep -q '"db":"ok"'
curl -fsS -o /dev/null -w '%{http_code}\n' https://status.omid.dev/
```

Alert on prolonged failure. Loopback probes from `./check-prod-ready.sh` are a sanity check only — they do **not** replace an external monitor.
## Agents (remote hosts)

Agents are **not** part of the main Compose stack on `status.omid.dev`. They run on other machines and dial out to main.

| Method | When |
|--------|------|
| **`docker run`** | Preferred when the host already runs Docker |
| **Docker Compose** | Optional; same image via [`deploy/agent/docker-compose.yml`](../deploy/agent/docker-compose.yml) |
| **Static binary + systemd** | Lightweight hosts; env depends on control direction (below) |

Control direction (set on the agent in admin UI):

| Mode | Agent env | Network |
|------|-----------|---------|
| **Main → agent** (default for new) | `STATUS_CONTROL_LISTEN` + `STATUS_TOKEN` | Control listener reachable from main; prefer TLS + `https://` `control_address` |
| **Agent → main** | `STATUS_URL` + `STATUS_TOKEN` | Outbound HTTPS/WSS to main (NAT-friendly) |

Set **exactly one** of `STATUS_CONTROL_LISTEN` or `STATUS_URL`.

Agent requirements:

- Persistent volume/dir for the **minimal local DB** (`DATA_DIR`, multi-hour replay)
- For agent→main: outbound HTTPS/WSS to main
- For main→agent: control listen port reachable from main (prefer loopback + TLS reverse proxy; set admin `control_address` to `https://…`)
- Publish the status port if the agent vhost should serve local status or redirect public visitors to main.
- ICMP may need `CAP_NET_RAW` / `setcap` (see below)

### `docker run` agent (preferred)

Main → agent (matches UI default). Host publish defaults to **loopback** (SSH tunnel, same-host main, or a local TLS proxy). Inside the container the process still listens on `0.0.0.0` so Docker port mapping works. Prefer terminating TLS on the host with [`nginx-agent-control.conf.example`](nginx-agent-control.conf.example) and setting the agent’s admin **control address** to `https://agent.example.com` (not the main `nginx-reverse-proxy.conf.example` / `status.omid.dev` vhost).

```bash
docker pull ghcr.io/omidfarhang/status-omid-dev/agent:latest && \
docker run --rm --user root --entrypoint chown \
  -v status-agent-data:/data \
  ghcr.io/omidfarhang/status-omid-dev/agent:latest 65534:65534 /data && \
docker run -d --restart unless-stopped \
  --name status-agent \
  -e STATUS_CONTROL_LISTEN=0.0.0.0:8091 \
  -e STATUS_TOKEN=... \
  -e DATA_DIR=/data \
  -e STATUS_RETENTION=24h \
  -p 127.0.0.1:8091:8091 \
  -p 127.0.0.1:8090:8090 \
  -v status-agent-data:/data \
  --cap-add=NET_RAW \
  ghcr.io/omidfarhang/status-omid-dev/agent:latest
```

The first `docker run` prepares the volume for `nobody` (UID and GID `65534`); the agent starts only if that step succeeds. If an existing agent already crash-loops on `/data/agent.db: permission denied`, repair its volume and restart it with the same token:

```bash
docker run --rm --user root --entrypoint chown \
  -v status-agent-data:/data \
  ghcr.io/omidfarhang/status-omid-dev/agent:latest -R 65534:65534 /data && \
docker restart status-agent
```

To expose the control port on a reachable interface (firewall to main only), change the publish to e.g. `-p 8091:8091`. Do not leave bare HTTP open on the public internet when you can put TLS in front instead.

Agent → main (NAT-friendly):

```bash
docker run --rm --user root --entrypoint chown \
  -v status-agent-data:/data \
  ghcr.io/omidfarhang/status-omid-dev/agent:latest 65534:65534 /data && \
docker run -d --restart unless-stopped \
  --name status-agent \
  -e STATUS_URL=https://status.omid.dev \
  -e STATUS_TOKEN=... \
  -e DATA_DIR=/data \
  -e STATUS_RETENTION=24h \
  -p 127.0.0.1:8090:8090 \
  -v status-agent-data:/data \
  --cap-add=NET_RAW \
  ghcr.io/omidfarhang/status-omid-dev/agent:latest
```

The UI install snippet already publishes `-p 127.0.0.1:8090:8090`. Keep the status listener on **`0.0.0.0:8090`** inside the container (Docker `-p` cannot reach a process bound only to `127.0.0.1`). Host publish stays loopback; [`nginx-agent-control.conf.example`](nginx-agent-control.conf.example) proxies `/` to that port on the same vhost as control.

### Docker Compose agent (optional)

When you add an agent, rotate its token, or open the update instructions for an outdated agent, the **Docker Compose** tab lets you preview and download `docker-compose.yml` and `.env`. Save both files in a dedicated directory on the agent host and follow the command in that tab. For an agent already managed by Compose, follow the instructions for your existing configuration so you keep its data volume.

To configure the repository templates by hand, run these steps on the **agent host**:

```bash
cd deploy/agent
cp .env.example .env
# pin IMAGE_TAG; set STATUS_TOKEN and either STATUS_URL or STATUS_CONTROL_LISTEN
docker compose pull
docker compose up -d
```

Files: [`deploy/agent/docker-compose.yml`](../deploy/agent/docker-compose.yml), [`deploy/agent/.env.example`](../deploy/agent/.env.example). Caps include `NET_RAW` for ICMP. Uncomment ports for main→agent control and/or the optional status page.

Both the repository template and the Compose file downloaded from Admin include an optional mount for [Host DNS servers](#host-dns-servers).

If you move an existing agent stack to this directory, carry over its current environment values and any Compose customizations. Use `docker compose ls` to find its project name and set `COMPOSE_PROJECT_NAME` in the new `.env` to that name (typically `deploy` for the old layout). This keeps the stack attached to its existing named volume.

### Binary + systemd

```bash
# After placing the binary:
sudo install -m 755 status-agent /usr/local/bin/status-agent
sudo setcap cap_net_raw+ep /usr/local/bin/status-agent   # optional, for ICMP
```

Environment: `STATUS_TOKEN`, plus either `STATUS_CONTROL_LISTEN` (main→agent; **prefer `127.0.0.1:8091`** behind a TLS reverse proxy, and set `control_address` to `https://…`) or `STATUS_URL` (agent→main); optional `DATA_DIR` (default `./agent-data`), optional `STATUS_RETENTION` (Go duration for local acked/unacked results, default/min `24h`, e.g. `48h`), optional `STATUS_LABELS` (JSON object reported on hello/heartbeat, e.g. `{"region":"eu"}`). Use `0.0.0.0:8091` only when intentionally exposing the control listener.

### Private agent health alerts

In Admin → Agents, open an agent and choose **Edit** (or **Health settings** for Local). Save the settings to enable health sampling. To receive notifications, use the settings shortcut or go to **Alerts → Rules** and create an **Agent health failure and recovery** rule for one agent or all agents. Select the existing channels you want to notify. Agent health alerts appear in Alerts → History and do not affect public status or check incidents.

Main sends a stopped-reporting alert after 60 seconds without contact, evaluated every 15 seconds. It sends a recovery when contact resumes. Agents that have never connected do not alert, and main cannot detect its own outage.

Upgrade main and the agents to a build that supports managed health settings. Once saved, settings sync through the normal agent connection; changing them needs no restart. The agent samples every 30 seconds from the same environment as its regular probes:

| Setting | What it measures |
|---------|------------------|
| DNS resolver | Leave blank to use the same system lookup path as ICMP hostname probes. Enter an IPv4 or IPv6 address to use a specific resolver instead. The test hostname defaults to `www.google.com`. |
| Outbound HTTPS | Defaults to the agent's HTTPS address for Main (or Main's public URL for main→agent) and `https://www.google.com/` for Local. Supply an HTTPS URL if Main has no HTTPS address or you want a different target. Requires a 2xx response and valid TLS; does not follow redirects. |
| Gateway ping | Pings the configured IPv4 or IPv6 address. Native Linux agents detect default gateways when blank. For a link-local IPv6 address, include the interface (e.g. `fe80::1%eth0`). Gateway results help diagnose DNS or HTTPS failures and do not open a separate alert. |
| Alert failure thresholds | Set DNS and outbound HTTPS separately to 1–30 consecutive failed samples. Each defaults to 3. A successful or unavailable result breaks the failure streak; a successful result also recovers an open alert. |
| Resource scope | Select Host for a native Linux process or Container for a Linux container. Memory and CPU use Linux pressure stall information (PSI); container pressure requires readable cgroup v2 metrics. Memory alerts at 10% stall time and CPU at 20%, using the one-minute average for five consecutive samples. |
| Filesystems | With a scope selected, list up to 16 absolute paths separated by commas (e.g. `/data,/`). Each monitored path alerts with less than 10% space available to an unprivileged process. Container paths refer to mounts visible inside the container. |

If your Compose deployment used health environment variables, copy those settings into the admin UI before recreating the containers with the updated Compose files. You can then remove the old variables from the deployment's environment file. Previously saved per-agent channel selections in the admin UI are migrated to alert rules.

On a Docker Compose network, the default DNS probe may report Docker’s DNS forwarder at `127.0.0.11`. When Docker publishes the upstream addresses in the `# ExtServers:` line of the container’s `/etc/resolv.conf`, the health page lists those addresses separately. The probe still tests DNS through the forwarder. To probe a particular upstream server directly, set its address in **Health settings → DNS resolver**.

#### Host DNS servers

With main and the agent on v1.7.2 or later, Agent Health can show **Host DNS servers** alongside **Docker DNS forwarder** (`127.0.0.11`) and **Upstream DNS servers** (for example, the `systemd-resolved` stub at `127.0.0.53`). Update main before updating agents. The host list is for reference; the probe still uses the agent's configured resolver.

1. On the agent host, confirm `/run/systemd/resolve/resolv.conf` is a readable file: `test -f /run/systemd/resolve/resolv.conf && test -r /run/systemd/resolve/resolv.conf`. If the file is absent, leave the mount disabled.
2. Under the `agent` service's existing `volumes:` list, uncomment the line below. If you have an older Compose file, add the line and keep the existing data volume.

   ```yaml
   - /run/systemd/resolve/resolv.conf:/run/status-host-resolv.conf:ro
   ```

3. From the agent's Compose directory, run `docker compose up -d agent`. For a container named `status-agent`, verify the file is visible with `docker exec status-agent cat /run/status-host-resolv.conf`. Wait for the next health sample, then look for **Host DNS servers** in Admin → Agents → Health.

With Docker Run, use `--mount type=bind,source=/run/systemd/resolve/resolv.conf,target=/run/status-host-resolv.conf,readonly`. Native agents using `systemd-resolved` read the host file directly when available.

#### Gateway detection

For Docker agents, set **Gateway address** in Health settings to an address reachable from the container. To find the host’s default gateways, run `ip -4 route show default` and `ip -6 route show default` on the agent host. If you leave the field blank, the default Docker deployment shows the gateway check as unavailable. A host’s link-local IPv6 gateway typically requires a native agent or host networking; the ping uses the agent’s own network namespace.

If an older Compose file fails to start with a mount error for `/proc/1/net/route` or `/proc/1/net/ipv6_route`, remove the entire bind mount entries for those files and run `docker compose up -d`. Keep the existing data volume and token.

For a custom Docker deployment that needs default gateway discovery, export the host’s `/proc/net/route` or `/proc/net/ipv6_route` to readable regular files on the host. Bind-mount the exported files read-only at `/run/status-host-route` and `/run/status-host-ipv6-route`, respectively. Create the files before starting Docker, omit IPv6 if unavailable, and refresh the files in place when routes change. Do not bind-mount the live procfs files directly.

Main sends one failure and one recovery per agent condition and channel for each episode. Missing, unsupported, or stale metrics leave the previous episode open until a healthy sample arrives. Check alert rules and check mute windows apply to checks only.

Health sampling also feeds the authenticated Agents pages, even when no alert channels are selected. The inventory highlights conditions that need attention. Each agent detail has separate resource and connectivity charts, each with a time range from 2 minutes to 24 hours. The page also shows the latest 20 connectivity failures within the retained 24-hour history, with reasons when the agent reports them. Host CPU is shown as a share of total CPU capacity. Container CPU is shown relative to one core and may exceed 100%; container RAM and swap use readable cgroup v2 counters. Older agents may report only probe and alert states until upgraded.

### ICMP / `setcap`

ICMP checks often need raw sockets. Without capability, the probe returns a clear error in the result message; **HTTP, TCP, DNS, and SSL checks keep working**.

| Install | How |
|---------|-----|
| Binary on Linux | `sudo setcap cap_net_raw+ep /usr/local/bin/status-agent` |
| Docker | `--cap-add=NET_RAW` (the agent image also attempts `setcap` at build time) |

Re-run `setcap` after replacing the binary.

## Agent-local status page

- Disabled by default; enable under **Admin → Agents → (agent) → Status page**.
- Config (listen address, title, visible checks) is pushed in the agent config snapshot.
- When enabled, the agent serves a **read-only** HTML page at `/` and JSON at `/api/status` from its local DB only — no enrollment tokens or control APIs.
- When disabled, the agent uses the same listener to temporarily redirect visitors to the main public status page. It caches the public URL from main's config snapshot (Settings → Public URL, defaulting to main's `PUBLIC_URL`). An outbound agent falls back to `STATUS_URL` before it receives a public URL. An inbound agent with no cached URL starts redirecting after its first sync.
- Same host as control: listen **`0.0.0.0:8090`** in agent config, host publish `127.0.0.1:8090:8090`, and use [`nginx-agent-control.conf.example`](nginx-agent-control.conf.example) (`/` → agent status listener, `/control/*` → control). The proxy needs no redirect URL.
- Not a substitute for the main public page at `/` on the control plane.

## Local development

```bash
make dev            # air (Go) + Vite HMR — use http://127.0.0.1:5173
make build          # SPA + server + agent (one-shot)
make run            # DATA_DIR=./data ./bin/status-server (no watch)
make test
```

Optional: build images locally with `docker build -f deploy/Dockerfile.server .` for iteration. Production path remains **pull from GHCR**.

## Explicit non-goals for deploy (1.7.3)

- Auto-SSH deploy from Actions (manual pull/up on the server)
- TLS certificates managed inside this app’s Compose
- Building production images on the application server
- Bundling remote agents into the main host’s Compose file
- Built-in SQLite→Postgres migration tooling

## Related docs

- [Architecture](architecture.md) — runtime components and agent protocol
- [PRD](prd.md) — product goals and constraints
- [Features](features.md) — 1.7.3 vs deferred capabilities
- [Fail2ban](fail2ban/README.md) — optional host bans for admin auth spraying
- [SECURITY.md](../SECURITY.md) — reporting and operator hardening tips
