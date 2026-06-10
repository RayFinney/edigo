# Task 05 - Verification

- pnpm -r build/test (bridge tests grew); go suites untouched (no Go changes) — skip unless something forced a change.
- e2e: extend editor.spec.ts — (a) focus retention: type into headline, wait >2s (autosave fires), expect input still focused (page.evaluate document.activeElement) and value intact; (b) field click: click the H1 in the iframe, expect the headline INPUT to be focused (not just card expanded); keep existing assertions.
- Live run: stop compose app services (cms/studio/docs-site/demo) if running; local CMS+demo(+rebuild with editor origins)+studio; seed idempotent; playwright full suite green. Report that compose was stopped and how to restart it.
Commit: task 05: editor-polish verification.

## Security constraints
- e2e creds via env as before [V14].
