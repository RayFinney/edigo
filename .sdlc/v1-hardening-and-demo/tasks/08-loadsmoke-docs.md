# Task 08 - Load smoke + docs completeness

- scripts/load-smoke.mjs: args --url --workers (8) --requests (500) --token; hits story endpoint (+ one ?w=640&format=auto asset URL if --asset given); reports total time, rps, p50/p95/p99, non-200 count. No deps (fetch + perf hooks).
- docs/deployment.md: compose-first quickstart (full stack incl. bootstrap), production checklist (TLS, credential rotation, rate limits, janitor windows, single-instance caveats for locks+limiter+janitor, CDN advice), upgrade notes (migrations run on boot).
- docs/getting-started.md rewritten compose-first (dev mode second); configuration.md new env rows (rate limit, janitor, bootstrap password); index.md reading guide + pillar table final state; README refresh (v1 feature list, compose quickstart, apps table).
Commit: task 08: load smoke + deployment docs.

## Security constraints
- load-smoke header comment + docs: own-stack only, never third-party/production [R21]. deployment.md production checklist covers R11/R12/R15/R8 (rotate creds, TLS, no infra ports, retention/limiter/lock single-instance caveats).
