# Task 02 - Retention janitor

app/janitor: Service{Run(ctx) once + Loop(ctx, interval)} with Store port (PurgeOutbox(before), PurgeDeliveries(before), PruneSaveVersions(keep)); postgres/janitor.go implements (CHECK actual column/status names in outbox + webhook_deliveries + story_versions). Config + main wiring (interval 0 = off; log counts per run). Unit test with fake store (cutoff math); integration test: insert aged rows via direct SQL through the harness pool? (harness doesn't expose pool — add a small test helper or use repo inserts with old timestamps via SQL exec on a fresh pgx conn from EDIGO_TEST_DATABASE_URL), run janitor once, assert counts. Token-expiry DECISION paragraph added to docs/users-and-roles.md (no expiry in v1, revoke+rotate recipe).
Commit: task 02: retention janitor.

## Security constraints
- Publish versions NEVER pruned (by construction + regression test) [R5]. Batched deletes (~1000/chunk), counts logged [R6]. 0 = off for every knob, validated; never 'delete everything' [R7]. 30d delivery retention documented as operational state [R8].
