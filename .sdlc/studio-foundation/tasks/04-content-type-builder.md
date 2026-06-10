# Task 04 - Content-type builder

- `/spaces/[id]/content-types`: table (name, slug, kind, field count), create dialog (name, slug `[a-z0-9-]+`, kind root|nestable — both immutable after create, said in UI), delete with 409 surfacing ("still used by stories").
- `/spaces/[id]/content-types/[typeId]`: schema editor —
  - ordered field rows: name (`[a-z][a-z0-9_]*`, uniqueness checked client-side), type select (10 types), remove, move up/down (buttons fine here; dnd is for bloks values, not schema)
  - per-field detail: required, translatable (only for value-shaped types: text, textarea, richtext, option, link — disable otherwise), default (text input, typed best-effort), options editor (string list) when type=option, blok_whitelist multi-select of nestable type slugs when type=bloks
  - Save → `PUT {name, schema}`; 422 details mapped to field rows; dirty-state indicator.
- Field-type metadata table in `lib/schema.ts` (which types translatable, which need options/whitelist) — exported, the story form (task 06) reuses it.

Commit: `task 04: content-type builder`.

## Security constraints
- Verify/extend server rejection of reserved field names (constructor, prototype DO match the [a-z][a-z0-9_]* pattern) + test; client-side reserved/duplicate name UX guard [S29].
- Schema length cap <=100 server-side (add if missing) + client add-button cap [S30]. kind/slug immutable everywhere.
