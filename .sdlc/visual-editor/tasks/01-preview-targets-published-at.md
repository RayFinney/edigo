# Task 01 - Go: preview targets + published_at

- Migration 0012: ALTER TABLE spaces ADD COLUMN preview_targets jsonb NOT NULL DEFAULT '[]' (+down).
- domain/space: PreviewTarget{Name,Prefix,Template}; Space.PreviewTargets []PreviewTarget; Validate(): name nonempty, prefix matches ^[a-z0-9-/]*$ (no leading slash), template parses as http(s) URL and contains {slug}; max 20 targets.
- postgres SpaceRepo: scan/write the column (json marshal); app/space Update cmd + httpapi PUT body/DTO gain preview_targets.
- httpapi stories: include published_at in storyDTO (list+get) — fold publishedStoryDTO into storyDTO if cleanest, keep response keys stable otherwise.
- Integration test: PUT preview_targets roundtrip, validation 422 (bad template/prefix), published_at null then set after publish in list+get.

Commit: task 01: preview targets + published_at.

## Security constraints
- Template: http(s) only, contains {slug}, <=500 chars; prefix ^[a-z0-9-/]*$ <=100; <=20 targets [V1]. Defensive JSONB unmarshal in repo [V13]. Integration test: javascript: template -> 422.
