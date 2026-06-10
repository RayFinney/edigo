# Task 03 - Enqueue subscriber + delivery worker + SSRF guard

- app/webhook: NewEnqueueSubscriber(repo) func(ctx, envelope) error - matches enabled subscriptions for (envelope.SpaceID, envelope.Type), enqueues Delivery rows (payload = envelope JSON); registered in main for every SpaceScoped event type (alongside audit).
- adapters/webhookworker: Worker{deliveries repo, client, clock, log}; Run(ctx) poll loop (1s): ClaimDue(20) -> for each: POST sub.URL with headers (X-Edigo-Event, X-Edigo-Delivery, X-Edigo-Signature, Content-Type json, User-Agent edigo-webhook), 10s timeout; 2xx -> MarkDelivered; else MarkFailed with Backoff. Needs subscription join on claim (url+secret+disabled check at send time; disabled -> mark dead with "subscription disabled").
- guardedClient(cfg flags): http.Client with DialContext resolving host then vetoing loopback/link-local/private/ULA/multicast/unspecified ranges per flags; redirects: disallow (CheckRedirect -> error). Used by worker now, dispatcher in task 04.
- Unit: range vetoes table (127.0.0.1, ::1, 10.x, 172.16.x, 192.168.x, 169.254.x, fc00::, public OK), redirect refusal; worker logic with fake repo+httptest: success, failure->backoff, exhaustion->dead, disabled->dead, inflight reclaim.
- Commit: task 03: webhook delivery worker + SSRF-guarded client.
## Security constraints (from security-review.md)
- DialContext resolves itself, validates EVERY address (netip.Unmap), dials the vetted IP literal — hostname never re-resolved. [W1]
- Veto set: loopback, private, link-local uni+multi, multicast, unspecified, fc00::/7, fec0::/10, 64:ff9b::/96, 100.64.0.0/10, 192.0.0.0/24, broadcast; table tests incl. ::ffff:10.0.0.1. [W2]
- Transport Proxy: nil; CheckRedirect -> error. [W3]
- Scheme + guard re-checked at send time (flag flips affect stored URLs). [W14]
- Response reads via LimitReader (4 KiB); last_error truncated 1 KiB + control chars stripped. [W8, W24]
- Reclaim window >= 5 min (or concurrent batch with documented bound); CAS result updates. [W9]
- Enqueue requires non-empty envelope.SpaceID (space-less enqueues nothing — tested). [W16]
- Logs: subscription/delivery ids + status only; never secrets/signatures. [W13]
