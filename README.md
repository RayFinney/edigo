# edigo

Open, self-hostable headless CMS (Storyblok-style), v1. Go backend (hexagonal, Postgres + S3), **visual editor** with live preview and click-to-edit, studio management UI, field-level i18n, image optimization on delivery (WebP/AVIF + resize via query params), signed webhooks + a Node plugin runtime, per-principal rate limiting, retention janitor.

**Full documentation lives in [`docs/`](docs/index.md)** — getting started, deployment, configuration, content model, APIs (incl. OpenAPI), studio + visual editor guides, SDKs, extending.

## Quickstart (full stack)

```powershell
$env:EDIGO_ROOT_TOKEN = "<32+ random characters>"
docker compose -f docker-compose.yml -f docker-compose.full.yml up -d --build
node scripts/bootstrap.mjs
docker compose -f docker-compose.yml -f docker-compose.full.yml up -d demo
```

Demo site http://localhost:3000 · docs http://localhost:3001 · studio http://localhost:3002. Dev setup (Go on the host): [getting started](docs/getting-started.md); production: [deployment](docs/deployment.md).

## Tests

```sh
go test ./...   # unit + architecture guard; DB/S3/imgproxy tests skip without env (see docs/getting-started.md)
```

## Monorepo

Go lives at the repo root; JavaScript packages (`packages/*`) and apps (`web/*`) are pnpm workspaces — `pnpm install`, then `pnpm -r build` / `pnpm -r test`. CI runs both toolchains (`.github/workflows/ci.yml`).

Apps: `web/demo` (example site, :3000) · `web/docs` (documentation, :3001) · `web/studio` (management UI, :3002 — see [docs/studio.md](docs/studio.md)).

## Security posture

- **Deploy behind TLS**; the binary serves plain HTTP.
- **Uploaded assets are publicly reachable by URL** (unguessable UUIDs, no privacy controls in v1); SVG is served as attachment by design. Front `/cdn/v1/assets` with a CDN/rate-limiting proxy before internet exposure.
- Never publish the MinIO/imgproxy ports in production; rotate all dev credentials. Details: [docs/configuration.md](docs/configuration.md).
- edigo is headless: content is opaque JSON; HTML escaping/sanitization is the consuming frontend's responsibility.

## Architecture

`internal/domain` (pure, stdlib-only) ← `internal/app` (use cases, ports) ← `internal/adapters` (postgres, httpapi, s3, imgproxy, bus, hooks). Boundaries enforced by `internal/arch_test.go`. Extension surfaces: [docs/extending.md](docs/extending.md). Roadmap: [.sdlc/ROADMAP.md](.sdlc/ROADMAP.md).
