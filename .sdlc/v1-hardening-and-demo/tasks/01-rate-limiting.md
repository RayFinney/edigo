# Task 01 - Rate limiting

httpapi/ratelimit.go: keyed token buckets (x/time/rate if clean, else hand-rolled), limiter registry with lazy bucket creation + periodic sweep of idle keys (avoid unbounded map); middleware wrapping mgmt (post-auth, principal key) and cdn stories+assets (token key else IP host); 429 {"error":"rate_limited"} + Retry-After: 1; config RPS/burst, 0=off. Wire main+harness (harness: high limit so existing tests unaffected; one integration test with tiny limit via dedicated server instance if harness allows, else unit-test the middleware with httptest directly in the httpapi package). Docs: configuration.md rows.
Commit: task 01: rate limiting.

## Security constraints
- Bounded bucket registry (idle-key sweep / LRU); 10k-key memory test [R1]. RemoteAddr host only, no XFF [R2]. Fail-open + WARN on internal limiter errors; no per-request refill resets [R4].
