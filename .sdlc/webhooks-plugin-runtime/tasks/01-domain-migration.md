# Task 01 - Webhook/remote-hook domain + migration 0011

- domain/webhook: Subscription{ID, SpaceID, Name, URL, EventTypes[], Secret, Disabled, timestamps} Validate() (name 1-100, url parse + scheme per config flag passed in, event types from catalog, non-empty list); Delivery{ID, SubscriptionID, EventID, EventType, Payload []byte, Status pending|inflight|delivered|dead, Attempts, NextAttemptAt, LastError, ResponseStatus, timestamps}; RemoteHook{ID, SpaceID, HookPoint, URL, Secret, TimeoutMS (100..5000 default 2000), FailureMode open|closed, Position, Disabled} Validate() with AllowedHookPoints allowlist; Backoff(attempt int) (time.Duration, dead bool); sign.go: Sign(secret, body) "sha256=<hex>" + Verify (subtle).
- EventCatalog: exported list of deliverable (space-scoped) event types - reuse/move subscribers.AllEventTypes minus user.* into domain/event.SpaceScopedTypes and have the audit list build from it.
- events + hook names per 00-context.
- Migration 0011: webhook_subscriptions (space FK RESTRICT, unique(space_id,name)), webhook_deliveries (subscription FK CASCADE, index (status, next_attempt_at), index (subscription_id, created_at desc)), remote_hooks (space FK RESTRICT, index (space_id, hook_point, position), unique(space_id, hook_point, url)).
- Unit: validation tables, backoff schedule, sign/verify round-trip + tamper.
- Commit: task 01: webhook/remote-hook domain, migration 0011.
## Security constraints (from security-review.md)
- RemoteHook.Validate enforces the same scheme rules as Subscription.Validate; flags plumbed in, never globals. [W14]
- Config defaults false for ALLOW_HTTP/ALLOW_PRIVATE; startup WARN when true. [W14]
- Secrets: 32 bytes crypto/rand; never in events/logs/String(). [W13]
- SpaceScopedTypes excludes user.*; unit test pins the exclusion. [W16]
- asset.upload REMOVED from AllowedHookPoints (io.Reader cmd must never be JSON-marshaled). [W4]
- Domain caps: <=5 enabled remote hooks per (space, point); <=20 subscriptions per space. [W7, W19]
- Space deletion removes subscriptions + remote hooks in-tx (or FK->409). [W17]
