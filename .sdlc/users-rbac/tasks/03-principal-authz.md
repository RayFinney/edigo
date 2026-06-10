# Task 03 — Principal, authz, auth middleware extension

- `app/authz`: `Principal{Kind, ID, IsAdmin, Grade, PublishedOnly, Role *rbac.Role, HasMembership bool}`; `WithPrincipal/PrincipalFrom`; `Actor()`; decision helpers: `CanManageSpace(p) bool` etc. and `CheckContent(ctx, action, fullSlug, ctSlug) error` (root/admin/mgmt-token → allow; user → membership role Allows; no principal → ErrForbidden).
- Extend `app/auth.Service.Authenticate` family: new `AuthenticateSession(ctx, rawCookie)` using session service. The httpapi middleware becomes: Authorization header present → bearer path (unchanged semantics); else `edigo_session` cookie → session validate → Principal{Kind: user}. 401 otherwise (mgmt) — keep the public asset route untouched.
- CSRF middleware (mgmt mux only): mutating methods (POST/PUT/PATCH/DELETE) with cookie-authenticated principal require `X-CSRF-Token` equal (constant-time) to the session's csrf token → else 403 `{"error":"csrf"}`. Bearer principals exempt. Login/logout: login exempt (no session yet), logout requires it.
- Space guard rework: `requireSpaceAccess(action rbac.Action)` replaces `requireSpaceManage` on space-scoped routes: root/admin/mgmt-token-of-space → allow; user → resolve membership role (one query), check space-level `role.AllowsAction(action)` (any rule lists it), stash role on principal for downstream fine checks; delivery tokens stay rejected on mgmt. Old `requireSpaceManage` semantics map to `space.manage`.
- Backward compat: all existing integration tests must still pass with root/management tokens.
- Unit tests: middleware matrix (bearer vs cookie vs none), CSRF accept/reject, guard allow/deny per principal kind.
- Verify + commit: `task 03: principal, authz, session auth middleware + csrf`.

## Security constraints (from security-review.md)
- Fail closed everywhere: zero-value Principal denies all helpers; CheckContent with Kind==user and Role==nil/!HasMembership returns ErrForbidden (never panic/allow); absent principal denies. [U14]
- CSRF exemption keyed on HOW the principal authenticated (cookie vs bearer); a present-but-invalid Authorization header 401s without cookie fallback; constant-time CSRF compare. [U11]
- Cookie-fallback auth wired into the mgmt wrapper ONLY; /cdn/v1/ stays bearer-only (test: session cookie alone on delivery -> 401). [U13]
- Startup WARN when EDIGO_INSECURE_COOKIES=true; EDIGO_SESSION_TTL_HOURS validated positive; Cookie/Set-Cookie never logged. [U8, U9]
- Per-request session->user join (is_admin/disabled changes instant). [U17]
