# Configuration

All configuration is environment variables, validated at startup (fail-fast). 🔒 = secret: never logged by edigo, never put in error messages; treat accordingly in your deployment.

## Core

| Variable | Required | Default | Notes |
|---|---|---|---|
| `EDIGO_DATABASE_URL` 🔒 | yes | — | Postgres connection string |
| `EDIGO_ROOT_TOKEN` 🔒 | yes | — | Bootstrap bearer token; **minimum 32 characters** enforced. Full access incl. space creation |
| `EDIGO_HTTP_ADDR` | no | `:8080` | Listen address |
| `EDIGO_MAX_BODY_BYTES` | no | `5242880` (5 MiB) | Body cap on JSON write routes |
| `EDIGO_MAX_ASSET_BYTES` | no | `104857600` (100 MiB) | Body cap on the asset upload route (the only route exempt from `EDIGO_MAX_BODY_BYTES`) |
| `EDIGO_HOOK_REQUIRE_FIELD` | no | — | Enables the example publish hook (see [Extending](extending.md)) |
| `EDIGO_SESSION_TTL_HOURS` | no | `168` (7 days) | User session lifetime |
| `EDIGO_INSECURE_COOKIES` | no | `false` | **Dev only**: drops the Secure cookie flag for plain-HTTP development; startup logs a WARN when set |
| `EDIGO_ALLOW_HTTP_WEBHOOKS` | no | `false` | **Dev only**: permit http:// webhook/remote-hook targets; WARN at startup |
| `EDIGO_ALLOW_PRIVATE_WEBHOOKS` | no | `false` | Permit outbound calls to private/loopback ranges (conscious opt-in for internal integrations); WARN at startup |

## Object storage (required)

| Variable | Required | Notes |
|---|---|---|
| `EDIGO_S3_ENDPOINT` | yes | `host:port`, no scheme (e.g. `localhost:9000`) |
| `EDIGO_S3_ACCESS_KEY` | yes | |
| `EDIGO_S3_SECRET_KEY` 🔒 | yes | |
| `EDIGO_S3_BUCKET` | yes | Created automatically if missing |
| `EDIGO_S3_USE_SSL` | no (`false`) | `true` for https endpoints |

## Image optimization (optional, all-or-nothing)

When unset, raw asset delivery works and transform requests return `501`. Setting only part of the group is a startup error — a partially configured (unsigned) engine never runs.

| Variable | Notes |
|---|---|
| `EDIGO_IMGPROXY_URL` | Base URL of the **network-internal** imgproxy instance |
| `EDIGO_IMGPROXY_KEY` 🔒 | Hex, ≥16 bytes decoded. Generate: 32 random bytes hex (`openssl rand -hex 32`). Must equal imgproxy's `IMGPROXY_KEY` |
| `EDIGO_IMGPROXY_SALT` 🔒 | Same format; must equal imgproxy's `IMGPROXY_SALT` |

## Deployment posture

- **Terminate TLS in front of edigo** — the binary serves plain HTTP and bearer tokens must not transit unencrypted networks.
- **Never publish MinIO or imgproxy ports in production.** The base `docker-compose.yml` keeps imgproxy internal; `docker-compose.override.yml` (dev only) publishes it on loopback. Rotate the dev credentials and signing secrets outside development.
- **Front `/cdn/v1/assets` with a CDN or reverse proxy with rate limiting** before internet exposure: the endpoint is unauthenticated and image transforms cost CPU. Responses carry `Cache-Control: public, max-age=31536000, immutable` (+ `Vary: Accept` in auto-format mode), so CDN fronting is highly effective.
