package integration

import (
	"net/http"
	"testing"
)

// TestVersionsLivenessOnDeletedStory (run-1 backlog regression): version
// reads on a soft-deleted story must 404 like every other read.
func TestVersionsLivenessOnDeletedStory(t *testing.T) {
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "liveness-space")
	pageType := contentTypeID(t, srv, spaceID, "page")
	storyID := createStory(t, srv, spaceID, "doomed", nil, pageType, map[string]any{"title": "x"})

	// produce a version, capture its id
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID, rootToken,
		map[string]any{"name": "doomed", "content": map[string]any{"title": "y"}}); status != http.StatusOK {
		t.Fatalf("update: %d", status)
	}
	status, resp := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID+"/versions", rootToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list versions: %d", status)
	}
	versionID := resp["versions"].([]any)[0].(map[string]any)["id"].(string)

	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID, rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}

	for _, path := range []string{
		"/mgmt/v1/spaces/" + spaceID + "/stories/" + storyID + "/versions",
		"/mgmt/v1/spaces/" + spaceID + "/stories/" + storyID + "/versions/" + versionID,
	} {
		if status, _ := doJSON(t, srv, "GET", path, rootToken, nil); status != http.StatusNotFound {
			t.Fatalf("GET %s on deleted story: %d, want 404", path, status)
		}
	}
	// restore must also refuse (the story is gone)
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID+"/versions/"+versionID+"/restore", rootToken, nil); status != http.StatusNotFound {
		t.Fatal("restore on deleted story must 404")
	}
}
