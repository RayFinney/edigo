# Task 01 - Go: user-scoped space listing

Closes the carried run-6 PO decision (admin/member space discovery).

- `app/space.Repo` += `ListForUser(ctx, userID string) ([]space.Space, error)`; postgres impl: `SELECT s.* FROM spaces s JOIN memberships m ON m.space_id = s.id WHERE m.user_id = $1 ORDER BY s.name`.
- `app/space.Service` += `ListForUser(ctx, userID)` (plain read, no hooks — mirrors List/Get).
- httpapi: replace `requireRoot` on `GET /mgmt/v1/spaces` with a handler-level branch: principal root → all; KindUser+IsAdmin → all; KindUser → ListForUser(p.ID); KindToken → 403 (uniform ErrForbidden). New tiny guard `usersOrRoot` or branch inside `list` — pick whichever keeps auth.go conventions.
- Integration test (users_rbac or spaces test file): member user sees only their space; admin sees all; management token → 403; root still sees all.
- docs/api/management.md: update the Spaces table row.

Commit: `task 01: user-scoped space listing`.

## Security constraints
- Principal branch exactly: root all / KindUser+IsAdmin all / KindUser ListForUser / KindToken uniform 403 [S18,S1].
- INNER JOIN memberships, parameterized; integration test: member-only visibility, admin all, token 403, root unchanged [S18].
