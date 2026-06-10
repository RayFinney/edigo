# Task 06 - @edigo/plugin-host package + example plugin

packages/plugin-host/: package.json (name @edigo/plugin-host, type module, zero deps, scripts: build=tsc, test=node --test after build), tsconfig (ES2022, NodeNext, strict, declaration), src/index.ts:
- createPluginHost({secret}): verifySignature (node:crypto timingSafeEqual over hmac), request router: if X-Edigo-Event header -> event path: parse envelope, dispatch onEvent handlers (await all; handler errors -> 500 so edigo retries); else -> remote-hook path: parse {hook_point, space_id, cmd}, run onBefore handler chain for the point (each gets (cmd, ctx{hookPoint, spaceId}) and returns cmd or void=unchanged); Veto error class -> respond {action:"veto", message}; success -> {action:"continue", cmd}.
- exports: createPluginHost, Veto, types (Envelope, HookContext).
- tests (node --test, src/*.test.ts compiled): signature accept/reject, event dispatch, before mutate, veto, unknown point continue, bad json 400.
- examples/slug-guard/: plugin.mjs using the built package (relative import): vetoes story.publish when cmd/story title contains "TODO" (note: publish cmd carries SpaceID+ID only -> the example instead hooks story.update and vetoes when content.title contains "TODO"; documents WHY); logs story.published events. README with run instructions.
- npm install (none needed beyond typescript devDep) + npm run build + npm test must pass; .gitignore: node_modules, dist? COMMIT dist? No - gitignore dist + node_modules; CI builds (run 5). package-lock committed.
- Commit: task 06: @edigo/plugin-host + slug-guard example.
## Security constraints (from security-review.md)
- Verify: HMAC over raw body bytes; hex-decode presented value; length mismatch rejected BEFORE timingSafeEqual; digests compared, never strings. [W22]
- createPluginHost throws on missing/empty secret. [W22]
- Body cap 1 MiB -> 413; non-POST -> 405. [W23]
- Event dispatch keys on the VERIFIED body's envelope.type; header selects code path only. [W11]
- Handlers receive envelope id + delivery header; README: duplicates are normal, de-dupe on ids. [W10]
