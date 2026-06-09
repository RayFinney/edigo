package integration

import (
	"net/http"
	"testing"
)

func TestVersioningAndPublish(t *testing.T) {
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "ver-space")
	pageType := contentTypeID(t, srv, spaceID, "page")
	storyID := createStory(t, srv, spaceID, "home", nil, pageType, map[string]any{"title": "v1"})
	base := "/mgmt/v1/spaces/" + spaceID + "/stories/" + storyID

	// publish v1
	status, resp := doJSON(t, srv, "PUT", base+"/publish", rootToken, nil)
	if status != http.StatusOK || resp["published_at"] == nil {
		t.Fatalf("publish: status %d, resp %v", status, resp)
	}

	// save v2 (draft differs from published)
	if status, _ := doJSON(t, srv, "PUT", base, rootToken, map[string]any{
		"name": "home", "content": map[string]any{"title": "v2"},
	}); status != http.StatusOK {
		t.Fatalf("update: %d", status)
	}

	// versions: publish + save, newest first, no content in list
	status, resp = doJSON(t, srv, "GET", base+"/versions", rootToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list versions: %d", status)
	}
	versions := resp["versions"].([]any)
	if len(versions) != 2 {
		t.Fatalf("expected 2 versions, got %d", len(versions))
	}
	newest := versions[0].(map[string]any)
	oldest := versions[1].(map[string]any)
	if newest["action"] != "save" || oldest["action"] != "publish" {
		t.Fatalf("unexpected version order: %v", versions)
	}
	if _, has := newest["content"]; has {
		t.Fatal("version list must omit content snapshots")
	}

	// fetch the publish snapshot, restore it → draft equals v1 again
	status, resp = doJSON(t, srv, "GET", base+"/versions/"+oldest["id"].(string), rootToken, nil)
	if status != http.StatusOK || resp["content"].(map[string]any)["title"] != "v1" {
		t.Fatalf("get version: status %d, resp %v", status, resp)
	}
	status, resp = doJSON(t, srv, "POST", base+"/versions/"+oldest["id"].(string)+"/restore", rootToken, nil)
	if status != http.StatusOK || resp["content"].(map[string]any)["title"] != "v1" {
		t.Fatalf("restore: status %d, content %v", status, resp["content"])
	}
	// restore appended a third version
	status, resp = doJSON(t, srv, "GET", base+"/versions", rootToken, nil)
	if status != http.StatusOK || len(resp["versions"].([]any)) != 3 {
		t.Fatalf("expected 3 versions after restore, got %v", resp["total"])
	}

	// publish with missing required field → 422 with field detail
	emptyID := createStory(t, srv, spaceID, "empty", nil, pageType, map[string]any{})
	status, resp = doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+emptyID+"/publish", rootToken, nil)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("publish without required: expected 422, got %d (%v)", status, resp)
	}
	if details, _ := resp["details"].(map[string]any); details["title"] == nil {
		t.Fatalf("expected title detail, got %v", resp)
	}

	// unpublish clears published_at
	status, resp = doJSON(t, srv, "PUT", base+"/unpublish", rootToken, nil)
	if status != http.StatusOK || resp["published_at"] != nil {
		t.Fatalf("unpublish: status %d, published_at %v", status, resp["published_at"])
	}

	// publishing a folder → 422
	folderID := createFolder(t, srv, spaceID, "folder", nil)
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+folderID+"/publish", rootToken, nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("publish folder: expected 422, got %d", status)
	}
}
