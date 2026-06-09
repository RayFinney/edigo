# Shared context — assets run

Extends `.sdlc/content-core/tasks/00-context.md` (all run-1 conventions apply verbatim: layout, ports, canonical use-case shape, error mapping, testing rules, arch boundaries). This file adds only what is new.

## New module surface

```
internal/
  domain/asset/            # Asset, Folder entities + validation + filename sanitization
  app/asset/               # use cases: upload, update, delete, list, folder CRUD
  app/ports.go             # + BlobStore port
  adapters/s3/             # minio-go BlobStore adapter
  adapters/imgproxy/       # signed-URL builder + HTTP proxy client
  adapters/postgres/assets.go, assetfolders.go, migrations/0007_assets.sql
  adapters/httpapi/assets.go, assetfolders.go, assetdelivery.go
docs/                      # markdown documentation (task 08)
```

## Conventions added this run

- **BlobStore port** (`internal/app/ports.go`):
  `Put(ctx, key, contentType string, size int64, r io.Reader) error`, `Get(ctx, key) (io.ReadCloser, int64, error)`, `Delete(ctx, key) error`. Keys are `<spaceID>/<assetID>/<filename>`.
- **Upload flow** (task 03): read first 512 bytes → sniff content type → cross-check against extension allowlist → if image/{png,jpeg,gif}: decode config for dimensions from a tee → stream remainder to BlobStore. Multipart parsing with `r.MultipartReader()` (streaming), not `ParseMultipartForm`.
- **Binary deletion is post-commit best-effort**: soft-delete row in tx + emit event; storage delete after commit, failure logged WARN (orphan blobs acceptable; row is source of truth).
- **Per-route body cap**: the global `MaxBody` middleware must exempt the upload route; the upload handler applies its own `http.MaxBytesReader` with `EDIGO_MAX_ASSET_BYTES` (default 100 MiB).
- **imgproxy**: compose service, internal only. Go builds `/{signature}/{processing}/plain/s3://{bucket}/{key}@{ext}` URLs signed HMAC-SHA256 with `IMGPROXY_KEY`/`IMGPROXY_SALT` (hex, shared via env with edigo). `format=auto` is implemented by forwarding the client `Accept` header to imgproxy with auto-format enabled (`IMGPROXY_AUTO_WEBP`/`AUTO_AVIF` env on the imgproxy side, edigo omits the format segment).
- **Config additions**: `EDIGO_S3_ENDPOINT`, `EDIGO_S3_ACCESS_KEY`, `EDIGO_S3_SECRET_KEY`, `EDIGO_S3_BUCKET`, `EDIGO_S3_USE_SSL`, `EDIGO_MAX_ASSET_BYTES`, `EDIGO_IMGPROXY_URL`, `EDIGO_IMGPROXY_KEY`, `EDIGO_IMGPROXY_SALT`. S3 settings required; imgproxy settings optional — when unset, transform params return 501 with a clear error (raw delivery still works).
- **Per-task git commit** after each task's verify step is green: `task NN: <summary>`.

## Integration test gating

`internal/integration` harness gains optional asset wiring: S3 tests require `EDIGO_TEST_S3_ENDPOINT` (+ key/secret/bucket); imgproxy tests additionally `EDIGO_TEST_IMGPROXY_URL` (+ key/salt). Each layer skips independently with a clear message. docker-compose provides minio (9000) and imgproxy (8081) so QA can run everything.

## Task order

01 storage+infra → 02 domain+migration → 03 use cases+repos → 04 management API → 05 asset refs in content → 06 public delivery → 07 image optimization → 08 docs. Commit after each.
