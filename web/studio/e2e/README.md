# Visual-editor e2e (Playwright)

**Manual/QA only — never enable in CI** (chromium download + live stack + credentials). Credentials come from env, never from code [V14].

## Prerequisites

1. Docker stack up, CMS on :8080, demo seeded (`pnpm --filter demo seed`).
2. Demo running on :3000 with its seed env **plus** `NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS=http://localhost:3002`.
3. Studio running on :3002 (`EDIGO_BASE_URL=http://localhost:8080`).
4. A studio user with content rights in the demo space (docs/studio.md bootstrap recipe).
5. The demo space has a preview target: template `http://localhost:3000/api/preview?secret=<EDIGO_PREVIEW_SECRET>&slug=/{slug}` (Settings → Preview).

## Run

```powershell
$env:STUDIO_EMAIL="editor@studio.test"; $env:STUDIO_PASSWORD="…"
pnpm --filter studio exec playwright install chromium   # once
pnpm --filter studio e2e
```
