# Task 06 - Studio: visual editor route + bridge hook

- lib/editor-bridge.ts: useEditorBridge({iframeRef, frameOrigin, onSelect, onHover?}): {status: "connecting"|"connected", pushStory(story, language), highlight(uid|null), ping()} — wires createEditorCore: window message listener (source===iframe.contentWindow && origin check by core), ping on iframe load event + retry every 1s until ready (max ~10), story push function used by the page (page debounces 150ms).
- visual/page.tsx: loads story/type/space (run-6 queries); resolvePreviewUrl -> no target => hint screen with link to settings; split layout: left = StoryForm (reused, with asset picker), right = iframe (sandbox="allow-scripts allow-same-origin allow-forms", src=resolved url); toolbar: back to form view, name, draft/published badge (published_at), language tabs (push re-resolves), viewport presets (sm/md/full width classes), open-in-tab, save/publish/unpublish (run-6 mutations); push on every content/name/language change (debounced 150ms, delivery-shaped + resolveLanguage).
- select handler: findUidPath(content, uid) -> array of (field, index) steps; expand those BlokCards + scroll into view + flash ring. Implementation: selection state {uid, ts} passed down through StoryForm -> BlokListEditor -> BlokCard (new optional props selectedUid/onHoverBlok; default-undefined so the plain form view is untouched).
- BlokCard hover (header) -> onHoverBlok(uid) -> highlight(uid); mouseleave -> highlight(null).

Commit: task 06: visual editor route.

## Security constraints
- sandbox exactly 'allow-scripts allow-same-origin allow-forms' + rationale comment [V4]; frameOrigin = resolved URL origin; event.source===iframe.contentWindow AND origin check [V7]; no '*'; lock emails/URLs as text/attributes only [V15].
