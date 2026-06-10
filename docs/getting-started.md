# Getting started

## The fast path: the full stack in containers

```powershell
$env:EDIGO_ROOT_TOKEN = "<32+ random characters>"
docker compose -f docker-compose.yml -f docker-compose.full.yml up -d --build
node scripts/bootstrap.mjs
docker compose -f docker-compose.yml -f docker-compose.full.yml up -d demo
```

That's CMS (8080) + demo site (3000) + docs (3001) + studio (3002), seeded and ready — details and the production checklist live in [deployment](deployment.md). The rest of this page is the **development setup** (Go on the host, infra in containers).

## Prerequisites

Go ≥ 1.25, Node ≥ 20 + pnpm 9, Docker (Postgres, MinIO, imgproxy).

## 1. Start the infrastructure

```sh
docker compose up -d
```

This brings up Postgres (127.0.0.1:5432), MinIO (127.0.0.1:9000, console 9001) and imgproxy (compose-internal; the dev override publishes it on 127.0.0.1:8081).

## 2. Configure and run edigo

```powershell
$env:EDIGO_DATABASE_URL  = "postgres://edigo:edigo@localhost:5432/edigo?sslmode=disable"
$env:EDIGO_ROOT_TOKEN    = "change-me-to-a-long-random-value-min32"
$env:EDIGO_S3_ENDPOINT   = "localhost:9000"
$env:EDIGO_S3_ACCESS_KEY = "edigo"
$env:EDIGO_S3_SECRET_KEY = "edigo-dev-secret"
$env:EDIGO_S3_BUCKET     = "edigo-assets"
# optional — image optimization (dev values match docker-compose defaults):
$env:EDIGO_IMGPROXY_URL  = "http://127.0.0.1:8081"
$env:EDIGO_IMGPROXY_KEY  = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
$env:EDIGO_IMGPROXY_SALT = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"

go run ./cmd/edigo
```

Migrations apply automatically on startup. `GET /healthz` returns `{"status":"ok"}`.

## 3. First content, via curl

```sh
ROOT="Authorization: Bearer $EDIGO_ROOT_TOKEN"

# a space (root token only)
curl -s -X POST localhost:8080/mgmt/v1/spaces -H "$ROOT" -d '{
  "name":"Website","slug":"website","default_language":"en","languages":["en","de"]}'
# → note the returned space id as $SP

# a nestable component and a root type
curl -s -X POST localhost:8080/mgmt/v1/spaces/$SP/content-types -H "$ROOT" -d '{
  "name":"Hero","slug":"hero","kind":"nestable",
  "schema":[{"name":"headline","type":"text","translatable":true}]}'
curl -s -X POST localhost:8080/mgmt/v1/spaces/$SP/content-types -H "$ROOT" -d '{
  "name":"Page","slug":"page","kind":"root",
  "schema":[{"name":"title","type":"text","required":true,"translatable":true},
            {"name":"body","type":"bloks","blok_whitelist":["hero"]}]}'
# → note the page type id as $CT

# a story, then publish it
curl -s -X POST localhost:8080/mgmt/v1/spaces/$SP/stories -H "$ROOT" -d '{
  "name":"Home","slug":"home","content_type_id":"'$CT'",
  "content":{"title":"Hello","title__i18n__de":"Hallo",
             "body":[{"component":"hero","headline":"Big"}]}}'
curl -s -X PUT localhost:8080/mgmt/v1/spaces/$SP/stories/$STORY/publish -H "$ROOT"

# a delivery token, then read the published story in German
curl -s -X POST localhost:8080/mgmt/v1/spaces/$SP/tokens -H "$ROOT" \
  -d '{"name":"web","grade":"delivery","published_only":true}'
curl -s "localhost:8080/cdn/v1/stories/home?language=de" \
  -H "Authorization: Bearer $DELIVERY_TOKEN"
```

## 4. Tests

```sh
go test ./...           # unit + architecture guard; DB-backed tests skip without env
# full integration (after docker compose up):
$env:EDIGO_TEST_DATABASE_URL = "postgres://edigo:edigo@localhost:5432/edigo?sslmode=disable"
$env:EDIGO_TEST_S3_ENDPOINT  = "localhost:9000"   # + ACCESS_KEY/SECRET_KEY/BUCKET
$env:EDIGO_TEST_IMGPROXY_URL = "http://127.0.0.1:8081"  # + KEY/SALT
go test ./... -count=1
```
