# Requirements — studio-foundation (run 6)

Scope per ROADMAP run 6. Autonomous PO decisions with rationale. The studio is the management UI for humans; the visual editor (run 7) mounts INSIDE this shell, so the form generator and app skeleton built here are run 7's foundation.

## PO decisions

| Decision | Choice | Rationale |
|---|---|---|
| API access architecture | **Same-origin proxy**: Next.js `rewrites()` forwards `/mgmt/v1/:path*` and `/cdn/v1/:path*` to `EDIGO_BASE_URL`. The browser only ever talks to the studio origin | The run-3 session cookie is `HttpOnly, SameSite=Lax` (auth.go) — cross-origin XHR would not carry it. Proxying makes cookies+CSRF work unchanged, needs zero Go changes, and avoids CORS entirely |
| Auth flow | Login page POSTs `/mgmt/v1/auth/login` (proxied); session cookie set by the Go server passes through the proxy; client keeps `csrf_token` from login//auth/me **in memory only** and sends `X-CSRF-Token` on mutations; 401 anywhere → redirect to /login | Matches run-3 contract exactly; no token storage in localStorage |
| Space discovery (carried run-6 PO decision) | **Go change**: `GET /mgmt/v1/spaces` accepts user principals — members get their member spaces (JOIN memberships), instance admins get all spaces, root keeps all; machine tokens stay 403 | Studio's space switcher is dead without it; smallest possible API change; closes the carried backlog item |
| Space creation in studio | Out — `POST /spaces` stays root-token-only; studio shows guidance for bootstrapping via API | Changing the creation trust model is not this run's job |
| UI stack | Next.js 15 App Router + TS + **Tailwind v4 + shadcn/ui** (locked stack decision); dark-friendly neutral theme | Locked in roadmap |
| Data layer | **TanStack Query** for server state (queries keyed per space, invalidation after mutations); plain `fetch` wrapper (`lib/api.ts`) handling CSRF injection + error normalization (422 `details` surfaced per-field) | The studio is mutation-heavy across many screens; manual refetch choreography would be worse complexity |
| Rendering mode | The studio is a **client-side app** behind login: pages are client components over TanStack Query; no RSC data fetching (`force-dynamic`, no caching of authed data) | Authed, per-user, highly interactive — RSC adds nothing but cookie-forwarding complexity |
| Form generator | Schema-driven `<FieldInput>` per field type: text/textarea→inputs, richtext→**JSON textarea (v0)**, number/boolean/datetime/option/link→native controls, asset→AssetPicker dialog, bloks→nested blok list with add (whitelist-aware)/remove/**dnd-kit reorder**, reference→UUID list editor (v0). Built as standalone components (`components/story-form/`) because run 7 re-embeds them | Roadmap: "built here as a standalone component because run 7 reuses it inside the editor". Richtext editing UX is run 7+ scope |
| i18n editing | Language switcher (space.languages) in the story form; non-default language shows translatable fields as `field__i18n__lang` overlay values with "untranslated → falls back" indicator; non-translatable fields read-only in non-default mode | Matches the run-1 storage convention exactly; server strips `__i18n__` on delivery |
| Draft semantics | Form edits buffer locally; explicit **Save draft** button (PUT story); **Publish/Unpublish** buttons surface 422 validation `details` inline; version history panel (list + restore) | Autosave is run 7 (debounced via editor); explicit save keeps v0 predictable |
| Asset library | Folder browser + search + paginated grid, multipart upload, metadata edit (filename, per-language alt), soft delete; `AssetPicker` dialog reused by the asset field | FR from roadmap; picker is what the form needs |
| Settings screens | Tokens (create→show-once, list, revoke), Webhooks (CRUD + secret-once + deliveries list + redeliver), Remote hooks (CRUD + secret-once), Roles (CRUD with rules editor: actions/path_prefix/content_types), Members (list/add by user id/remove; admin-only user directory lookup via GET /users when principal is admin) | Completes "token/webhook management screens" + the RBAC cookbook surface |
| Studio port | dev/start on **:3002** (demo 3000, docs 3001) | Convention |
| Out of scope | Visual editor + presence/locking (run 7), autosave, user self-registration, space create/delete UI, richtext WYSIWYG, drag-move in the content tree (move via dialog v0; tree dnd is run 7 polish), Vue SDK | Roadmap |

## Functional requirements

**FR1 Go: user-scoped space listing** — `GET /mgmt/v1/spaces`: root → all; instance-admin user → all; member user → member spaces only; delivery/management tokens → 403. Repo `ListForUser` (JOIN memberships), service `ListFor(principal)`, route guard swap, integration test (member sees only theirs, admin sees all, token 403), api/management.md row update.

**FR2 Studio scaffold** — `web/studio`: Next.js 15 + Tailwind v4 + shadcn/ui; `next.config.ts` rewrites `/mgmt/v1/*`+`/cdn/v1/*` → `EDIGO_BASE_URL`; `lib/api.ts` (CSRF header injection, JSON errors normalized to `{status, error, details}`, 401 → login redirect); login page; `AuthProvider` (me query, csrf in memory); protected layout; logout.

**FR3 Shell + switcher** — sidebar nav (Content, Assets, Content types, Settings), space switcher (FR1 data), routes under `/spaces/[spaceId]/…`, space dashboard (name, languages, quick links).

**FR4 Content-type builder** — list/create (name, slug, kind immutable after create)/edit; schema editor: ordered field rows (add/remove/reorder), type select (10 types), flags (required, translatable where value-shaped, default, options for option-type, blok_whitelist for bloks referencing nestable types), save → PUT; 409/422 surfaced.

**FR5 Content tree** — story tree browser: lazy folder expansion (`?folder=`), type-badged rows, create story/folder dialog (root-type picker, slug field), move dialog (destination folder picker + position), delete (folder-empty 409 surfaced), link to story form.

**FR6 Story form** — schema-driven form from the story's content type; all 10 field types editable (per PO table); bloks: nested list, add from whitelist (or any nestable), remove, dnd-kit reorder, recursive nesting; language switcher + untranslated indicators; Save draft / Publish / Unpublish with inline 422 details; version history side panel (list versions, view snapshot meta, restore → confirm).

**FR7 Asset library** — `/spaces/[id]/assets`: folder sidebar (create/rename/delete folders), search box, paginated grid with previews (`?w=` thumbnails for rasters), upload button (multipart), detail drawer (filename, per-language alt, delete); `AssetPicker` dialog component (same browser, select-mode) wired into the form's asset field showing the picked asset's preview + clear.

**FR8 Settings** — `/spaces/[id]/settings`: tabs Tokens / Webhooks / Remote hooks / Roles / Members per PO decisions; all secrets shown exactly once in a copy-to-clipboard dialog and never rendered again.

**FR9 Docs + verification** — `docs/studio.md` (setup, auth model incl. proxy rationale, screen guide, RBAC interplay); index.md links + pillar row; full verification: `pnpm -r build`+`test` green, Go suite green, studio `next build` green without CMS, live smoke (login → browse seeded demo space → edit+publish a story → asset upload → token create).

## Non-functional
- `next build` green without a running CMS (no build-time data fetching).
- No `dangerouslySetInnerHTML`; all content rendered as text through React.
- Tokens/secrets never persisted client-side (memory-only CSRF; show-once dialogs).
- Bundle hygiene: no server-only env leaked (`EDIGO_BASE_URL` is server-side, used only by rewrites).
- Go: hexagonal boundaries respected (ListForUser through repo port); full suite green.
- Per-task commits.
