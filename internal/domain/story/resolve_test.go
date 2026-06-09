package story

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestResolveLanguage(t *testing.T) {
	content := map[string]any{
		"title":           "Hello",
		"title__i18n__de": "Hallo",
		"empty__i18n__de": "",
		"empty":           "fallback",
		"plain":           "untranslated",
		"plain__i18n__fr": "traduit",
		"count":           float64(3),
		"body": []any{
			map[string]any{
				"component": "hero", "_uid": "u1",
				"headline": "Big", "headline__i18n__de": "Groß",
				"children": []any{
					map[string]any{"component": "hero", "_uid": "u2", "headline": "Deep", "headline__i18n__de": "Tief"},
				},
			},
		},
	}

	t.Run("requested language wins, fallback for missing/empty, nested bloks resolved", func(t *testing.T) {
		got := ResolveLanguage(content, "de", "en")
		if got["title"] != "Hallo" {
			t.Fatalf("title = %v", got["title"])
		}
		if got["empty"] != "fallback" {
			t.Fatalf("empty translation must fall back, got %v", got["empty"])
		}
		if got["plain"] != "untranslated" {
			t.Fatalf("untranslated field must keep base, got %v", got["plain"])
		}
		outer := got["body"].([]any)[0].(map[string]any)
		if outer["headline"] != "Groß" {
			t.Fatalf("nested headline = %v", outer["headline"])
		}
		inner := outer["children"].([]any)[0].(map[string]any)
		if inner["headline"] != "Tief" {
			t.Fatalf("deep nested headline = %v", inner["headline"])
		}
	})

	t.Run("default language is strip-only", func(t *testing.T) {
		got := ResolveLanguage(content, "en", "en")
		if got["title"] != "Hello" || got["plain"] != "untranslated" {
			t.Fatalf("default language must keep base values: %v", got)
		}
	})

	t.Run("declared but untranslated language falls back wholesale", func(t *testing.T) {
		got := ResolveLanguage(content, "fr", "en")
		if got["title"] != "Hello" {
			t.Fatalf("fr title must fall back, got %v", got["title"])
		}
		if got["plain"] != "traduit" {
			t.Fatalf("fr plain = %v", got["plain"])
		}
	})

	t.Run("no __i18n__ key survives in any output", func(t *testing.T) {
		for _, lang := range []string{"de", "en", "fr", "xx"} {
			raw, err := json.Marshal(ResolveLanguage(content, lang, "en"))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), "__i18n__") {
				t.Fatalf("lang %s: i18n key leaked: %s", lang, raw)
			}
		}
	})

	t.Run("input is not mutated", func(t *testing.T) {
		before, _ := json.Marshal(content)
		_ = ResolveLanguage(content, "de", "en")
		after, _ := json.Marshal(content)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("ResolveLanguage must not mutate its input")
		}
	})
}
