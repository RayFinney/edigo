# Task 04 - Studio: preview settings + URL resolver

- lib/types.ts: Space.preview_targets; lib/preview.ts: resolvePreviewUrl(targets, fullSlug) -> {url, origin} | null — longest matching prefix ("" matches all; segment-boundary match like RBAC), template {slug} replaced with encoded full_slug ("home" -> "" so the demo root works: replace {slug} after a literal "/" collapses // -> /; keep simple: slug path = full_slug === "home" ? "" : full_slug).
- components/settings/preview-tab.tsx: rows (name, prefix, template) add/remove, client-side validation hints ({slug} required, http(s) only), resolved example per row, save via PUT /spaces (existing space payload + preview_targets; needs name/default_language/languages from current space). Wire as first tab in settings page when present.
- queries: invalidate ["space", id] after save.

Commit: task 04: preview targets settings.

## Security constraints
- Client template validation mirrors server (http(s) + {slug}); resolved URLs only as attribute values [V1,V2].
