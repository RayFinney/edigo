package story

import "testing"

// Run-1 backlog regression: the published snapshot must not alias the draft.
func TestDeepCloneContentNoAliasing(t *testing.T) {
	draft := map[string]any{
		"title": "Hello",
		"body": []any{
			map[string]any{"component": "hero", "headline": "big", "tags": []any{"a", "b"}},
		},
	}
	clone := deepCloneContent(draft)

	// mutate every level of the original
	draft["title"] = "hacked"
	blok := draft["body"].([]any)[0].(map[string]any)
	blok["headline"] = "hacked"
	blok["tags"].([]any)[0] = "hacked"

	if clone["title"] != "Hello" {
		t.Fatal("top-level value aliased")
	}
	cb := clone["body"].([]any)[0].(map[string]any)
	if cb["headline"] != "big" {
		t.Fatal("nested map aliased")
	}
	if cb["tags"].([]any)[0] != "a" {
		t.Fatal("nested slice aliased")
	}
	if deepCloneContent(nil) != nil {
		t.Fatal("nil stays nil")
	}
}
