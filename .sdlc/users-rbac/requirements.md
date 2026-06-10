# Requirements — users-rbac (run 3)

Scope per ROADMAP run 3. Autonomous PO decisions with rationale; security review challenges them.

## PO decisions

| Decision | Choice | Rationale |
|---|---|---|
| Password hashing | **argon2id** (x/crypto), PHC-encoded string; params t=1, m=64MiB, p=4, keyLen=32 | OWASP-recommended; PHC string keeps params upgradable per-hash |
| Sessions | **Server-side rows in Postgres**, opaque 32-byte crypto-random token in an `edigo_session` cookie (`HttpOnly`, `SameSite=Lax`, `Secure` unless `EDIGO_INSECURE_COOKIES=true` for plain-HTTP dev), token stored **SHA-256-hashed**; fixed 7-day expiry; logout deletes the row; session id regenerated on every login (no fixation) | Same hygiene as API tokens; revocable; no JWT statelessness traps |
| CSRF | **Double-submit via custom header**: each session row carries a crypto-random `csrf_token`, returned by login and `GET /mgmt/v1/auth/me`; every mutating request authenticated *by cookie* must send `X-CSRF-Token` matching it (constant-time). Bearer-token requests are exempt (no ambient credential) | Standard SPA pattern; SameSite=Lax is the second layer |
| Login throttling | In-memory fixed-window counter per (lowercased email) and per remote IP: 10 failures / 15 min → 429 with no account-existence leak | Closes the credential-stuffing gap the run-1 review accepted only because no password auth existed |
| User model | Global users (`email` unique, citext-style lowercased), `is_admin` instance flag, `disabled_at` soft-disable | Instance admins replace many root-token duties for humans |
| RBAC model | Per-space **custom roles**: `Role{space_id, name, rules[]}`; `Rule{actions[], path_prefix, content_types[]}`. Actions: `content.read`, `content.write`, `content.publish`, `assets.write`, `types.manage`, `space.manage`. `path_prefix` scopes content actions to a story `full_slug` subtree ("" = all); `content_types` to type slugs ([] = all). **Membership** binds user→space→role (one role per user per space) | Exactly the roadmap example ("editors write under /blog, only Article") without a generic policy engine |
| Enforcement | Two layers: (1) route guards check the space-level action; (2) story use cases call an `authz.ContentChecker` with (action, full_slug, content_type_slug) after loading the target — subtree/type scoping enforced where the data is. Principal travels in request context (documented exception, like tx-in-ctx). Root token and `management` API tokens keep full access (machines bypass RBAC by grade, unchanged) | Coarse checks cheap at the edge; fine checks exact at the core |
| Actor attribution (T22) | `Principal.Actor()` → `"root"`, `"token:<id>"`, `"user:<id>"`; stamped into **event envelopes** (new `actor` field), **story_versions.created_by**, and the audit subscriber log line | Closes run-1 accepted risk T22 |
| Bootstrap | Root token creates the first admin user (`POST /mgmt/v1/users`); admins manage users; `space.manage` members manage roles/memberships/tokens of their space | No new bootstrap secret |
| Out of scope | OAuth/SSO, password reset emails (admin sets passwords), MFA, per-user API tokens, custom permission actions, session "remember me" variants, UI | Run 6+ / future |

## Functional requirements

### FR1 — Users
Admin-only CRUD: `POST/GET/PUT/DELETE /mgmt/v1/users[...]` (root token or `is_admin` session). Fields: email, name, password (write-only), is_admin, disabled. Email validated + lowercased + unique. Password policy: ≥10 chars. Disabled users cannot log in; their sessions are rejected. Self-service: `PUT /mgmt/v1/auth/password` (current password required, all other sessions invalidated). Deleting a user deletes sessions + memberships (hard delete; content attribution keeps the opaque id string).

### FR2 — Sessions & login
`POST /mgmt/v1/auth/login {email, password}` → sets cookie, returns `{user, csrf_token}`. Uniform `401 invalid credentials` for unknown email / wrong password / disabled user; constant-ish timing (always run argon2 verify against a dummy hash on unknown email). `POST /mgmt/v1/auth/logout` (cookie+CSRF) deletes the session. `GET /mgmt/v1/auth/me` → user + memberships + csrf_token. Throttle per FR decisions; 429 body identical regardless of account existence.

### FR3 — Roles & memberships (per space)
`POST/GET/PUT/DELETE /mgmt/v1/spaces/{id}/roles[...]` and `.../members[...]` (`{user_id, role_id}`), guarded by `space.manage`. Rule validation: known actions, `path_prefix` matches slug-path grammar (`[a-z0-9-]+(/[a-z0-9-]+)*` or empty), content_types non-empty strings. Deleting a role in use by memberships → 409. A user may hold one membership per space.

### FR4 — Enforcement matrix
| Action | Routes/use cases |
|---|---|
| `content.read` | mgmt story GET/list, versions read |
| `content.write` | story create/update/move/delete, restore |
| `content.publish` | publish/unpublish |
| `assets.write` | asset upload/update/delete, asset-folder CRUD (asset/folder GET/list need any membership) |
| `types.manage` | content-type CUD (read needs any membership) |
| `space.manage` | space update, tokens, roles, members (space read needs any membership) |
Subtree/type scoping applies to the four content actions: create checks the **target** parent path + type; update/delete/publish check the **existing** story; move checks **both** old and new locations. Folders have no content type → type restriction list does not block folder ops within the path scope. Root token, management tokens, and instance admins bypass RBAC. Delivery API unchanged (token-graded).

### FR5 — Actor attribution
Envelope gains `actor`; `story_versions.created_by text NOT NULL DEFAULT ''`; audit log line includes actor. All write use cases stamp the acting principal (sourced from request ctx; background/system actions stamp `"system"`).

### FR6 — Events
`user.created/updated/deleted`, `membership.created/deleted`, `role.created/updated/deleted` — slim payloads (ids, email NOT included in payloads; user id only). Hook points for the same.

### FR7 — Docs
`docs/users-and-roles.md` (model, permission cookbook, login/CSRF flow for SPA clients), update `docs/api/management.md`, `docs/configuration.md` (new env vars), `docs/extending.md` (new hooks/events + actor field).

## Non-functional
- New deps: `golang.org/x/crypto` (argon2) only.
- Login endpoint and session checks add ≤1 query per request (session join user).
- Integration tests cover the full matrix happy/deny paths; throttle test with fake clock not real sleeps.
- All run-1/2 conventions (arch boundaries, tx+outbox, error mapping, secret redaction) carry over.
