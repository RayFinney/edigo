package story

import (
	"slices"
	"strings"
)

// i18nSeparator is the storage convention for field-level translations:
// "<field>__i18n__<lang>". This file is the only place that grammar lives.
// Language codes are validated to never contain underscores (space rules),
// and schema field names may never contain the separator, so the split is
// unambiguous.
const i18nSeparator = "__i18n__"

// I18nKey builds the storage key for a translated field value.
func I18nKey(base, lang string) string { return base + i18nSeparator + lang }

// SplitI18nKey decomposes a storage key. ok is false for keys that do not
// follow the convention.
func SplitI18nKey(key string) (base, lang string, ok bool) {
	base, lang, found := strings.Cut(key, i18nSeparator)
	if !found || base == "" || lang == "" || strings.Contains(lang, i18nSeparator) {
		return "", "", false
	}
	return base, lang, true
}

// IsI18nKey reports whether key follows the translation convention.
func IsI18nKey(key string) bool {
	_, _, ok := SplitI18nKey(key)
	return ok
}

// ContentLanguages collects the translation languages present anywhere in a
// content tree (event payload context; the default language is implied).
func ContentLanguages(content map[string]any) []string {
	seen := map[string]bool{}
	collectLanguages(content, seen, 0)
	out := make([]string, 0, len(seen))
	for lang := range seen {
		out = append(out, lang)
	}
	slices.Sort(out)
	return out
}

func collectLanguages(node any, seen map[string]bool, depth int) {
	if depth > MaxContentDepth {
		return
	}
	switch t := node.(type) {
	case map[string]any:
		for key, val := range t {
			if _, lang, ok := SplitI18nKey(key); ok {
				seen[lang] = true
			}
			collectLanguages(val, seen, depth+1)
		}
	case []any:
		for _, el := range t {
			collectLanguages(el, seen, depth+1)
		}
	}
}
