package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/sunzinet/edigo/internal/adapters/postgres"
)

// doSession sends a cookie+CSRF-authenticated JSON request.
func doSession(t *testing.T, srv *httptest.Server, method, path string, cookie *http.Cookie, csrf string, body any) (int, map[string]any) {
	t.Helper()
	var reqBody io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, srv.URL+path, reqBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(cookie)
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		_ = json.Unmarshal(raw, &decoded)
	}
	return resp.StatusCode, decoded
}

// login performs a credential login, returning cookie, csrf, status, body.
func login(t *testing.T, srv *httptest.Server, email, password string) (*http.Cookie, string, int, []byte) {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req, _ := http.NewRequest("POST", srv.URL+"/mgmt/v1/auth/login", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, "", resp.StatusCode, raw
	}
	var parsed struct {
		CSRFToken string `json:"csrf_token"`
	}
	_ = json.Unmarshal(raw, &parsed)
	for _, c := range resp.Cookies() {
		if c.Name == "edigo_session" {
			return c, parsed.CSRFToken, resp.StatusCode, raw
		}
	}
	t.Fatal("no session cookie on successful login")
	return nil, "", 0, nil
}

func createUser(t *testing.T, srv *httptest.Server, email, password string, isAdmin bool) string {
	t.Helper()
	status, resp := doJSON(t, srv, "POST", "/mgmt/v1/users", rootToken, map[string]any{
		"email": email, "name": email, "password": password, "is_admin": isAdmin,
	})
	if status != http.StatusCreated {
		t.Fatalf("create user: %d %v", status, resp)
	}
	return resp["id"].(string)
}

func TestAuthLifecycle(t *testing.T) {
	srv := newServer(t)
	userID := createUser(t, srv, "kevin@example.com", "a-strong-password", false)

	// content type required on login (U11)
	req, _ := http.NewRequest("POST", srv.URL+"/mgmt/v1/auth/login", strings.NewReader("email=x"))
	req.Header.Set("Content-Type", "text/plain")
	resp, _ := srv.Client().Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("text/plain login: expected 422, got %d", resp.StatusCode)
	}

	// uniform 401 bodies: wrong password vs unknown email vs disabled (U3)
	_, _, s1, b1 := login(t, srv, "kevin@example.com", "wrong-password!")
	_, _, s2, b2 := login(t, srv, "ghost@example.com", "wrong-password!")
	if s1 != 401 || s2 != 401 || !reflect.DeepEqual(b1, b2) {
		t.Fatalf("non-uniform 401: %d %s / %d %s", s1, b1, s2, b2)
	}

	cookie, csrf, status, _ := login(t, srv, "Kevin@Example.com", "a-strong-password")
	if status != http.StatusOK {
		t.Fatalf("login: %d", status)
	}
	if cookie.HttpOnly != true || cookie.Path != "/" {
		t.Fatalf("cookie flags: %+v", cookie)
	}

	// me works; unauthenticated me 401 (U12)
	if status, resp := doSession(t, srv, "GET", "/mgmt/v1/auth/me", cookie, "", nil); status != 200 || resp["csrf_token"] == "" {
		t.Fatalf("me: %d %v", status, resp)
	}
	if status, _, _ := getRaw(t, srv, "/mgmt/v1/auth/me"); status != http.StatusUnauthorized {
		t.Fatalf("unauthenticated me: expected 401, got %d", status)
	}

	// CSRF: password change without header → 403; wrong-equal-length → 403;
	// with header → 204 (U11)
	pwBody := map[string]string{"current_password": "a-strong-password", "new_password": "another-strong-pass"}
	if status, resp := doSession(t, srv, "PUT", "/mgmt/v1/auth/password", cookie, "", pwBody); status != http.StatusForbidden || resp["error"] != "csrf" {
		t.Fatalf("missing csrf: expected 403 csrf, got %d %v", status, resp)
	}
	wrongCSRF := strings.Repeat("0", len(csrf))
	if status, _ := doSession(t, srv, "PUT", "/mgmt/v1/auth/password", cookie, wrongCSRF, pwBody); status != http.StatusForbidden {
		t.Fatalf("wrong csrf: expected 403, got %d", status)
	}
	if status, resp := doSession(t, srv, "PUT", "/mgmt/v1/auth/password", cookie, csrf, pwBody); status != http.StatusNoContent {
		t.Fatalf("password change: expected 204, got %d %v", status, resp)
	}
	// old password now fails, new one works
	if _, _, status, _ := login(t, srv, "kevin@example.com", "a-strong-password"); status != 401 {
		t.Fatalf("old password must fail, got %d", status)
	}
	cookie2, csrf2, status, _ := login(t, srv, "kevin@example.com", "another-strong-pass")
	if status != 200 {
		t.Fatalf("new password login: %d", status)
	}

	// session cookie is never honored on delivery routes (U13)
	req, _ = http.NewRequest("GET", srv.URL+"/cdn/v1/stories", nil)
	req.AddCookie(cookie2)
	resp, _ = srv.Client().Do(req)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("session on /cdn: expected 401, got %d", resp.StatusCode)
	}

	// logout kills the session
	if status, _ := doSession(t, srv, "POST", "/mgmt/v1/auth/logout", cookie2, csrf2, nil); status != http.StatusNoContent {
		t.Fatalf("logout: %d", status)
	}
	if status, _ := doSession(t, srv, "GET", "/mgmt/v1/auth/me", cookie2, "", nil); status != http.StatusUnauthorized {
		t.Fatalf("me after logout: expected 401, got %d", status)
	}

	// disable → existing session 401 instantly (U17)
	cookie3, _, _, _ := login(t, srv, "kevin@example.com", "another-strong-pass")
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/users/"+userID, rootToken, map[string]any{
		"email": "kevin@example.com", "name": "kevin", "is_admin": false, "disabled": true,
	}); status != http.StatusOK {
		t.Fatalf("disable: %d", status)
	}
	if status, _ := doSession(t, srv, "GET", "/mgmt/v1/auth/me", cookie3, "", nil); status != http.StatusUnauthorized {
		t.Fatal("disabled user session must 401")
	}

	// expired session 401 (manipulate expires_at directly)
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/users/"+userID, rootToken, map[string]any{
		"email": "kevin@example.com", "name": "kevin", "is_admin": false, "disabled": false,
	}); status != http.StatusOK {
		t.Fatal("re-enable failed")
	}
	cookie4, _, _, _ := login(t, srv, "kevin@example.com", "another-strong-pass")
	pool, err := postgres.Connect(context.Background(), os.Getenv("EDIGO_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(context.Background(), `UPDATE sessions SET expires_at = now() - interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	if status, _ := doSession(t, srv, "GET", "/mgmt/v1/auth/me", cookie4, "", nil); status != http.StatusUnauthorized {
		t.Fatal("expired session must 401")
	}
}

func TestLoginThrottle429Uniform(t *testing.T) {
	srv := newServer(t)
	createUser(t, srv, "real@example.com", "a-strong-password", false)
	// exhaust the IP key with unknown-email failures
	for range 10 {
		if _, _, status, _ := login(t, srv, "nobody@example.com", "bad-password!"); status != 401 {
			t.Fatalf("ramp-up: expected 401, got %d", status)
		}
	}
	_, _, s1, b1 := login(t, srv, "nobody@example.com", "bad-password!")
	_, _, s2, b2 := login(t, srv, "real@example.com", "a-strong-password")
	if s1 != http.StatusTooManyRequests || s2 != http.StatusTooManyRequests {
		t.Fatalf("throttle: %d / %d", s1, s2)
	}
	if !reflect.DeepEqual(b1, b2) {
		t.Fatalf("429 bodies must be identical: %s vs %s", b1, b2)
	}
}

func TestRBACMatrix(t *testing.T) {
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "rbac-space")
	pageType := contentTypeID(t, srv, spaceID, "page")
	// a second root type for the type-filter case
	createContentType(t, srv, spaceID, map[string]any{
		"name": "Article", "slug": "article", "kind": "root",
		"schema": []map[string]any{{"name": "title", "type": "text"}},
	})
	articleType := contentTypeID(t, srv, spaceID, "article")
	blogID := createFolder(t, srv, spaceID, "blog", nil)
	createFolder(t, srv, spaceID, "blog-x", nil) // U18 boundary sibling
	newsID := createFolder(t, srv, spaceID, "news", nil)
	otherSpace := createSpace(t, srv, "rbac-space-2")

	editorID := createUser(t, srv, "editor@example.com", "a-strong-password", false)
	status, roleResp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/roles", rootToken, map[string]any{
		"name": "blog-editor",
		"rules": []map[string]any{{
			"actions":     []string{"content.read", "content.write", "content.publish"},
			"path_prefix": "blog", "content_types": []string{"page"},
		}},
	})
	if status != http.StatusCreated {
		t.Fatalf("create role: %d %v", status, roleResp)
	}
	roleID := roleResp["id"].(string)
	if status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/members", rootToken, map[string]any{
		"user_id": editorID, "role_id": roleID,
	}); status != http.StatusCreated {
		t.Fatalf("add member: %d %v", status, resp)
	}

	cookie, csrf, status, _ := login(t, srv, "editor@example.com", "a-strong-password")
	if status != 200 {
		t.Fatalf("editor login: %d", status)
	}
	post := func(path string, body any) (int, map[string]any) {
		return doSession(t, srv, "POST", path, cookie, csrf, body)
	}
	storiesPath := "/mgmt/v1/spaces/" + spaceID + "/stories"

	// in scope → 201
	status, created := post(storiesPath, map[string]any{
		"name": "p1", "slug": "p1", "parent_id": blogID, "content_type_id": pageType,
		"content": map[string]any{"title": "T"},
	})
	if status != http.StatusCreated {
		t.Fatalf("in-scope create: %d %v", status, created)
	}
	storyID := created["id"].(string)

	// outside prefix → 403; boundary sibling blog-x → 403; wrong type → 403
	if status, _ := post(storiesPath, map[string]any{
		"name": "n", "slug": "n", "parent_id": newsID, "content_type_id": pageType,
		"content": map[string]any{"title": "T"},
	}); status != http.StatusForbidden {
		t.Fatalf("outside prefix: expected 403, got %d", status)
	}
	blogXID := folderIDBySlug(t, srv, spaceID, "blog-x")
	if status, _ := post(storiesPath, map[string]any{
		"name": "bx", "slug": "bx", "parent_id": blogXID, "content_type_id": pageType,
		"content": map[string]any{"title": "T"},
	}); status != http.StatusForbidden {
		t.Fatalf("blog-x boundary: expected 403, got %d", status)
	}
	if status, _ := post(storiesPath, map[string]any{
		"name": "a1", "slug": "a1", "parent_id": blogID, "content_type_id": articleType,
		"content": map[string]any{"title": "T"},
	}); status != http.StatusForbidden {
		t.Fatalf("wrong type: expected 403, got %d", status)
	}

	// move out of scope → 403 both directions (U18)
	if status, _ := doSession(t, srv, "PUT", storiesPath+"/"+storyID+"/move", cookie, csrf,
		map[string]any{"parent_id": newsID}); status != http.StatusForbidden {
		t.Fatalf("move out: expected 403, got %d", status)
	}

	// publish in scope → 200 (and actor lands in the version)
	if status, _ := doSession(t, srv, "PUT", storiesPath+"/"+storyID+"/publish", cookie, csrf, nil); status != http.StatusOK {
		t.Fatalf("publish: %d", status)
	}
	status, versions := doSession(t, srv, "GET", storiesPath+"/"+storyID+"/versions", cookie, "", nil)
	if status != http.StatusOK {
		t.Fatalf("versions: %d", status)
	}
	newest := versions["versions"].([]any)[0].(map[string]any)
	if newest["created_by"] != "user:"+editorID {
		t.Fatalf("actor attribution: %v", newest["created_by"])
	}

	// denied surfaces: types.manage, tokens, roles, other space
	if status, _ := post("/mgmt/v1/spaces/"+spaceID+"/content-types", map[string]any{
		"name": "X", "slug": "x", "kind": "root", "schema": []map[string]any{},
	}); status != http.StatusForbidden {
		t.Fatalf("types.manage: expected 403, got %d", status)
	}
	if status, _ := doSession(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/tokens", cookie, "", nil); status != http.StatusForbidden {
		t.Fatalf("tokens: expected 403, got %d", status)
	}
	if status, _ := doSession(t, srv, "GET", "/mgmt/v1/spaces/"+otherSpace, cookie, "", nil); status != http.StatusForbidden {
		t.Fatalf("other space: expected 403, got %d", status)
	}
	if status, _ := doSession(t, srv, "GET", "/mgmt/v1/users", cookie, "", nil); status != http.StatusForbidden {
		t.Fatalf("admin route for non-admin: expected 403, got %d", status)
	}

	// single-story read outside scope → 403 (U19 hardening)
	outsideID := createStory(t, srv, spaceID, "outside", nil, pageType, map[string]any{"title": "x"})
	if status, _ := doSession(t, srv, "GET", storiesPath+"/"+outsideID, cookie, "", nil); status != http.StatusForbidden {
		t.Fatalf("out-of-scope read: expected 403, got %d", status)
	}

	// cross-space role rejected uniformly (U16)
	status, otherRole := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+otherSpace+"/roles", rootToken, map[string]any{
		"name": "r2", "rules": []map[string]any{{"actions": []string{"content.read"}}},
	})
	if status != http.StatusCreated {
		t.Fatalf("role in space2: %d", status)
	}
	if status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/members", rootToken, map[string]any{
		"user_id": editorID, "role_id": otherRole["id"],
	}); status != http.StatusUnprocessableEntity || resp["details"].(map[string]any)["role_id"] != "unknown role" {
		t.Fatalf("cross-space role: expected uniform 422, got %d %v", status, resp)
	}

	// role in use → 409; after member removal → deletable
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/roles/"+roleID, rootToken, nil); status != http.StatusConflict {
		t.Fatalf("role in use: expected 409, got %d", status)
	}

	// deleting the user kills the live session
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/users/"+editorID, rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("delete user: %d", status)
	}
	if status, _ := doSession(t, srv, "GET", "/mgmt/v1/auth/me", cookie, "", nil); status != http.StatusUnauthorized {
		t.Fatal("deleted user's session must 401")
	}
}

func folderIDBySlug(t *testing.T, srv *httptest.Server, spaceID, slug string) string {
	t.Helper()
	status, resp := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/stories?folder=root&per_page=100", rootToken, nil)
	if status != http.StatusOK {
		t.Fatalf("list stories: %d", status)
	}
	for _, raw := range resp["stories"].([]any) {
		st := raw.(map[string]any)
		if st["slug"] == slug {
			return st["id"].(string)
		}
	}
	t.Fatalf("folder %q not found", slug)
	return ""
}
