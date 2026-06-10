# Shared context — visual-editor

Extends run-5/6 contexts. Per-task commits. Mixed run: 3 Go tasks, then packages/bridge, then studio.

## Layout
```
internal/domain/space            # preview_targets (task 01)
internal/adapters/postgres/migrations/0012_preview_targets.*
internal/app/editlock/           # lock service + port (task 03)
internal/adapters/editlock/      # in-memory store adapter
internal/adapters/httpapi/       # spaces DTO, story published_at, lock endpoints
packages/bridge/src/protocol.ts  # + createEditorCore (task 04)
web/studio/lib/editor-bridge.ts  # React hook over the core
web/studio/lib/preview.ts        # resolvePreviewUrl
web/studio/lib/resolve-language.ts
web/studio/app/(authed)/spaces/[spaceId]/content/story/[storyId]/visual/page.tsx
web/studio/components/settings/preview-tab.tsx
web/studio/e2e/                  # playwright demo-loop smoke
docs/visual-editor.md
```

## Conventions
- Protocol: docs/bridge-protocol.md v1 is FROZEN — the editor implements it (editor→frame: story/highlight/ping; frame→editor: ready/select/hover; envelope + drop-don't-throw rules identical).
- Editor inbound check: `event.source === iframe.contentWindow && event.origin === frameOrigin` (single pinned origin — no allowlist on the editor side); outbound always `postMessage(msg, frameOrigin)`.
- Story push payload: delivery-shaped `{uuid, name, slug, full_slug, content_type: <type slug>, content: <language-resolved>}` + `language`.
- resolve-language semantics (mirror server): for translatable fields and lang ≠ default: value = `f__i18n__<lang>` ?? `f`; ALL `__i18n__*` keys stripped from output recursively (bloks arrays walked with nestable schemas; unknown components passed through with __i18n__ keys stripped defensively).
- Lock DTO: `{locked_by: {id, email}, expires_at, mine}`; TTL 30s server-side; client heartbeat 10s, lockout poll 5s, autosave debounce 1500ms, push debounce 150ms.
- Test DB for Go integration: edigo_test (NEVER the live edigo DB). Env block as in run 6.
- Demo env note for e2e: demo needs EDIGO_* env + NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS=http://localhost:3002 and a preview target template `http://localhost:3000/api/preview?secret=<secret>&slug=/{slug}` on the demo space.
- PowerShell: env per-command; fresh sessions for CSRF negatives; never $home.

## Task order
01 Go preview targets + published_at → 02 Go edit locks → 03 bridge editor core → 04 studio preview settings + url resolver → 05 studio resolve-language → 06 visual editor route + bridge hook → 07 autosave + locking UI → 08 tree/form integration → 09 playwright e2e → 10 docs + verification. Commit after each.
