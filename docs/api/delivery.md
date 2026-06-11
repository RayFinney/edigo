# Delivery API

The read side, built for consuming frontends.

Machine-readable: [OpenAPI](openapi.yaml) / browse at /api/openapi on the docs site.

## Stories — `/cdn/v1/stories` (token required)

Auth: a `delivery` or `management` token; **the space is inferred from the token** (no space in the path). `published_only` delivery tokens cannot read drafts (403). The root token is rejected here (it carries no space).

| Method & path | Params |
|---|---|
| `GET /cdn/v1/stories/{full_slug}` | `version=published\|draft` (default published), `language=<code>` |
| `GET /cdn/v1/stories` | `starts_with=<slug prefix>`, `content_type=<type slug>`, `version`, `language`, `page`, `per_page` (≤100) |

Semantics:

- `version=published` serves the frozen published copy — later draft edits never appear; stories without a published version are 404 (indistinguishable from nonexistent)
- `language` resolves translatable fields server-side with fallback to the default language; `__i18n__` keys never appear in responses; undeclared languages are 422 (see [i18n](../i18n.md))
- `asset` fields are resolved server-side: the stored UUID becomes `{"id", "filename", "url", "alt"}` (path-only `url` under `/cdn/v1/assets/…`; `alt` follows the requested language; missing/deleted assets become `null`)
- folders are never returned

Response shape:

```json
{ "story": { "uuid": "…", "name": "Home", "slug": "home", "full_slug": "home",
             "content_type": "page", "published_at": "…", "content": { … } } }
```

List responses: `{stories: […], total, page, per_page}`.

## Assets — `/cdn/v1/assets` (public)

`GET /cdn/v1/assets/{assetId}/{filename}` — **no token**. Serves the binary with long-lived immutable cache headers; the filename must match exactly. Add query parameters for [image optimization](../assets.md#image-optimization) (`w`, `h`, `fit`, `q`, `format=auto`). `HEAD` is supported; range requests are not (v1).

Security headers on every asset response: `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'; sandbox`; SVG and other non-inline-safe types arrive as `Content-Disposition: attachment`. edigo serves content as opaque data — **HTML escaping of content rendered into pages is the consuming frontend's responsibility.**
