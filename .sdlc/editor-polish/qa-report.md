# QA report — editor-polish

## Verdict: PASS

## Test results
`pnpm -r test`: bridge **16/16** (incl. v1.1 strict field rejection, payload passthrough, editableField cases), plugin-host 8/8, sdk-react 8/8. `pnpm -r build` exit 0 — verified twice (before/after heals).

## E2E results
Playwright re-run by QA against the live stack — **2/2**: the demo loop now asserts **focus + value retention through a full autosave cycle** and **field-level click-to-select** (iframe `h1` click → hero card re-expands AND the headline input is focused); lock takeover unchanged green.

## Security constraints
P1 ✓ (FIELD_RE gates all four touchpoints — validator, frame attribute read with `componentEl.contains` scoping, hook re-check, studio pre-querySelector check; regex whitelist excludes selector metacharacters) · P2 ✓ (absent-field valid, present-invalid drops; v1.1 changelog, envelope version stays 1) · P4 ✓ (stylesheet fully static) · P5 ✓ (loadedAt only ever holds own-response values; foreign saves always differ → reload; effect condition unchanged) · P6 ✓ (setKey shallow-immutable, untouched) · Hover ✓ (`.edigo-hover` via `closest('[data-edigo-uid]')` only — never field elements; cleared on mouseleave + destroy).

## Healing iterations
1 of 3 (QA): removed the orphaned `annotatedUid` wrapper left by task 02. Post-QA, its backlog finding #1 was also closed (both in `cf4c308`): edits to not-yet-saved bloks carry their client key to the new object, so **brand-new components keep focus too**.

## Findings & backlog
- Live probes: tree story links → `/visual` ✓; demo `/` carries exactly **15** `data-edigo-field` annotations matching blocks.tsx ✓; en/de 200 ✓.
- Backlog: one e2e assertion that a foreign save reloads the other editor's content (P5 currently covered by reasoning + the unchanged effect condition); demo routes language by query param (`/de` path 404 by design — note, not a bug).
- Code quality: clean; the focus retry loop is minimal with proper teardown; the seed origin-based target replacement is sound.
