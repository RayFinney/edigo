# Task 07 - Docs integration + verification

docs/sdk-react.md (install, components map, editable, fetch helpers, draft-mode recipe, bridge mounting) + index.md reading guide + pillar row; ROADMAP note pnpm chosen + Fumadocs deferred. Full verification: pnpm -r build && pnpm -r test green from clean install, go test ./... short green, demo + docs next build green. Commit: task 07: sdk docs + workspace verification.

## Security constraints
- sdk docs restate: secrets/tokens server-only, headless XSS boundary, frame-ancestors guidance, bridge mounts only in draft mode [B10,B11,B16,B17,B18]; verification greps client output/source for token env names (must be absent) [B11].
