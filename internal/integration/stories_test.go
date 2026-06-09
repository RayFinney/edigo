package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// setupContentSpace provisions a space with hero (nestable) and page (root)
// types and returns the space id.
func setupContentSpace(t *testing.T, srv *httptest.Server, slug string) string {
	t.Helper()
	spaceID := createSpace(t, srv, slug)
	createContentType(t, srv, spaceID, map[string]any{
		"name": "Hero", "slug": "hero", "kind": "nestable",
		"schema": []map[string]any{{"name": "headline", "type": "text", "translatable": true}},
	})
	createContentType(t, srv, spaceID, map[string]any{
		"name": "Page", "slug": "page", "kind": "root",
		"schema": []map[string]any{
			{"name": "title", "type": "text", "required": true, "translatable": true},
			{"name": "body", "type": "bloks", "blok_whitelist": []string{"hero"}},
		},
	})
	return spaceID
}

func contentTypeID(t *testing.T, srv *httptest.Server, spaceID, slug string) string {
	t.Helper()
	status, resp := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/content-types", rootToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list content types: %d", status)
	}
	for _, raw := range resp["content_types"].([]any) {
		ct := raw.(map[string]any)
		if ct["slug"] == slug {
			return ct["id"].(string)
		}
	}
	t.Fatalf("content type %q not found", slug)
	return ""
}

func createFolder(t *testing.T, srv *httptest.Server, spaceID, slug string, parentID any) string {
	t.Helper()
	status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/stories", rootToken, map[string]any{
		"name": slug, "slug": slug, "is_folder": true, "parent_id": parentID,
	})
	if status != http.StatusCreated {
		t.Fatalf("create folder: status %d, resp %v", status, resp)
	}
	return resp["id"].(string)
}

func createStory(t *testing.T, srv *httptest.Server, spaceID, slug string, parentID any, ctID string, content map[string]any) string {
	t.Helper()
	status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/stories", rootToken, map[string]any{
		"name": slug, "slug": slug, "parent_id": parentID,
		"content_type_id": ctID, "content": content,
	})
	if status != http.StatusCreated {
		t.Fatalf("create story: status %d, resp %v", status, resp)
	}
	return resp["id"].(string)
}

func TestStoryTreeLifecycle(t *testing.T) {
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "tree-space")
	pageType := contentTypeID(t, srv, spaceID, "page")

	blogID := createFolder(t, srv, spaceID, "blog", nil)
	postID := createStory(t, srv, spaceID, "post-1", blogID, pageType, map[string]any{
		"title": "Hello", "title__i18n__de": "Hallo",
		"body": []any{map[string]any{"component": "hero", "headline": "big"}},
	})

	// full_slug materialized; _uid injected
	status, resp := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/stories/"+postID, rootToken, nil)
	if status != http.StatusOK || resp["full_slug"] != "blog/post-1" {
		t.Fatalf("get story: status %d, full_slug %v", status, resp["full_slug"])
	}
	blok := resp["content"].(map[string]any)["body"].([]any)[0].(map[string]any)
	if uid, _ := blok["_uid"].(string); uid == "" {
		t.Fatal("blok _uid missing after round-trip")
	}

	// move blog under archive → descendant full_slug updates
	archiveID := createFolder(t, srv, spaceID, "archive", nil)
	if status, resp := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+blogID+"/move", rootToken,
		map[string]any{"parent_id": archiveID}); status != http.StatusOK {
		t.Fatalf("move: status %d resp %v", status, resp)
	}
	status, resp = doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/stories/"+postID, rootToken, nil)
	if status != http.StatusOK || resp["full_slug"] != "archive/blog/post-1" {
		t.Fatalf("descendant full_slug after move = %v", resp["full_slug"])
	}

	// tenant isolation (T6): identical tree in a second space is untouched
	otherSpace := setupContentSpace(t, srv, "tree-space-2")
	otherPageType := contentTypeID(t, srv, otherSpace, "page")
	otherBlog := createFolder(t, srv, otherSpace, "blog", nil)
	otherPost := createStory(t, srv, otherSpace, "post-1", otherBlog, otherPageType, map[string]any{"title": "x"})
	otherArchive := createFolder(t, srv, otherSpace, "archive", nil)
	_ = otherArchive
	status, resp = doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+otherSpace+"/stories/"+otherPost, rootToken, nil)
	if status != http.StatusOK || resp["full_slug"] != "blog/post-1" {
		t.Fatalf("space B tree was touched by space A move: %v", resp["full_slug"])
	}

	// sibling slug conflict → 409
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/stories", rootToken, map[string]any{
		"name": "dup", "slug": "post-1", "parent_id": blogID, "content_type_id": pageType,
		"content": map[string]any{"title": "x"},
	}); status != http.StatusConflict {
		t.Fatalf("sibling slug conflict: expected 409, got %d", status)
	}

	// move cycle → 422
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+archiveID+"/move", rootToken,
		map[string]any{"parent_id": blogID}); status != http.StatusUnprocessableEntity {
		t.Fatalf("cycle move: expected 422, got %d", status)
	}

	// invalid content (unknown field) → 422
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+postID, rootToken, map[string]any{
		"name": "post-1", "content": map[string]any{"title": "x", "ghost": true},
	}); status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown content field: expected 422, got %d", status)
	}

	// undeclared i18n language → 422
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+postID, rootToken, map[string]any{
		"name": "post-1", "content": map[string]any{"title": "x", "title__i18n__fr": "Bonjour"},
	}); status != http.StatusUnprocessableEntity {
		t.Fatalf("undeclared language: expected 422, got %d", status)
	}

	// delete non-empty folder → 409; story delete → 404 afterwards
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/stories/"+blogID, rootToken, nil); status != http.StatusConflict {
		t.Fatalf("delete non-empty folder: expected 409, got %d", status)
	}
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/stories/"+postID, rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("delete story: expected 204, got %d", status)
	}
	if status, _ := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/stories/"+postID, rootToken, nil); status != http.StatusNotFound {
		t.Fatalf("soft-deleted story must 404, got %d", status)
	}

	// content-type delete while in use → 409
	usedSpace := setupContentSpace(t, srv, "ct-in-use")
	usedType := contentTypeID(t, srv, usedSpace, "page")
	createStory(t, srv, usedSpace, "home", nil, usedType, map[string]any{"title": "x"})
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+usedSpace+"/content-types/"+usedType, rootToken, nil); status != http.StatusConflict {
		t.Fatalf("delete in-use content type: expected 409, got %d", status)
	}
}
