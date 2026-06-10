# Task 02 - Bridge: field-level select + local hover outline

- protocol.ts: FIELD_RE = ^[a-z][a-z0-9_]{0,63}$; select validator accepts OPTIONAL field matching FIELD_RE (absent = blok-level; invalid type/format -> payload reject? NO: invalid field value rejects the message (strict), absence is fine); editor core unchanged otherwise (it already passes through payload). editableField(name) helper (returns {} unless FIELD_RE).
- index.ts (frame): click handler resolves fieldName = closest('[data-edigo-field]') getAttribute (validated FIELD_RE) and uid = closest('[data-edigo-uid]') from the FIELD element if found else event.target; sends select {uid, field?}. Local hover affordance: static stylesheet gains .edigo-hover { outline: 1.5px dashed ... ; outline-offset: 2px; } (distinct color from .edigo-highlight); on mouseover apply to closest('[data-edigo-uid]') component root ONLY (never [data-edigo-field] elements), remove from previous; clear on document mouseleave + destroy.
- docs/bridge-protocol.md: select payload gains optional field (v1.1 changelog entry, additive; v1 receivers unaffected per unknown-key tolerance).
- protocol.test.ts: select with valid field passes + payload preserved; field with bad charset/type rejected; absent field fine; editableField helper cases; editor core handleInbound passes field through.
- sdk-react: re-export editableField.
Commit: task 02: field-level select + hover outline (protocol v1.1).

## Security constraints
- FIELD_RE gate on BOTH sides before any DOM/selector use [B6-analog]; hover class from the static stylesheet only; no new postMessage surface beyond the optional validated key [V16/V17 hold].
