# Task 06 - Story form (form generator v0)

`/spaces/[id]/content/story/[storyId]` + `components/story-form/*` (standalone — run 7 re-embeds).

- Load story + its content type (content_type_id from DTO) + space languages.
- `<StoryForm schema content language defaultLanguage onChange>` renders per-field editors from `lib/schema.ts`:
  - text/link → Input; textarea → Textarea; richtext → JSON textarea with parse validation (v0); number → number input; boolean → Checkbox; datetime → datetime-local input mapped to RFC3339; option → Select from declared options; asset → AssetPicker stub button (wired in 07: store uuid, show id meanwhile); reference → uuid-list editor (add/remove rows); bloks → BlokListEditor.
  - BlokListEditor: cards per element (component name + summary), collapse/expand to a nested StoryForm fields view (recursive), add-menu from blok_whitelist (else all nestable types), remove, **dnd-kit sortable reorder**. New bloks get `component` only (server assigns `_uid`).
- i18n: language tabs from space.languages; default lang edits bare keys; other langs edit `<field>__i18n__<lang>` for translatable fields (untranslated badge + fallback preview of default value), non-translatable fields shown disabled with default-language value.
- Toolbar: Save draft (PUT {name, content}; name editable inline), Publish, Unpublish — 422 `details` rendered inline at top AND mapped to fields where keys match; success toasts.
- Version history sheet: `GET …/versions` list (actor, action, created_at), restore button (`POST …/versions/{vid}/restore`) with confirm → reloads form.
- Local dirty buffer; warn on navigate with unsaved changes (beforeunload + route guard best-effort).

Commit: `task 06: story form generator`.

## Security constraints
- Shallow immutable form updates keyed by SCHEMA field names; no deep-merge of API JSON; Object.hasOwn for content key reads [S14,S29].
- Richtext JSON.parse in try/catch -> user-facing validation [S14]. Blok add disabled at depth >=16 [S25].
- Mutations never retry 4xx; 422 details rendered as text [S23]. All values rendered as React text [S14].
