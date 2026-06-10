# Users & roles

Human access: user accounts with cookie sessions, per-space roles, scoped permissions. Machine access (API tokens) is unchanged — root and `management` tokens bypass RBAC entirely.

## Users

Global accounts (`email` unique, lowercased; argon2id password hashing). Two privilege tiers: **instance admins** (`is_admin`: manage users, bypass all space RBAC) and regular users (access only through space memberships). Users can be disabled — existing sessions stop working on their very next request.

**Bootstrap:** the root token creates the first admin (`POST /mgmt/v1/users` with `is_admin: true`); admins create everyone else. There is no self-registration and **no password-reset flow in v1**: admins set initial passwords — deliver them out-of-band and have users rotate them via `PUT /mgmt/v1/auth/password` immediately.

## Login & sessions (for SPA clients)

```
POST /mgmt/v1/auth/login          {"email": "...", "password": "..."}   (Content-Type: application/json required)
  → Set-Cookie: edigo_session=…; HttpOnly; SameSite=Lax; Path=/; Secure
  → {"user": {...}, "csrf_token": "..."}
```

- Sessions are server-side rows, 7-day TTL (`EDIGO_SESSION_TTL_HOURS`), revoked by logout/password-change/disable/delete.
- **CSRF:** every mutating request authenticated by cookie must carry `X-CSRF-Token` with the value from login (or `GET /mgmt/v1/auth/me`). Bearer-token requests are exempt. Missing/wrong token → `403 {"error":"csrf"}`.
- Failed logins are throttled: 10 failures per 15 minutes per email **and** per client IP → uniform 429. The IP is the TCP peer — `X-Forwarded-For` is deliberately ignored, so behind a reverse proxy all users share one IP budget (the email key is the primary control). Login errors never reveal whether an account exists.
- Session cookies are only valid on `/mgmt/v1` — the Delivery API stays token-only.

## Roles & rules

A role is a set of rules; a **membership** binds user → space → role (one per user per space).

```json
POST /mgmt/v1/spaces/{id}/roles
{ "name": "blog-editor",
  "rules": [{ "actions": ["content.read", "content.write", "content.publish"],
              "path_prefix": "blog", "content_types": ["page"] }] }
```

Actions: `content.read`, `content.write`, `content.publish`, `assets.write`, `types.manage`, `space.manage`. For the three `content.*` actions, `path_prefix` confines the rule to a story subtree (matched on full segment boundaries: `blog` covers `blog` and `blog/x`, never `blog-x`) and `content_types` to type slugs. Empty prefix/list = unrestricted. Non-content actions are always space-wide.

### Enforcement matrix

| Action | Grants |
|---|---|
| `content.read` | story list/get, version history (single get + versions are scope-checked) |
| `content.write` | story create/update/move/delete/restore — **moves need permission on both the old and new location** |
| `content.publish` | publish/unpublish |
| `assets.write` | asset + asset-folder writes (reads need any membership) |
| `types.manage` | content-type create/update/delete (reads need any membership) |
| `space.manage` | space settings, tokens, roles, members |

### What scoping does NOT do (read this)

- **`space.manage` is transitively full control of the space**: its holder can edit their own role, grant any permission, and mint management API tokens that bypass RBAC. Treat it as "space admin".
- **Prefix/type scoping confines writes and publishes — story *list* responses are not filtered** by prefix or type: any member with `content.read` sees all story metadata-and-content in list responses space-wide. Single-story reads are scope-checked. Plan space boundaries (not path prefixes) around confidentiality.
- **Folders carry no content type**, so folder operations inside the path scope bypass the type filter. Place type-restricted editors under leaf folders if that matters.

## Actor attribution

Every event envelope carries `actor` (`root`, `token:<id>`, `user:<id>`, `system`), every story version records `created_by`, and the audit log line includes the actor — always id-strings, never emails.

## Worked example

```sh
# admin bootstraps the blog editor
curl -X POST :8080/mgmt/v1/users -H "$ROOT" -d '{"email":"erin@x.de","name":"Erin","password":"<strong>","is_admin":false}'
curl -X POST :8080/mgmt/v1/spaces/$SP/roles -H "$ROOT" -d '{"name":"blog-editor","rules":[{"actions":["content.read","content.write","content.publish"],"path_prefix":"blog","content_types":["page"]}]}'
curl -X POST :8080/mgmt/v1/spaces/$SP/members -H "$ROOT" -d '{"user_id":"<erin>","role_id":"<role>"}'
# Erin can now create/publish pages under blog/… and nothing else.
```

## Token lifetime (a v1 decision)

API tokens **do not expire automatically** in v1 — a deliberate decision, not an omission. Tokens are SHA-256 hashes at rest, shown exactly once, and **revocation is immediate** (effective on the next request). Automatic expiry would add rotation ceremony to every consuming frontend without closing a concrete v1 threat; the per-principal [rate limiter](configuration.md) bounds abuse of a leaked token until it is revoked. Rotation recipe: create the replacement token, deploy it to the consumer, revoke the old one — zero downtime. Revisit post-v1 if compliance requirements demand max-age policies.
