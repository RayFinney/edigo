# Task 07 - Docs + cross-language e2e

- docs/webhooks-and-plugins.md per FR6 (incl. signature verification recipe in TS+Go, retry table, redelivery, remote-hook wire protocol spec with examples, fail-mode guidance, SSRF flags, plugin-host quickstart + slug-guard walkthrough).
- Update: docs/extending.md ("run 4" markers -> shipped, link out), docs/api/management.md (webhooks/remote-hooks/deliveries routes), docs/configuration.md (new env flags), docs/index.md pillar table.
- Cross-language e2e (internal/integration/pluginhost_test.go, gated on node + built dist presence): start examples/slug-guard via exec.Command(node), register as remote hook (story.update fail closed) + webhook (story.published) in a space; update story with TODO title -> 422 veto from the Node plugin; publish clean story -> plugin receives signed event (assert via plugin stdout or a callback file? simplest: plugin writes received event types to a temp file passed via env; test polls the file).
- Commit: task 07: webhooks/plugins docs + cross-language e2e.
## Security constraints (from security-review.md)
- Docs: at-least-once + no timestamp binding -> receivers de-dupe on event/delivery id, may reject stale occurred_at. [W10]
- Docs: failure_mode closed mandatory for security/compliance vetoes; compile-time hooks run before remote hooks (mutations re-checked only by domain validation). [W20, W21]
- Docs: SSRF flags + plaintext-over-http consequence; plugin host posture (localhost bind / TLS in front, never bare internet). [W14, W23]
- Docs: delivery payload/dead-letter retention unbounded in v1 + manual cleanup pointer. [W18]
- Docs: space.manage now includes data-stream exfiltration + command-mutating hook installation (U15 redux, loud). 
