# Task 04 - Frontend backlog fixes

- packages/bridge index.ts: document mouseleave listener -> queueHover(null) (hover-null when pointer leaves the page); destroy() removes it.
- studio blok-list.tsx: summary via contentValue/Object.hasOwn; delete components/ui/alert-dialog.tsx (unused).
- studio resolve-language.ts: skip empty-string translated overlays (server parity: translated !== "" check).
- web/demo package.json: start uses PORT env (cross-platform: "start": "next start -p %PORT%"? NO — use node: next start -p ${PORT:-3000} breaks on Windows; simplest: keep -p 3000 but read PORT via env in a tiny start script OR document compose sets PORT... decide: next start respects PORT env natively when -p omitted -> change scripts to plain "next start" (Next uses $PORT or 3000 default) for all three apps; compose sets PORT.
Commit: task 04: frontend backlog sweep.
