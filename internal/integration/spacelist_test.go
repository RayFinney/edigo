package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// grantMembership creates a minimal role in the space and adds the user.
func grantMembership(t *testing.T, srv *httptest.Server, spaceID, userID string) {
	t.Helper()
	status, roleResp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/roles", rootToken, map[string]any{
		"name": "member-" + userID[:8], "rules": []map[string]any{{"actions": []string{"content.read"}}},
	})
	if status != http.StatusCreated {
		t.Fatalf("create role: %d %v", status, roleResp)
	}
	if status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/members", rootToken, map[string]any{
		"user_id": userID, "role_id": roleResp["id"],
	}); status != http.StatusCreated {
		t.Fatalf("add member: %d %v", status, resp)
	}
}

func listedSpaceIDs(t *testing.T, resp map[string]any) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, raw := range resp["spaces"].([]any) {
		out[raw.(map[string]any)["id"].(string)] = true
	}
	return out
}

// TestSpaceListingScopedByPrincipal covers S18: GET /mgmt/v1/spaces is
// root → all, instance admin → all, member user → member spaces only,
// machine token → uniform 403.
func TestSpaceListingScopedByPrincipal(t *testing.T) {
	srv := newServer(t)
	spaceA := createSpace(t, srv, "list-space-a")
	spaceB := createSpace(t, srv, "list-space-b")

	memberID := createUser(t, srv, "list-member@example.com", "a-strong-password", false)
	createUser(t, srv, "list-admin@example.com", "a-strong-password", true)
	grantMembership(t, srv, spaceA, memberID)

	// member: only space A, even though space B exists
	cookie, csrf, status, _ := login(t, srv, "list-member@example.com", "a-strong-password")
	if status != http.StatusOK {
		t.Fatalf("member login: %d", status)
	}
	status, resp := doSession(t, srv, "GET", "/mgmt/v1/spaces", cookie, csrf, nil)
	if status != http.StatusOK {
		t.Fatalf("member list: %d %v", status, resp)
	}
	ids := listedSpaceIDs(t, resp)
	if !ids[spaceA] || ids[spaceB] || len(ids) != 1 {
		t.Fatalf("member sees %v, want exactly {%s}", ids, spaceA)
	}

	// instance admin: all spaces
	cookie, csrf, status, _ = login(t, srv, "list-admin@example.com", "a-strong-password")
	if status != http.StatusOK {
		t.Fatalf("admin login: %d", status)
	}
	status, resp = doSession(t, srv, "GET", "/mgmt/v1/spaces", cookie, csrf, nil)
	if status != http.StatusOK {
		t.Fatalf("admin list: %d %v", status, resp)
	}
	ids = listedSpaceIDs(t, resp)
	if !ids[spaceA] || !ids[spaceB] {
		t.Fatalf("admin sees %v, want both %s and %s", ids, spaceA, spaceB)
	}

	// machine tokens: uniform 403 regardless of grade
	_, mgmtToken := createToken(t, srv, spaceA, "management", false)
	if status, _ := doJSON(t, srv, "GET", "/mgmt/v1/spaces", mgmtToken, nil); status != http.StatusForbidden {
		t.Fatalf("management token list: %d, want 403", status)
	}

	// root: unchanged, sees everything
	status, resp = doJSON(t, srv, "GET", "/mgmt/v1/spaces", rootToken, nil)
	if status != http.StatusOK {
		t.Fatalf("root list: %d", status)
	}
	ids = listedSpaceIDs(t, resp)
	if !ids[spaceA] || !ids[spaceB] {
		t.Fatalf("root sees %v, want both", ids)
	}
}
