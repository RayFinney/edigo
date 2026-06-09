package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// createContentType provisions a content type and returns its id.
func createContentType(t *testing.T, srv *httptest.Server, spaceID string, body map[string]any) string {
	t.Helper()
	status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/content-types", rootToken, body)
	if status != http.StatusCreated {
		t.Fatalf("create content type: status %d, resp %v", status, resp)
	}
	return resp["id"].(string)
}

func TestContentTypeLifecycle(t *testing.T) {
	srv := newServer(t)
	spaceID := createSpace(t, srv, "ct-space")

	// nestable hero, then a root page whitelisting it
	createContentType(t, srv, spaceID, map[string]any{
		"name": "Hero", "slug": "hero", "kind": "nestable",
		"schema": []map[string]any{{"name": "headline", "type": "text", "translatable": true}},
	})
	pageID := createContentType(t, srv, spaceID, map[string]any{
		"name": "Page", "slug": "page", "kind": "root",
		"schema": []map[string]any{
			{"name": "title", "type": "text", "required": true, "translatable": true},
			{"name": "body", "type": "bloks", "blok_whitelist": []string{"hero"}},
		},
	})

	// whitelist pointing at a root type → 422
	status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/content-types", rootToken, map[string]any{
		"name": "Bad", "slug": "bad", "kind": "root",
		"schema": []map[string]any{{"name": "body", "type": "bloks", "blok_whitelist": []string{"page"}}},
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("root type in whitelist: expected 422, got %d (%v)", status, resp)
	}

	// duplicate slug in same space → 409
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/content-types", rootToken, map[string]any{
		"name": "Page2", "slug": "page", "kind": "root", "schema": []map[string]any{},
	}); status != http.StatusConflict {
		t.Fatalf("duplicate slug: expected 409, got %d", status)
	}

	// same slug in another space is fine (tenancy)
	otherSpace := createSpace(t, srv, "ct-space-2")
	createContentType(t, srv, otherSpace, map[string]any{
		"name": "Page", "slug": "page", "kind": "root", "schema": []map[string]any{},
	})

	// reserved i18n marker in field name → 422
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/content-types", rootToken, map[string]any{
		"name": "Evil", "slug": "evil", "kind": "root",
		"schema": []map[string]any{{"name": "title__i18n__de", "type": "text"}},
	}); status != http.StatusUnprocessableEntity {
		t.Fatalf("i18n marker field name: expected 422, got %d", status)
	}

	// get round-trips the schema
	status, resp = doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/content-types/"+pageID, rootToken, nil)
	if status != http.StatusOK || resp["slug"] != "page" {
		t.Fatalf("get content type: status %d, resp %v", status, resp)
	}
	schema := resp["schema"].([]any)
	if len(schema) != 2 || schema[0].(map[string]any)["name"] != "title" {
		t.Fatalf("schema did not round-trip: %v", schema)
	}

	// cross-space access with a scoped token → 403
	_, mgmtToken := createToken(t, srv, otherSpace, "management", false)
	if status, _ := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/content-types/"+pageID, mgmtToken, nil); status != http.StatusForbidden {
		t.Fatalf("cross-space content type read: expected 403, got %d", status)
	}
}
