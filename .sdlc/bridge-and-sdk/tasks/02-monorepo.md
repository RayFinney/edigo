# Task 02 - Monorepo plumbing + CI

pnpm-workspace.yaml (packages/*, web/*), root package.json (private, scripts build/test = pnpm -r), migrate plugin-host into the workspace (remove package-lock.json, pnpm install at root, verify its npm test still green via pnpm), .github/workflows/ci.yml (go vet+short test job; node job: pnpm/action-setup, install, -r build, -r test). Root README note. Commit: task 02: pnpm monorepo + CI.

## Security constraints
- CI: pnpm install --frozen-lockfile; single root lockfile; workflow permissions: contents: read [B15].
