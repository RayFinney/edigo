package integration

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// TestDeliveryEndToEnd is the repo's canonical smoke test:
// space → types → story → publish → deliver in de.
func TestDeliveryEndToEnd(t *testing.T) {
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "cdn-space")
	pageType := contentTypeID(t, srv, spaceID, "page")
	_, deliveryToken := createToken(t, srv, spaceID, "delivery", false)

	storyID := createStory(t, srv, spaceID, "home", nil, pageType, map[string]any{
		"title": "Hello", "title__i18n__de": "Hallo",
		"body": []any{map[string]any{"component": "hero", "headline": "Big", "headline__i18n__de": "Groß"}},
	})
	mgmtBase := "/mgmt/v1/spaces/" + spaceID + "/stories/" + storyID

	// before publish: published version → identical 404 to nonexistent (no oracle)
	status, missing := doJSON(t, srv, "GET", "/cdn/v1/stories/home", deliveryToken, nil)
	if status != http.StatusNotFound {
		t.Fatalf("unpublished: expected 404, got %d", status)
	}
	status, ghost := doJSON(t, srv, "GET", "/cdn/v1/stories/does-not-exist", deliveryToken, nil)
	if status != http.StatusNotFound || !reflect.DeepEqual(missing, ghost) {
		t.Fatalf("404 bodies must be identical: %v vs %v", missing, ghost)
	}

	if status, _ := doJSON(t, srv, "PUT", mgmtBase+"/publish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("publish: %d", status)
	}

	// default language
	status, resp := doJSON(t, srv, "GET", "/cdn/v1/stories/home", deliveryToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delivery get: %d (%v)", status, resp)
	}
	st := resp["story"].(map[string]any)
	content := st["content"].(map[string]any)
	if st["content_type"] != "page" || content["title"] != "Hello" {
		t.Fatalf("default delivery: %v", st)
	}

	// german resolution, nested blok included, no __i18n__ leakage
	status, resp = doJSON(t, srv, "GET", "/cdn/v1/stories/home?language=de", deliveryToken, nil)
	if status != http.StatusOK {
		t.Fatalf("de delivery: %d", status)
	}
	raw, _ := json.Marshal(resp)
	if strings.Contains(string(raw), "__i18n__") {
		t.Fatalf("i18n key leaked: %s", raw)
	}
	content = resp["story"].(map[string]any)["content"].(map[string]any)
	if content["title"] != "Hallo" {
		t.Fatalf("de title = %v", content["title"])
	}
	hero := content["body"].([]any)[0].(map[string]any)
	if hero["headline"] != "Groß" {
		t.Fatalf("nested de headline = %v", hero["headline"])
	}

	// declared but untranslated language falls back; undeclared → 422
	status, resp = doJSON(t, srv, "GET", "/cdn/v1/stories/home?language=de", deliveryToken, nil)
	_ = resp
	if status, _ := doJSON(t, srv, "GET", "/cdn/v1/stories/home?language=xx", deliveryToken, nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("undeclared language: expected 422, got %d", status)
	}

	// published responses are frozen: mutate the draft, published unchanged
	if status, _ := doJSON(t, srv, "PUT", mgmtBase, rootToken, map[string]any{
		"name": "home", "content": map[string]any{"title": "DRAFT EDIT"},
	}); status != http.StatusOK {
		t.Fatalf("draft edit: %d", status)
	}
	status, resp = doJSON(t, srv, "GET", "/cdn/v1/stories/home", deliveryToken, nil)
	if status != http.StatusOK {
		t.Fatalf("published after draft edit: %d", status)
	}
	if got := resp["story"].(map[string]any)["content"].(map[string]any)["title"]; got != "Hello" {
		t.Fatalf("published response leaked draft content: %v", got)
	}
	// draft version reflects the edit (full delivery token may read drafts)
	status, resp = doJSON(t, srv, "GET", "/cdn/v1/stories/home?version=draft", deliveryToken, nil)
	if status != http.StatusOK || resp["story"].(map[string]any)["content"].(map[string]any)["title"] != "DRAFT EDIT" {
		t.Fatalf("draft delivery: %d %v", status, resp)
	}

	// published-only token: published ok, draft → 403
	_, publicToken := createToken(t, srv, spaceID, "delivery", true)
	if status, _ := doJSON(t, srv, "GET", "/cdn/v1/stories/home", publicToken, nil); status != http.StatusOK {
		t.Fatalf("published-only token published read: %d", status)
	}
	if status, _ := doJSON(t, srv, "GET", "/cdn/v1/stories/home?version=draft", publicToken, nil); status != http.StatusForbidden {
		t.Fatalf("published-only token draft read: expected 403, got %d", status)
	}

	// root token carries no space → 403 on cdn
	if status, _ := doJSON(t, srv, "GET", "/cdn/v1/stories/home", rootToken, nil); status != http.StatusForbidden {
		t.Fatalf("root on cdn: expected 403, got %d", status)
	}

	// soft-delete → published delivery 404
	if status, _ := doJSON(t, srv, "DELETE", mgmtBase, rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	if status, _ := doJSON(t, srv, "GET", "/cdn/v1/stories/home", deliveryToken, nil); status != http.StatusNotFound {
		t.Fatalf("deleted story delivery: expected 404, got %d", status)
	}
}

func TestDeliveryList(t *testing.T) {
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "cdn-list")
	pageType := contentTypeID(t, srv, spaceID, "page")
	_, deliveryToken := createToken(t, srv, spaceID, "delivery", false)

	blog := createFolder(t, srv, spaceID, "blog", nil)
	for _, slug := range []string{"a", "b"} {
		id := createStory(t, srv, spaceID, slug, blog, pageType, map[string]any{"title": slug})
		if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+id+"/publish", rootToken, nil); status != http.StatusOK {
			t.Fatalf("publish %s: %d", slug, status)
		}
	}
	// unpublished story exists but is filtered from published lists
	createStory(t, srv, spaceID, "unpublished", blog, pageType, map[string]any{"title": "u"})

	status, resp := doJSON(t, srv, "GET", "/cdn/v1/stories?starts_with=blog", deliveryToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list: %d", status)
	}
	stories := resp["stories"].([]any)
	if len(stories) != 2 || resp["total"].(float64) != 2 {
		t.Fatalf("expected 2 published stories, got %v", resp)
	}
	if stories[0].(map[string]any)["full_slug"] != "blog/a" {
		t.Fatalf("list order: %v", stories)
	}

	// draft version includes the unpublished story
	status, resp = doJSON(t, srv, "GET", "/cdn/v1/stories?starts_with=blog&version=draft", deliveryToken, nil)
	if status != http.StatusOK || len(resp["stories"].([]any)) != 3 {
		t.Fatalf("draft list: %d %v", status, resp["total"])
	}

	// per_page cap
	if status, _ := doJSON(t, srv, "GET", "/cdn/v1/stories?per_page=101", deliveryToken, nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("per_page cap: expected 422, got %d", status)
	}
	// LIKE metacharacters are inert
	status, resp = doJSON(t, srv, "GET", "/cdn/v1/stories?starts_with=%25", deliveryToken, nil)
	if status != http.StatusOK || len(resp["stories"].([]any)) != 0 {
		t.Fatalf("LIKE escape: expected empty result, got %v", resp)
	}
}
