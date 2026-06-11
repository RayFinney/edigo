# Content model

## Spaces

A **space** is the tenancy root: every content type, story, token, and asset belongs to exactly one space, and the isolation is enforced inside every database query. A space declares its languages: `default_language` plus an ordered `languages` list (codes like `en`, `de`, `de-AT` — two-letter, optional region; underscores are impossible by validation).

## Content types

A content type defines a schema. Two kinds:

- **root** — addressable stories (pages, posts) are instances of root types
- **nestable** — components ("bloks") usable inside `bloks` fields

A schema is an ordered list of fields:

| Field type | Value shape | Notes |
|---|---|---|
| `text`, `textarea` | string | translatable |
| `richtext` | object | stored opaque (e.g. ProseMirror doc); translatable |
| `number` | number | |
| `boolean` | bool | |
| `datetime` | RFC3339 string | |
| `option` | string | requires declared `options`; translatable |
| `link` | string | translatable |
| `asset` | asset UUID string | existence-validated against the space's assets; the Delivery API resolves it to `{id, filename, url, alt}` (alt follows the requested language; deleted assets become `null`) |
| `bloks` | array of component objects | optional `blok_whitelist` of nestable slugs (empty = any nestable) |
| `reference` | array of story UUID strings | stored, not dereferenced (v1) |

Per-field flags: `required` (enforced **only at publish**), `translatable` (value-shaped types only), `default`.

Field names: `[a-z][a-z0-9_]*`, unique, never `component`/`_uid`, never containing `__i18n__`. Schemas are validated on save; deleting a type still used by stories is rejected (409). Slug and kind are immutable after creation.

## Stories & folders

Stories form a tree: **folders** (no content) organize **stories** (content). Each node has a `slug` (`[a-z0-9-]+`, unique among siblings) and a materialized `full_slug` (`blog/post-1`); moving a folder atomically recomputes all descendant slugs. Folders with children cannot be deleted; deletes are soft.

Story content is a JSON tree validated against the schema: unknown keys are rejected, every `bloks` element carries its component name and a server-generated, stable `_uid` (the future visual editor's anchor), nesting is capped at depth 32.

## Draft, publish, history

Every story has a **draft** (the working copy) and optionally a **published** version (frozen at publish time — later draft edits never leak into delivery). Publishing runs full validation including `required` fields; drafts may be incomplete. Every save and publish appends to an immutable version history; restoring a version writes it as a new draft through the normal save path (hooks and validation apply). Folders cannot be published.

## API tokens

Space-scoped bearer tokens, SHA-256-hashed at rest, shown exactly once at creation:

- `management` — full read/write on its space
- `delivery` — read-only on the Delivery API; with `published_only: true` it cannot read drafts (the safe choice for public frontends)

The root token (env) bootstraps: it alone creates spaces and may act in any space.
