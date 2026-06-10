# Task 06 - Full-stack compose + bootstrap

- Go Dockerfile (multi-stage: golang:1.x-alpine build -> alpine run, CGO off, /edigo binary, EXPOSE 8080).
- next configs: output "standalone" (all three apps); web/{studio,docs,demo}/Dockerfile: node:22-alpine, pnpm fetch/install workspace-aware (use corepack; build context = repo root with -f), copy standalone+static+public, CMD node server.js (PORT env).
- .dockerignore (node_modules, .next, .git, dist, test-results).
- docker-compose.full.yml: extends base infra + cms (env wired to service names: postgres:5432, minio:9000, imgproxy:8081 -> check EDIGO_IMGPROXY_URL internal port), studio (EDIGO_BASE_URL=http://cms:8080... WAIT: studio rewrites are SERVER-side -> http://cms:8080 works in-network; browser hits studio :3002 only), docs-site :3001, demo :3000 (needs tokens -> bootstrap prints them; demo starts degraded until env provided -> compose reads .env.demo or compose env_file; document the two-step: up infra+cms -> bootstrap -> up apps with generated env). scripts/bootstrap.mjs: waits /healthz, admin user (EDIGO_BOOTSTRAP_ADMIN_PASSWORD or generated), studio role+membership, runs seed v2 (import or child exec), sets preview target (PREVIEW_ORIGIN arg), writes .env.demo + prints summary. Root README + deployment.md (task 08) document the flow.
Commit: task 06: dockerfiles + full compose + bootstrap.

## Security constraints
- Admin password: env override or generated + printed once with history warning [R9]. .env.demo mode 0600, gitignored, never-commit warning [R10]. Postgres host binding -> 127.0.0.1 in base compose; full compose publishes app ports only [R11]. Go image runs non-root (USER) [R13]. Root token via env pass-through only, never hardcoded in compose [R15].
