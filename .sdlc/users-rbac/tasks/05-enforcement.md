# Task 05 — Enforcement wiring

- Route guard mapping per FR4 across server.go: stories read → `content.read`; story mutations → `content.write`; publish/unpublish → `content.publish`; assets/asset-folders writes → `assets.write`, reads → any-membership; content-types CUD → `types.manage`, reads → any-membership; spaces/tokens/roles/members → `space.manage` (space GET → any-membership).
- Story service fine checks via `authz.CheckContent` (already allows non-user principals): Create (parent path + type slug — resolve type slug from the loaded content type), Update/Delete (loaded story full_slug + its type slug), Publish/Unpublish (same, action content.publish), Move (old AND new parent paths, content.write), Restore (content.write on the story). Folders: ctSlug "".
- Asset service: no subtree scoping (assets aren't in the story tree) — guard level only.
- ListStories for scoped users is NOT filtered by prefix in v1 (read returns metadata they can already see via guard `content.read` space-wide) — document as accepted limitation in docs + security review.
- Integration smoke inside this task: editor-role user can write under allowed prefix, 403 outside; publish denied without content.publish.
- Verify + commit: `task 05: rbac enforcement (guards + content scoping)`.

## Security constraints (from security-review.md)
- Create/move targets checked as the RESULTING full_slug (joinSlug(parent, slug)); move checks old full_slug AND new resulting full_slug; boundary tests incl. scope root. [U18]
- CheckContent runs inside the use case immediately after load, before any mutation. [U14]
- Route-coverage matrix test: every /mgmt/v1 route except login rejects unauthenticated; every space-scoped route denies a membership-less session user. [U14]
- SHOULD: CheckContent(content.read) on single-story GET + versions read; if declined, U19 docs wording mandatory.
- Delivery routes stay token-graded, outside RBAC. [U13]
