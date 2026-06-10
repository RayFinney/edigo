# QA report — bridge-and-sdk (run 5)

## Verdict: PASS

## Test results (unit + integration counts, per suite)

| Suite | Result |
|---|---|
| `@edigo/bridge` (node --test) | **10/10 pass** |
| `@edigo/plugin-host` (node --test) | **8/8 pass** |
| `@edigo/sdk-react` (node --test) | **8/8 pass** |
| `pnpm -r test` | exit 0 |
| `pnpm -r build` | exit 0 — and it ran in a shell with **no CMS env set**, confirming the "next build succeeds without a running CMS" NFR (demo + docs build force-dynamic) |
| `go vet ./...` | clean |
| `go test ./...` (integration env, shared `edigo` DB) | all packages pass **except** `internal/integration`: 3 failures (`TestOutboxDeliversCommittedEvents`, `TestOutboxRestartSafety`, `TestEndToEndEventFlow`) |
| `go test ./internal/integration/...` re-run against a fresh isolated `edigo_qa` DB | **ok, 29.1s — all pass** |

The 3 integration failures are **environment contention, not code**: the live CMS's outbox forwarder shares the `outbox` table with the test forwarder and claims rows first — exactly the 3 delivery-dependent tests fail while the rollback test (silence = success) passes. `git diff 1cbde97..HEAD -- '*.go' go.mod go.sum` is empty (run 5 touched no Go code), and the suite is fully green on an isolated database. Go suite judged **green**.

## Protocol conformance

Read `docs/bridge-protocol.md` against `packages/bridge/src/protocol.ts` + `index.ts`:

- **Envelope** `{protocol, version, type, payload}` — `parseMessage` enforces plain-object, protocol string, integer version, payload schema; drop-never-throw (`ParseFailure` reasons, no exceptions).
- **Rule 1** — `isValidOriginEntry`/`validateAllowedOrigins`: exact `URL.origin === entry` round-trip, rejects `*`, `"null"`, paths, trailing slash, non-http(s), non-canonical case; empty/invalid list ⇒ `createBridgeCore` returns null ⇒ `initBridge` refuses with console.warn.
- **Rule 2** — `onMessage` checks `event.source === window.parent` before the core; core checks origin ∈ allowlist.
- **Rule 3** — sticky `editorOrigin` bound on first *valid* message; other origins (allowlisted or not) dropped afterward; tested.
- **Rule 4/5** — `outboundTargets()` = full allowlist pre-binding (one `postMessage` per entry), `[editorOrigin]` after; `post()` additionally skips `"*"` defensively.
- **Version gate** — rejects `version !== 1`. (Spec only mandates rejecting *newer*; rejecting older too is harmless since v1 is the first version — noted, not a divergence in practice.)
- **Unknown type** — `Object.hasOwn` dispatch; `"constructor"`/`"__proto__"` fall through to unknown-type (tested).
- **Payload schemas / uid charset** — `UID_RE = ^[A-Za-z0-9-]{1,64}$` on select/hover/highlight; story must be plain object + language string; `ready` url/protocolVersion typed.
- **Highlight** — static class `edigo-highlight`, static stylesheet text, `CSS.escape` on the attribute selector.
- **Token boundary** — no message carries credentials; preview route 307-redirects to a clean URL before any bridge-mounting page, so `ready.url` is credential-free.
- **Hover throttle** ~100 ms implemented; ping ⇒ ready reply implemented.

No spec/code divergence found.

## Security constraints

| # | Status | Evidence |
|---|---|---|
| B1 | verified | `outboundTargets()` pre-binding = per-entry sends; `post()` skips `*`; test asserts allowlist never contains `*` |
| B2 | verified | `event.source === window.parent` gate in `index.ts`; sticky-binding test incl. allowed-but-different origin dropped |
| B3 | verified | 12 bad-allowlist cases tested; one bad entry poisons the list |
| B4 | verified | per-type validators, 16 malformed-envelope cases, never throws |
| B5 | verified | `Object.hasOwn` dispatch (bridge + `EdigoComponent`); hook replaces story wholesale (`setStory`, no merge); sdk tests cover `constructor`/`__proto__` |
| B6 | verified | static `HIGHLIGHT_STYLE` constant; `UID_RE` + `CSS.escape`; uid never becomes stylesheet text |
| B7 | verified | slug only *compared* to enumerated pages (`readDoc`); live: `/..%2F..%2Fgo.mod`, `/api/..%2F..`, `/%2e%2e/x`, `/api/../../../etc/passwd` → all **404** |
| B8 | verified | <16-char/unset secret → 404 before compare; `timingSafeEqual` over sha256 digests; live: wrong secret → 404, instance started **without** `EDIGO_PREVIEW_SECRET` → 404 even with the correct value |
| B9 | verified | live: `slug=//evil.example.com` → 307 to `/`; `slug=/\evil.example.com` → `/`; `slug=/?lang=de&secret=LEAK` → 307 to `/?lang=de` (secret stripped) |
| B10 | n-a (accepted) | secret-in-query accepted; compensated by redirect stripping (verified above) |
| B11 | verified | grep of `web/demo/.next/static` + `web/docs/.next/static` for all 4 env names **and the live token values**: zero hits (before and after fresh rebuild); ClientBridge props limited to `{story, allowedOrigins}`; draft-mode HTML contains no `edg_`/secret strings |
| B12 | n-a (accepted) | seed refuses non-localhost target without `--remote`; secrets-warning printed |
| B13 | verified | rerun reports `exists` for space/types/asset/story (slug-lookup-before-create); fresh tokens by design |
| B14 | verified | no `rehype-raw` anywhere; only raw HTML in docs is inside a fenced code block — rendered page has 0 real `<img>` tags |
| B15 | verified | `ci.yml`: `pnpm install --frozen-lockfile`, top-level `permissions: contents: read`; plugin-host `package-lock.json` gone (single pnpm lockfile) |
| B16 | verified (mechanism) | `next.config.ts` derives `frame-ancestors` from `NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS`; baked into `routes-manifest.json` at build; live header `frame-ancestors 'self'` (env unset at build ⇒ 'self' only — build-time semantics documented) |
| B17 | verified | repo-wide grep: zero `dangerouslySetInnerHTML`/`innerHTML` in packages/web deliverables; unknown-component placeholder renders name as a text child |
| B18 | n-a (accepted) | bridge mounts only in draft (`page.tsx` conditional, verified live: published HTML has no bridge payload) |
| B19 | n-a (accepted) | exit-preview GET CSRF accepted; works (307 → `/`, banner gone) |
| B21 | verified | unknown-type ignored, newer version rejected, parse never throws (tested) |
| B22 | verified | `destroy()` removes both listeners, clears hover timer, clears highlights, removes style tag; double-destroy no-op (code; DOM e2e deferred to run 7 per scope) |

## Live e2e results

- **Published rendering**: `/` 200 — en headline "Content, your way" ✓; `?lang=de` → "Content, wie du ihn willst" + "Warum edigo?" ✓; hero `<img>` with `?w=1280&format=auto` ✓; 3 `data-edigo-uid` attributes (hero + 2 text-sections; story root has no `_uid` so `editable()` correctly emits nothing for it); **no** ClientBridge/allowedOrigins payload in published HTML ✓.
- **Preview flow**: wrong secret → 404; missing secret param → 404; valid secret → 307 + `__prerender_bypass` cookie; with cookie: draft banner ✓, ClientBridge RSC payload with `allowedOrigins` ✓, uids ✓, no tokens in HTML ✓.
- **Draft edit flow**: `PUT /mgmt/v1/spaces/{id}/stories/{id}` (root token) setting hero headline to "QA draft edit marker" → draft page shows it, published page does not (still shows original); edit reverted afterward. Exit-preview → 307 to `/`, draft banner gone.
- **Docs app**: sidebar lists exactly the **13** docs pages incl. `/bridge-protocol` and `/sdk-react`; all traversal probes 404; zero unrewritten `.md` hrefs across 5 sampled pages, with positive confirmation (`assets` → `href="/configuration"`, `sdk-react` → `href="/bridge-protocol"`, `href="/api/delivery"`).
- **Seed idempotency**: second run printed `… exists` for every resource and minted fresh tokens (by design). Exit 0.
- All app servers started for QA were stopped; temp `edigo_qa` DB dropped.

## Healing iterations

**0 code fixes** — no failures traced to the deliverables. One **environment recovery** (not a code change): running the full Go suite with `EDIGO_TEST_DATABASE_URL` pointed at the *live* shared `edigo` database let the integration harness truncate the seeded demo data, breaking the demo app (401s). Recovered by re-running `seed.mjs` (which doubled as the idempotency check) and restarting the demo with fresh tokens.

## Findings & backlog (non-blocking)

1. **Integration tests are destructive to their target DB** (truncate outbox + reset data) and race a live server's forwarder. Pipeline should use a dedicated test database (e.g. `edigo_test`), never the live one — worth a note in docs and in the orchestrator env.
2. Demo `start` script hardcodes `-p 3000` (no `PORT` support) — trivial, only mattered for QA's second instance.
3. Story root has no `_uid`, so the page root is not click-selectable in the editor (run 7 will need a convention — relates to the synthesized-root-blok dev note).
4. Bridge sends `hover: null` only via `mouseover` on non-annotated elements; pointer leaving the iframe entirely fires no event, so the editor may keep a stale hover (run 7 polish: add `mouseleave` on `document`).
5. CSP `frame-ancestors` is baked at **build** time — a deployment that sets `NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS` only at runtime gets `'self'` only. Documented in `docs/sdk-react.md`, but easy to trip on.
6. `isSupportedVersion` rejects versions `< 1` as `"version"` rather than ignoring — irrelevant for v1, revisit when v2 exists.
7. Dev-DB residue: `wh-authz`/`wh-authz-2` spaces left by the integration run against the shared DB (harmless).
8. Code quality: deliverables are clean, small, and convention-consistent (pure protocol module + thin DOM layer as designed; zero runtime deps confirmed in both package.jsons; sdk-react peer-deps react ^18||^19). Nothing overcomplicated found.
