# React SDK (@edigo/sdk-react)

Helpers for rendering edigo content in React/Next.js: a component-map renderer, Delivery API fetch helpers, and a live-preview hook speaking the [bridge protocol](bridge-protocol.md). `web/demo` in the repo is a complete working example.

```sh
pnpm add @edigo/sdk-react        # react 18 or 19 peer; @edigo/bridge comes with it
```

## The component map

Content types map to React components. `<EdigoComponent>` looks the blok's `component` name up in your map (own properties only — schema-driven, never the prototype chain) and renders it; unknown components render a visible placeholder in development and nothing in production.

```tsx
import { EdigoComponent, editable, type BlokComponentProps, type ComponentMap } from "@edigo/sdk-react";

function Hero({ blok }: BlokComponentProps) {
  return (
    <section {...editable(blok)}>
      <h1>{String(blok.headline ?? "")}</h1>
    </section>
  );
}

function Page({ blok, components }: BlokComponentProps) {
  const body = Array.isArray(blok.body) ? blok.body : [];
  return (
    <article {...editable(blok)}>
      {body.map((child) => (
        <EdigoComponent key={String(child._uid)} blok={child} components={components} />
      ))}
    </article>
  );
}

export const components: ComponentMap = { page: Page, hero: Hero };
```

`editable(blok)` spreads `data-edigo-uid="<_uid>"` onto the element — the anchor the visual editor uses for click-to-select and hover highlighting. Spread it on every component's root element.

The story root carries its type on the story (not in `content`), so synthesize the root blok:

```tsx
<EdigoComponent blok={{ ...story.content, component: story.content_type }} components={components} />
```

**XSS boundary:** edigo delivers content as opaque JSON — escaping is your frontend's job. React escapes text children automatically; keep it that way. Never feed story content through `dangerouslySetInnerHTML` (the SDK itself contains none).

## Fetching content — server-side only

`fetchStory` / `fetchStories` wrap the [Delivery API](api/delivery.md). **Tokens are secrets**: call these from server components, route handlers, or other server-only code, and keep tokens in non-`NEXT_PUBLIC_` env vars so they can never reach a client bundle.

```tsx
import { fetchStory } from "@edigo/sdk-react";

const story = await fetchStory("blog/post-1", {
  baseUrl: process.env.EDIGO_BASE_URL!,
  token: process.env.EDIGO_DELIVERY_TOKEN!, // published_only delivery token for the public site
  version: "published",
  language: "de",
});
// null on 404; throws (status only) on other failures
```

## Draft mode + live preview (Next.js App Router)

The visual editor loads your site in an iframe and pushes draft stories over `postMessage` — no tokens ever cross the bridge. The recipe (full version in `web/demo`):

1. **Preview route** — `/api/preview?secret=…&slug=/…` verifies a long random secret (constant-time, fail-closed when unset), enables `draftMode()`, and redirects to a clean same-origin path with the secret stripped.
2. **Page** — in draft mode, fetch with a draft-capable token (`version: "draft"`) and render a client component; otherwise render server-side.
3. **Client component** — `useEdigoStory` returns the server-fetched story until the editor pushes a draft, then the pushed story (replaced wholesale, never merged). Pass only `{story, allowedOrigins}` — never tokens.

```tsx
"use client";
import { EdigoComponent, useEdigoStory, type Story } from "@edigo/sdk-react";
import { components } from "./components";

export default function LivePage({ story, allowedOrigins }: { story: Story; allowedOrigins: string[] }) {
  const live = useEdigoStory(story, { allowedOrigins });
  return <EdigoComponent blok={{ ...live.content, component: live.content_type }} components={components} />;
}
```

`allowedOrigins` is the exact list of editor origins permitted to drive the page (e.g. `["https://studio.example.com"]`) — no wildcards; the bridge refuses to activate otherwise. The hook is SSR-safe and inert outside an iframe, but mount it **only in draft mode** anyway: the bridge has no business on your public pages.

**Embedding guard:** your preview deployment must also allow framing by the editor at the browser level — set `Content-Security-Policy: frame-ancestors 'self' https://studio.example.com` (the demo derives this from `NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS` in `next.config.ts`). Keep the directive tight; it is the second half of the origin handshake.

## Environment summary (demo conventions)

| Variable | Side | Purpose |
|---|---|---|
| `EDIGO_BASE_URL` | server | CMS origin |
| `EDIGO_DELIVERY_TOKEN` | server | `published_only` token for public pages |
| `EDIGO_PREVIEW_TOKEN` | server | draft-capable token, used only when draft mode is on |
| `EDIGO_PREVIEW_SECRET` | server | guards `/api/preview` (≥16 chars or the route is dead) |
| `NEXT_PUBLIC_EDIGO_EDITOR_ORIGINS` | both | comma-separated editor origins for the bridge allowlist + CSP |

Only the editor-origins list is public; everything else stays on the server.
