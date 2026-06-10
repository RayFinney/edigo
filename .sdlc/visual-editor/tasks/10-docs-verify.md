# Task 10 - Docs + verification

- docs/visual-editor.md: what it is, setup recipe (seed demo, set NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS on demo, add preview target in studio settings, open /visual), how the loop works (bridge protocol reference), locking semantics (soft lock, takeover, TTL), autosave behavior, limitations (single instance lock store, secret-in-template note, WS deferred).
- docs/studio.md screen-guide row + docs/index.md pillar (visual editor shipped); ROADMAP run 7 entry + locked-stack table WS row amended (REST lock+poll v1, WS revisit run 8).
- Verification: pnpm -r build/test green; full Go suite green (edigo_test env); studio build without CMS; live: lock endpoints exercised (two sessions: acquire/409/takeover), preview target saved via API, /visual page renders with iframe src resolved, e2e spec executed against the running stack (report result; if chromium install impossible, document + fall back to manual verification of the push/select paths via the e2e helpers).

Commit: task 10: visual editor docs + verification.

## Security constraints
- Docs carry trust model (sandbox + origin boundary), AR1-AR3, lock semantics, autosave/version guidance [V3,V4,V6,V8,V10,V11]. Verification: two-session lock probes, javascript: template 422, resolved iframe src, e2e or documented fallback.
