# Task 07 - Studio: autosave + locking UI

- lib/use-edit-lock.ts: useEditLock(spaceId, storyId): {state: "acquiring"|"mine"|"locked"|"error", lockedBy, takeover()} — PUT on mount, heartbeat 10s while mine, poll GET 5s while locked, DELETE on unmount + pagehide (fetch keepalive), takeover -> PUT {force:true}.
- visual/page.tsx integration: locked -> read-only banner ("<email> is editing — Take over") + StoryForm fieldset disabled (wrap in <fieldset disabled> or pass through; simplest: overlay pointer-events-none + banner) + no autosave/push? Still push current server state for viewing; no edits.
- autosave: debounce 1500ms after content/name change while state==="mine"; reuses save mutation; status chip (Saved / Saving... / Save failed - retry button); flush on publish (save then publish if dirty).
- beforeunload warning removed in editor when autosaved (keep if save in flight).

Commit: task 07: autosave + edit locking.

## Security constraints
- Autosave only while mine, 1500ms debounce, skip when unchanged [V11]; release on unmount/pagehide keepalive; read-only blocks edits AND autosave.
