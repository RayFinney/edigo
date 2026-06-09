# Task 05 — Draft/published versioning & history

**Goal:** Publish lifecycle with full validation at the gate, plus append-only history enabling rollback.

## Deliverables
- Domain (`internal/domain/story`): published state on Story (`PublishedContent map[string]any`, `PublishedAt *time`); `Publish()` requires publish-mode validation to have passed; `Unpublish()`. Events: `StoryPublished` (payload: full_slug, language list present in content), `StoryUnpublished`.
- `internal/app/story`: `PublishStory` (validate publish-mode incl. required fields → copy draft to published → version row → event), `UnpublishStory`, `ListStoryVersions`, `RestoreStoryVersion` (loads snapshot, writes it as new draft via the normal `UpdateStory` path — so hooks/events/validation apply).
- Versions: every `UpdateStory` and `PublishStory` appends to `story_versions{id, story_id, action(save|publish), content JSONB, created_at}` in the same tx. No retention policy.
- Postgres: migration `0005` — `published_content`, `published_at` columns; `story_versions` table, index `(story_id, created_at desc)`.
- `httpapi`: `PUT /mgmt/v1/spaces/{spaceId}/stories/{id}/publish`, `.../unpublish`, `GET .../versions` (paginated, snapshots omitted from list, fetch single via `GET .../versions/{vid}`), `POST .../versions/{vid}/restore`.
- Publishing a folder → 422. Publishing with missing required field → 422 with field details.

## Verify
- Unit: publish copies draft verbatim; required-field gate fires on publish not save; restore goes through UpdateStory (fake registry sees the Before hook).
- Integration: save → publish → save again (draft differs from published) → version list shows 3 rows → restore v1 → draft equals v1 content; unpublish clears published_at.

## Security constraints (from security-review.md)
- MUST: version endpoints are management-token-only (inherit `/mgmt` auth); a delivery token can never read `story_versions`. [T7]
- MUST: `RestoreStoryVersion` goes through `UpdateStory` so hook chain + draft validation apply to restored snapshots — regression-guard this in tests. [T19]
- NOTE: unbounded `story_versions` growth is an accepted v1 risk (documented; no retention policy). [T21]
