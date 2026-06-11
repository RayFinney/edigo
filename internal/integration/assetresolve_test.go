package integration

import (
	"net/http"
	"testing"
)

// TestDeliveryResolvesAssetFields: asset-type fields deliver a ref object
// {id, filename, url, alt} instead of the stored UUID; missing/deleted
// assets resolve to null (the UUID never leaks).
func TestDeliveryResolvesAssetFields(t *testing.T) {
	srv := newServer(t)
	spaceID := createSpace(t, srv, "asset-resolve-space")

	// hero starts with image as a LINK field — the type changes to asset
	// AFTER content exists (the legacy-content scenario)
	createContentType(t, srv, spaceID, map[string]any{
		"name": "Hero", "slug": "hero", "kind": "nestable",
		"schema": []map[string]any{
			{"name": "headline", "type": "text"},
			{"name": "image", "type": "link"},
		},
	})
	createContentType(t, srv, spaceID, map[string]any{
		"name": "Page", "slug": "page", "kind": "root",
		"schema": []map[string]any{
			{"name": "title", "type": "text"},
			{"name": "cover", "type": "asset"},
			{"name": "body", "type": "bloks", "blok_whitelist": []string{"hero"}},
		},
	})
	pageType := contentTypeID(t, srv, spaceID, "page")

	status, up := uploadAsset(t, srv, spaceID, rootToken, "Cover Image.png", pngFixture(t, 32, 16), "")
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %v", status, up)
	}
	assetID := up["id"].(string)
	// alt text for the resolution check
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/assets/"+assetID, rootToken, map[string]any{
		"filename": up["filename"], "alt": map[string]string{"en": "A cover", "de": "Ein Cover"},
	}); status != http.StatusOK {
		t.Fatalf("alt update: %d", status)
	}

	// the second hero carries a LEGACY URL string in its asset field (the
	// field's type changed after the content was written) — it must pass
	// through delivery unchanged, never reach the uuid lookup (no 500)
	legacyURL := "http://localhost:8080/cdn/v1/assets/whatever/old.png"
	storyID := createStory(t, srv, spaceID, "with-assets", nil, pageType, map[string]any{
		"title": "x",
		"cover": assetID,
		"body": []any{
			map[string]any{"component": "hero", "headline": "hi", "image": assetID},
			map[string]any{"component": "hero", "headline": "legacy", "image": legacyURL},
		},
	})
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID+"/publish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("publish: %d", status)
	}

	// NOW flip hero.image to an asset field: the first hero holds a uuid
	// (resolvable), the second a legacy URL string (must pass through)
	heroID := contentTypeID(t, srv, spaceID, "hero")
	if status, resp := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/content-types/"+heroID, rootToken, map[string]any{
		"name": "Hero",
		"schema": []map[string]any{
			{"name": "headline", "type": "text"},
			{"name": "image", "type": "asset"},
		},
	}); status != http.StatusOK {
		t.Fatalf("schema change: %d %v", status, resp)
	}
	_, deliveryToken := createToken(t, srv, spaceID, "delivery", true)

	status, resp := doJSON(t, srv, "GET", "/cdn/v1/stories/with-assets", deliveryToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delivery get: %d %v", status, resp)
	}
	content := resp["story"].(map[string]any)["content"].(map[string]any)

	wantURL := "/cdn/v1/assets/" + assetID + "/Cover-Image.png"
	cover, ok := content["cover"].(map[string]any)
	if !ok {
		t.Fatalf("cover not resolved to an object: %v", content["cover"])
	}
	if cover["id"] != assetID || cover["url"] != wantURL || cover["filename"] != "Cover-Image.png" || cover["alt"] != "A cover" {
		t.Fatalf("cover ref: %v", cover)
	}
	heroImg := content["body"].([]any)[0].(map[string]any)["image"].(map[string]any)
	if heroImg["url"] != wantURL {
		t.Fatalf("nested blok asset not resolved: %v", heroImg)
	}
	if legacy := content["body"].([]any)[1].(map[string]any)["image"]; legacy != legacyURL {
		t.Fatalf("legacy URL string in asset field must pass through unchanged, got %v", legacy)
	}

	// alt follows the requested language
	status, resp = doJSON(t, srv, "GET", "/cdn/v1/stories/with-assets?language=de", deliveryToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delivery de: %d", status)
	}
	cover = resp["story"].(map[string]any)["content"].(map[string]any)["cover"].(map[string]any)
	if cover["alt"] != "Ein Cover" {
		t.Fatalf("de alt: %v", cover["alt"])
	}

	// list responses resolve too
	status, resp = doJSON(t, srv, "GET", "/cdn/v1/stories", deliveryToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delivery list: %d", status)
	}
	listCover := resp["stories"].([]any)[0].(map[string]any)["content"].(map[string]any)["cover"]
	if _, ok := listCover.(map[string]any); !ok {
		t.Fatalf("list cover not resolved: %v", listCover)
	}

	// deleted asset -> null, never the raw uuid
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/assets/"+assetID, rootToken, nil); status != http.StatusNoContent {
		t.Fatal("asset delete failed")
	}
	status, resp = doJSON(t, srv, "GET", "/cdn/v1/stories/with-assets", deliveryToken, nil)
	if status != http.StatusOK {
		t.Fatalf("delivery after delete: %d", status)
	}
	content = resp["story"].(map[string]any)["content"].(map[string]any)
	if content["cover"] != nil {
		t.Fatalf("deleted asset should resolve to null, got %v", content["cover"])
	}
}
