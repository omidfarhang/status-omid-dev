# Security Policy

## Supported versions

Security fixes are applied to the latest code on `master` and to the most recent tagged release when practical. Older tags and unmaintained forks are not supported.

## Reporting a vulnerability

Please **do not** open a public GitHub issue for security problems.

Report privately by emailing **omidfarhang1989@gmail.com** with:

- A short description of the issue and its impact
- Steps to reproduce or a proof of concept (if available)
- Affected component (main server, agent, UI, deploy) and version / commit / image tag

You should receive an acknowledgment within a few days. Please give a reasonable window for a fix before any public disclosure.

## Scope (examples)

In scope:

- Authentication / session handling on the admin UI
- Agent enrollment tokens and result ingestion authentication
- Privilege issues that expose other tenants’ data (when multi-tenant features exist) or bypass admin auth
- Remote code execution, SSRF via check configuration that escapes intended probe behavior, or path traversal against the control plane
- Secrets leakage in logs, install snippets, or public status pages

Out of scope (unless there is a clear product bug):

- Denial of service by flooding probes or agent connections from an authorized agent
- Issues that require physical access or already-compromised admin credentials
- Vulnerabilities only in third-party dependencies with no demonstrated impact on Status (prefer reporting upstream; we will upgrade when notified)

## Hardening tips for operators

- Terminate TLS at the reverse proxy; with an `https` `PUBLIC_URL`, session cookies are Secure by default and `COOKIE_SECURE=false` is rejected
- Use the nginx examples’ security headers (HSTS, CSP, frame/nosniff/referrer); the Go process also sets them when reached directly or via `X-Forwarded-Proto` from a peer in `TRUSTED_PROXIES`. CSP allows React `style=` attributes via `style-src-attr` while blocking injected `<style>` blocks
- Local passwords must be at least 12 characters with a letter and a number; failed logins are limited per IP and locked per account (5 failures / 15 minutes)
- Optional host fail2ban on nginx access logs for repeated `POST /api/login` / `/api/setup` failures (see `docs/fail2ban/`); pair with the optional nginx `limit_req` on those paths. Add a stock nginx bot/scanner jail for probe noise. Do not ban on generic `/api/*` 401s or public-status 429s. The app also emits `auth_fail ip=… path=… reason=…` lines (no username) for Docker-log filters when `TRUSTED_PROXIES` is correct
- Admin UI API mutations send a double-submit CSRF header (`X-CSRF-Token` matching the `status_csrf` cookie); keep SameSite cookies and do not disable CSRF in production builds
- Keep the optional nginx `limit_req` on `/api/public/` (see `docs/nginx-*.conf.example`); the app already rate-limits `/api/public/status` per client IP (resolved via trusted-proxy `X-Forwarded-For` when applicable)
- Keep the Compose publish bind on loopback (`127.0.0.1`) and do not expose the app port publicly without TLS; configure `TRUSTED_PROXIES` (CIDR allowlist; default loopback + RFC1918, or `none` to ignore forwarded headers) so clients cannot spoof `X-Forwarded-*` if the port is ever reachable directly
- Before first admin exists, anyone who can reach `/admin/setup` can claim the instance — set `SETUP_TOKEN` for internet-facing first boot (or keep the app loopback-only until bootstrap finishes)
- Treat agent enrollment tokens as secrets; rotate compromised agents under Admin → Agents
- Set `SECRETS_ENCRYPTION_KEY` (`openssl rand -base64 32`) so TOTP seeds, agent dial tokens, SSO credentials (OIDC client secret / SAML SP private key), and alert channel secrets (SMTP password / sensitive webhook headers) are envelope-encrypted in the DB; with an `https` `PUBLIC_URL` or `PRODUCTION=true`, an empty key refuses to start (fail-closed). Share the same key across HA replicas and keep it with backups (see `docs/deploy.md`). Run `deploy/check-prod-ready.sh --strict` before go-live
- OIDC: ensure the IdP sets `email_verified` for accounts you expect to link to existing local users; unverified emails are not used for account linking
- Agent-local status page: on Docker use listen `0.0.0.0:8090` with host publish `127.0.0.1:8090:8090` (loopback-only on the host); on bare metal prefer `127.0.0.1:8090` behind a TLS proxy
- For main→agent control: prefer Docker host publish `127.0.0.1:8091:8091` with `STATUS_CONTROL_LISTEN=0.0.0.0:8091` inside the container (or bare-metal `127.0.0.1:8091`) behind a TLS reverse proxy, and set `control_address` to `https://…`; the control HTTP plane is rate-limited per IP
- Restrict who can create checks that hit internal network targets (admin-only in 1.5.14)

## Dependency monitoring

CI runs `govulncheck` on the Go module and `npm audit --audit-level=high` for the SPA. Dependabot opens weekly PRs for `gomod`, `web` npm, and GitHub Actions.
