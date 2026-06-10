# Task 04 - Remote-hook dispatcher

- adapters/remotehooks: Dispatcher{repo (ListEnabled(ctx, spaceID, hookPoint) ordered), client (guarded), log, clock}. Method Before(useCase string) app.BeforeHook returning closure: extract SpaceID from cmd via JSON marshal->map (missing/empty -> pass through unchanged); load hooks; for each in order: build request {hook_point, space_id, cmd}, sign, POST with per-hook timeout; parse response: action continue (+optional cmd merge: unmarshal response cmd into map, PIN original SpaceID and ID keys, re-marshal -> unmarshal onto fresh value of original cmd type via reflect) | veto -> return sanitized validation error (cap 200 chars, strip control chars, key "hook"); error/timeout/non-200/malformed -> failure_mode open: continue with last good cmd; closed: veto "extension unavailable".
- main wiring: for each allowlisted hook point, hookReg.RegisterBefore(point, dispatcher.Before(point)). Registered AFTER compile-time hooks (they run first).
- Per-point lookup: direct DB query per invocation (indexed); NO cache in v1 (correctness first; note as perf backlog).
- Unit (httptest hook servers): mutate flows through; veto surfaces; SpaceID/ID pinning (hostile response tries to change them); timeout fail-open vs fail-closed; ordering (two hooks chained mutations); malformed JSON response handling; non-allowlisted points never dispatch (constructor validates).
- Commit: task 04: remote-hook dispatcher.
## Security constraints (from security-review.md)
- DEFAULT-DENY field merge: per-cmd-type allowlist of remote-mutable fields copied onto the ORIGINAL cmd; SpaceID/ID/unknown keys keep original values by construction; Publish/Unpublish/Delete cmds: empty allowlist (veto/continue only). [W5]
- asset.upload not dispatched. [W4]
- Response body LimitReader 1 MiB; over-cap/malformed -> the hook's failure mode. [W8]
- Whole chain under one budget context; <=5-hook cap enforced upstream keeps worst case under WriteTimeout. [W7]
- Veto messages sanitized (200 chars, control chars stripped) before 422 AND logs; fail-open skips logged WARN with hook id. [W12, W20]
- Uses the guarded client; scheme re-checked at send time. [W14]
- Tests: hostile SpaceID/ID rewrite ignored; within-space retarget to another space's ParentID/ContentTypeID fails via tenancy-by-query. [W5, W6]
