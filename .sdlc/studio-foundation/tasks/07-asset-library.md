# Task 07 - Asset library + picker

- `/spaces/[id]/assets`: folder sidebar (`GET /asset-folders`, create/rename/delete with 409 surfacing), search input (`?search=`), grid of cards — raster previews via `<img src="{url}?w=320&format=auto">`, non-image types get an extension tile; pagination (load more).
- Upload button: file input (multi), multipart POST per file with optional `folder_id`; progress per file; errors surfaced (413 size cap, 422 type).
- Detail drawer on click: big preview, filename edit, per-language alt fields (space.languages), folder move (select), delete (confirm), copy-URL button (absolute CMS URL).
- `components/asset-picker.tsx`: dialog variant of the browser (folders+search+grid, click = select) returning `{id, url, filename}`; wire the story-form asset field: picked state shows thumbnail + filename + clear button, stores the uuid in content.

Commit: `task 07: asset library + picker`.

## Security constraints
- Previews via plain <img> only; SVG protection is server-side (attachment+sandbox) — never iframe/object/embed [S17].
- Filenames are text, never path-joined [S15]. Upload 413/422 surfaced, no auto-retry [S24].
