# Task 06 - web/docs

Next.js app: lib/docs.ts (enumerate ../../docs/**/*.md at request time), app/[[...slug]]/page.tsx renders react-markdown + remark-gfm + rehype-highlight, layout with sidebar nav (sections: root pages, api/), minimal clean CSS (dark-friendly), force-dynamic. next build green. Commit: task 06: web/docs app.

## Security constraints
- Slug resolution = allowlist-by-enumeration over docs/**/*.md (input never joined into paths; resolved path startsWith docsRoot); traversal slugs 404 (tested) [B7]; react-markdown defaults (no rehype-raw / raw HTML / dangerouslySetInnerHTML) [B14]; pinned dep versions in root lockfile [B15].
