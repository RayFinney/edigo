# Security Review — bridge-and-sdk

Reviewer: security agent (read-only), 2026-06-10. Threats B1-B22 (continues T/A/U/W). First browser-side trust surface. Constraints appended to task files; the protocol spec carries the normative rules.

## Threat Model (condensed)
| # | Threat | Sev | Mitigation (task) |
|---|---|---|---|
| B1 | Pre-handshake ready sent with targetOrigin "*" leaks frame URL | Med | Per-allowlist-entry pinned sends; "*" forbidden always (01,03) |
| B2 | First-writer-wins origin capture; non-parent windows on allowed origins | Med | event.source===window.parent + sticky binding (01,03) |
| B3 | Allowlist entry hygiene ("*", "null", paths) | Med | Validate entries at init; exact origin equality (01,03) |
| B4 | Malformed payloads reach DOM/React | Med | Per-type payload schemas; drop-don't-throw (01,03) |
| B5 | Prototype pollution via story merge; component:"constructor" dispatch | **High** | Replace-not-merge; Object.hasOwn dispatch; tests (04) |
| B6 | CSS injection via uid into injected styles | Med | Static stylesheet only; charset regex + CSS.escape (03) |
| B7 | web/docs slug → path traversal over ../../docs | **High** | Allowlist-by-enumeration; input never joined to paths (06) |
| B8 | Preview route fail-open on unset secret; non-constant compare | **High** | <16-char/unset secret → 404 pre-compare; timingSafeEqual over digests (05) |
| B9 | Open redirect via ?slug=; secret propagated | Med | Same-origin path normalization; strip secret (05) |
| B10 | Secret in URL query (logs/history) | Low-Med | ACCEPTED (Next pattern); compensations (05,07) |
| B11 | Tokens reaching client bundle (NEXT_PUBLIC slip / client-component props) | **High** | Server-only fetches; ClientBridge props {story,allowedOrigins} only; bundle grep (04,05,07) |
| B12 | Seed prints secrets, wields root token | Low | ACCEPTED dev tooling; localhost guard + warning (05) |
| B13 | Seed races/token sprawl | Low | 409-as-success; token reuse (05) |
| B14 | rehype-raw/raw HTML in docs app | Med | Defaults kept; no rehype-raw/dangerouslySetInnerHTML (06) |
| B15 | unified-ecosystem supply chain; CI drift | Med | frozen-lockfile CI; pinned versions; contents:read (02,06) |
| B16 | Clickjacking of frameable preview | Low-Med | CSP frame-ancestors from origins env; customer guidance (05,07) |
| B17 | XSS via story content / placeholder markup | Med | No dangerouslySetInnerHTML anywhere; text-child placeholder; boundary docs (04,05,07) |
| B18 | Compromised editor origin drives preview page | Low | ACCEPTED (model-inherent); draft-only mount; separate-origin advice (07) |
| B19 | exit-preview CSRF | Low | ACCEPTED (annoyance) |
| B21 | Version/type probing throws | Low | Ignore unknown, reject newer, never throw (01,03) |
| B22 | destroy() leaks listener/styles | Low | Full teardown; double-destroy no-op (03,04) |

## Accepted Risks
B10 secret-in-query; B12 seed tooling; B18 editor-origin trust; Next-managed draft cookie; B19; per-request docs FS reads. Prior risks carry over.

## Blockers
None — B5/B7/B8/B11 gated by task constraints.

## What the Plan Already Gets Right
Explicit allowlist activation; both directions pinned; token-free bridge with server-side draft flow; constant-time compare named up front; correct env split; zero-dep public packages; pure testable protocol module; versioned envelope with ignore/reject rules; static highlight class; draft-only mounting; force-dynamic builds; spec-as-contract.