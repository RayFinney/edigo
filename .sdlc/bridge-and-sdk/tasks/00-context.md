# Shared context — bridge-and-sdk

Extends prior run contexts. Per-task commits. JS-heavy run: Go untouched except docs.

## Layout
```
pnpm-workspace.yaml + root package.json   # packages/*, web/*
packages/bridge/        # zero-dep TS: src/protocol.ts (pure), src/index.ts (DOM), tests
packages/sdk-react/     # React peer dep: components, fetch, hook, renderToStaticMarkup tests
web/demo/               # Next.js App Router demo site + scripts/seed.mjs
web/docs/               # Next.js docs renderer over ../../docs/*.md
docs/bridge-protocol.md # THE contract
.github/workflows/ci.yml
```

## Conventions
- TS configs mirror plugin-host (ES2022, NodeNext for packages; Next.js apps use next's defaults with strict).
- Package names: @edigo/bridge, @edigo/sdk-react; workspace:* linking from web/demo.
- Tests: node --test --test-force-exit over compiled dist (Windows hang lesson from run 4); node:http client where HTTP is needed.
- Envelope: {protocol:"edigo-bridge", version:1, type:"ready|select|hover|story|highlight|ping", payload:{}}.
- data attribute: data-edigo-uid; highlight class: edigo-highlight (injected <style>).
- Demo env: EDIGO_BASE_URL, EDIGO_DELIVERY_TOKEN (published-only for prod path), EDIGO_PREVIEW_TOKEN (draft-capable, server-only), EDIGO_PREVIEW_SECRET (route handler guard), NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS (comma list for the bridge allowlist).
- Seed script env: EDIGO_BASE_URL + EDIGO_ROOT_TOKEN; creates space "demo" (slug demo-site), types page/hero/text-section, home + /de content with title__i18n__de, uploads one image asset, publishes, creates delivery + preview tokens, prints env lines for the demo app.
- next build must not hit the network: every page `export const dynamic = "force-dynamic"`.

## Task order
01 protocol spec → 02 monorepo plumbing + CI → 03 packages/bridge → 04 packages/sdk-react → 05 web/demo + seed → 06 web/docs → 07 docs integration + full verification. Commit after each.