# Task 01 — Blob storage port, S3 adapter, infra

## Deliverables
- `app/ports.go`: add `BlobStore` port (signature per 00-context).
- `internal/adapters/s3/store.go`: minio-go adapter — `New(endpoint, accessKey, secretKey, bucket string, useSSL bool)`; ensures bucket exists on startup (idempotent); Put streams with known size; Get returns reader + size; Delete idempotent (no error on missing key).
- `internal/config`: new env vars per 00-context; S3 group required, imgproxy group optional (struct field `ImgproxyEnabled bool`).
- `docker-compose.yml`: add `minio` (with console), `imgproxy` (internal, S3 access to minio, `IMGPROXY_AUTO_WEBP=true`, `IMGPROXY_AUTO_AVIF=true`, signature key/salt envs), healthchecks; create-bucket init container or rely on adapter's ensure-bucket.
- `cmd/edigo/main.go`: construct the S3 store, fail fast on unreachable storage.

## Verify
- `go build/vet/test ./...` green (S3 adapter integration-tested in later tasks; unit-test key building + filename joining here).
- `docker compose up -d` brings up minio healthy.
- Commit: `task 01: blob storage port, s3 adapter, minio+imgproxy infra`.

## Security constraints (from security-review.md)
- MUST validate `EDIGO_IMGPROXY_KEY`/`EDIGO_IMGPROXY_SALT` at startup: hex-decodable, ≥16 bytes decoded; partial imgproxy config (URL without key/salt or vice versa) → fail fast. [A13]
- MUST extend secret redaction to `EDIGO_S3_SECRET_KEY`, `EDIGO_IMGPROXY_KEY`, `EDIGO_IMGPROXY_SALT` — never logged, never in errors. [A13]
- MUST validate `EDIGO_MAX_ASSET_BYTES` as positive integer. [A1]
- Compose: imgproxy internal-only (no published port in default file; `127.0.0.1` bind only in a dev override); MUST set `IMGPROXY_MAX_SRC_RESOLUTION`, `IMGPROXY_MAX_SRC_FILE_SIZE`, `IMGPROXY_MAX_ANIMATION_FRAMES`, concurrency cap, timeouts; `IMGPROXY_ALLOW_UNSAFE_URL` never set; `IMGPROXY_ALLOWED_SOURCES=s3://<bucket>/`. [A7, A9, A10]
- MinIO compose creds non-default, from env. [A12]
