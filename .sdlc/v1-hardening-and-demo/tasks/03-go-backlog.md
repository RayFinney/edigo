# Task 03 - Go backlog fixes

- Versions liveness: GetVersion/ListVersions 404 when the story is soft-deleted (locate the gap; align with Get's scope check) + regression test.
- Publish deep-clone: ensure published snapshot content is deep-copied from draft (inspect publish path; json round-trip or recursive copy) + regression test (mutate draft map after publish via Update; published stays).
- Noop scaffolding: find remaining run-1 noop placeholder code (grep noop/TODO scaffolding) and remove if truly dead; example-hook emptiness check (hooks/examples RequireFieldOnPublish — verify it guards empty field config; fix if not).
Commit: task 03: versions liveness + publish snapshot + scaffolding sweep.
