package integration

import (
	"net/http"
	"testing"
)

func TestSpaceAndTokenLifecycle(t *testing.T) {
	srv := newServer(t)
	spaceID := createSpace(t, srv, "alpha")
	_, mgmtToken := createToken(t, srv, spaceID, "management", false)

	// management token reads its own space
	status, resp := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID, mgmtToken, nil)
	if status != http.StatusOK || resp["slug"] != "alpha" {
		t.Fatalf("get space with mgmt token: status %d, resp %v", status, resp)
	}

	// wrong-space token → 403
	otherID := createSpace(t, srv, "beta")
	if status, _ := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+otherID, mgmtToken, nil); status != http.StatusForbidden {
		t.Fatalf("wrong-space token: expected 403, got %d", status)
	}

	// space creation requires root
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces", mgmtToken, map[string]any{
		"name": "x", "slug": "x", "default_language": "en", "languages": []string{"en"},
	}); status != http.StatusForbidden {
		t.Fatalf("space create with non-root: expected 403, got %d", status)
	}

	// token list never exposes hash or raw value
	status, resp = doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/tokens", mgmtToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list tokens: %d", status)
	}
	for _, raw := range resp["tokens"].([]any) {
		tok := raw.(map[string]any)
		if _, has := tok["token"]; has {
			t.Fatal("token list must not contain raw token values")
		}
		if _, has := tok["hash"]; has {
			t.Fatal("token list must not contain hashes")
		}
	}

	// revoked token → 401 on next request
	tokenID, raw2 := createToken(t, srv, spaceID, "management", false)
	if status, _ := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID, raw2, nil); status != http.StatusOK {
		t.Fatalf("fresh token should work, got %d", status)
	}
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/tokens/"+tokenID, rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("revoke: expected 204, got %d", status)
	}
	if status, _ := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID, raw2, nil); status != http.StatusUnauthorized {
		t.Fatalf("revoked token: expected 401, got %d", status)
	}

	// duplicate slug → 409
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces", rootToken, map[string]any{
		"name": "alpha2", "slug": "alpha", "default_language": "en", "languages": []string{"en"},
	}); status != http.StatusConflict {
		t.Fatalf("duplicate slug: expected 409, got %d", status)
	}

	// invalid language code → 422
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces", rootToken, map[string]any{
		"name": "g", "slug": "g", "default_language": "de_AT", "languages": []string{"de_AT"},
	}); status != http.StatusUnprocessableEntity {
		t.Fatalf("invalid language: expected 422, got %d", status)
	}

	// no/garbage auth → 401
	if status, _ := doJSON(t, srv, "GET", "/mgmt/v1/spaces", "", nil); status != http.StatusUnauthorized {
		t.Fatalf("missing auth: expected 401, got %d", status)
	}
}
