# Task 02 - Go: edit locks

- app/editlock: Service with port Store {Acquire(space,story,holder,ttl,force) (Lock,bool), Get, Release(space,story,holderID)}; Lock{HolderID,HolderEmail,ExpiresAt}. Acquire semantics: free or expired or same holder -> renew; held by other && !force -> conflict; force -> steal.
- adapters/editlock: in-memory store (mutex map, lazy expiry). Single-binary v1 note.
- httpapi: PUT /mgmt/v1/spaces/{id}/stories/{storyId}/lock (body {force?}) -> 200 {locked_by:{id,email},expires_at,mine} | 409 same shape; GET -> 200 state | 204 free; DELETE -> 204 (releases only own). Guard: g.space(rbac.ContentWrite, ...) for PUT/DELETE, ContentRead for GET; user principals only (root allowed for PUT? root = ops override: allow); machine tokens -> 403. Story existence checked (404 unknown story).
- Wire in server.go + main.go + integration harness.
- Integration test: acquire -> mine; second user 409 + locked_by email; renew extends; force steals; release frees; expiry frees (short TTL via test override or store interface); token 403.

Commit: task 02: story edit locks.

## Security constraints
- PUT/DELETE ContentWrite, GET ContentRead; tokens 403; user(+root) principals only [V9]. In-memory single-binary noted in code; no audit (commented) [V8,V10]. 409 carries locked_by email (by design).
