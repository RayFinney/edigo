# Task 08 — i18n resolution & Delivery API

**Goal:** The read side: public, delivery-token-authed API serving published (or draft) stories with server-side language resolution. Completes the i18n mechanism whose storage half was built in task 04.

## Deliverables
- `internal/domain/story/i18n.go` (extend): `ResolveLanguage(content map[string]any, lang, defaultLang string) map[string]any` — pure function: walks the tree (incl. nested bloks), for each translatable-style key set replaces base value with `__i18n__<lang>` value when present and non-empty, **strips all `__i18n__` keys from output**. Requested lang == default → strip-only. (Resolution is schema-independent by design — it operates on the key convention — document why: deleted/changed schemas must not break delivery.)
- `internal/app/delivery`: read-only use cases `GetStoryBySlug{FullSlug, Version, Language}`, `ListStories{StartsWith, ContentType, Page, PerPage, Version, Language}`. Rules: version=published → only stories with `published_at` (404/filtered otherwise); version=draft → token must allow drafts; language must be in space's declared list (422 otherwise), default when omitted; resolution applied to the returned content.
- `httpapi` delivery routes: `GET /cdn/v1/stories/{full_slug...}` (wildcard path), `GET /cdn/v1/stories` with query params. Auth: delivery **or** management tokens accepted; `delivery` tokens with `PublishedOnly` → `version=draft` rejected 403. Space inferred from token (no space in path — Storyblok-style). Response DTO: `{story: {uuid, name, slug, full_slug, content_type, published_at, content}}`; list adds `{stories: [...], total, page, per_page}` with `per_page` cap 100.
- Folders are never returned by slug-get (404); list with `starts_with` filters folders out but uses them for the prefix.

## Verify
- Unit: resolution table — translated present, missing (fallback), empty-string (fallback), nested blok translation, strip-only for default lang, no `__i18n__` key survives in any output.
- Integration: publish story with `title` + `title__i18n__de`; `?language=de` → German title, no i18n keys; `?language=fr` (declared, untranslated) → default title; `?language=xx` (undeclared) → 422; published-only token + `version=draft` → 403; unpublished story → 404 on published.
- Full-pipeline smoke: space → types → story → publish → deliver in `de` — this becomes the repo's canonical end-to-end test.

## Security constraints (from security-review.md)
- MUST: `version=published` responses are assembled exclusively from `published_content`/`published_at`; integration test mutates the draft post-publish and asserts the published delivery response is unchanged. [T7]
- MUST: delivery queries filter `deleted_at IS NULL`; integration test: publish → soft-delete → delivery GET → 404. [T8]
- MUST: unpublished and nonexistent slugs return an identical 404 body under `version=published` (no existence oracle). [T7]
- MUST: `?language=` accepted only if in the space's declared languages (422 otherwise) — the input gate keeping `ResolveLanguage` key construction safe. [T9]
- MUST: `starts_with` parameterized with `LIKE` metacharacters escaped; `per_page` capped at 100. [T16]
- MUST: keep the "no `__i18n__` key survives in any output" unit test as a permanent regression guard. [T9]
- MUST: README documents the headless XSS boundary — content is opaque JSON; HTML escaping/sanitization is the consuming frontend's responsibility. [T12]
- MUST: `ResolveLanguage` enforces the same max nesting depth (32) as validation. [T11]
