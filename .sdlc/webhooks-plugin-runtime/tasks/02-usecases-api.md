# Task 02 - Use cases, repos, management API

- app/webhook.Service (canonical shape, space.manage-guarded routes): CreateSubscription (server-generated secret returned once), UpdateSubscription (name/url/event_types/disabled; rotate_secret flag returns a fresh secret once), DeleteSubscription, Get/List; ListDeliveries (paginated newest-first), Redeliver (resets attempts=0, status=pending, next_attempt_at=now; only failed/dead/delivered rows); CreateRemoteHook/Update/Delete/List (validation incl. allowlist).
- postgres/webhooks.go + remotehooks.go repos (space-scoped everything); DeliveryRepo: Enqueue, ClaimDue(limit) (pending&due OR inflight older than 60s; sets inflight, returns rows), MarkDelivered, MarkFailed(attempts, nextAttempt|dead, lastError 1KiB truncated, responseStatus), Get (space-scoped via subscription join).
- httpapi/webhooks.go + remotehooks.go: routes under /mgmt/v1/spaces/{spaceId}/webhooks[...], .../webhooks/{whId}/deliveries[...], /remote-hooks[...]; DTOs never include secrets except the one-time create/rotate response.
- Unit: rotate returns new secret + old invalid for signing (domain-level), redeliver state rules; integration: CRUD + secret-once + 403 matrix reuse (space.manage).
- Commit: task 02: webhook/remote-hook use cases, repos, API.
## Security constraints (from security-review.md)
- Secret exactly once (create/rotate); GET/list DTOs + events id-only; integration test greps for secret absence. [W13]
- Delivery queries join subscriptions WHERE space_id = path space; foreign delivery ids -> uniform 403/404; in the 403 matrix. [W15]
- MarkDelivered/MarkFailed are CAS: WHERE id AND status='inflight'. [W9]
- Enforce caps (5 enabled hooks/point, 20 subscriptions/space) -> 422. [W7, W19]
- ListDeliveries DTO excludes the payload blob. [W18]
