# Deployment

Target: a single VPS running the whole stack under Docker Compose, behind Nginx, with Cloudflare in front of `shohruhdev.uz`.

---

## Sizing

| | Minimum | Comfortable |
|---|---|---|
| vCPU | 2 | 4 |
| RAM | 4 GB | 8 GB |
| Disk | 40 GB SSD | 80 GB SSD |

The observability stack is the memory floor, not the app: Prometheus, Loki, and Grafana together want ~1.5 GB. Below 4 GB total, drop Grafana and scrape Prometheus directly.

**Architecture must be amd64 or arm64 to match the images CI builds** — both are published, so either works. What does *not* work is building on an Apple Silicon Mac and pushing: a single-arch arm64 image fails on an amd64 host with `exec format error`, and the error appears at container start rather than at push, so it looks like an application crash. Never `docker push` from a laptop; let CI do it.

---

## Provisioning

```bash
# 1. Non-root user with docker access
adduser --disabled-password --gecos "" deploy
usermod -aG docker deploy

# 2. Docker Engine + Compose plugin
curl -fsSL https://get.docker.com | sh

# 3. Firewall — only 22, 80, 443. Everything else stays on the compose network.
ufw default deny incoming
ufw allow 22/tcp && ufw allow 80/tcp && ufw allow 443/tcp
ufw enable

# 4. Harden sshd: PasswordAuthentication no, PermitRootLogin no
```

Postgres, Redis, MinIO, Prometheus, Loki and Grafana are **not** published to the host in the production overlay. They're reachable only over the internal compose network. If you need Grafana from outside, tunnel it: `ssh -L 3001:localhost:3001 deploy@host`. Publishing Grafana on `:3001` with default credentials is how these boxes get owned.

---

## First deploy

```bash
git clone https://github.com/ShohruxMurodovich/shohruhdev.git /srv/shohruhdev
cd /srv/shohruhdev
cp .env.example .env
```

Then edit `.env`. The values that **must** change from the template:

| Variable | Why |
|---|---|
| `APP_ENV=production` | Switches log format, cookie flags, sampling |
| `LOG_FORMAT=json` | Loki can't parse the text handler |
| `POSTGRES_PASSWORD` | `openssl rand -base64 32` |
| `JWT_ACCESS_SECRET`, `JWT_REFRESH_SECRET` | `openssl rand -base64 48` each, and different from each other |
| `ANALYTICS_SALT` | `openssl rand -base64 32` |
| `MINIO_SECRET_KEY` | `openssl rand -base64 32` |
| `COOKIE_SECURE=true` | Otherwise the refresh cookie travels in cleartext |
| `COOKIE_DOMAIN=shohruhdev.uz` | Apex, **no leading dot** |
| `POSTGRES_SSLMODE=require` | If Postgres is ever moved off-box |
| `APP_URL`, `NEXT_PUBLIC_SITE_URL` | `https://shohruhdev.uz` |
| `CORS_ORIGINS` | `https://shohruhdev.uz` — never `*` |
| `GRAFANA_ADMIN_PASSWORD` | Not `admin` |
| `OTEL_TRACES_SAMPLER_ARG` | `0.1` — 100% sampling in production is expensive and rarely useful |

Then:

```bash
make prod-config     # inspect the merged config before starting anything
make prod-up
make migrate
make seed            # first deploy only
```

---

## TLS and Cloudflare

DNS: `A` record for `shohruhdev.uz` → the VPS IP, proxied (orange cloud). `CNAME www` → `shohruhdev.uz`, also proxied.

SSL/TLS mode must be **Full (strict)**. "Flexible" makes Cloudflare talk to your origin over plain HTTP, which means the refresh cookie is transmitted unencrypted on the last hop and `COOKIE_SECURE=true` silently prevents it from ever being set.

Issue an origin certificate from Cloudflare (15-year validity, trusted only by Cloudflare) and place it where the Nginx config expects:

```
deploy/nginx/certs/shohruhdev.uz.pem
deploy/nginx/certs/shohruhdev.uz.key   # chmod 600
```

Cloudflare settings worth checking:

- **Real visitor IPs.** `deploy/nginx/snippets/cloudflare-realip.conf` restores them from `CF-Connecting-IP`. The IP list needs refreshing from https://www.cloudflare.com/ips/ — a stale list attributes every request to a Cloudflare edge IP, which breaks per-IP rate limiting *and* makes every analytics visitor hash identical. There's a cron for it below.
- **Disable Rocket Loader and HTML minification on `/api/*`.** Both buffer and rewrite responses, which breaks SSE and WebSocket upgrades.
- **A Page Rule bypassing cache on `/api/*`.** Otherwise Cloudflare will happily cache an authenticated JSON response and serve it to the next visitor.

---

## Operations

### Deploying an update

```bash
cd /srv/shohruhdev
git pull
make prod-up          # rebuilds changed images and recreates those services
make migrate
```

Migrations are additive and run before the new API accepts traffic (compose `depends_on` with `condition: service_completed_successfully`). For a destructive migration, expand-and-contract across two deploys rather than one — add the new column, deploy code that writes both, backfill, then drop the old column in a later release.

`.github/workflows/deploy.yml` does this over SSH on a tagged release.

### Backups

```bash
make backup           # → backups/shohruhdev-YYYYmmdd-HHMMSS.sql.gz
```

`pg_dump` runs **inside** the container. This is not stylistic: a client older than the server refuses to dump at all, and the local dev client is 14 against a 17 server. Running it in the container guarantees the versions match.

Nightly, as the `deploy` user:

```cron
15 3 * * * cd /srv/shohruhdev && make backup >> /var/log/shdev-backup.log 2>&1
30 3 * * * find /srv/shohruhdev/backups -name '*.sql.gz' -mtime +30 -delete
0  4 * * 0 cd /srv/shohruhdev && ./deploy/scripts/refresh-cloudflare-ips.sh
```

A backup that has never been restored is a hypothesis. Verify quarterly:

```bash
gunzip -c backups/latest.sql.gz | docker compose exec -T postgres psql -U shdev -d restore_test
```

MinIO objects need separate treatment — `mc mirror` to off-box storage. A Postgres dump contains media *rows*, not media *files*.

### Health and monitoring

| | |
|---|---|
| Liveness | `https://shohruhdev.uz/api/v1/health` |
| Readiness | `.../health/ready` — checks Postgres and Redis |
| Metrics | internal only, `http://api:8080/metrics` |
| Dashboards | Grafana via SSH tunnel |

Alerts worth having from day one: API 5xx rate above 1% for 5 minutes, p99 latency above 2 s, Postgres connections above 80% of `POSTGRES_MAX_OPEN_CONNS`, disk above 80%, and `github_rate_limit_remaining` near zero.

### Rolling back

```bash
git checkout <previous-tag>
make prod-up
```

Application rollback is quick. **Schema rollback usually isn't**, which is why migrations are expand-and-contract: the previous release must be able to run against the current schema. `make migrate-down` exists but reverting a migration that dropped a column does not bring the data back.

---

## Failure playbook

| Symptom | Likely cause | Check |
|---|---|---|
| 502 from Nginx | API container down or unhealthy | `make logs SERVICE=api`, `make ps` |
| API restart loop | Config validation failed at boot | Logs name the exact missing/malformed variable |
| Migrations won't apply | Advisory lock held by a dead run | `SELECT * FROM pg_locks WHERE locktype='advisory'` |
| SSE/WS delivers nothing, then everything at once | Buffering re-enabled somewhere | Nginx `proxy_buffering off` on that route; Cloudflare Rocket Loader off |
| Cloudflare 524 on a stream | Heartbeat not reaching the client | Confirm the 15 s heartbeat and that compression is off for the route |
| Every visitor shares one analytics hash | Stale Cloudflare IP list — all requests look like one edge IP | Run the refresh script |
| Heatmap empty | `GITHUB_TOKEN` unset, expired, or out of GraphQL points | Response `meta.degraded` names the reason |
| `exec format error` at start | Single-arch image on the wrong CPU | Rebuild via CI, not locally |
| Upload fails `SignatureDoesNotMatch` | `MINIO_PUBLIC_URL` differs from the host the browser used | They must match exactly, scheme included |
| Login works, next request 401s | Cookie not set — `COOKIE_SECURE` without HTTPS, or a `COOKIE_DOMAIN` with a leading dot | Inspect `Set-Cookie` in the login response |
