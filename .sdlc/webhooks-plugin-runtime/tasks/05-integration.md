# Task 05 - Integration tests (Go side e2e)

internal/integration/webhooks_test.go:
- subscription lifecycle: create (secret once, never again in GET/list), update, rotate, disable, delete; event-type validation 422; http url rejected (harness allows? harness sets ALLOW_HTTP for httptest receivers - config plumbed through harness); 403 for non-space.manage.
- delivery e2e: httptest receiver capturing requests; create subscription -> publish a story -> receiver gets POST within timeout; verify signature against the created secret; verify headers + envelope payload (type story.published, actor present).
- retry/dead: receiver returns 500; create -> trigger event -> delivery fails; manipulate next_attempt_at via DB to fast-forward; assert attempts increment and final dead; redeliver endpoint -> receiver now 200 -> delivered.
- remote hooks e2e: httptest hook server mutating story title on story.update -> update via API -> stored content has mutation; veto server on story.publish -> 422 with sanitized message; timeout server with fail open -> operation succeeds; fail closed -> 422; hostile server rewriting SpaceID -> operation still lands in the original space.
- Harness: wire enqueue subscriber + worker + dispatcher exactly like main; worker poll interval shortened via constructor param for tests.
- Commit: task 05: webhooks + remote hooks integration e2e.
## Security constraints (from security-review.md)
- 403 matrix: webhooks, deliveries (incl. redeliver), remote hooks — wrong-space token, non-member user, cross-space delivery id. [W15]
- e2e asserts: signature verifies, X-Edigo-Delivery unique per attempt, envelope id + occurred_at in the signed body. [W10]
- SSRF check: loopback subscription never delivers under default flags (goes dead with guard error); harness reachability comes from ALLOW_PRIVATE=true — asserted explicitly. [W1, W2]
