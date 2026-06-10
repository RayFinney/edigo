# Task 02 — User + session use cases, repos

- `app/user.Service` (canonical shape): `Create` (admin sets initial password), `Update` (name/email/is_admin/disabled; NOT password), `SetPassword(adminCmd)`, `ChangeOwnPassword(userID, current, new)` (verify current; delete all other sessions), `Delete` (cascades sessions+memberships via FK), `Get`, `List` (paginated). Emits user.* events.
- `app/session.Service`: `Login(email, password, now)` → throttle check → load by lowercased email (unknown → verify against DummyHash, uniform error) → verify → reject disabled → create session (new token via crypto/rand reader injected, csrf token likewise, TTL from config) → return (session, user, rawToken, csrf). `Logout(sessionID)`. `Validate(rawToken, now)` → session+user join, expired → delete + 401, disabled user → 401. `DeleteAllForUser(userID, exceptSessionID)`.
- Throttle: `app/session/throttle.go` — fixed-window in-memory map (key: "email:<lower>" and "ip:<addr>"), 10 fails/15min, success resets email key; `Clock` injected; concurrency-safe; bounded size (LRU-ish purge of expired windows on access).
- `postgres/{users,sessions,roles,memberships}.go` repos: users (lower(email) lookups), sessions (by token_hash, delete expired opportunistically on validate), roles (rules JSONB round-trip), memberships (join role for resolution: `GetRoleForUser(ctx, spaceID, userID) (rbac.Role, error)`).
- Roles/membership use cases: `app/rbac.Service` — role CRUD (validate; delete in use → 409), membership add/remove (user+role must exist, role must belong to the space; one per user/space → 409 on dup).
- Unit tests: login uniform-error paths (unknown email vs wrong password indistinguishable in error AND both run a verify), throttle window math with fake clock, expired-session rejection, change-password invalidates other sessions, role-in-use 409.
- Verify + commit: `task 02: user, session, rbac use cases + repos`.

## Security constraints (from security-review.md)
- One global semaphore (limit 4) around EVERY argon2 op: login verify, dummy verify, hash-on-set, current-password verify — dummy path acquires identically. [U1]
- Login order: throttle check -> load-or-dummy -> verify -> disabled check -> session create. Both throttle keys increment on every failure regardless of account existence; 429 body+headers byte-identical. [U3, U4]
- Throttle: hard entry cap with evict-oldest; keys = SHA-256(lower(email)) / SHA-256(RemoteAddr host); XFF/X-Real-IP never consulted; keys never logged. [U5, U6]
- Session + CSRF tokens from injected io.Reader (crypto/rand in main); login never reads the inbound cookie. [U7]
- Validate: expires_at > now (injected clock) before principal construction; expired -> delete + 401. [U10]
- Admin SetPassword deletes ALL target-user sessions; ChangeOwnPassword deletes all but current and counts current-password failures in the throttle (user-id key). [U21, U22]
- Membership role loaded WHERE id = $1 AND space_id = $2 — uniform failure on cross-space refs. [U16]
- Login passwords >512 bytes -> uniform 401 without hashing. [U2]
- Space deletion removes roles/memberships in-tx (or FK violation maps to 409, never 500). [housekeeping]
