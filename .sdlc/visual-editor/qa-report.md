# QA report — visual-editor (run 7)

## Verdict: PASS
(after 1 healed defect — see Healing iterations)

## Test results (per suite)

| Suite | Result | Evidence |
|---|---|---|
| `go vet ./...` | PASS | exit 0 |
| `go test ./...` (edigo_test env) | PASS | all packages ok; `internal/integration` 22.1s incl. `previewtargets_test.go`, `locks_test.go` |
| `pnpm -r build` (EDIGO_BASE_URL **unset**) | PASS | studio + demo production builds green (`/visual` route 5.29 kB) |
| `@edigo/bridge` | PASS | 14/14 |
| `@edigo/plugin-host` | PASS | 8/8 |
| `@edigo/sdk-react` | PASS | 8/8 |
| studio `tsc --noEmit` | PASS | exit 0 (re-run after heal) |

## E2E results (playwright)

- Initial re-run: **2/2 passed (16.3s)** — demo loop (type → live iframe update → click-to-select → autosave → publish) and lock takeover (two users, banner + force + heartbeat eviction).
- After the heal + rebuild/restart: **3/3 passed (18.1s)** — the 2 committed specs plus an ad-hoc i18n spec (deleted afterwards): language tab → `de` → iframe `h1` shows the seeded "Content, wie du ihn willst"; back to `en` → base headline. Verifies the language-switch re-push end to end in a real browser.

## Live probe results

**Preview-target validation** (PUT /mgmt/v1/spaces): `javascript:`/`data:` templates → 422; missing `{slug}` → 422; 21 targets → 422 [V1].

**Lock matrix** (two real cookie sessions via the proxy): acquire mine=true → second user 409 with holder email → force takeover 200 → original renew 409 (steal visible) → foreign DELETE no-op → own DELETE frees (GET 204) → management token 403 [V9] → unknown story 404 → CSRF-less PUT 403 → outsider 403.

**published_at**: present in story list + single GET, nullable.

## Security constraints (V1–V17)

All **PASS** (V3/V6/V8/V10 as accepted risks AR1-AR4, documented): template validation live-probed (V1); literal `{slug}` substitution (V2); exact sandbox string + trust-model docs (V4); single pinned origin, `event.source` check, zero `*` targetOrigins by grep (V5/V7); machine tokens cannot lock, email-in-409 by design (V9); autosave gated on lock+dirty+not-pending (V11); resolver Object.hasOwn + depth cap + strip-all **after heal** (V12); defensive JSONB scan (V13); env-only e2e credentials + never-CI README (V14); zero dangerouslySetInnerHTML (V15); version gate + drop-don't-throw + per-direction tables, unit-tested (V16/V17). Protocol conformance: `createEditorCore` matches the frozen v1 spec; the frame side is untouched.

## Healing iterations

**1 of 3 used — V12 strip-all violation.** `lib/resolve-language.ts` recursed only through schema-declared bloks fields, so `__i18n__` keys nested below *unknown components* (e.g. a type deleted after content was stored) leaked into the story pushed to the frame (confirmed by node check), while the server resolver is schema-independent. Fix: `stripI18nDeep` — schema-independent deep strip mirroring the server (objects collapse to `{}` beyond the depth cap) applied to copied values and translated overlays. Verified: node checks 5/5, tsc clean, studio rebuilt + restarted, full e2e 3/3 green. Committed post-QA as `b539802`.

## Findings & backlog

1. (Healed) V12 unknown-component strip gap — above.
2. (Backlog, cosmetic) Client overlays empty-string translations; the server skips empty values — a cleared translation previews empty while Delivery serves the base value. Preview-fidelity nit.
3. (Backlog nit) The demo-loop spec edits and publishes the live Home story; QA restored it. Consider a dedicated e2e story or afterEach restore.
4. Code review: clean — protocol logic correctly isolated in packages/bridge, thin hook, idiomatic lock service/port/adapter split, tidy storyDTO consolidation. Minor nit: array-index keys in preview-tab rows.
5. Autosave version growth remains AR3 → run-8 retention/pruning.

Cleanup: probe artifacts deleted, locks freed, Home story restored + republished, ad-hoc spec/check files removed.
