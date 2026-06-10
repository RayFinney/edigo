# edigo

Open, self-hostable headless CMS (Storyblok-style). Go backend, hexagonal architecture, Postgres + S3, event-driven extension points, field-level i18n, image optimization on delivery.

**Full documentation lives in [`docs/`](docs/index.md)** — getting started, configuration, content model, API references, i18n, assets, extending.

## Quickstart

```sh
docker compose up -d
```

```powershell
$env:EDIGO_DATABASE_URL  = "postgres://edigo:edigo@localhost:5432/edigo?sslmode=disable"
$env:EDIGO_ROOT_TOKEN    = "change-me-to-a-long-random-value-min32"
$env:EDIGO_S3_ENDPOINT   = "localhost:9000"
$env:EDIGO_S3_ACCESS_KEY = "edigo"
$env:EDIGO_S3_SECRET_KEY = "edigo-dev-secret"
$env:EDIGO_S3_BUCKET     = "edigo-assets"
go run ./cmd/edigo
```

`GET /healthz` → `{"status":"ok"}`. Continue with [getting started](docs/getting-started.md).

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
