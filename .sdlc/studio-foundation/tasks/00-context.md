# Shared context — studio-foundation

Extends prior run contexts. Per-task commits. One Go task (01); the rest is web/studio.

## Layout
```
internal/…                         # task 01 only: spaces ListForUser + route guard
web/studio/
├── next.config.ts                 # rewrites /mgmt/v1/* + /cdn/v1/* -> EDIGO_BASE_URL (server env)
├── app/
│   ├── login/page.tsx
│   ├── (authed)/layout.tsx        # AuthProvider + shell; redirects to /login on 401
│   ├── (authed)/page.tsx          # space picker landing
│   └── (authed)/spaces/[spaceId]/
│       ├── page.tsx               # dashboard
│       ├── content/…              # tree + story form  (/content, /content/story/[storyId])
│       ├── assets/page.tsx
│       ├── content-types/…        # list + /content-types/[typeId]
│       └── settings/page.tsx      # tabs
├── components/ui/*                # shadcn components
├── components/story-form/*        # form generator (run 7 reuses)
└── lib/api.ts, lib/queries.ts     # fetch wrapper + TanStack Query hooks
```

## Conventions
- Studio port 3002. Demo 3000, docs 3001, CMS 8080.
- `lib/api.ts`: `api(method, path, body?)` — relative paths (proxy!), `credentials: "same-origin"` default, sets `X-CSRF-Token` from the auth store on POST/PUT/PATCH/DELETE, `content-type: application/json` unless FormData; throws `ApiError {status, error, details}`; 401 triggers auth store reset (login redirect by AuthProvider).
- CSRF token lives in a module-level store (Zustand not needed — React context from AuthProvider), populated by login response or `GET /mgmt/v1/auth/me`, never persisted.
- TanStack Query keys: `["spaces"]`, `["space", id]`, `["types", spaceId]`, `["stories", spaceId, folderId]`, `["story", spaceId, storyId]`, `["assets", spaceId, …]`, etc. Mutations invalidate their list+detail keys.
- API shapes: see docs/api/management.md — list envelopes `{spaces|content_types|stories|assets|tokens|webhooks|roles|members: […]}` (+ total/page/per_page where paginated); errors `{error, details?}`; secrets (`token`, `secret`) present ONLY in the create/rotate response.
- Story content: root content object has no `component`/`_uid`; bloks elements have server-generated `_uid` + `component`. i18n: `<field>__i18n__<lang>` sibling keys for translatable fields, default language uses the bare key.
- Field types: text, textarea, richtext, number, boolean, datetime, option (needs options), link, asset (uuid string), bloks (array, optional blok_whitelist), reference (uuid array).
- Tests: components stay logic-light; pure logic (schema helpers, i18n key mapping, content tree utils) goes in `lib/` with node --test over compiled output is NOT used here — studio has no test script v0 beyond `tsc`/`next build` (QA covers live flows). Keep functions pure anyway.
- node --test Windows lesson still applies to packages/* (untouched this run).
- Live env for verification: CMS on :8080 (root token `demo-root-token-0123456789abcdef0123456789`), Docker stack up; seeded demo space `demo-site` exists. Studio needs a USER: create via API (`POST /mgmt/v1/users` root, then role+membership for demo space) during verification.
- PowerShell env vars do not persist between tool calls — set in the same command.

## Task order
01 Go spaces-for-users → 02 scaffold+login → 03 shell+switcher → 04 content-type builder → 05 content tree → 06 story form → 07 asset library → 08 settings → 09 docs+verification. Commit after each.
