# Task 09 - Playwright demo-loop e2e

- web/studio/e2e/editor.spec.ts + playwright.config.ts (chromium only, baseURL http://localhost:3002, no webServer — stack started externally); devDeps @playwright/test; script "e2e": "playwright test".
- Spec (assumes CMS+demo+studio running + seeded space + studio user env STUDIO_EMAIL/STUDIO_PASSWORD + demo preview target configured): login -> open demo-site -> content -> home -> Visual editor; expect iframe loaded + status connected; type into headline field -> expect iframe h1 text updates (frame locator); click h1 in iframe -> expect corresponding BlokCard expanded/flashed; publish -> expect toast.
- Keep selectors resilient (data-testid on: editor status, headline input path is dynamic -> use blok card expansion + first text input inside).
- NOT in CI. README note in e2e/.

Commit: task 09: playwright demo-loop e2e.

## Security constraints
- Credentials via env only (STUDIO_EMAIL/STUDIO_PASSWORD); e2e/README: manual/QA only, never CI [V14].
