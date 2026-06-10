# Task 08 — Docs

- `docs/users-and-roles.md`: user model, admin bootstrap flow, role/rule cookbook (the blog-editor example end-to-end with curl), enforcement matrix table, login/CSRF flow for SPA clients (cookie + X-CSRF-Token), session lifetimes, throttling behavior, accepted limitation (list endpoints not prefix-filtered).
- Update `docs/api/management.md` (auth/users/roles/members endpoints; note which guards apply per route group), `docs/configuration.md` (EDIGO_INSECURE_COOKIES, EDIGO_SESSION_TTL_HOURS), `docs/extending.md` (new hooks/events, envelope `actor` field), `docs/index.md` pillar table (users ✅).
- Verify env vars/routes against code; commit: `task 08: users-rbac documentation`.

## Security constraints (from security-review.md)
- Document: space.manage = transitively full space control [U15]; prefix/type scoping confines WRITES AND PUBLISHES, NOT READS [U19]; throttle ignores XFF + proxy/NAT caveat [U6]; EDIGO_INSECURE_COOKIES dev-only + startup warning; admin-set initial passwords delivered out-of-band and rotated; folder ops within scope bypass the type filter [U20].
