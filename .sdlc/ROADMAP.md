# edigo — Road to v1

Run-by-run plan for the remaining `/sdlc` pipeline runs. Each run is one full pipeline (PO → Security → Implementation → QA), committed per task, with its own `.sdlc/<slug>/` state. Sequencing follows the dependency chain, not preference — the bridge protocol is specced before any editor code exists, and the content model (run 1) was frozen first because everything downstream bakes it into public contracts.

## v1 definition (the finish line)

A self-hostable CMS a team can actually use:

- Manage spaces, content types, content tree, and assets through a web UI
- **Image optimization on delivery**: modern formats (WebP/AVIF, content-negotiated or explicit) and on-the-fly resizing via query params on asset URLs
- **Visual editor**: schema-driven forms, iframe live preview of the customer's own frontend, click-to-edit, autosave, publish — demoed against a Next.js site using `@edigo/react`
- Users with roles/permissions (folder-subtree + content-type scoped), single-editor locking
- Field-level i18n end to end (already in core; surfaced in editor + SDK)
- Extensible three ways: compile-time Go hooks (done), signed webhooks, and a **Node plugin runtime** for sync mutate/veto hooks written in TypeScript
- Single `docker compose up` deployment
- **Documentation site**: every feature documented in `docs/` (MDX), rendered by its own Next.js app (`web/docs`) on the same stack — covering setup, both HTTP APIs, the content model, i18n, the extension surfaces (hooks/webhooks/plugin-host), the bridge protocol, and SDK guides

Out of v1 (recorded so nobody asks twice): collaborative multi-editor CRDT editing, WASM in-process runtime, GraphQL, marketplace/plugin distribution, search, CDN cache layer.

## Locked stack decisions

| Area | Decision |
|---|---|
| Backend | Go, hexagonal, Postgres, Watermill (unchanged) |
| Editor & mgmt UI | **Next.js + TypeScript + shadcn/ui** (single app: `web/studio`) |
| Repo | **Monorepo** — Go at root, `web/` apps + `packages/` JS libs via pnpm workspaces (introduced in run 5) |
| Frontend SDK | `packages/bridge` (vanilla TS, framework-agnostic) + `packages/sdk-react` (React/Next.js helpers) |
| Plugins | Signed **webhooks** (async) + **remote-hook protocol** (sync HTTP callback, mutate/veto, strict timeout) + official **Node plugin host** (`packages/plugin-host`) wrapping both with a TS API |
| Editor concurrency | **Single-editor locking** — v1 (run 7): REST soft-lock with heartbeat/poll (Next.js rewrites can't proxy WS upgrades and the Lax cookie doesn't flow cross-origin); WS presence channel + publish notifications revisit in run 8+ |
| Documentation | Markdown content in `docs/` at repo root; rendered by `web/docs` (Next.js + react-markdown, hand-rolled — run-5 PO decision; Fumadocs migration deferred to run 8). Every run from run 2 on ends with a documentation task writing/updating the `docs/` pages for what it shipped |
| Workspace tooling | pnpm workspaces, plain `pnpm -r` scripts (run-5 PO decision; no turborepo) |

## Runs

### Run 2 — `assets` ✅ SHIPPED (2026-06-09, QA PASS, 196 tests vs live stack)
Asset pillar: blob storage port (S3-compatible; MinIO in compose), upload via presigned or proxied multipart, asset entity (space-scoped, folder tree reusing the existing tree mechanics, metadata: filename, mime, size, dimensions, alt text per language), soft delete, `asset` field values become real references validated against the asset table, delivery of public asset URLs. Events: `asset.uploaded/updated/deleted`.
**Image optimization engine**: asset delivery URLs accept query params (`?w=`, `?h=`, `?fit=`, `?format=webp|avif|auto`, `?q=`) — `auto` negotiates the best format from the `Accept` header. Recommended engine: **imgproxy** as a compose sidecar behind the Go delivery endpoint (signed internal URLs so only the CMS can request transforms; libvips-fast; AVIF/WebP out of the box) — final engine choice (imgproxy vs native Go/libvips binding) is a run-2 PO decision, but it ships in this run either way, with transform results cache-friendly (immutable URLs, long max-age). The security phase must cover transform-parameter abuse (decompression bombs, unbounded dimensions → param allowlists + caps).
Final task: bootstrap `docs/` (MDX) with the run-1 backlog — getting started, configuration, content model, management + delivery API references, i18n, hooks/events — plus the new asset docs. Plain markdown until run 5 gives it an app.
**Depends on:** nothing new. **Unlocks:** editor asset library (run 6).

### Run 3 — `users-rbac` ✅ SHIPPED (2026-06-10, QA PASS, closes accepted-risk T22)
Replaces "static tokens only" for humans: user accounts (argon2id), session auth (HttpOnly cookies + CSRF) for the studio, roles with permissions scoped by folder subtree and content type ("editors write under /blog, only Article"), space membership, **actor attribution** stamped into `story_versions`, event envelopes, and audit logs (closes accepted-risk T22). API tokens remain for machine/delivery access, now creatable per-user-permission. Auth port from run 1 makes this a swap-in; the security phase of this run is the heavyweight one.
**Depends on:** nothing new. **Unlocks:** studio login (run 6), meaningful locking identity (run 7).

### Run 4 — `webhooks-plugin-runtime` ✅ SHIPPED (2026-06-10, QA PASS, cross-language plugin e2e green)
The async extension surface, off the existing bus: webhook subscriptions (per space, per event type, secret-signed HMAC payloads, retries with backoff, dead-letter status + redelivery endpoint). Then the sync surface: **remote-hook protocol** — registered HTTPS endpoints called by the Before-hook chain (JSON cmd in, mutated-cmd-or-veto out, hard timeout ~2s, fail-open/fail-closed per registration). Finally `packages/plugin-host`: a Node package that turns both into a clean TS API (`onBeforePublish(async (story) => ...)`) so plugin authors never see the wire format. Ships with one real example plugin (auto-translate via DeepL stub or slug-lint).
**Depends on:** run 3 (who may register hooks = permission). **Unlocks:** the "extensible CMS" demo story.

### Run 5 — `bridge-and-sdk` ✅ SHIPPED (2026-06-10, QA PASS, 26 JS tests + full live e2e)
The visual editor's public contract, **spec first**: a written postMessage protocol document (versioned; message types: init/handshake, draft-tree push, click-to-select with `_uid` path, hover highlight, save-state) — this run's security review focuses on origin validation and the draft-token story. Then `packages/bridge` (vanilla TS implementing the frontend side: DOM annotation helper `data-edigo-uid`, click capture, re-render events), `packages/sdk-react` (component-mapping `<EdigoComponent>` API, draft-mode fetch helpers for Next.js App Router), and `web/demo` — a small Next.js site consuming a seeded space, proving the SDK without any editor existing yet. Monorepo plumbing (pnpm workspaces, turborepo or plain scripts, CI for both toolchains) lands here — and with it **`web/docs`**: the documentation app (Next.js + Fumadocs-or-equivalent, shadcn styling) rendering the `docs/` MDX accumulated since run 2, with the bridge protocol spec and SDK guides as its first new pages.
**Depends on:** delivery API draft mode (done). **Unlocks:** run 7's preview pane has something to talk to; docs have a home.

### Run 6 — `studio-foundation` ✅ SHIPPED (2026-06-10, QA PASS, full authz matrix + proxy e2e verified live)
`web/studio`, Next.js + shadcn/ui: login/session against run 3, space switcher, **content-type builder UI** (schema editor with field-type palette, translatable/required flags, blok whitelists), content tree browser (folders, drag-move, create/delete), plain content form view (the form generator's v0: schema-driven fields, nested bloks add/reorder/remove via dnd-kit, language switcher with untranslated indicators — built here as a standalone component because run 7 reuses it inside the editor), asset library (upload, browse, pick), token/webhook management screens.
**Depends on:** runs 2, 3 (4 for webhook screens). **Unlocks:** run 7.

### Run 7 — `visual-editor` ✅ SHIPPED (2026-06-10, QA PASS, demo loop verified by browser e2e)
The marquee feature, assembled from parts that now all exist: editor route embedding the customer preview URL in an iframe, editor side of the bridge protocol (handshake, draft push on every form change, click-to-select mapping `_uid` → form focus, hover overlays), debounced autosave to the management API, publish/unpublish with validation-error surfacing, version history + restore UI, **presence channel** (WS endpoint on the Go side fed by `story.opened/closed` events; soft lock, read-only banner for the second editor, takeover flow), preview-domain configuration per space (the folder→domain mapping from the original brainstorm lands here). Acceptance bar: full demo loop — edit `web/demo` content live, click an element in the preview, change a field, see it update as you type, publish.
**Depends on:** runs 5, 6. **Unlocks:** v1 demo.

### Run 8 — `v1-hardening-and-demo` ✅ SHIPPED (2026-06-10, QA PASS — v1.0.0)
Pre-release sweep: revisit accepted risks now that exposure is real (per-token rate limiting at minimum, token expiry decision, outbox/versions retention pruning job), the QA backlog items still open (noop scaffolding removal, `GetVersion` liveness check, deep-clone publish snapshot), full-stack `docker compose` (Go + studio + docs + imgproxy + Postgres + MinIO) with one-command bootstrap + seed content, OpenAPI document for both APIs embedded in `web/docs`, full documentation completeness pass (every v1 feature has a page; studio + editor user guides with screenshots), load smoke on the delivery path.
**Final QA = build a modern demo website.** The acceptance artifact is not a checklist but a polished, production-grade demo site (Next.js + Tailwind/shadcn, modern design): multi-language (en/de), content modeled and entered through the studio, responsive images via the optimization engine (`format=auto`, srcset widths), fully editable in the visual editor with live preview, deployed from the seeded compose stack. Replaces/extends run 5's minimal `web/demo`. If building that site through edigo end-to-end feels good, v1 ships; every friction point found becomes a fix in this run.
**Depends on:** everything. **Output:** taggable `v1.0.0` + the demo site as the living showcase.

## v1.0.0 — done (2026-06-10)

All eight runs shipped. The v1 definition above is met: studio + visual editor with live preview/click-to-edit/locking, image pipeline, RBAC + sessions, field-level i18n end to end, three extension surfaces, OpenAPI'd APIs, one-command compose stack with bootstrap, documented throughout, demo site as the living showcase. Run-8 hardening: per-principal rate limiting, retention janitor (publish versions never pruned), token-expiry decision recorded, backlog swept (deep-clone snapshots, versions liveness, scaffolding removal, frontend nits). Load smoke (local, limiter off): stories ~511 rps p50 13 ms; transforms ~85 rps p50 90 ms (imgproxy CPU-bound; CDN-front in production).

**Deferred past v1** (recorded): WS presence hub + lock audit, distributed rate limiting, S3 server-side copy on rename, 304/HEAD on transforms, dispatcher chain-consistency wart, route-coverage matrix test, delivery-side asset URL resolution, Fumadocs migration, sdk-vue, token expiry, signed release tags.

## Sizing & sequencing notes

- Relative weight (in run-1 units, which was ~6.7k LOC / 8 tasks): runs 2–5 are each ≈0.8–1.0× (run 2 grew with the image engine); run 6 ≈1.3×; run 7 ≈1.5×; run 8 ≈0.8× (grew with the demo site). The two studio runs are the bulk of the remaining work — consistent with the original estimate that the editor experience is ~70% of the product.
- Runs 2 and 3 are independent of each other and could be reordered; everything else is chained.
- Each run's PO phase re-validates this scope against what the previous runs actually produced — this file is direction, not contract. Update it at the end of every run.
- Per-task git commits throughout (established practice as of run 2).
- Carried backlog (from run-2 QA): S3 server-side copy for asset renames; HEAD-on-transform efficiency + If-None-Match/304 handling. From run 1: noop scaffolding removal, GetVersion liveness check, deep-clone publish snapshot, example-hook emptiness check. From run-3 QA: literal route-coverage matrix test; from run-4 QA: dispatcher chain-consistency on fail-open rebuild failure, delivery-row retention purge; ~~run-6 PO decision: admin space discovery~~ (✅ closed in run 6: GET /spaces is principal-scoped). From run-7 QA: empty-string translation preview divergence (client overlays, server skips empty); dedicated e2e story instead of mutating Home; WS presence channel + lock audit revisit; autosave version growth folds into the existing retention/pruning item. From run-6 QA: `published_at` in the story list DTO (content-tree publish indicator, run 7 wants it anyway); BlokCard summary via contentValue (cosmetic); unused `alert-dialog.tsx` (adopt or drop). From run-5 QA: dedicated test-database convention (integration suite truncates its target DB and races a live forwarder); root-story `_uid` selectability convention + `document` mouseleave → hover null (both run 7); CSP frame-ancestors is build-time (documented, revisit for runtime config); delivery-side asset-field URL resolution (demo works around with a link field); demo PORT env support. Fold into run 8 or earlier touchpoints.
