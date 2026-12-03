# Architecture — Status

High-level system design for the control plane, agents, hybrid protocol, and data model. This describes the **running system** in this repository—not a speculative design sketch.

Code map:

| Area | Location |
|------|----------|
| Main entry | `cmd/server` |
| Agent entry | `cmd/agent` |
| HTTP API, auth, UI routes | `internal/api`, `internal/auth`, `internal/ui` |
| Store + migrations | `internal/store`, `internal/db/migrations` |
| Probes (incl. HTTP chain) | `internal/probes` |
| Scheduler / incidents / offline / retention | `internal/scheduler` |
| Alerts | `internal/alerts` |
| Agent WS hub + local checker | `internal/agentws`, `internal/localagent` |
| HA leader election + config bus | `internal/ha` |
| Remote agent | `agent/client`, `agent/runner`, `agent/store`, `agent/statuspage` |

## System overview

```mermaid
flowchart TB
  subgraph mainNode [Main Server]
    UI[Web UI]
    API[Control API]
    Scheduler[Scheduler / state machine]
    LocalAgent[Local checker]
    DB[(SQLite or Postgres)]
    MainStatus[Main status page]
    UI --> API
    API --> Scheduler
    API --> DB
    Scheduler --> LocalAgent
    Scheduler --> DB
    MainStatus --> DB
  end

  subgraph remote [Remote hosts]
    AgentA[Agent A]
    AgentADB[(Agent A local DB)]
    AgentB[Agent B]
    AgentBDB[(Agent B local DB)]
    AgentAStatus[Optional A status page]
    AgentA --- AgentADB
    AgentB --- AgentBDB
    AgentAStatus --> AgentADB
  end

  AgentA -->|"WS preferred / HTTP fallback"| API
  AgentB -->|"WS preferred / HTTP fallback"| API
  AgentA -->|"agent-to-agent probe"| AgentB
  AgentA --> TargetsA[Other targets near A]
  AgentB --> TargetsB[Other targets near B]
  LocalAgent --> TargetsLocal[Targets from main]
```

## Components

| Component | Role |
|-----------|------|
| **Web UI** | Admin dashboard; define monitors; assign to agents; agent-to-agent checks; alerts; status pages |
| **Control API** | REST (and WebSocket) surface for UI and agents |
| **Scheduler / state machine** | Evaluates results, opens/closes incidents, triggers alerts, tracks agent liveness |
| **Local checker** | Built-in agent on main; runs assigned checks without a separate process |
| **Remote agent** | Outbound client on other hosts; executes probes; durable local DB; optional local status page |
| **Main database** | Source of truth for config; results, incidents, alert history (SQLite default, optional Postgres) |
| **Agent local database** | Minimal durable store: cached assigned config, pending/sent results, local view for optional status page |

## Trust and network model

- Main is the **source of truth** for check definitions and alert config; agents store a **cache** of their assigned config plus local results.
- Agents authenticate with enrollment tokens; they never accept inbound **control** connections from main.
- Agents always initiate outbound **control** connections to main (works behind NAT and most firewalls).
- Main public status page is unauthenticated read-only; admin UI requires session auth.
- Local password login can require a second factor (TOTP and/or WebAuthn passkey) when enrolled; SSO sessions rely on the IdP.
- An agent may optionally expose an inbound **read-only status page** (disabled by default). That is not a control channel.

## Hybrid agent protocol with fallback

### Preferred path (WebSocket)

1. Agent connects outbound to main at `/agent/ws` with enrollment credentials.
2. Main pushes check config snapshots and incremental updates.
3. Agent streams heartbeats and check results on the same socket.

**Latency target:** config changes visible to the agent in under 5 seconds when the socket is healthy.

### Fallback path (HTTP)

Used when WebSocket cannot be established or is unstable (proxy issues, reconnect storms):

1. Agent `GET /agent/config?since=...` on an interval (default 30–60 seconds).
2. Agent `POST /agent/results` with batched results.
3. Agent `POST /agent/heartbeat`.
4. Same bearer enrollment token as the WebSocket path.

**Latency target:** config propagation ≤ 60 seconds on the poll interval.

### Protocol rules

| Rule | Detail |
|------|--------|
| Outbound-only | Agents initiate all connections |
| Versioned config | `config_version`; on change, agent applies a full snapshot |
| Idempotent results | Dedupe by result UUID or `(check_id, agent_id, checked_at)` |
| Offline behavior | Checks assigned only to an offline agent become `unknown` after a grace period; multi-agent checks continue on remaining agents |
| Durable result store | Agent writes every result to a local minimal DB (not only memory); default retention ≥ 24h (configurable, enough for multi-hour main outages) |
| Result replay | While main is unreachable, agent keeps scheduling checks; on reconnect, uploads unsent results in chronological batches with idempotent IDs |

### Message kinds

**Main → agent**

- `config_snapshot` — full assigned check set + version
- `config_updated` — hint to apply new snapshot
- `ping` / keepalive

**Agent → main**

- `hello` — agent id, version, labels/capabilities
- `heartbeat` — liveness timestamp
- `result` — check outcome (success/fail, latency, message, checked_at)
- `ack` — confirmation of applied config version

## Check execution model

1. Admin creates a check on main and assigns it to **one or more** agents (including local).
2. Scheduler/config publisher includes the check in each assignee’s config version.
3. Agent persists the assigned config in its local DB and runs the probe on its interval.
4. Agent writes each result to the local DB, then reports to main (or queues if disconnected).
5. After N consecutive failures (threshold), **main** marks DOWN and opens an incident.
6. On recovery (success meeting recovery rules), main resolves the incident and may fire recovery alerts.

Main owns incident and alert decisions for the global view so multi-agent state stays consistent. An agent’s optional status page may show a simplified local view derived only from what that agent has stored.

### Agent-to-agent monitoring

Configured entirely on main:

1. Each agent has a **probe address** (host and optional ports) registered or edited by the admin—the address other agents use to reach it.
2. Admin creates an **agent reachability** check: choose **source** agent(s) and a **target** agent, plus probe method (ICMP, TCP port, or HTTP URL derived from the target’s probe settings).
3. Source agents receive the check like any other assignment and probe the target’s address.
4. Results mean “can agent A see/reach agent B?” and appear on main with the same incident/alert machinery.

This does not require agents to open a control API to each other—only the same probe types used for ordinary hosts.

### Agent local database

| Concern | Behavior |
|---------|----------|
| Technology | SQLite beside the agent process (`agent/store`) |
| Contents | Assigned config snapshot/version, result rows (sent + pending), optional local status settings |
| Retention | Default ≥ 24 hours (`STATUS_RETENTION`); prune after successful ack from main and/or by age |
| Disconnect behavior | Keep running checks for the full retention window; do not drop in-memory-only |
| Reconnect | Batch upload pending results; main dedupes by result id |

### Status pages

| Page | Where | Default | Data source |
|------|-------|---------|-------------|
| Main status pages | Main server at **`/`** (default) and **`/s/{slug}`**; optional custom Host | Configured by admin | Main DB (global) |
| Admin UI | Main server at **`/admin/*`** | Auth required | Main DB |
| Agent status page | Each agent | **Disabled** | That agent’s local DB only |

Main public pages are GitHub Status–like (components, day history, past incidents)—see [ui-sitemap.md](ui-sitemap.md). Enabling an agent status page is an admin opt-in pushed in config: listen address/port, title, which of *this agent’s* checks to show.

## Data model

Logical entities (see `internal/db/migrations` for schema):

| Entity | Purpose |
|--------|---------|
| `users` | Accounts with `role` (admin/viewer), local and/or SSO identity |
| `teams` / `team_members` | Optional ownership groups; `team_id` on checks/agents for ACL |
| `agents` | id, name, token_hash, labels, last_seen, version, online state, probe_address |
| `checks` | type, config JSON, interval, timeout, retries, thresholds; agent-reachability stores target_agent_id + probe method |
| `check_assignments` | check_id ↔ agent_id (source agents for execution) |
| `results` | Time-series outcomes; retain raw for N days (`RETENTION_DAYS`) |
| `incidents` | check_id, opened_at, resolved_at, status, summary |
| `maintenance_windows` / `maintenance_window_checks` | Scheduled one-shot or recurring windows; empty check set = all checks; coexists with `checks.mute_until` |
| `alert_channels` | SMTP, webhook endpoints |
| `alert_rules` | What triggers which channel |
| `alert_events` | Sent/attempted notifications for audit and dedupe |
| `status_page` | Public page rows (slug, default flag, optional custom_host, branding, settings) |
| `status_page_checks` | Which checks appear on each public page |
| Agent status-page config | Per-agent: enabled (default false), bind, title, visible check ids—pushed in agent config snapshot |

**On each agent (local DB):** config meta, assigned checks, results (with acked/pending), optional local status settings.

## Deployment

Full detail: [deploy.md](deploy.md).

| Artifact | How it runs |
|----------|-------------|
| **Main** | Docker Compose on the status host; image from GHCR (CI on `master`); publish `127.0.0.1:${APP_PORT:-8080}`; **host nginx** terminates TLS for `status.omid.dev` and proxies HTTP + WebSocket |
| **Agent** | Separate hosts: GHCR `agent` image via `docker run` (optional `deploy/docker-compose.agent.yml`) or static binary + systemd; env `STATUS_URL` + `STATUS_TOKEN`; local data dir for SQLite; optional status-page listen when enabled |
| **CI** | GitHub Actions builds/pushes `ghcr.io/omidfarhang/status-omid-dev/server` and `.../agent`; server deploy is `git pull && docker compose pull && docker compose up -d` (no on-server `--build`) |

Main defaults to a SQLite volume; set `DATABASE_URL=postgres://…` (optional Compose `postgres` profile) for Postgres. Agent volume remains a minimal local SQLite DB.

### High availability

Multiple main replicas share **Postgres** (`HA_ENABLED=true`). SQLite is single-node only.

| Piece | Behavior |
|-------|----------|
| HTTP / agent API / WS | Every replica serves traffic behind a load balancer |
| Leader election | Session-scoped Postgres advisory lock (`internal/ha`); only the leader runs local checker, offline sweeper, retention, session cleanup |
| Sessions | Stored in Postgres — shared across replicas without sticky cookies (sticky still helps long-lived `/agent/ws`) |
| Config fan-out | Mutating replica `NOTIFY`s peers; each hub pushes snapshots to agents connected to that replica |
| Health | `GET /healthz` reports `instance_id` and whether this process is leader |

See [deploy.md](deploy.md) and `deploy/docker-compose.ha.yml`.

### ICMP note

Remote (and local) ICMP checks may require:

```bash
sudo setcap cap_net_raw+ep /usr/local/bin/status-agent
```

HTTP, TCP, DNS, and SSL must work without this capability.

## Security considerations

- Hash enrollment tokens at rest; show plaintext token only at creation/rotation.
- Do not log tokens, SMTP passwords, or webhook secrets.
- Assume private network or TLS at the edge; prefer HTTPS URLs for agents in production.
- Rate-limit agent and login endpoints to reduce abuse.
- Agent status page: off by default; when enabled, expose only read-only status; do not serve admin APIs or tokens on that listener.

## Future architecture (out of 1.0.0)

- First-class chat integrations beyond webhooks
- Horizontal result storage (object store / TSDB) for very long retention

## Related docs

- [PRD](prd.md)
- [Feature list](features.md)
- [User stories](user-stories.md)
- [UI sitemap](ui-sitemap.md)
- [Build and deploy](deploy.md)
