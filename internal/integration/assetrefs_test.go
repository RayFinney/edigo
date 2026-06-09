package integration

import (
	"net/http"
	"testing"
)

func TestAssetReferencesInContent(t *testing.T) {
	srv := newServer(t)
	spaceID := createSpace(t, srv, "ref-space")
	createContentType(t, srv, spaceID, map[string]any{
		"name": "Card", "slug": "card", "kind": "root",
		"schema": []map[string]any{
			{"name": "title", "type": "text", "required": true},
			{"name": "image", "type": "asset"},
		},
	})
	cardType := contentTypeID(t, srv, spaceID, "card")

	status, up := uploadAsset(t, srv, spaceID, rootToken, "pic.png", pngFixture(t, 4, 4), "")
	if status != http.StatusCreated {
		t.Fatalf("upload: %d", status)
	}
	assetID := up["id"].(string)

	// valid ref: create + publish succeed
	storyID := createStory(t, srv, spaceID, "card-1", nil, cardType, map[string]any{
		"title": "T", "image": assetID,
	})
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID+"/publish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("publish with valid ref: %d", status)
	}

	// cross-space asset → undifferentiated 422
	otherSpace := createSpace(t, srv, "ref-space-2")
	status, otherUp := uploadAsset(t, srv, otherSpace, rootToken, "other.png", pngFixture(t, 2, 2), "")
	if status != http.StatusCreated {
		t.Fatalf("other upload: %d", status)
	}
	status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/stories", rootToken, map[string]any{
		"name": "bad", "slug": "bad", "content_type_id": cardType,
		"content": map[string]any{"title": "T", "image": otherUp["id"]},
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("cross-space ref: expected 422, got %d", status)
	}
	if details := resp["details"].(map[string]any); details["image"] != "unknown asset" {
		t.Fatalf("oracle check: message must be undifferentiated, got %v", details)
	}

	// deleting the referenced asset is allowed (dangling refs accepted)…
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/assets/"+assetID, rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("delete referenced asset: %d", status)
	}
	// …but the next save of the story now fails the ref check
	status, resp = doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID, rootToken, map[string]any{
		"name": "card-1", "content": map[string]any{"title": "T", "image": assetID},
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("ref to deleted asset: expected 422, got %d (%v)", status, resp)
	}
}
