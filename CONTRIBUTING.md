# Contributing to Status

Thanks for helping improve Status. This guide covers how to develop, test, and propose changes.

## Development setup

1. Install **Go** (version in [`go.mod`](go.mod)), **Node.js 22+**, and Make.
2. Clone the repo and build:

   ```bash
   make build
   make run
   ```

3. Open `http://localhost:8080/admin/setup` and create the admin account.
4. Optional UI hot reload: keep the server on `:8080`, then `cd web && npm install && npm run dev`.

Useful targets:

| Command | Purpose |
|---------|---------|
| `make build` | Build SPA into `internal/ui/dist`, then server + agent |
| `make run` | Build and run the server with `DATA_DIR=./data` |
| `make test` | `go test ./...` |
| `make test-web` | Vitest smoke for `web/src` helpers (`cd web && npm test`) |
| `make tidy` | `go mod tidy` |

Do not commit `bin/`, `data/`, `web/node_modules/`, or local `.env` files.

## Code style

- Match surrounding Go and TypeScript patterns; prefer small, focused changes.
- Keep comments short and only where intent is non-obvious.
- Redact secrets in logs; never log enrollment tokens or session cookies.
- Probe and agent protocol changes should include tests under `internal/` or `agent/` as appropriate.

## Pull requests

1. Fork (or branch from `master`) and keep commits focused.
2. Run `make test` (and exercise the UI path you touched) before opening a PR.
3. Describe **what** changed and **why**; link related issues.
4. For deploy/docs changes, update [`docs/deploy.md`](docs/deploy.md) or the README when behavior users rely on changes.
5. CI must pass (SPA build + SPA unit tests + Go tests). Image publish: `master` → `beta`, `v*` tags → `latest` (+ version).

## Issue reports

Include:

- Status version or git SHA / image tag
- Whether the issue is on **main**, **agent**, or both
- Steps to reproduce, expected vs actual behavior
- Relevant logs with secrets redacted

Security issues: do **not** open a public issue — see [SECURITY.md](SECURITY.md).

## Scope notes

The product is self-hosted and SQLite-first for single-node installs; Postgres + `HA_ENABLED` cover multi-replica main. Large new surfaces (native chat apps, multi-tenant billing) stay deferred — see [`docs/features.md`](docs/features.md). Propose large scope expansions as an issue first.

## License

By contributing, you agree that your contributions are licensed under the [MIT License](LICENSE).
