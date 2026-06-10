# Extending edigo

Two extension surfaces today (webhooks and the Node plugin runtime arrive in roadmap run 4). Both are wired at compile time in `cmd/edigo/main.go`.

## Synchronous hooks — mutate or veto

`Before` hooks run **before the use-case transaction opens** (for uploads: before the binary touches storage). They receive the command, may return a mutated copy, or return an error to veto the operation — a `ValidationError` becomes a 422 response. `After` observers run post-commit; their panics are recovered and logged, never propagated. Hooks execute with full application trust; registration is compile-time only, and by convention hooks must not mutate auth-derived fields (`SpaceID`). Domain validation always runs after the Before chain.

| Hook point | Command type |
|---|---|
| `space.create` / `space.update` | `app/space.CreateCmd` / `UpdateCmd` |
| `space.delete` | space id (`string`) |
| `token.create` / `token.revoke` | `app/token.CreateCmd` / `RevokeCmd` |
| `contenttype.create` / `update` / `delete` | `app/contenttype.CreateCmd` / `UpdateCmd` / `DeleteCmd` |
| `story.create` / `update` / `move` / `delete` | `app/story.CreateCmd` / `UpdateCmd` / `MoveCmd` / `DeleteCmd` |
| `story.publish` / `story.unpublish` | `app/story.PublishCmd` |
| `asset.upload` / `update` / `delete` | `app/asset.UploadCmd` / `UpdateCmd` / `DeleteCmd` |
| `assetfolder.create` / `update` / `delete` | `app/asset.FolderCreateCmd` / `FolderUpdateCmd` / `DeleteCmd` |
| `user.create` / `update` / `delete` | `app/user.CreateCmd` / `UpdateCmd` / user id |
| `role.create` / `update` / `delete` | `app/rbac.RoleCmd` / `RoleCmd` / role id |
| `membership.create` / `delete` | `app/rbac.AddMemberCmd` / membership id |

Reference hook: `internal/adapters/hooks/examples/require_field.go` — set `EDIGO_HOOK_REQUIRE_FIELD=seo_title` and publishing is vetoed until the draft contains that field.

## Async domain events — observe

Every committed state change emits an event through a **transactional outbox**: at-least-once delivery, never an event for a rolled-back change, never a lost event for a committed one. Subscribe by type on topics `edigo.events.<type>`:

```
space.created|updated|deleted
contenttype.created|updated|deleted
story.created|updated|moved|deleted|published|unpublished
asset.uploaded|updated|deleted
user.created|updated|deleted          (space-less: space_id empty)
role.created|updated|deleted
membership.created|deleted
```

Envelope: `{id, type, space_id, entity_id, actor, occurred_at, payload}` — `actor` is the acting principal (`root`, `token:<id>`, `user:<id>`, `system`), always server-derived. Payloads are deliberately slim — ids, slugs, filenames, language context; never tokens, never emails, never full content. Subscriber errors are retried 5× with backoff, then the event is dropped with an `ERROR` log carrying its id (recoverable from the `outbox` table; forwarded rows are kept, marked `published_at`). A panicking subscriber is contained.

The bus is Watermill GoChannel in-process today; swapping to NATS touches only `internal/adapters/bus`.

## Webhooks & remote hooks (shipped)

The async (signed webhooks with retries/dead-letter/redelivery) and sync (remote hooks: HTTP mutate/veto with fail modes) surfaces plus the `@edigo/plugin-host` TypeScript package are documented in [webhooks-and-plugins.md](webhooks-and-plugins.md).
