# Task 05 - Content tree browser

- `/spaces/[id]/content`: tree view — roots from `GET /stories?folder=root`, folders expand lazily (`?folder=<id>`, cached per folder key); rows: icon (folder/story), name, slug, type badge, publish-state dot (published/draft/unpublished-changes if detectable from DTO), actions menu.
- Create dialog (story or folder): parent = clicked folder or root; name auto-slugs (editable slug field, `[a-z0-9-]+`); story needs content-type select (root types only); creates then navigates to the form (stories) or expands (folders).
- Move dialog: destination folder tree picker + position; calls `PUT …/move`; invalidates source+target folder queries.
- Rename: PUT story `{name, content}` keeps content as-is (folders: name only). Slug is immutable in v1 UI (server materializes full_slug; renaming slugs is backlog).
- Delete with confirm; folder-with-children 409 surfaced.
- Pagination: "load more" per folder when `total > page*per_page`.

Commit: `task 05: content tree browser`.

## Security constraints
- Lazy paginated expansion only (tree and move-dialog picker); no whole-tree prefetch [S25].
