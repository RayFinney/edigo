# Task 01 — User + RBAC domain, migration 0008

- `domain/user`: `User{ID, Email, Name, PasswordHash, IsAdmin, DisabledAt *, CreatedAt, UpdatedAt}`; `Validate()` (email regex + lowercase normalization, name nonempty); `HashPassword(pw string, rand io.Reader)` (argon2id PHC, reject <10 chars), `VerifyPassword(hash, pw)` (parses PHC params, constant-time compare), exported `DummyHash` for unknown-email timing equalization.
- `domain/rbac`: `Action` enum (6 actions per FR4), `Rule{Actions, PathPrefix, ContentTypes}`, `Role{ID, SpaceID, Name, Rules}`; `Role.Validate()` (known actions, prefix grammar `^$|^[a-z0-9-]+(/[a-z0-9-]+)*$`, no empty type slugs); `Role.Allows(action Action, fullSlug, ctSlug string) bool` — content actions match prefix (exact segment boundary: prefix `blog` matches `blog` and `blog/x`, not `blog-x`) and type list (folders: empty ctSlug passes the type filter); non-content actions ignore scope.
- Events (`domain/event`): `UserCreated/Updated/Deleted{ID}`, `RoleCreated/Updated/Deleted{Space, ID}`, `MembershipCreated/Deleted{Space, ID, UserID...}` — ids only, never emails. Envelope gains `Actor string` field (json `actor`) — wire-compat additive.
- Hook names: `user.create/update/delete`, `role.create/update/delete`, `membership.create/delete`.
- Migration `0008_users_rbac`: `users` (email text unique on lower(email) via unique index, password_hash, is_admin bool, disabled_at, timestamps), `sessions` (id uuid PK, user_id FK CASCADE, token_hash unique, csrf_token, created_at, expires_at), `roles` (id, space_id FK RESTRICT, name, rules jsonb, timestamps, unique(space_id,name)), `memberships` (id, user_id FK CASCADE, space_id FK RESTRICT, role_id FK RESTRICT, created_at, unique(user_id, space_id)); `story_versions ADD COLUMN created_by text NOT NULL DEFAULT ''`.
- Unit tests: hash/verify round-trip + wrong password + tampered PHC + short password; Allows() table (prefix boundaries, type filters, folder pass, non-content ignore-scope); role validation.
- Verify + commit: `task 01: user+rbac domain, migration 0008`.

## Security constraints (from security-review.md)
- DummyHash generated with exact production params (timing-indistinguishable verify). [U3]
- HashPassword rejects <10 chars and >512 bytes. [U2]
- VerifyPassword bounds parsed PHC params (v=19, m<=262144KiB, t<=16, p<=8, keyLen==32); out-of-bounds = failed verify, never an allocation. [U24]
- Derived-key compare via crypto/subtle.ConstantTimeCompare. [U3]
- Role.Allows: exact segment-boundary prefix matching (blog matches blog, blog/x; never blog-x) with boundary table tests incl. scope-root and empty prefix. [U18]
- FKs: sessions.user_id CASCADE, memberships.user_id CASCADE, memberships.role_id RESTRICT, roles.space_id RESTRICT; unique index lower(email). [U16]
- No email field on any event struct — ids only. [U23]
