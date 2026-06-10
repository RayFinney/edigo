# Requirements — editor-polish

User-tested feedback on the run-7 visual editor. Four items, one is a bug.

## Root-cause analysis (the focus bug)

Two compounding causes, both in the studio:

1. **Unstable React keys**: `BlokCard` keys come from a module WeakMap keyed by *object identity* (`keyOf(blok)`). Every keystroke produces new blok objects (shallow immutable updates), so the key changes → React unmounts/remounts the card subtree → the focused input disappears.
2. **Own-save state reset**: 1.5 s after typing stops, autosave PUTs and invalidates the story query; the refetch bumps `updated_at`, and the page's load-effect (`updated_at !== loadedAt`) **replaces the whole local content state with the server copy** → full subtree remount → focus lost even mid-word on the next autosave cycle.

## PO decisions

| Decision | Choice | Rationale |
|---|---|---|
| Focus fix — keys | Key bloks by `_uid` when present; only uid-less (new, unsaved) bloks fall back to the WeakMap identity key | Server-stable identity beats object identity; new bloks gain a `_uid` on the next save |
| Focus fix — own saves | The save mutation records the response's `updated_at` as the new `loadedAt` (state already matches what was saved); the load-effect then only replaces local state on FOREIGN changes (restore, another editor's takeover edit) | Stops the autosave→refetch→reset cycle without giving up external-change pickup |
| Field-level select | **Additive protocol v1.1**: `select` payload gains OPTIONAL `field` (schema-grammar name). v1 receivers are wire-compatible (payload validators check known keys only; unknown keys pass). Frame click resolution: nearest `[data-edigo-field]` for the field name, then nearest `[data-edigo-uid]` ancestor for the blok | Field targeting without breaking the frozen v1 envelope/rules; documented as 1.1 in the protocol changelog |
| Field annotation API | `editableField(name)` helper in @edigo/bridge (re-exported by sdk-react): `{"data-edigo-field": name}` spread on the element rendering one field's value; demo components annotate their text fields | Mirrors `editable()`; consumers opt in per field |
| Studio focus jump | `select {uid, field?}` → existing card expansion + scroll, THEN focus the input inside the field wrapper (`[data-testid="field-<name>"]` → first input/textarea/select/button) after expansion paints | Reuses the run-7 selection plumbing; field name validated before any DOM query |
| In-iframe hover affordance | The frame-side bridge applies a local `edigo-hover` class (static stylesheet, dashed outline) to the closest `[data-edigo-uid]` element on mouseover, removed on leave — **components only; `data-edigo-field` elements never get the outline** (fields are inline content; the outline communicates "editable component") | What the user asked for verbatim; pure frame-local UI, no protocol traffic |
| Visual editor by default | Story navigation targets `/visual` everywhere (tree row click + row action, form page swaps its button to be the secondary view); `/visual` with no preview target **auto-renders the form view content** instead of the hint screen (hint becomes a banner with a settings link) | "Open by default, disabled as option" — and spaces without preview targets degrade seamlessly |
| Out of scope | Multi-select, field-level highlight editor→frame, hover tooltips, protocol v2 | Keep the patch tight |

## Functional requirements

**FR1 (bug)** Typing in any visual-editor field never loses focus: across keystrokes, across autosave cycles. Same for the plain form view.

**FR2** Clicking an annotated field inside the iframe expands/scrolls to the owning blok AND focuses that field's input. Clicking a component (not a field) behaves as today. Field names validated (`^[a-z][a-z0-9_]*$`) on both sides; unknown/missing field falls back to blok-level select.

**FR3** Tree click + actions open `/visual`; form view reachable from the editor (existing link) and from a tree action; `/visual` without a preview target renders the form content with a "no preview target" banner.

**FR4** Hovering a component inside the iframe shows a dashed outline on that component's root only (never on field elements, never on plain content); outline clears on mouseout/leave; editor-driven `highlight` (form-card hover) keeps its existing distinct style.

**FR5** Protocol doc updated (v1.1 additive changelog entry: optional `select.field`); bridge tests cover the new payload validation + direction rules; e2e extended: focus retention while typing through an autosave cycle + field-click focus jump.

## Non-functional
- No breaking protocol/API changes (v1 frames keep working against the v1.1 editor and vice versa).
- All B/S/V constraints carry (origin pinning, uid/field charset gates, static stylesheets, no `*`).
- Suites green; per-task commits; e2e green against the local stack.
