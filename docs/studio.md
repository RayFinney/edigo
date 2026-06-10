# Studio (web/studio)

The management UI: spaces, content types, the content tree, a schema-driven story editor with field-level i18n, the asset library, and space settings (tokens, webhooks, remote hooks, roles, members). Next.js 15 + shadcn/ui, port **3002** (demo is 3000, docs 3001).

```sh
pnpm install
EDIGO_BASE_URL=http://localhost:8080 pnpm --filter studio dev   # http://localhost:3002
```

`EDIGO_BASE_URL` is the only configuration and it is **server-side only** — it feeds two literal rewrites in `next.config.ts`; it never reaches client bundles.

## Auth model (why a proxy?)

edigo sessions are `HttpOnly, SameSite=Lax` cookies — a browser will not attach them to cross-origin API calls. The studio therefore **proxies** `/mgmt/v1/*` and `/cdn/v1/*` to the CMS via Next.js rewrites: the browser only ever talks to the studio origin, so cookies and the CSRF flow work unchanged and the CMS needs no CORS configuration.

- **Login** posts to `/mgmt/v1/auth/login` (proxied); the CMS sets the session cookie through the proxy.
- The **CSRF token** from login (or `GET /auth/me` on reload) lives in studio memory only — never in localStorage — and is sent as `X-CSRF-Token` on every mutation.
- Any 401 resets the session state and returns you to the login screen; nothing auto-retries.
- Login is **throttled server-side** per email and per client IP; the studio surfaces 429 as "too many attempts". The login endpoint itself carries no CSRF token (it is pre-auth, JSON-only, and credentials are not ambient).
- In production, run the studio and any preview/demo sites on **separate hosts** — locally the different ports keep their cookies apart, but host-scoped cookies are shared across ports.

## Bootstrapping the first user

User creation is API-only (root token). With a running CMS:

```sh
# 1. create the user (instance admin in this example)
curl -X POST http://localhost:8080/mgmt/v1/users \
  -H "Authorization: Bearer $EDIGO_ROOT_TOKEN" -H "Content-Type: application/json" \
  -d '{"email":"admin@example.com","name":"Admin","password":"a-strong-password","is_admin":true}'

# 2. non-admin users additionally need a role + membership per space:
curl -X POST http://localhost:8080/mgmt/v1/spaces/$SPACE/roles \
  -H "Authorization: Bearer $EDIGO_ROOT_TOKEN" -H "Content-Type: application/json" \
  -d '{"name":"editor","rules":[{"actions":["content.read","content.write","content.publish","assets.write"]}]}'
curl -X POST http://localhost:8080/mgmt/v1/spaces/$SPACE/members \
  -H "Authorization: Bearer $EDIGO_ROOT_TOKEN" -H "Content-Type: application/json" \
  -d '{"user_id":"<userId>","role_id":"<roleId>"}'
```

Then sign in at `http://localhost:3002/login`.

## What you see is what your role allows

The space picker lists **your** spaces (instance admins see all — `GET /spaces` is principal-scoped). Sections degrade by permission: members without `space.manage` get a "no permission" notice on Settings; every mutation is enforced server-side by the RBAC matrix — the UI hiding something is convenience, not the security boundary. See [users & roles](users-and-roles.md).

## Screen guide

- **Content types** — create types (slug + kind are immutable), build schemas: ordered fields, 10 field types, `required` (enforced at publish), `translatable` (value-shaped types), defaults, option lists, blok whitelists. Schemas are capped at 100 fields; `component`, `_uid`, `constructor`, `prototype` and `__i18n__`-containing names are rejected.
- **Content** — the story tree: lazy folder expansion, create stories (root types) and folders with auto-slugs, rename, move via folder picker (descendant slugs recompute), delete (non-empty folders refuse). Click a story to edit.
- **Story editor** — the form is generated from the schema. Language tabs edit `__i18n__` overlays for translatable fields (untranslated values show a fallback badge); structure (add/remove/reorder bloks) is edited in the default language. Bloks reorder by drag handle; richtext is a raw JSON editor in v1. **Save draft** then **Publish** (validation errors land inline); version history (with restore-as-draft) sits behind the clock icon.
- **Assets** — folders, search, multi-file upload (the CMS sniffs types and enforces the size cap), thumbnails through the image pipeline, per-language alt text, copy public path. SVG never renders inline anywhere in the studio.
- **Visual editor** — per story, when a [preview target](visual-editor.md) covers it: live preview, click-to-select, autosave, single-editor locking.
- **Settings** — Preview targets / Tokens / Webhooks / Remote hooks / Roles / Members. **Every secret (token value, webhook or remote-hook signing secret) is shown exactly once** in a copy dialog and cannot be retrieved later — rotation creates a fresh one.

## Operational notes

- Uploads are size-capped (`EDIGO_MAX_ASSET_BYTES`) but not rate-limited in v1 — storage quotas/monitoring are an infrastructure concern.
- The studio performs no build-time data fetching: `pnpm --filter studio build` works without a CMS.
