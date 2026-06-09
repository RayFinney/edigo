# Task 04 — Asset management API

## Deliverables
- `httpapi/assets.go`: handlers per FR3. Upload: streaming `r.MultipartReader()`, accepts `file` part (+ optional `folder_id` field part BEFORE the file part; document the ordering requirement), per-route `http.MaxBytesReader` with `EDIGO_MAX_ASSET_BYTES`, 413 structured on overflow. DTO includes a ready-to-use `url` path (`/cdn/v1/assets/{id}/{filename}`).
- `httpapi/assetfolders.go`: folder CRUD handlers.
- `httpapi/middleware.go`: `MaxBody` exempts `multipart/form-data` requests (upload handler enforces its own cap — never uncapped).
- `httpapi/server.go`: routes under `requireSpaceManage`.
- Integration tests (DB+S3 gated): upload png → 201 with dimensions + url; list/search; update alt with undeclared language → 422; wrong-space token → 403; oversized upload → 413; disallowed type (e.g. .exe) → 422; folder lifecycle incl. non-empty delete 409.

## Verify
- Full suite green (S3 tests skip without env). Commit: `task 04: asset management API`.

## Security constraints (from security-review.md)
- `MaxBody` exemption keyed on the upload **route** (method + path pattern), NEVER on Content-Type; all other write routes keep the 5 MiB cap regardless of declared type. Test: JSON route + `Content-Type: multipart/form-data` + >5 MiB body → 413. [A1]
- Upload handler applies `http.MaxBytesReader(EDIGO_MAX_ASSET_BYTES)` before reading any part — no code path reads the body uncapped. [A1]
- Non-file parts via `io.LimitReader` (1 KiB, overflow → 422); part count capped (10); unknown part names → 422. [A2]
- `folder_id` UUID-parsed and existence-checked space-scoped. [A14]
- Search ILIKE escapes `%`/`_`/`\`. [T16 carryover]
