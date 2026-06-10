package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// sessionFor creates a user with full content rights in the space and logs in.
func sessionFor(t *testing.T, srv *httptest.Server, spaceID, email string) (*http.Cookie, string) {
	t.Helper()
	userID := createUser(t, srv, email, "a-strong-password", false)
	status, roleResp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/roles", rootToken, map[string]any{
		"name": "lock-" + userID[len(userID)-12:], "rules": []map[string]any{{"actions": []string{"content.read", "content.write"}}},
	})
	if status != http.StatusCreated {
		t.Fatalf("create role: %d %v", status, roleResp)
	}
	if status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/members", rootToken, map[string]any{
		"user_id": userID, "role_id": roleResp["id"],
	}); status != http.StatusCreated {
		t.Fatalf("add member: %d %v", status, resp)
	}
	cookie, csrf, status, _ := login(t, srv, email, "a-strong-password")
	if status != http.StatusOK {
		t.Fatalf("login: %d", status)
	}
	return cookie, csrf
}

// TestEditLocks covers run-7 task 02: acquire/renew/conflict/takeover/
// release/expiry semantics + machine-token rejection. Harness TTL is 2s.
func TestEditLocks(t *testing.T) {
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "lock-space")
	pageType := contentTypeID(t, srv, spaceID, "page")
	storyID := createStory(t, srv, spaceID, "locked-story", nil, pageType, map[string]any{"title": "x"})
	lockPath := "/mgmt/v1/spaces/" + spaceID + "/stories/" + storyID + "/lock"

	aCookie, aCSRF := sessionFor(t, srv, spaceID, "lock-a@example.com")
	bCookie, bCSRF := sessionFor(t, srv, spaceID, "lock-b@example.com")

	// A acquires
	status, resp := doSession(t, srv, "PUT", lockPath, aCookie, aCSRF, nil)
	if status != http.StatusOK || resp["mine"] != true {
		t.Fatalf("A acquire: %d %v", status, resp)
	}

	// B conflicts and sees who holds it (V9 by design)
	status, resp = doSession(t, srv, "PUT", lockPath, bCookie, bCSRF, nil)
	if status != http.StatusConflict || resp["mine"] != false {
		t.Fatalf("B acquire while held: %d %v", status, resp)
	}
	if email := resp["locked_by"].(map[string]any)["email"]; email != "lock-a@example.com" {
		t.Fatalf("locked_by email: %v", email)
	}

	// A renews (expires_at advances)
	first := resp["expires_at"].(string)
	time.Sleep(50 * time.Millisecond)
	status, resp = doSession(t, srv, "PUT", lockPath, aCookie, aCSRF, nil)
	if status != http.StatusOK || resp["mine"] != true || resp["expires_at"].(string) <= first {
		t.Fatalf("A renew: %d %v (prev %s)", status, resp, first)
	}

	// GET state as B: held, not mine
	status, resp = doSession(t, srv, "GET", lockPath, bCookie, bCSRF, nil)
	if status != http.StatusOK || resp["mine"] != false {
		t.Fatalf("B get: %d %v", status, resp)
	}

	// B takes over with force
	status, resp = doSession(t, srv, "PUT", lockPath, bCookie, bCSRF, map[string]any{"force": true})
	if status != http.StatusOK || resp["mine"] != true {
		t.Fatalf("B takeover: %d %v", status, resp)
	}

	// B releases -> free (204 on GET)
	if status, _ := doSession(t, srv, "DELETE", lockPath, bCookie, bCSRF, nil); status != http.StatusNoContent {
		t.Fatalf("B release: %d", status)
	}
	if status, _ := doSession(t, srv, "GET", lockPath, aCookie, aCSRF, nil); status != http.StatusNoContent {
		t.Fatalf("get after release: %d", status)
	}

	// expiry: A acquires, waits past the 2s harness TTL, B acquires freely
	if status, _ := doSession(t, srv, "PUT", lockPath, aCookie, aCSRF, nil); status != http.StatusOK {
		t.Fatalf("A reacquire: %d", status)
	}
	time.Sleep(2100 * time.Millisecond)
	if status, resp := doSession(t, srv, "PUT", lockPath, bCookie, bCSRF, nil); status != http.StatusOK || resp["mine"] != true {
		t.Fatalf("B acquire after expiry: %d %v", status, resp)
	}

	// release of someone else's lock is a silent no-op
	if status, _ := doSession(t, srv, "DELETE", lockPath, aCookie, aCSRF, nil); status != http.StatusNoContent {
		t.Fatal("foreign release should 204")
	}
	if status, resp := doSession(t, srv, "GET", lockPath, bCookie, bCSRF, nil); status != http.StatusOK || resp["mine"] != true {
		t.Fatalf("lock survived foreign release: %d %v", status, resp)
	}

	// machine tokens cannot lock (V9)
	_, mgmtToken := createToken(t, srv, spaceID, "management", false)
	if status, _ := doJSON(t, srv, "PUT", lockPath, mgmtToken, nil); status != http.StatusForbidden {
		t.Fatalf("token lock: %d, want 403", status)
	}

	// unknown story 404s
	if status, _ := doSession(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/019e0000-0000-7000-8000-000000000000/lock", bCookie, bCSRF, nil); status != http.StatusNotFound {
		t.Fatalf("unknown story lock: %d, want 404", status)
	}
}
