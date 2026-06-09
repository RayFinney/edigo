# Task 07 — Image optimization engine (imgproxy)

## Deliverables
- `internal/adapters/imgproxy/imgproxy.go`: `URLBuilder` — given storage key + validated `Transform{Width, Height, Fit, Quality, Format}`, builds the signed imgproxy path (HMAC-SHA256 over salt+path, base64url, key/salt hex-decoded from env). `Format == "auto"` → omit format segment (imgproxy auto-negotiates via forwarded `Accept`). Plus `Client.Fetch(ctx, signedPath, accept string)` → proxied response (status, headers subset, body reader).
- `internal/app/assetdelivery`: `OpenTransformed(ctx, assetID, filename, rawParams url.Values, accept string)`:
  - param allowlist: exactly `w h fit q format` — any other query key → 422 ("unknown transform parameter");
  - bounds: w/h ints 1–4000; q 1–100; fit ∈ cover|contain|fill (mapped to imgproxy fill|fit|force); format ∈ webp|avif|jpeg|png|auto;
  - only `Transformable` (raster) assets; others → 422;
  - imgproxy not configured → 501 with clear message;
  - response streamed with the same immutable cache headers; `Vary: Accept` when format=auto.
- `httpapi/assetdelivery.go`: route detects presence of any query param → transformed path.
- Unit: signature golden test (known key/salt/path → expected signature), param validation table (every bound edge), fit mapping, Vary header logic.
- Integration (imgproxy-gated): upload png → `?w=10&format=webp` → 200, `image/webp`, decoded width 10; `?w=99999` → 422; `?sharpen=5` → 422; transform on pdf → 422.

## Verify
- Full suite green. Commit: `task 07: image optimization via signed imgproxy`.

## Security constraints (from security-review.md)
- `OpenTransformed` reuses the exact raw-delivery lookup (not-deleted + filename-match) before contacting imgproxy; deleted → 404 transform test. [A15]
- `Client.Fetch` copies only allowlisted headers (`Content-Type`, `Content-Length`); upstream non-200 → log with request id, return generic 502-class JSON — never stream imgproxy's error body. [A11]
- `Vary: Accept` whenever the format segment is omitted (auto); forward only normalized Accept (presence of `image/avif`/`image/webp`), not the raw header. [A18]
- HMAC over salt+path with hex-decoded key/salt (golden test); source segment built only from `StorageKey()`. [A9]
- Strict param allowlist (`w h fit q format`), bounds as specced; unknown key → 422; non-raster → 422; unconfigured → 501. [A8]
