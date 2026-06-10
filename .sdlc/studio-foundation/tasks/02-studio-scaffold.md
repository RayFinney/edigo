# Task 02 - Studio scaffold + auth

`web/studio`: Next.js 15 + TS + Tailwind v4 + shadcn/ui (init non-interactively; if the CLI fights, hand-roll the needed ui components — button, input, label, card, dialog, select, dropdown-menu, table, tabs, badge, textarea, checkbox, separator).

- `next.config.ts`: `rewrites()` → `/mgmt/v1/:path*` and `/cdn/v1/:path*` to `${process.env.EDIGO_BASE_URL ?? "http://localhost:8080"}` (server env only).
- `lib/api.ts` per 00-context (ApiError, CSRF injection, FormData passthrough).
- `lib/auth.tsx`: AuthProvider — `me` query (GET /mgmt/v1/auth/me), holds `{user, memberships, csrfToken}` in memory; login(email, password) → POST /auth/login, stores csrf; logout() → POST /auth/logout + reset; unauthenticated state routes to /login.
- `app/login/page.tsx`: email+password form, error display (401 → "invalid credentials", 429 → "too many attempts"), redirects to / when already authed.
- `app/(authed)/layout.tsx`: requires auth (spinner → redirect), QueryClientProvider, minimal header with user email + logout.
- `app/(authed)/page.tsx`: placeholder listing spaces (full switcher in 03).
- package.json scripts dev/build/start on port 3002; workspace picks it up automatically.
- `pnpm --filter studio build` green without CMS.

Commit: `task 02: studio scaffold + login`.

## Security constraints
- EDIGO_BASE_URL server-only; rewrites = two literal patterns, no catch-all [S3,S9].
- api(): X-CSRF-Token from memory on mutations; never retry 4xx; 401 -> auth reset + single login redirect [S11,S12,S23].
- CSRF memory-only; reload recovery via GET /auth/me; never localStorage [S11].
- No inline scripts / dangerouslySetInnerHTML (applies to ALL studio tasks) [S14]. 429 login messaging, no auto-retry [S26].
