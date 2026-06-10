# Task 09 - Docs + verification

- `docs/studio.md`: running the studio (env: EDIGO_BASE_URL, port 3002), auth model (proxy architecture + why: SameSite=Lax cookie, CSRF header, sessions), bootstrap recipe (root token → create user via API → role → membership → login), screen guide per section, RBAC interplay (what non-managers don't see/can't do), secrets show-once policy.
- docs/index.md: pillar row update (studio shipped) + reading-guide link. docs/api/management.md already updated in 01 — verify.
- README: apps list note (demo 3000, docs 3001, studio 3002).
- Full verification: `pnpm -r build` + `pnpm -r test` green from frozen-lockfile state; `go vet ./...` + full `go test ./...` (integration env) green; studio build green without CMS; live smoke — create studio user+role+membership via API, login, browse demo space, edit hero headline + save + publish, verify on demo site, upload asset, create+revoke token, create webhook (see secret once).
- Update ROADMAP run-6 entry → shipped.

Commit: `task 09: studio docs + verification`.

## Security constraints
- Bundle grep: no EDIGO_BASE_URL value / secret env names in client output [S3,S11].
- studio.md documents proxy rationale, CSRF model, login throttle, show-once policy, upload-quota ops note, prod host separation [S4,S5,A6].
- Live smoke negative test: non-member sees no demo space + 403 on direct navigation [S18].
