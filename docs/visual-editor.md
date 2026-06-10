# Visual editor

Edit content inside your own frontend: the studio embeds your site in an iframe, pushes the draft over the [bridge protocol](bridge-protocol.md) as you type, and maps clicks in the preview back to the form. Built run 7; the protocol is the frozen v1 contract from run 5 — any site using `@edigo/sdk-react`'s `useEdigoStory` (or `@edigo/bridge` directly) just works.

## Setup

1. **Your frontend** renders edigo content with the SDK and mounts the bridge in draft mode ([React SDK guide](sdk-react.md)). It must allow framing by the studio: set `NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS=http://localhost:3002` (demo convention — feeds both the bridge allowlist and `frame-ancestors`).
2. **Preview target** (studio → Settings → Preview): a URL template per folder subtree, `{slug}` replaced by the story path. For the demo:
   `http://localhost:3000/api/preview?secret=<EDIGO_PREVIEW_SECRET>&slug=/{slug}`
   The longest matching `prefix` wins (`""` = whole space) — this is the folder→domain mapping: point `blog/` at one site and everything else at another.
3. Open a story → **Visual editor**.

## How the loop works

```
studio (editor side)                      iframe (your site, draft mode)
  ── ping ───────────────────────────────▶  bridge replies ready
  ◀─ ready ──────────────────────────────   status: preview connected
  ── story {draft, language-resolved} ───▶  useEdigoStory re-renders   (150 ms debounce)
  ◀─ select {uid} ────────────────────────  you click an element
       form expands + scrolls to that blok
  ── highlight {uid} ────────────────────▶  hover a blok card -> outline in the preview
```

The pushed story is **delivery-shaped**: translatable fields are resolved for the active language client-side and every `__i18n__` key is stripped — the frame sees exactly what the Delivery API would serve. Switching the language tab re-pushes.

## Autosave & publishing

While you hold the edit lock, changes autosave **1.5 s after you stop typing** (the toolbar shows Saving…/Saved). Publish saves first if needed; validation errors (required fields) appear inline. Every save appends an immutable version — **publish regularly to keep history meaningful**; version retention/pruning is planned for run 8.

## Single-editor locking

Opening the visual editor takes a **soft lock** (30 s TTL, renewed every 10 s). A second editor sees a read-only banner with the holder's email and a **Take over** button; taking over flips the original session to read-only within one heartbeat. Closing the tab releases the lock; a crashed tab simply expires.

- Locks are held by users (machine tokens cannot lock) and require `content.write`; takeover is open to any writer — it is coordination, not access control, and lock events are not audited.
- v1 stores locks **in memory**: they vanish on CMS restart (clients re-acquire within seconds) and do not replicate across multiple CMS instances.

## Trust model & security notes

- The iframe is **sandboxed** (`allow-scripts allow-same-origin allow-forms`) but the real boundary is the web origin model: the preview site is cross-origin to the studio — it cannot read studio cookies or DOM. Its only channel is postMessage, pinned both ways to the resolved preview origin and validated message-by-message (the editor accepts only `ready/select/hover` with strict payloads).
- A **malicious preview target** is therefore a malicious page *inside* the studio's layout, not inside its origin — but it does receive the drafts you push. Preview targets are space configuration (`space.manage`): point them only at sites you operate.
- Templates may carry your frontend's **preview secret**; it is visible to space members and in the iframe URL. It gates draft *viewing* only. If that's not acceptable, use a secret-less preview route on a non-public deployment.

## E2E

`web/studio/e2e` contains a Playwright spec for the full loop (type → live update → click-to-select → publish, plus lock takeover). Manual/QA only — see its README.
