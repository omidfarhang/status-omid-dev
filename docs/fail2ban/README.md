# Fail2ban (optional host hardening)

Status already rate-limits login (20/min/IP) and locks accounts after repeated password failures. Host **fail2ban** is optional defense in depth: ban abusive client IPs at the firewall so they stop reaching the container.

**Prefer nginx access logs** (real `$remote_addr`, one file at the TLS edge). Docker/`auth_fail` lines are a fallback when you must watch container stdout.

## What to ban

| Signal | Use |
|--------|-----|
| `POST /api/login` or `/api/setup` with `401` / `403` / `429` | App-specific jail ([filter-nginx-auth.conf](filter-nginx-auth.conf) + [jail-status-auth.local](jail-status-auth.local)) |
| Vulnerability scanners (`/.env`, `/wp-admin`, …) | Stock community filters such as `nginx-botsearch` — complementary, not Status-specific |
| Generic `/api/*` `401` (stale sessions, CSRF) | **Do not** — bans real admins |
| Public status `429` | **Do not** by default — shared NAT / scrapers; rely on nginx `limit_req` + app limits |

Also keep nginx connection limits / timeouts for slow connection floods; fail2ban is a poor primary control there.

## Install (nginx jail)

1. Copy the filter into fail2ban’s filter directory (paths vary by distro):

   ```bash
   sudo cp docs/fail2ban/filter-nginx-auth.conf /etc/fail2ban/filter.d/status-nginx-auth.conf
   sudo cp docs/fail2ban/jail-status-auth.local /etc/fail2ban/jail.d/status-auth.local
   ```

2. Set `logpath` in the jail to your site’s access log (often `/var/log/nginx/access.log` or a per-vhost file).

3. Reload:

   ```bash
   sudo fail2ban-client reload
   sudo fail2ban-client status status-auth
   ```

Ignore / never ban loopback (`127.0.0.1`, `::1`) — the examples set `ignoreip` accordingly.

## Docker `auth_fail` fallback

The app emits username-free lines on credential failures:

```text
auth_fail ip=203.0.113.50 path=/api/login reason=password
```

Reasons: `password`, `setup_token`, `mfa`, `webauthn`.

Use [filter-docker-auth.conf](filter-docker-auth.conf) only if you point fail2ban at container logs (e.g. Docker json-file). Client IP is correct only when `TRUSTED_PROXIES` matches your edge nginx (default loopback + RFC1918). With `TRUSTED_PROXIES=none` behind local nginx, the logged IP is `127.0.0.1` and bans are useless or harmful.

HA: each replica has its own log stream — prefer the single nginx access log instead.

## Related

- Nginx `limit_req` on `/api/login` and `/api/setup`: [nginx-reverse-proxy.conf.example](../nginx-reverse-proxy.conf.example), [nginx-ha.conf.example](../nginx-ha.conf.example)
- Operator hardening: [SECURITY.md](../../SECURITY.md)
- Deploy notes: [deploy.md](../deploy.md)
