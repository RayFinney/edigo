# Security review — editor-polish

Threat series **P1-P6**. Tiny additive surface; all B/S/V constraints carry. No blockers.

| ID | STRIDE | Threat | Severity | Mitigation |
|----|--------|--------|----------|------------|
| P1 | T | `field` value from the semi-trusted frame reaches studio DOM queries (selector injection) | Medium | `FIELD_RE ^[a-z][a-z0-9_]{0,63}$` gated on BOTH sides before any DOM/selector use; validated value only ever used inside a template-literal attribute selector — the regex is the whitelist, CSS.escape unnecessary. |
| P2 | I | Wire-compat break for v1 peers | Low | Confirmed: payload validators check declared keys only — v1 receivers tolerate the extra key; absence falls back to blok-level select. Additive v1.1 changelog. |
| P3 | D | Focus-stealing via select spam from a hostile frame | Low | select only fires on real user clicks in legit frames; a hostile preview target is AR2 territory (self-configured). Focus jumps only on select messages (never hover). Accepted. |
| P4 | T | Hover stylesheet interpolation (CSS injection) | Low | `.edigo-hover` is static text in the existing static stylesheet; no uid/field interpolation anywhere. |
| P5 | T | loadedAt bookkeeping suppresses FOREIGN changes (takeover edits, restores) | High | loadedAt is set only from the OWN save response's updated_at; any other updated_at still differs → reload. Covered by reasoning + e2e takeover test staying green. |
| P6 | T | uid-keying breaks S14 immutability discipline | Low | Keys affect React/dnd reconciliation only; state updates stay shallow-immutable keyed by schema names. |

Additive constraints (beyond what the task files carry): invalid `field` (wrong type/charset) **rejects the whole message** (strict, drop-don't-throw); studio focuses only on click-driven `select`, never on hover.

Accepted risks: P3 (UX-level, AR2-adjacent). Blockers: **none**.
