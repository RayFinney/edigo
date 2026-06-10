# Shared context — editor-polish

Small focused run. Files: packages/bridge/src/{protocol,index}.ts + protocol.test.ts; packages/sdk-react/src/index.ts; docs/bridge-protocol.md; web/demo/components/blocks.tsx; web/studio: components/story-form/{blok-list,story-form}.tsx, app/.../story/[storyId]/visual/page.tsx + form page + content tree page; web/studio/e2e/editor.spec.ts.

Conventions: field-name grammar ^[a-z][a-z0-9_]*$ (FIELD_RE in protocol.ts next to UID_RE); selection state shape {uid, field?: string, nonce}; bridge local hover class "edigo-hover" (dashed outline, distinct from editor-driven "edigo-highlight"); v1.1 = additive only (VERSION stays 1; doc changelog entry). Stack for verification: local CMS+demo+studio (compose stays for the user — use ports only if free, else note; the compose stack currently RUNS on 3000-3002/8080 — STOP IT first or coordinate; preferred: docker compose -f docker-compose.yml -f docker-compose.full.yml stop cms studio docs-site demo, then local servers, and restart compose afterwards is NOT needed — leave that to the user, just say so in the summary).

Task order: 01 focus bug -> 02 bridge field select + hover -> 03 demo annotations -> 04 studio field focus + default-visual -> 05 verify + e2e. Commit per task.
