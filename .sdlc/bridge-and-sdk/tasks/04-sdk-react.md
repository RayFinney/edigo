# Task 04 - packages/sdk-react

src/index.ts(x): editable(blok), <EdigoComponent blok components> recursive renderer (bloks arrays via field walk; unknown component -> NODE_ENV!=production placeholder div else null), fetchStory/fetchStories({baseUrl, token, slug, version, language, fetch?}), useEdigoStory(initialStory, {allowedOrigins}) client hook (lazy import of @edigo/bridge usage; SSR-safe). workspace dep on @edigo/bridge; react/react-dom peers. Tests: renderToStaticMarkup snapshots (nested bloks, data-edigo-uid attrs present, unknown component placeholder), fetchStory URL/auth assembly against a node:http stub. Commit: task 04: @edigo/sdk-react.

## Security constraints
- useEdigoStory replaces state wholesale (never merges) [B5]; component dispatch own-property only (Object.hasOwn); tests with component:'constructor' and own '__proto__' story key [B5]; placeholder renders name as text child; zero dangerouslySetInnerHTML [B17]; fetch helpers documented server-side-only [B11].
