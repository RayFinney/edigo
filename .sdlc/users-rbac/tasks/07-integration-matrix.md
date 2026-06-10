# Task 07 — Integration matrix

`internal/integration/rbac_test.go` (+ auth_test.go): full-stack scenarios —
- login lifecycle: login (cookie+csrf) → me → mutate without CSRF header → 403 → with header → 200 → logout → 401; wrong password vs unknown email → identical 401 bodies; throttle → 429 after 10 failures (fake clock not feasible over HTTP — use the service-level unit test for window math, integration asserts the 429 occurs and the body is uniform).
- admin bootstrap: root creates admin user; admin creates a normal user, space role ("editor": content.read+write+publish under `blog`, types [`page`]), membership.
- matrix: editor writes under blog → 201; outside blog → 403; wrong type under blog → 403; move from blog to outside → 403; publish allowed (has content.publish); types.manage denied → 403; tokens endpoint denied → 403; second space entirely 403 (no membership).
- disabled user: admin disables → existing session 401.
- session expiry: short EDIGO_SESSION_TTL via harness override → 401 after expiry (manipulate by direct DB update of expires_at, no sleeps).
- backward compat: root + management tokens still pass all earlier suites untouched.
- Verify + commit: `task 07: rbac/auth integration matrix`.

## Security constraints (from security-review.md)
- MUST assert: identical 401 bodies (unknown email / wrong password / disabled); identical 429 across existence; CSRF 403 without header AND with wrong-but-equal-length header; session cookie on /cdn/v1 -> 401; deleted user session -> 401; expired session -> 401 (expires_at manipulation); cross-space role membership rejected; U18 boundaries (blog-x denied under blog; move out denied both directions). [U3, U4, U11, U13, U18]
- All run-1/2 suites stay green with root/management tokens (machine-credential regression). 
