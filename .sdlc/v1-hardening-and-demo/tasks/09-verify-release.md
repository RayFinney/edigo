# Task 09 - Verification + release prep

- All suites: pnpm -r build/test; full go test (edigo_test env); studio/demo/docs builds without CMS.
- Live stack (local, not compose — compose verified in QA): CMS+demo v2+studio; seed v2; playwright e2e 2/2 (update spec ONLY if demo v2 changed selectors — keep h1); load-smoke run against local delivery, numbers recorded.
- Rate limit + janitor live probes (burst 429; janitor run with tiny windows via env on a scratch server if feasible, else integration tests count).
- ROADMAP: run 8 shipped + v1 done section; CHANGELOG-ish summary in README or docs/index.
- DO NOT tag yet — tag v1.0.0 after QA PASS (pipeline-complete step).
Commit: task 09: v1 verification.

## Security constraints
- QA gates: limiter burst-429 + key isolation + bounded registry [R1,R4]; janitor publish-version guarantee [R5]; bootstrap secret handling + file perms [R9,R10]; openapi secret grep [R16]. Tag only after QA PASS, no push [R22].
