# Task 04 — Auth, users, roles, members endpoints

- `httpapi/authn.go`: `POST /mgmt/v1/auth/login` (throttled; sets cookie `HttpOnly; SameSite=Lax; Path=/; Secure` unless insecure-cookies config; returns `{user, csrf_token}`), `POST /mgmt/v1/auth/logout`, `GET /mgmt/v1/auth/me` (user + memberships incl. space slug/role name + csrf_token), `PUT /mgmt/v1/auth/password`. Login/logout/me are mounted INSIDE the auth-wrapped mgmt mux EXCEPT login (no credentials yet) — login mounts on the outer mux at the exact path.
- `httpapi/users.go`: admin-or-root-only CRUD per FR1; DTO never includes password_hash; create requires password; `PUT .../users/{id}/password` admin set.
- `httpapi/roles.go`, `members.go`: per-space CRUD guarded by `space.manage`. Role DTO: `{id, name, rules:[{actions, path_prefix, content_types}]}`. Member DTO includes user id/email/name + role id/name.
- Session cookie flags from config; cookie cleared on logout.
- Verify + commit: `task 04: auth/users/roles/members endpoints`.

## Security constraints (from security-review.md)
- Login registered as exactly POST /mgmt/v1/auth/login on the outer mux; regression tests: unauthenticated me/logout/password -> 401. [U12]
- Login handler requires Content-Type: application/json (422 otherwise). [U11]
- Cookie: HttpOnly; SameSite=Lax; Path=/; Secure unless insecure flag; NO Domain attribute. [U9]
- password_hash in no DTO/log/error; password fields write-only; is_admin settable only on the admin user-Update DTO. [U17, U23]
- Logout clears cookie + deletes row, requires CSRF.
