# Task 08 - Settings screens

`/spaces/[id]/settings` with tabs:

- **Tokens**: table (name, grade, published_only, created); create dialog (name, grade delivery|management, published_only checkbox) → show-once dialog with copy button (value never refetchable, said in UI); revoke with confirm.
- **Webhooks**: table (name, url, event_types, status); create/edit dialog (name, https url, event-type multi-select from the documented catalog); secret shown once on create + on `rotate_secret`; deliveries sub-view per webhook (status, attempts, last error, next retry) with redeliver button.
- **Remote hooks**: table (hook_point, url, failure_mode, timeout, position, enabled); create/edit dialog; secret-once dialog.
- **Roles**: table (name, rules summary); editor dialog — rules list: actions multi-select (content.read/write/publish, assets.read/write, types.manage, space.manage — mirror rbac actions), optional path_prefix, optional content_types (slug multi-select); delete (409 while memberships use it surfaced).
- **Members**: table (user email/name if resolvable, role name); add dialog — role select + user identification: if current user is instance admin, searchable user list via `GET /users`; otherwise plain user-UUID input with help text; remove with confirm.

All secret displays: one-time dialog, copy-to-clipboard, never stored. Event-type list + hook points: hardcode from docs/webhooks-and-plugins.md into `lib/catalog.ts`.

Commit: `task 08: settings screens`.

## Security constraints
- Show-once secrets: imperative mutation handling (NOT cached in Query cache), cleared from state on dialog close [S11].
- Webhook URL client check http(s)-only via URL parse; server authoritative [S16].
- GET /users only when is_admin; 403 fallback = UUID input [S22]. All tabs degrade on 403 [S27].
