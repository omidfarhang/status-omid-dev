# Status

Self-hosted uptime and network status monitoring. Run a **main** control plane on one server and **agents** on others; configure checks from main, and have agents ping, curl, and report back.

## Documentation

Requirements and design live under [`docs/`](docs/):

- [Docs index](docs/README.md)
- [Product requirements (PRD)](docs/prd.md)
- [Feature list](docs/features.md)
- [Architecture](docs/architecture.md)
- [User stories](docs/user-stories.md)
- [UI sitemap](docs/ui-sitemap.md)
- [Build and deploy](docs/deploy.md) — GHCR + Compose + host nginx

## Development (phase 2+)

```bash
make build          # builds SPA into internal/ui/dist, then server + agent
DATA_DIR=./data ./bin/status-server
# open http://localhost:8080/admin/setup — then create HTTP/TCP checks assigned to Local
```

The built-in local agent runs assigned checks inside the server process. Or `cd web && npm run dev` for Vite with `/api` proxied to `:8080`.

## Deploy (planned)

Production main under **https://status.omid.dev**: CI publishes images to GHCR; the server runs `docker compose pull && docker compose up -d`; host nginx terminates TLS to `127.0.0.1:${APP_PORT:-8080}`. Agents install separately on other hosts. Details: [docs/deploy.md](docs/deploy.md).
