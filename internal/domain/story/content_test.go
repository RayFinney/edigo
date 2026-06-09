package story

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/contenttype"
)

var pageSchema = contenttype.Schema{
	{Name: "title", Type: contenttype.FieldText, Required: true, Translatable: true},
	{Name: "count", Type: contenttype.FieldNumber},
	{Name: "live", Type: contenttype.FieldBoolean},
	{Name: "when", Type: contenttype.FieldDatetime},
	{Name: "tone", Type: contenttype.FieldOption, Options: []string{"light", "dark"}},
	{Name: "body", Type: contenttype.FieldBloks, BlokWhitelist: []string{"hero"}},
	{Name: "anyblok", Type: contenttype.FieldBloks},
	{Name: "rel", Type: contenttype.FieldReference},
	{Name: "rich", Type: contenttype.FieldRichtext},
}

var heroSchema = contenttype.Schema{
	{Name: "headline", Type: contenttype.FieldText, Required: true, Translatable: true},
	{Name: "children", Type: contenttype.FieldBloks},
}

func testResolve(slug string) (contenttype.Schema, bool, error) {
	if slug == "hero" {
		return heroSchema, true, nil
	}
	return nil, false, nil
}

var langs = []string{"en", "de"}

func validate(content map[string]any, mode Mode) error {
	return ValidateContent(pageSchema, testResolve, langs, "en", content, mode)
}

func TestValidateContent(t *testing.T) {
	cases := []struct {
		name    string
		content map[string]any
		mode    Mode
		wantKey string // "" = valid
	}{
		{"valid full tree", map[string]any{
			"title": "Hello", "count": float64(2), "live": true,
			"when": "2026-06-09T12:00:00Z", "tone": "dark",
			"body": []any{map[string]any{"component": "hero", "_uid": "u1", "headline": "Hi", "headline__i18n__de": "Hallo"}},
			"rel":  []any{"0197a3a3-1111-7111-8111-111111111111"},
			"rich": map[string]any{"type": "doc"},
		}, ModePublish, ""},
		{"empty draft ok", map[string]any{}, ModeDraft, ""},
		{"unknown field", map[string]any{"nope": "x"}, ModeDraft, "nope"},
		{"component at top level", map[string]any{"component": "page"}, ModeDraft, "component"},
		{"wrong type text", map[string]any{"title": 7}, ModeDraft, "title"},
		{"wrong type number", map[string]any{"count": "7"}, ModeDraft, "count"},
		{"wrong type bool", map[string]any{"live": "yes"}, ModeDraft, "live"},
		{"bad datetime", map[string]any{"when": "tomorrow"}, ModeDraft, "when"},
		{"option not declared", map[string]any{"tone": "neon"}, ModeDraft, "tone"},
		{"richtext not object", map[string]any{"rich": "text"}, ModeDraft, "rich"},
		{"reference not uuid", map[string]any{"rel": []any{"not-a-uuid"}}, ModeDraft, "rel.0"},
		{"required missing on publish", map[string]any{"count": float64(1)}, ModePublish, "title"},
		{"required empty string on publish", map[string]any{"title": ""}, ModePublish, "title"},
		{"required ok on draft", map[string]any{"count": float64(1)}, ModeDraft, ""},

		{"blok not in whitelist", map[string]any{
			"body": []any{map[string]any{"component": "gallery", "_uid": "u1"}},
		}, ModeDraft, "body.0.component"},
		{"blok unknown type in open field", map[string]any{
			"anyblok": []any{map[string]any{"component": "gallery", "_uid": "u1"}},
		}, ModeDraft, "anyblok.0.component"},
		{"blok missing component", map[string]any{
			"body": []any{map[string]any{"_uid": "u1"}},
		}, ModeDraft, "body.0.component"},
		{"blok missing uid", map[string]any{
			"body": []any{map[string]any{"component": "hero", "headline": "x"}},
		}, ModeDraft, "body.0._uid"},
		{"nested blok field error", map[string]any{
			"body": []any{map[string]any{"component": "hero", "_uid": "u1", "headline": 5}},
		}, ModeDraft, "body.0.headline"},
		{"nested required enforced on publish", map[string]any{
			"title": "t",
			"body":  []any{map[string]any{"component": "hero", "_uid": "u1"}},
		}, ModePublish, "body.0.headline"},
		{"three levels deep", map[string]any{
			"body": []any{map[string]any{"component": "hero", "_uid": "u1", "headline": "a",
				"children": []any{map[string]any{"component": "hero", "_uid": "u2", "headline": "b",
					"children": []any{map[string]any{"component": "hero", "_uid": "u3", "headline": 9}},
				}},
			}},
		}, ModeDraft, "body.0.children.0.children.0.headline"},

		{"i18n ok", map[string]any{"title__i18n__de": "Hallo"}, ModeDraft, ""},
		{"i18n unknown base", map[string]any{"ghost__i18n__de": "x"}, ModeDraft, "ghost__i18n__de"},
		{"i18n not translatable", map[string]any{"count__i18n__de": float64(1)}, ModeDraft, "count__i18n__de"},
		{"i18n undeclared language", map[string]any{"title__i18n__fr": "Bonjour"}, ModeDraft, "title__i18n__fr"},
		{"i18n default language", map[string]any{"title__i18n__en": "Hello"}, ModeDraft, "title__i18n__en"},
		{"i18n wrong value type", map[string]any{"title__i18n__de": 7}, ModeDraft, "title__i18n__de"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validate(tc.content, tc.mode)
			if tc.wantKey == "" {
				if err != nil {
					t.Fatalf("expected valid, got %v", err)
				}
				return
			}
			v, ok := domain.AsValidation(err)
			if !ok {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if _, found := v.Details[tc.wantKey]; !found {
				t.Fatalf("expected detail on %q, got %v", tc.wantKey, v.Details)
			}
		})
	}
}

func TestValidateContentDepthLimit(t *testing.T) {
	build := func(depth int) map[string]any {
		leaf := map[string]any{"component": "hero", "_uid": "u", "headline": "x"}
		node := leaf
		for range depth {
			node = map[string]any{"component": "hero", "_uid": "u", "headline": "x", "children": []any{node}}
		}
		return map[string]any{"body": []any{node}}
	}
	// depth at the limit passes…
	if err := validate(build(MaxContentDepth-2), ModeDraft); err != nil {
		t.Fatalf("expected depth under limit to pass, got %v", err)
	}
	// …one past the limit fails with the depth message
	err := validate(build(MaxContentDepth+1), ModeDraft)
	v, ok := domain.AsValidation(err)
	if !ok {
		t.Fatalf("expected ValidationError, got %v", err)
	}
	found := false
	for _, msg := range v.Details {
		if strings.Contains(msg, "nesting depth") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected depth violation, got %v", v.Details)
	}
}

func TestEnsureUIDs(t *testing.T) {
	n := 0
	newID := func() string { n++; return fmt.Sprintf("gen-%d", n) }
	content := map[string]any{
		"rich": map[string]any{"type": "doc", "content": []any{map[string]any{"type": "paragraph"}}},
		"body": []any{
			map[string]any{"component": "hero", "headline": "a",
				"children": []any{map[string]any{"component": "hero", "_uid": "keep", "headline": "b"}}},
		},
	}
	if err := EnsureUIDs(pageSchema, testResolve, content, newID); err != nil {
		t.Fatal(err)
	}
	outer := content["body"].([]any)[0].(map[string]any)
	if outer["_uid"] != "gen-1" {
		t.Fatalf("outer blok did not get a uid: %v", outer)
	}
	inner := outer["children"].([]any)[0].(map[string]any)
	if inner["_uid"] != "keep" {
		t.Fatal("existing _uid must be preserved")
	}
	// richtext (opaque) must never be touched
	para := content["rich"].(map[string]any)["content"].([]any)[0].(map[string]any)
	if _, has := para["_uid"]; has {
		t.Fatal("EnsureUIDs must not walk into richtext documents")
	}
}

func TestSplitI18nKey(t *testing.T) {
	cases := []struct {
		key        string
		base, lang string
		ok         bool
	}{
		{"title__i18n__de", "title", "de", true},
		{"title__i18n__de-AT", "title", "de-AT", true},
		{"title", "", "", false},
		{"__i18n__de", "", "", false},
		{"title__i18n__", "", "", false},
		{"a__i18n__b__i18n__c", "", "", false},
	}
	for _, c := range cases {
		base, lang, ok := SplitI18nKey(c.key)
		if base != c.base || lang != c.lang || ok != c.ok {
			t.Fatalf("SplitI18nKey(%q) = (%q,%q,%v), want (%q,%q,%v)", c.key, base, lang, ok, c.base, c.lang, c.ok)
		}
	}
}
