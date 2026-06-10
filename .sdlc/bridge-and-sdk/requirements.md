# Requirements — bridge-and-sdk (run 5)

Scope per ROADMAP run 5. Autonomous PO decisions with rationale. **The protocol spec is the deliverable that matters most** — it becomes public contract the moment the SDK ships; runs 6–7 implement the editor side against it unchanged.

## PO decisions

| Decision | Choice | Rationale |
|---|---|---|
| Workspace tooling | **pnpm workspaces** (pnpm 9 present); plain `pnpm -r` scripts, no turborepo | Per locked stack decision; turbo adds nothing at 4 packages |
| Bridge activation | The bridge activates only when (a) running inside an iframe AND (b) `initBridge({allowedOrigins})` is called with an explicit, non-empty origin list — **no wildcard, no default, no auto-detection from query params** | Origin allowlisting is the protocol's security foundation; the embedding site (the customer's preview deployment) decides which editor origins may drive it |
| Origin handling | Inbound: every `message` event's `event.origin` checked against `allowedOrigins` before parsing; outbound: `postMessage(msg, editorOrigin)` where `editorOrigin` is the *validated* origin captured from the first valid inbound message — never `*` | Both directions pinned; no data leaves toward unknown origins |
| Draft tokens | The bridge **never carries tokens or credentials**. Draft content flows server-side: Next.js `draftMode()` + a preview route handler exchanging a preview secret; the editor pushes draft *story JSON* over postMessage (same-browser, no network) | Same trust model as Storyblok; tokens stay on the server |
| Protocol versioning | Envelope `{protocol: "edigo-bridge", version: 1, type, payload}`; receivers ignore unknown types (forward-compat) and reject version > supported | Public contract hygiene from day one |
| Message catalog v1 | frame→editor: `ready {url, protocolVersion}`, `select {uid}`, `hover {uid \| null}` · editor→frame: `story {story, language}`, `highlight {uid \| null}`, `ping` (frame replies `ready`) | Exactly the surface run 7 needs; save-state stays editor-internal |
| DOM annotation | `data-edigo-uid="<_uid>"` via the `editable(blok)` helper (bridge + sdk-react re-export); click/hover capture walks `closest('[data-edigo-uid]')`; highlight = injected stylesheet class toggle | Matches the `_uid` anchor designed into run 1 |
| Bridge package | `packages/bridge`: zero runtime deps; **protocol logic (envelope create/validate, origin checks) is a pure module** unit-tested with node --test; DOM wiring is a thin layer over it (exercised by web/demo + run 7) | Testability without a DOM test harness |
| sdk-react | `packages/sdk-react`: React 18+/19 peer dep. `<EdigoComponent blok components>` recursive renderer with component map (unknown component → dev-visible placeholder, prod → null), `editable()`, `fetchStory()/fetchStories()` delivery wrappers (server-friendly, token via param), `useEdigoStory(initial, bridgeOptions)` client hook (live story state from bridge pushes). Tests via `react-dom/server` renderToStaticMarkup under node --test (no DOM needed) | Smallest API that makes the demo + run 7 work |
| web/demo | Next.js (App Router, TS) consuming the Delivery API server-side with `[[...slug]]` catch-all, components mapped via sdk-react, `force-dynamic` (no build-time CMS dependency), draft mode: `/api/preview?secret=&slug=` route handler toggling `draftMode()` + bridge mounting only in draft mode. `scripts/seed.mjs` provisions a demo space (root token) | Proves the SDK end-to-end without the editor |
| web/docs | Next.js app rendering the repo's `docs/*.md` (react-markdown + remark-gfm, simple clean styling, sidebar nav from the file list). **Hand-rolled, not Fumadocs**: satisfies "docs as its own app on the same stack" with ~5 files; Fumadocs migration deferred (run 8 candidate) — noted deviation | The run's risk budget belongs to the bridge/SDK, not docs-framework config |
| Styling | Plain CSS (no Tailwind setup in this run) for demo/docs; shadcn/Tailwind arrive with web/studio (run 6) where they're actually needed | Avoid pulling run-6 toolchain forward |
| CI | `.github/workflows/ci.yml`: Go job (vet + short tests) + Node job (pnpm install, -r build, -r test) | "CI for both toolchains lands here" |
| Out of scope | The editor itself (run 7), bridge DOM e2e automation (run 7's editor tests cover it), realtime/locking, Fumadocs, Tailwind, sdk-vue | Roadmap |

## Functional requirements

**FR1 Protocol spec** — `docs/bridge-protocol.md`: versioned, message catalog with JSON examples, handshake sequence diagram (text), origin-validation rules (normative MUSTs), draft-token boundary statement, forward-compat rules. This file is the contract; bridge and (later) editor implement it.

**FR2 packages/bridge** — `createBridgeCore(opts)` pure protocol state machine + `initBridge(opts)` DOM binding: ready-on-init + ping reply, click→select, mouseover→hover (throttled), story push → subscriber callbacks, highlight → outline class on the matching `[data-edigo-uid]`, `destroy()` removes everything. Not embedded (top window) → `initBridge` returns null. Unit tests: envelope validation (bad protocol/version/type/origin), handshake sequencing, subscriber dispatch.

**FR3 packages/sdk-react** — per decisions; `fetchStory` hits `/cdn/v1/stories/{slug}?version&language` with `Authorization: Bearer`; SSR-safe (no window references outside the hook); hook degrades to initial story when bridge inactive.

**FR4 web/demo** — renders a seeded space (`page` root type + `hero`/`text-section` nestables incl. an image via the asset URL + i18n example); `?lang=de` switch; preview route + bridge mount in draft mode; seed script idempotent (slug-checks before create).

**FR5 web/docs** — sidebar of all docs pages (incl. api/ subdir), markdown rendering with code highlighting (rehype-highlight), index page = docs/index.md.

**FR6 Monorepo** — root `package.json` + `pnpm-workspace.yaml` covering `packages/*`, `web/*`; plugin-host joins the workspace (its npm-lock removed in favor of the pnpm lockfile); root scripts `build`, `test`; CI workflow.

## Non-functional
- All packages build with `tsc` strict; `pnpm -r build && pnpm -r test` green.
- `next build` for demo + docs must succeed **without a running CMS** (dynamic rendering).
- Go side untouched except docs; full Go suite stays green.
- Bridge + sdk-react keep zero runtime dependencies (React is a peer).
- Per-task commits.
