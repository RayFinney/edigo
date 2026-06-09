# Task 07 — Synchronous hook registry (interceptors)

**Goal:** Replace the no-op `HookRegistry` with the real in-process extension point: typed Before-interceptors that can mutate or veto commands before any transaction opens, and After-observers post-commit.

## Deliverables
- `internal/app`: finalize the `HookRegistry` port shape (started in task 01):
  - `RegisterBefore(useCase string, fn func(ctx, cmd any) (any, error))` and `RegisterAfter(useCase string, fn func(ctx, result any))` — or a typed-generics variant if it stays simple; **decide in-task, bias to the simplest thing that's type-safe at registration site**, note the choice.
  - Use-case name constants in one place (`app/hooknames.go`): `space.create`, `story.publish`, etc. — these are public extension contract, document them in README.
  - Chain semantics: Before hooks run in registration order, each receives the (possibly mutated) command from the previous; first error aborts with that error (mapped to 422/`ErrHookVeto` upstream). After observers run post-commit, errors logged not propagated.
- `internal/adapters/hooks/registry.go`: in-memory implementation (replaces no-op). Registration happens in main before server start; no runtime registration API (that's the future plugin runtime's job).
- Proof hook: `hooks/examples/require_field.go` — `Before story.publish`: vetoes publish when env-configured `EDIGO_HOOK_REQUIRE_FIELD=<field>` is set and the draft lacks that field. Registered conditionally in main.
- Confirm every state-changing use case from tasks 02–05 actually runs its chain (they call the port already; this task audits the wiring and adds the use-case name constants where missing).
- README section: "Extending edigo" — hook points table, Before/After semantics, event topics from task 06.

## Verify
- Unit: chain ordering (two hooks, second sees first's mutation); veto short-circuits (fake repo never called); After error doesn't fail the use case.
- Integration: with `EDIGO_HOOK_REQUIRE_FIELD=seo_title`, publish without the field → 422 mentioning the hook; with the field → 200. Audit subscriber (task 06) still fires only on success.

## Security constraints (from security-review.md)
- MUST: the canonical use-case shape guarantees domain validation runs after the Before-hook chain (mutated commands fully re-validated inside the tx); unit test: a hook injects an invalid mutation, the use case still 422s. [T19]
- MUST: After-observer invocation recovers panics (log, never propagate); unit test: panicking After hook does not fail the use case. [T20]
- MUST: README "Extending edigo" states hooks execute with full application trust, registration is compile-time only (no runtime registration), and hooks must not mutate auth-derived command fields (`SpaceID`). [T19]
