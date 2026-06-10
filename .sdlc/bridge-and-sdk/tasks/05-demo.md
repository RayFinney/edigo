# Task 05 - web/demo + seed

Next.js 15 App Router TS app per FR4: app/[[...slug]]/page.tsx (server component, fetchStory published unless draftMode, language via ?lang=), components/ (Page, Hero with <img> from asset url, TextSection), components map, app/api/preview/route.ts (secret check -> draftMode().enable -> redirect; constant-time secret compare), app/api/exit-preview, ClientBridge component (mounted only in draft mode; useEdigoStory). scripts/seed.mjs per 00-context (idempotent, prints env). next build green without CMS. Commit: task 05: web/demo + seed script.

## Security constraints
- /api/preview fails closed (unset/<16-char secret -> 404 pre-compare); timingSafeEqual over sha256 digests [B8]; redirect normalized to same-origin path (single '/', reject //,\\,scheme-like), secret never propagated [B9]; tokens/secret server-only; ClientBridge props limited to {story, allowedOrigins} [B11]; CSP frame-ancestors 'self' + editor origins via next.config headers [B16]; no dangerouslySetInnerHTML [B17]; seed: refuse non-localhost without --remote, duplicate-slug=success, token reuse, secrets warning line [B12,B13].
