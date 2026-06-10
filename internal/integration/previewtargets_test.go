package integration

import (
	"net/http"
	"testing"
)

// TestPreviewTargetsAndPublishedAt covers run-7 task 01: preview_targets
// roundtrip + validation (V1) and published_at in story list/get DTOs.
func TestPreviewTargetsAndPublishedAt(t *testing.T) {
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "preview-space")

	// fresh space: empty targets in the DTO
	status, resp := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID, rootToken, nil)
	if status != http.StatusOK {
		t.Fatalf("get space: %d", status)
	}
	if targets, ok := resp["preview_targets"].([]any); !ok || len(targets) != 0 {
		t.Fatalf("expected empty preview_targets array, got %v", resp["preview_targets"])
	}

	// roundtrip
	update := map[string]any{
		"name": resp["name"], "default_language": resp["default_language"], "languages": resp["languages"],
		"preview_targets": []map[string]any{
			{"name": "site", "prefix": "", "template": "http://localhost:3000/api/preview?secret=x&slug=/{slug}"},
			{"name": "blog", "prefix": "blog", "template": "https://blog.example.com/preview/{slug}"},
		},
	}
	status, resp = doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID, rootToken, update)
	if status != http.StatusOK {
		t.Fatalf("update space: %d %v", status, resp)
	}
	if targets := resp["preview_targets"].([]any); len(targets) != 2 ||
		targets[1].(map[string]any)["prefix"] != "blog" {
		t.Fatalf("roundtrip targets: %v", resp["preview_targets"])
	}

	// validation: hostile schemes and missing {slug} are 422 (V1)
	for _, tmpl := range []string{"javascript:alert(1)//{slug}", "data:text/html,{slug}", "https://example.com/no-slug"} {
		update["preview_targets"] = []map[string]any{{"name": "x", "template": tmpl}}
		if status, resp := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID, rootToken, update); status != http.StatusUnprocessableEntity {
			t.Fatalf("template %q: expected 422, got %d %v", tmpl, status, resp)
		}
	}

	// published_at: null before publish, set after — in get AND list
	pageType := contentTypeID(t, srv, spaceID, "page")
	storyID := createStory(t, srv, spaceID, "pv-story", nil, pageType, map[string]any{"title": "x"})

	status, got := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID, rootToken, nil)
	if status != http.StatusOK || got["published_at"] != nil {
		t.Fatalf("pre-publish published_at: %d %v", status, got["published_at"])
	}
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID+"/publish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("publish: %d", status)
	}
	status, got = doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID, rootToken, nil)
	if status != http.StatusOK || got["published_at"] == nil {
		t.Fatalf("post-publish published_at missing in get: %v", got["published_at"])
	}
	status, list := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/stories?folder=root", rootToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list: %d", status)
	}
	for _, raw := range list["stories"].([]any) {
		st := raw.(map[string]any)
		if st["id"] == storyID && st["published_at"] == nil {
			t.Fatal("published_at missing in list DTO")
		}
	}
}
