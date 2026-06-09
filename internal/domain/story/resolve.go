package story

// ResolveLanguage returns a copy of a content tree with translatable values
// resolved for the requested language: where a non-empty
// "<field>__i18n__<lang>" sibling exists, it replaces the base value; the
// base value is the fallback otherwise. ALL "__i18n__" keys are stripped
// from the output — none may ever reach an API response.
//
// Resolution is deliberately schema-independent (it operates on the key
// convention, walking nested maps and arrays uniformly): deleting or
// changing a content type must never break delivery of stored content.
// Requesting the default language degenerates to strip-only, because
// validation forbids storing default-language values under i18n keys.
func ResolveLanguage(content map[string]any, lang, defaultLang string) map[string]any {
	if lang == defaultLang {
		lang = "" // no override lookup, strip-only
	}
	return resolveMap(content, lang, 0)
}

func resolveMap(m map[string]any, lang string, depth int) map[string]any {
	out := make(map[string]any, len(m))
	if depth > MaxContentDepth {
		// stored content is depth-bounded by validation; beyond the cap we
		// return nothing rather than risk leaking unresolved keys
		return out
	}
	for key, val := range m {
		if IsI18nKey(key) {
			continue
		}
		if lang != "" {
			if trans, ok := m[I18nKey(key, lang)]; ok && !isEmptyValue(trans) {
				val = trans
			}
		}
		out[key] = resolveValue(val, lang, depth+1)
	}
	return out
}

func resolveValue(val any, lang string, depth int) any {
	switch t := val.(type) {
	case map[string]any:
		return resolveMap(t, lang, depth)
	case []any:
		out := make([]any, len(t))
		for i, el := range t {
			out[i] = resolveValue(el, lang, depth)
		}
		return out
	default:
		return val
	}
}
