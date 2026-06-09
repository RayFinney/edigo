# Management API

Base: `/mgmt/v1`. Auth: `Authorization: Bearer <token>` — the root token, or a `management`-grade token scoped to the space in the path (mismatch → 403). Bodies are JSON (cap: `EDIGO_MAX_BODY_BYTES`) except the asset upload. Errors are `{"error": "...", "details": {field: message}?}` with 401/403/404/409/413/422/5xx semantics.

## Spaces (root token only for create/list)

| Method & path | Body | Notes |
|---|---|---|
| `POST /spaces` | `{name, slug, default_language, languages[]}` | 201 |
| `GET /spaces` | — | root only |
| `GET /spaces/{spaceId}` | — | |
| `PUT /spaces/{spaceId}` | `{name, default_language, languages[]}` | slug immutable |
| `DELETE /spaces/{spaceId}` | — | 409 unless empty; cascades tokens |

## Tokens

| Method & path | Body | Notes |
|---|---|---|
| `POST /spaces/{id}/tokens` | `{name, grade: "management"\|"delivery", published_only?}` | raw token in the response **once** |
| `GET /spaces/{id}/tokens` | — | never returns raw values or hashes |
| `DELETE /spaces/{id}/tokens/{tokenId}` | — | effective on the next request |

## Content types

| Method & path | Body |
|---|---|
| `POST /spaces/{id}/content-types` | `{name, slug, kind: "root"\|"nestable", schema: [field…]}` |
| `GET /spaces/{id}/content-types` · `GET …/{typeId}` | — |
| `PUT …/{typeId}` | `{name, schema}` (slug/kind immutable) |
| `DELETE …/{typeId}` | 409 while stories use the type |

Field object: `{name, type, required?, translatable?, default?, options?, blok_whitelist?}` — see [content model](../content-model.md) for the rules.

## Stories

| Method & path | Body / params |
|---|---|
| `POST /spaces/{id}/stories` | `{name, slug, parent_id?, is_folder?, content_type_id?, position?, content?}` |
| `GET /spaces/{id}/stories` | `?folder=root\|<id>&content_type=<id>&page&per_page` (≤100) |
| `GET /spaces/{id}/stories/{storyId}` | — |
| `PUT …/{storyId}` | `{name, content}` — draft save |
| `PUT …/{storyId}/move` | `{parent_id, position}` |
| `DELETE …/{storyId}` | soft delete; folders must be empty |
| `PUT …/{storyId}/publish` · `…/unpublish` | full validation at publish; folders 422 |
| `GET …/{storyId}/versions` | paginated, snapshots omitted |
| `GET …/{storyId}/versions/{versionId}` | snapshot included |
| `POST …/{storyId}/versions/{versionId}/restore` | restores as a new draft |

## Assets

| Method & path | Body / params |
|---|---|
| `POST /spaces/{id}/assets` | multipart: optional `folder_id` part, then `file` part (cap: `EDIGO_MAX_ASSET_BYTES`) |
| `GET /spaces/{id}/assets` | `?folder=root\|<id>&content_type=image/&search=&page&per_page` |
| `GET /spaces/{id}/assets/{assetId}` | — |
| `PUT …/{assetId}` | `{filename, folder_id?, alt: {lang: text}}` — metadata only |
| `DELETE …/{assetId}` | soft delete |

Asset DTO includes `url`, `width`/`height` (raster), `size_bytes`, `content_type`, `alt`.

## Asset folders

| Method & path | Body |
|---|---|
| `POST /spaces/{id}/asset-folders` | `{name, parent_id?}` |
| `GET /spaces/{id}/asset-folders` | — |
| `PUT …/{folderId}` | `{name, parent_id?}` (cycles rejected) |
| `DELETE …/{folderId}` | 409 unless empty |
