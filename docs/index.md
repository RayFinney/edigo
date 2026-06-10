# edigo

edigo is an open, self-hostable headless CMS in the spirit of Storyblok: structured content modeled as **component trees**, edited through a visual editor (roadmap), delivered as JSON through a fast read API, extensible at every lifecycle point.

## Architecture

Hexagonal — a pure domain core, use cases behind ports, adapters at the edge. The boundary is enforced by a build-failing architecture test, not convention.

```
┌──────────────────────────────────────────────────────────┐
│  Driving adapters:  Management API (/mgmt/v1)            │
│                     Delivery API (/cdn/v1)               │
│                     Public asset delivery + imgproxy     │
├──────────────────────────────────────────────────────────┤
│  Application:       use cases (hooks → tx+outbox → after)│
├──────────────────────────────────────────────────────────┤
│  Domain:            spaces, content types, stories,      │
│                     assets, events — stdlib only         │
├──────────────────────────────────────────────────────────┤
│  Driven adapters:   Postgres (pgx), S3/MinIO, Watermill  │
│                     bus, imgproxy, hook registry         │
└──────────────────────────────────────────────────────────┘
```

## Pillar status

| Pillar | Status |
|---|---|
| Content core (spaces, types, stories, i18n, versioning) | ✅ shipped |
| Events + hooks extension architecture | ✅ shipped |
| Assets + image optimization | ✅ shipped |
| Users & roles (sessions, RBAC, actor attribution) | ✅ shipped |
| Webhooks + remote hooks + Node plugin host | ✅ shipped |
| Bridge protocol + frontend SDKs (@edigo/bridge, @edigo/sdk-react) | ✅ shipped |
| Studio (management UI: types, content, assets, settings) | ✅ shipped |
| Visual editor (live preview, click-to-select, autosave, locking) | ✅ shipped |

## Reading guide

- [Getting started](getting-started.md) — running stack in five minutes
- [Deployment](deployment.md) — full compose stack, bootstrap, production checklist
- [Configuration](configuration.md) — every environment variable
- [Content model](content-model.md) — spaces, types, stories, publishing
- [Internationalization](i18n.md) — field-level translation
- [Assets](assets.md) — upload, folders, image optimization
- [Users & roles](users-and-roles.md) — accounts, sessions/CSRF, RBAC cookbook
- [Studio](studio.md) — the management UI: setup, auth model, screen guide
- [Visual editor](visual-editor.md) — live preview editing, preview targets, locking
- [Webhooks & plugins](webhooks-and-plugins.md) — events out, remote hooks, @edigo/plugin-host
- [Bridge protocol](bridge-protocol.md) — the visual editor's postMessage contract
- [React SDK](sdk-react.md) — component rendering, fetch helpers, live preview
- [Management API](api/management.md) / [Delivery API](api/delivery.md)
- [Extending edigo](extending.md) — hooks and events
