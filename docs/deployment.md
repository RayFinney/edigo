# Deployment

edigo ships as one Go binary plus three optional Next.js apps (studio, docs, demo), with Postgres, MinIO (or any S3), and imgproxy as services. The compose files in the repo run the whole thing.

## Full stack in four commands

```powershell
$env:EDIGO_ROOT_TOKEN = "<32+ random characters>"                       # never hardcode (R15)
docker compose -f docker-compose.yml -f docker-compose.full.yml up -d --build
node scripts/bootstrap.mjs                                              # seed + admin user + preview target
docker compose -f docker-compose.yml -f docker-compose.full.yml up -d demo   # picks up .env.demo
```

Then: **demo** http://localhost:3000 · **docs** http://localhost:3001 · **studio** http://localhost:3002 (log in as `admin@edigo.local` — the bootstrap prints the password **once**; set `EDIGO_BOOTSTRAP_ADMIN_PASSWORD` beforehand to choose your own).

What bootstrap does: waits for `/healthz`, runs the idempotent demo seed, creates the admin user, points the demo space's preview target at the demo site, and writes the demo's tokens to `.env.demo` (gitignored, mode 0600 — never commit or share it).

Migrations run automatically when the CMS boots — upgrades are `docker compose build cms && docker compose up -d cms`.

## Production checklist

- **TLS**: the binary serves plain HTTP. Terminate TLS in front (reverse proxy / ingress) and remove `EDIGO_INSECURE_COOKIES`.
- **Rotate every default credential**: `POSTGRES_PASSWORD`, MinIO root user/password, `EDIGO_IMGPROXY_KEY`/`_SALT` (≥16 random bytes, hex), and a fresh 32+ char `EDIGO_ROOT_TOKEN`. The compose defaults are development values that live in the repo's history.
- **Never publish infra ports**: postgres/minio/imgproxy must stay on the internal network (the full compose already publishes only the app ports; the base file binds postgres/minio to loopback for dev).
- **Hosts**: run the studio and content sites on separate hostnames (cookie hygiene; see [studio docs](studio.md)).
- **Rate limiting**: `EDIGO_RATE_LIMIT_RPS`/`_BURST` (default 50/100 per principal) are in-memory and per-instance — front with a CDN/WAF for distributed limits on the public delivery path.
- **Retention**: the janitor (hourly by default) purges dispatched outbox rows (7 d), settled webhook deliveries (30 d), and `save` versions beyond the newest 50 per story. **Publish versions are never pruned.** Tune via `EDIGO_JANITOR_*`; any `0` disables that knob. Export delivery rows first if you need them as evidence.
- **Single-instance features**: edit locks, the rate limiter, and the janitor coordinate in process memory. Run **one CMS replica** in v1; multi-replica coordination is on the roadmap.
- **Backups**: Postgres (content, users, versions) and the S3 bucket (assets) are the state; everything else is reproducible.
- **Load**: sanity-check your deployment with `node scripts/load-smoke.mjs` — against your own stack only.

## Running without compose

Any S3-compatible store and any Postgres ≥14 work; imgproxy is optional (transforms 501 without it). Set the env per [configuration](configuration.md) and run the binary. The Next.js apps build with `pnpm --filter <app> build` (set `BUILD_STANDALONE=1` for container images) — note the demo bakes `NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS` at build time.
