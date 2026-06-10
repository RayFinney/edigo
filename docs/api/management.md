# Management API

Base: `/mgmt/v1`. Auth, one of:
- `Authorization: Bearer <token>` — the root token, or a `management`-grade token of the space in the path (machine principals bypass RBAC);
- the `edigo_session` cookie (user login) — RBAC applies per [users & roles](../users-and-roles.md), and mutating requests must carry `X-CSRF-Token`.

Bodies are JSON (cap: `EDIGO_MAX_BODY_BYTES`) except the asset upload. Errors are `{"error": "...", "details": {field: message}?}` with 401/403/404/409/413/422/429/5xx semantics. Route guards: per-route RBAC actions listed in the enforcement matrix.

Machine-readable: [OpenAPI](openapi.yaml) / browse at /api/openapi on the docs site.

## Authentication (sessions)

| Method & path | Body | Notes |
|---|---|---|
| `POST /auth/login` | `{email, password}` | unauthenticated; `Content-Type: application/json` required; throttled (429); sets the session cookie, returns `{user, csrf_token}` |
| `GET /auth/me` | — | user principal; returns user, memberships, csrf_token |
| `PUT /auth/password` | `{current_password, new_password}` | cookie+CSRF; invalidates all other sessions |
| `POST /auth/logout` | — | cookie+CSRF; deletes the session, clears the cookie |

## Users (root or instance admin)

| Method & path | Body |
|---|---|
| `POST /users` | `{email, name, password, is_admin}` |
| `GET /users` · `GET /users/{userId}` | paginated list / single |
| `PUT /users/{userId}` | `{email, name, is_admin, disabled}` — the only place `is_admin` is settable |
| `PUT /users/{userId}/password` | `{password}` — kills all of the user's sessions |
| `DELETE /users/{userId}` | hard delete; sessions + memberships cascade |

## Webhooks & remote hooks (space.manage)

| Method & path | Body / notes |
|---|---|
| `POST /spaces/{id}/webhooks` | `{name, url, event_types[]}` — secret in the response **once** |
| `GET /spaces/{id}/webhooks[/{webhookId}]` · `PUT …` (`rotate_secret: true` returns a fresh secret once) · `DELETE …` | |
| `GET /spaces/{id}/webhooks/{webhookId}/deliveries` | paginated; payload excluded |
| `POST …/deliveries/{deliveryId}/redeliver` | resets a delivered/dead row |
| `POST /spaces/{id}/remote-hooks` | `{hook_point, url, failure_mode, timeout_ms?, position?}` — secret once; ≤5 enabled per point |
| `GET /spaces/{id}/remote-hooks` · `PUT …/{hookId}` · `DELETE …/{hookId}` | |

Details: [webhooks & plugins](../webhooks-and-plugins.md).

## Roles & members (space.manage)

| Method & path | Body |
|---|---|
| `POST /spaces/{id}/roles` | `{name, rules: [{actions[], path_prefix?, content_types?}]}` |
| `GET /spaces/{id}/roles[/{roleId}]` · `PUT …/{roleId}` · `DELETE …/{roleId}` | delete → 409 while memberships use it |
| `POST /spaces/{id}/members` | `{user_id, role_id}` — role must belong to this space |
| `GET /spaces/{id}/members` · `DELETE …/{memberId}` | |

## Spaces (root token only for create)

| Method & path | Body | Notes |
|---|---|---|
| `POST /spaces` | `{name, slug, default_language, languages[]}` | 201 |
| `GET /spaces` | — | principal-scoped: root and instance-admin users see all spaces; member users see their membership spaces; machine tokens get 403 |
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
