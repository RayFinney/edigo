# Task 03 - App shell + space switcher

- `(authed)/page.tsx`: space cards from `GET /mgmt/v1/spaces` (task 01 semantics) → click into `/spaces/[spaceId]`; empty state explains bootstrap-by-API (root token) when the user has no spaces.
- `(authed)/spaces/[spaceId]/layout.tsx`: sidebar shell — space switcher dropdown (jump between spaces, preserves section), nav: Dashboard, Content, Content types, Assets, Settings; active state; 403/404 on space fetch → friendly "no access" screen.
- `(authed)/spaces/[spaceId]/page.tsx`: dashboard — space name/slug/languages, counts where cheap (types list length, recent stories via list page 1), quick links.
- `lib/queries.ts`: useSpaces, useSpace(spaceId) + invalidation helpers.

Commit: `task 03: shell + space switcher`.

## Security constraints
- Space list is server-filtered (task 01); never fetch-all-and-filter client-side [S18].
- 403/404 space fetch -> no-access screen, no retry loop [S23,S27].
