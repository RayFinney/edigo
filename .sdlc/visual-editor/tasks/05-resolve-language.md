# Task 05 - Studio: client-side language resolver

- lib/resolve-language.ts: resolveLanguage(content, schemaOf: (componentSlug)=>Field[]|undefined, rootSchema, lang, defaultLang) -> new content object: translatable fields overlaid (f__i18n__lang ?? f), ALL __i18n__ keys stripped (even untranslatable/unknown — strip-all guarantee like the server), bloks arrays recursed via component schema lookup, unknown components: strip __i18n__ keys only, depth-bounded (32). Pure module, no React.
- Used by task 06 for the story push. Keep deterministic + side-effect free (structural sharing not required).

Commit: task 05: client language resolver.

## Security constraints
- Object.hasOwn reads, depth cap 32, strip-all __i18n__ guarantee incl. unknown components, input never mutated [V12]. Tests: nesting, depth overflow, unknown components, own-__proto__ keys.
