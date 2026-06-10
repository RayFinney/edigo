# Shared context — users-rbac run

Extends run-1/run-2 context files (all conventions carry over). Per-task commits.

## New module surface

```
internal/
  domain/user/             # User entity, password hashing (argon2id, PHC)
  domain/rbac/             # Role, Rule, Action, Allowed() decision logic
  app/user/                # user CRUD + password change use cases
  app/session/             # login/logout/validate, CSRF, throttle
  app/authz/               # Principal, ctx plumbing, guards' decision API
  adapters/postgres/{users,sessions,roles,memberships}.go + migration 0008
  adapters/httpapi/{authn endpoints, guards rework, csrf middleware}
```

## Key conventions added

- **Principal-in-context** (`app/authz`): `authz.WithPrincipal(ctx, p)` / `authz.PrincipalFrom(ctx)`. Set once by the auth middleware. `Principal{Kind: root|token|user, ID, IsAdmin, TokenGrade, PublishedOnly}`; `Actor()` returns `root` / `token:<id>` / `user:<id>`; absent principal → `system`. This is the second sanctioned ctx value (after tx); nothing else goes in ctx.
- **Membership resolution**: the space-scoped guard resolves (user, space) → Role once per request and stashes it on the principal copy in ctx. Use cases needing fine checks call `authz.CheckContent(ctx, action, fullSlug, ctSlug) error` (returns ErrForbidden); it allows root/admin/management-token outright.
- **Password hashes**: PHC string `$argon2id$v=19$m=65536,t=1,p=4$<salt>$<hash>`; `domain/user.HashPassword(pw, rand)` / `VerifyPassword(hash, pw) (bool, error)`. Verify must be constant-time on the hash compare and run against `DummyHash` when no user exists.
- **Session cookie**: name `edigo_session`; raw token only in the cookie; SHA-256 hex stored. CSRF token random 32 bytes hex, stored on the session row, compared constant-time.
- **Auth middleware order**: bearer token → existing path (unchanged); else cookie → session lookup (join users, reject expired/disabled) → principal. Mutating methods with cookie auth require `X-CSRF-Token`.
- **Config additions**: `EDIGO_INSECURE_COOKIES` (default false; true only for plain-HTTP dev), `EDIGO_SESSION_TTL_HOURS` (default 168).
- Story service content checks: `Create` checks parent full_slug + type slug; `Update/Delete/Publish/Unpublish/Restore` check the loaded story; `Move` checks old AND new paths. The check runs inside the use case right after the load, before any mutation.

## Task order
01 domain (user+rbac+migration) → 02 session+user use cases → 03 principal/authz + middleware → 04 mgmt endpoints (auth, users, roles, members) → 05 enforcement wiring (guards + story/asset/type checks) → 06 actor attribution → 07 integration matrix tests → 08 docs. Commit after each.
