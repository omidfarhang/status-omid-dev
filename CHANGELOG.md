# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html) once tagged releases are cut.

## [Unreleased]

### Added

- `http_chain` check type: ordered multi-step HTTP requests with assert + extract (`{{vars}}`), shared sandboxed runner on main local checker and agents, chain editor and per-step results in admin UI
- Optional Postgres main store via `DATABASE_URL` (`postgres://` / `postgresql://`), dual-driver migrations, and Compose `--profile postgres`
- Distributed main HA: `HA_ENABLED` + Postgres advisory-lock leader election, config `NOTIFY` fan-out, `/healthz`, `deploy/docker-compose.ha.yml`, nginx HA example
- Repository community docs: CONTRIBUTING, SECURITY, CODE_OF_CONDUCT, SUPPORT, LICENSE (MIT), issue/PR templates
- Expanded root README (features, quick start, deploy, layout)

### Changed

- Product docs under `docs/` (PRD, features, architecture, user stories, UI sitemap, deploy, index) describe the shipped system instead of a pre-implementation baseline
- SQLite remains the default single-node store; agent local DB stays SQLite-only; HA mode requires Postgres

## Earlier history

Prior work landed on `master` before this changelog was introduced, including (non-exhaustive):

- Control plane with SQLite, admin auth bootstrap, embedded React SPA
- HTTP/TCP/ICMP/DNS/SSL probes, local agent, remote agents (WS + HTTP replay)
- Agent-to-agent reachability, JSON path HTTP checks, SSL warn as degraded
- Incidents, SMTP/webhook alerts, mute, overview charts, public status page
- Agent-local status page, Docker/Compose, GHCR CI, nginx example
- Password change, settings, retention prune, rate limits, install docs

See `git log` for the full commit history.
