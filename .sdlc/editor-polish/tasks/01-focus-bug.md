# Task 01 - Focus-loss bug (studio)

- blok-list.tsx keyOf: prefer blok._uid (string) as the sortable/React key; WeakMap identity fallback ONLY for uid-less bloks. containsUid/dnd ids unchanged otherwise.
- visual/page.tsx + form page: save mutation onSuccess records response.updated_at into loadedAt BEFORE invalidation so the load-effect skips own-save refetches; foreign updated_at values (restore, takeover) still reload. Keep dirty calc correct afterwards (story.data refetch will equal local state).
- Manual check: typing through an autosave cycle keeps caret (verified properly in 05 e2e).
Commit: task 01: keep input focus across edits and autosaves.

## Security constraints
- None new; behavior-only refactor (S14 immutability preserved — keys change, updates dont).
