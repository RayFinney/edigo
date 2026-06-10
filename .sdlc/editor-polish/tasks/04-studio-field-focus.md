# Task 04 - Studio: field focus jump + visual-by-default

- editor-bridge/select handler: pass payload.field (string, validate FIELD_RE client-side too) into selection {uid, field?, nonce}.
- BlokCard selection effect: after expand + scroll, when selection.field set and this card IS the uid: requestAnimationFrame -> cardRef.querySelector('[data-testid="field-${field}"] input, [data-testid=...] textarea, ...') -> .focus({preventScroll:true}) (CSS.escape not needed after FIELD_RE but use template only with validated name).
- Default-to-visual: content tree story link -> /visual; row menu gains "Form view" entry (visual already in menu -> swap labels); form page button stays ("Visual editor"); /visual with no preview target: render the form layout (reuse the form sections inline or simplest: keep split-page but iframe pane replaced by a centered notice card with settings link; form side fully functional) — pick the simplest that satisfies "editing works without a target".
Commit: task 04: field focus + visual editor by default.

## Security constraints
- FIELD_RE validation before querySelector composition [S14-analog]; lock/read-only semantics unchanged.
