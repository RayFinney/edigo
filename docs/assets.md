# Assets

## Upload

`POST /mgmt/v1/spaces/{spaceId}/assets` — `multipart/form-data` with an optional `folder_id` field part (before the file) and a `file` part. The route is capped by `EDIGO_MAX_ASSET_BYTES` (default 100 MiB).

What the server does with an upload:

- **filenames are sanitized** to `[A-Za-z0-9._-]` (path components stripped; dot-leading or dot-only names rejected) — the sanitized name is part of the public URL
- **the content type is derived from the file extension** against a closed allowlist (raster images, svg, pdf, txt/csv, mp4/webm, woff2, zip) and cross-checked against content sniffing; mismatches (e.g. HTML inside a `.gif`) are rejected. The client-declared type is ignored
- width/height are extracted for png/jpeg/gif
- the binary is streamed to object storage; `asset.uploaded` is emitted

The response includes a ready-to-use `url` (`/cdn/v1/assets/{id}/{filename}`).

Updates (`PUT .../assets/{assetId}`) change metadata only — filename (same type; the blob is moved so the URL stays consistent), folder, and per-language `alt`. **PUT is full-replace**: always send the complete metadata (omitting `alt` clears all alt text; omitting `folder_id` moves the asset to the root). Re-uploading content means a new asset. Deletes are soft; the binary is removed from storage best-effort.

## Folders

`/mgmt/v1/spaces/{spaceId}/asset-folders` — plain organizational hierarchy (no slugs). Folders must be empty to delete; cycles are rejected.

## Public delivery

`GET /cdn/v1/assets/{id}/{filename}` — **public, no token**. Anyone holding an asset URL can fetch it; UUIDs are unguessable, but there are **no privacy controls in v1**: treat every upload as world-readable.

- the filename must match exactly (stable, immutable cache URLs)
- `Cache-Control: public, max-age=31536000, immutable` — deleted assets may persist in downstream caches up to a year; use a new filename when replacing anything sensitive
- SVG (and anything not raster/pdf/video/font) is served with `Content-Disposition: attachment` — by design, scripts inside uploaded SVGs never execute on the edigo origin
- soft-deleted assets are 404; unknown/malformed ids return the identical 404

## Image optimization

Append query parameters to any **raster image** URL (png, jpeg, gif, webp, avif — not svg):

| Param | Values | Meaning |
|---|---|---|
| `w`, `h` | 1–4000 | target box (omit one to scale by ratio) |
| `fit` | `cover` (default), `contain`, `fill` | crop-to-fill, fit-within, stretch |
| `q` | 1–100 | quality |
| `format` | `webp`, `avif`, `jpeg`, `png`, `auto` | `auto` (default) negotiates the best format from the request `Accept` header |

Unknown parameters are rejected (422), not ignored. Transforms require the imgproxy integration ([configuration](configuration.md)); without it they return 501 while raw delivery keeps working. Transformed responses carry the same immutable cache headers plus `Vary: Accept` in auto mode.

### Responsive images example

```html
<img
  src="https://cms.example.com/cdn/v1/assets/0197…/hero.png?w=1280"
  srcset="
    https://cms.example.com/cdn/v1/assets/0197…/hero.png?w=640 640w,
    https://cms.example.com/cdn/v1/assets/0197…/hero.png?w=1280 1280w,
    https://cms.example.com/cdn/v1/assets/0197…/hero.png?w=1920 1920w"
  sizes="100vw" alt="…">
```

With `format` omitted (auto), browsers supporting AVIF/WebP receive those formats automatically.

## Asset references in content

`asset` fields store the asset UUID. Saving or publishing a story verifies every reference against the space's live assets; failures report one undifferentiated `unknown asset` per path. **Deleting an asset does not touch content that references it** — consumers see 404 images for dangling references, and the next save of an affected story fails validation until the reference is fixed.
