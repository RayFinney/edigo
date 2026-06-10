# Requirements — visual-editor (run 7)

Scope per ROADMAP run 7. Autonomous PO decisions with rationale. Acceptance bar: **the full demo loop** — open a `web/demo` story in the studio's visual editor, click an element in the preview, change a field, see it update as you type, publish.

## PO decisions

| Decision | Choice | Rationale |
|---|---|---|
| Editor bridge implementation | The **editor side of the protocol lives in `packages/bridge`** as a pure `createEditorCore` (mirror of `createBridgeCore`): frame-origin pinning, handshake state, envelope validation from the editor's perspective — unit-tested with node --test. The studio wires it to the iframe with a thin React hook | Protocol stays in ONE package next to its spec and frame side; the studio gets tested logic instead of ad-hoc postMessage code |
| Preview targets (folder→domain mapping) | Space gains `preview_targets: [{name, prefix, template}]` (JSONB, migration 0012). `template` is a URL template containing `{slug}` (e.g. `http://localhost:3000/api/preview?secret=…&slug=/{slug}`); `prefix` scopes it to a folder subtree (longest-prefix match, `""` = default). Editable in studio Settings → Preview | The original brainstorm's domain→folder mapping, smallest faithful model; templates make the demo's draft-mode entry (`/api/preview?secret&slug`) expressible without hardcoding edigo-isms into consumers |
| Preview secret exposure | The template may carry the consumer's preview secret; it is **space config readable by space members** and visible in the iframe URL. Accepted + documented: the secret only gates *draft viewing*, and studio members already hold content read | Alternative (server-side URL signing) couples CMS to consumer internals; out of v1 |
| Locking transport | **REST soft-lock with heartbeat + polling, not WebSocket** (deviation from the run-2-era locked table, documented in ROADMAP): `PUT/GET/DELETE /stories/{id}/lock` — PUT acquires/renews (TTL 30s, `{"force":true}` = takeover), GET reports state, client heartbeats ~10s and polls ~5s when locked out. In-memory lock store (single-binary v1) behind an app port | Next.js rewrites cannot proxy WebSocket upgrades (`next start`), and the SameSite=Lax cookie doesn't flow to a cross-origin WS. A ticket-auth WS hub is run-8+ machinery; REST lock+poll delivers the acceptance bar (soft lock, read-only banner, takeover) with ~1/5 the surface |
| Lock semantics | Lock keyed by (space, story); holder = user principal (id+email for the banner); machine tokens cannot lock (locks exist for humans). Acquire requires `content.write`. Expired locks are free; takeover always allowed (soft lock — the kicked editor sees the banner on next heartbeat) | Soft locking per roadmap; hard locking punishes crashed tabs |
| Draft push shape | Editor pushes the **delivery-shaped story** (`uuid, name, slug, full_slug, content_type` (slug), `content`) with translatable fields **resolved client-side** for the active language (`lib/resolve-language.ts` mirrors the server's ResolveLanguage: overlay `__i18n__` values, strip all `__i18n__` keys, recurse through bloks) | The demo's ClientBridge renders delivery-shaped stories; pushing raw draft JSON would leak `__i18n__` keys the SDK never sees in production |
| Editor route | New route `…/content/story/[storyId]/visual`: split view — StoryForm (reused from run 6) left, preview iframe right; viewport presets (mobile/tablet/full), language switcher, open-preview-in-tab. The plain form view stays for spaces without preview targets | Reuse over rebuild; the run-6 form was built for this |
| Click-to-select | frame `select {uid}` → editor finds the blok path by `_uid` (recursive content walk), expands ancestors + scrolls + flash-highlights the BlokCard; form field hover (collapsed card hover) → `highlight {uid}` to the frame | The `_uid` anchor designed in run 1, end to end |
| Autosave | In the visual editor only: debounced 1500 ms after the last change, only while holding the lock; explicit Save stays available; publish/unpublish buttons with the run-6 422 surfacing. The plain form view keeps explicit save | "see it update as you type" needs the push anyway; autosave persists what you already see |
| Publish state in tree (carried backlog) | `published_at` added to story list + get DTOs (server keeps it on the aggregate already); tree rows get a publish-state dot, editor toolbar shows draft/published badge | Run-6 QA backlog; the editor needs it anyway |
| E2E | Playwright (chromium) smoke committed under `web/studio/e2e`: login → open visual editor → iframe handshake → type into a field → assert the iframe text updates → click in the iframe → assert form selection. Run manually/QA (not in CI v1 — chromium download) | The demo loop is the acceptance bar; protocol unit tests alone can't prove the loop |
| Out of scope | WebSocket presence hub + publish notifications (run 8 revisit), multi-editor cursors, preview-URL signing, richtext WYSIWYG, tree drag-move | Roadmap / deferred |

## Functional requirements

**FR1 Preview targets (Go)** — migration 0012 `spaces.preview_targets jsonb NOT NULL DEFAULT '[]'`; domain: list of `{name, prefix, template}` — template http(s) URL containing `{slug}`, prefix `[a-z0-9-/]*`; validation in space.Validate; PUT /spaces accepts it; DTO returns it. Integration test (set, get, validation 422).

**FR2 `published_at` in story DTOs (Go)** — list + single GET return `published_at` (nullable). Integration assertion added.

**FR3 Edit locks (Go)** — app `editlock` service (port + in-memory adapter, TTL 30s): `PUT /mgmt/v1/spaces/{id}/stories/{storyId}/lock` body `{force?: bool}` → 200 `{locked_by: {id, email}, expires_at, mine: true}`; held by another & !force → 409 with the same shape (`mine: false`); GET → 200 lock state or 204 when free; DELETE → release own (others' = no-op without force). User principals only (tokens 403 except root for ops); requires content.write. Integration test: acquire/renew/conflict/takeover/expiry/release + RBAC.

**FR4 Editor core (packages/bridge)** — `createEditorCore(frameOrigin)`: validates inbound editor-perspective messages (`ready/select/hover`) with the same envelope rules pinned to ONE origin + source checking left to the caller; builds outbound `story/highlight/ping`; tracks handshake state (readyReceived). node --test coverage: origin pinning, payload validation, unknown-type ignore, handshake.

**FR5 Visual editor (studio)** — route per PO decisions: iframe (sandboxed: `allow-scripts allow-same-origin allow-forms`), `useEditorBridge` hook (source+origin checks, ping on iframe load, ready→connected state, debounced story push ~150 ms on form change + language switch, select→form focus, form hover→highlight); status indicator (connecting/connected/no bridge); viewport presets; resolvePreviewUrl (longest-prefix over preview_targets, `{slug}` substitution, home story → empty path handling).

**FR6 Autosave + locking (studio)** — on editor mount: acquire lock (force=false); 409 → read-only mode: banner "X is editing", Take over button (force=true), form disabled, poll GET every 5 s; while held: heartbeat PUT every 10 s, autosave (1500 ms debounce; skip while publish in flight), release on unmount/beforeunload (best-effort sendBeacon-style DELETE); save state indicator (saved/saving/error).

**FR7 Settings → Preview tab (studio)** — preview_targets editor (rows: name, prefix, template with `{slug}` validation hint), saved via PUT /spaces (space.manage); shows the resolved URL example per row.

**FR8 Tree + form integration (studio)** — publish-state dot (green published / amber draft-changes? v1: published vs never-published from `published_at`), "Visual editor" button on the form page + tree row action (only when a preview target matches the story).

**FR9 Playwright e2e (web/studio/e2e)** — the demo loop as an automated script (devDep playwright; `pnpm --filter studio e2e`); documented in docs; not wired into CI.

**FR10 Docs** — `docs/visual-editor.md` (setup incl. preview targets + demo recipe, how the loop works, locking semantics, limitations); studio.md + bridge-protocol.md cross-links (protocol unchanged — editor side now exists); index.md pillar update; ROADMAP run-7 + WS-deviation note.

## Non-functional
- Protocol v1 unchanged (the spec is the contract; the editor implements it).
- All run-5 frame-side security properties remain (no `*` targetOrigin, origin pinning both directions) [B1/B2 carry over].
- `pnpm -r build/test` + full Go suite green; per-task commits; studio build green without CMS.
