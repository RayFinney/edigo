package integration

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func pngFixture(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// uploadAsset posts a multipart upload and returns status + response.
func uploadAsset(t *testing.T, srv *httptest.Server, spaceID, bearer, filename string, content []byte, folderID string) (int, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if folderID != "" {
		if err := mw.WriteField("folder_id", folderID); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatal(err)
	}
	mw.Close()

	req, err := http.NewRequest("POST", srv.URL+"/mgmt/v1/spaces/"+spaceID+"/assets", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+bearer)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("invalid JSON: %s", raw)
		}
	}
	return resp.StatusCode, decoded
}

func TestAssetLifecycle(t *testing.T) {
	srv := newServer(t)
	spaceID := createSpace(t, srv, "asset-space")

	// folder, then upload into it
	status, folderResp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/asset-folders", rootToken,
		map[string]any{"name": "Heroes"})
	if status != http.StatusCreated {
		t.Fatalf("create folder: %d %v", status, folderResp)
	}
	folderID := folderResp["id"].(string)

	status, up := uploadAsset(t, srv, spaceID, rootToken, "Hero Image.png", pngFixture(t, 32, 16), folderID)
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %v", status, up)
	}
	assetID := up["id"].(string)
	if up["filename"] != "Hero-Image.png" || up["content_type"] != "image/png" {
		t.Fatalf("upload resp: %v", up)
	}
	if up["width"].(float64) != 32 || up["height"].(float64) != 16 {
		t.Fatalf("dimensions: %v x %v", up["width"], up["height"])
	}
	wantURL := "/cdn/v1/assets/" + assetID + "/Hero-Image.png"
	if up["url"] != wantURL {
		t.Fatalf("url: %v", up["url"])
	}

	// list + search
	status, list := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/assets?search=hero", rootToken, nil)
	if status != http.StatusOK || list["total"].(float64) != 1 {
		t.Fatalf("search: %d %v", status, list)
	}
	// LIKE metachars inert in search
	status, list = doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/assets?search=%25", rootToken, nil)
	if status != http.StatusOK || list["total"].(float64) != 0 {
		t.Fatalf("escaped search: %d %v", status, list)
	}

	// alt update: undeclared language → 422; declared → ok
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/assets/"+assetID, rootToken,
		map[string]any{"filename": "Hero-Image.png", "folder_id": folderID, "alt": map[string]string{"fr": "non"}}); status != http.StatusUnprocessableEntity {
		t.Fatalf("undeclared alt language: expected 422, got %d", status)
	}
	if status, resp := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/assets/"+assetID, rootToken,
		map[string]any{"filename": "Hero-Image.png", "folder_id": folderID, "alt": map[string]string{"de": "Held"}}); status != http.StatusOK {
		t.Fatalf("alt update: %d %v", status, resp)
	}

	// wrong-space token → 403
	otherSpace := createSpace(t, srv, "asset-space-2")
	_, otherToken := createToken(t, srv, otherSpace, "management", false)
	if status, _ := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/assets/"+assetID, otherToken, nil); status != http.StatusForbidden {
		t.Fatalf("cross-space asset read: expected 403, got %d", status)
	}

	// non-empty folder delete → 409
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/asset-folders/"+folderID, rootToken, nil); status != http.StatusConflict {
		t.Fatalf("non-empty folder delete: expected 409, got %d", status)
	}

	// asset delete → gone from mgmt
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/assets/"+assetID, rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("asset delete: %d", status)
	}
	if status, _ := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/assets/"+assetID, rootToken, nil); status != http.StatusNotFound {
		t.Fatalf("deleted asset must 404, got %d", status)
	}
	// now-empty folder deletes fine
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/asset-folders/"+folderID, rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("empty folder delete: %d", status)
	}
}

func TestAssetUploadRejections(t *testing.T) {
	srv := newServer(t)
	spaceID := createSpace(t, srv, "asset-reject")

	// disallowed type
	if status, _ := uploadAsset(t, srv, spaceID, rootToken, "run.exe", []byte("MZ binary"), ""); status != http.StatusUnprocessableEntity {
		t.Fatalf("exe upload: expected 422, got %d", status)
	}
	// html polyglot named .gif
	if status, _ := uploadAsset(t, srv, spaceID, rootToken, "page.gif", []byte("<!DOCTYPE html><script>x</script>"), ""); status != http.StatusUnprocessableEntity {
		t.Fatalf("polyglot: expected 422, got %d", status)
	}
	// oversized (harness caps assets at 256 KiB) → 413
	big := append(pngFixture(t, 1, 1), bytes.Repeat([]byte{0}, 512<<10)...)
	if status, _ := uploadAsset(t, srv, spaceID, rootToken, "big.png", big, ""); status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized: expected 413, got %d", status)
	}
	// ghost folder
	if status, _ := uploadAsset(t, srv, spaceID, rootToken, "a.png", pngFixture(t, 1, 1), "0197a3a3-0000-7000-8000-00000000aaaa"); status != http.StatusUnprocessableEntity {
		t.Fatalf("ghost folder: expected 422, got %d", status)
	}
	// non-uuid folder id
	if status, _ := uploadAsset(t, srv, spaceID, rootToken, "a.png", pngFixture(t, 1, 1), "not-a-uuid"); status != http.StatusUnprocessableEntity {
		t.Fatalf("bad folder id: expected 422, got %d", status)
	}
	// A2: multipart abuse — oversized field part, too many parts, unknown part
	postMultipart := func(build func(mw *multipart.Writer)) int {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		build(mw)
		mw.Close()
		req, _ := http.NewRequest("POST", srv.URL+"/mgmt/v1/spaces/"+spaceID+"/assets", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+rootToken)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if status := postMultipart(func(mw *multipart.Writer) {
		_ = mw.WriteField("folder_id", strings.Repeat("x", 2<<10)) // 2 KiB field
	}); status != http.StatusUnprocessableEntity {
		t.Fatalf("oversized field part: expected 422, got %d", status)
	}
	if status := postMultipart(func(mw *multipart.Writer) {
		for range 11 {
			_ = mw.WriteField("folder_id", "")
		}
	}); status != http.StatusUnprocessableEntity {
		t.Fatalf("too many parts: expected 422, got %d", status)
	}
	if status := postMultipart(func(mw *multipart.Writer) {
		_ = mw.WriteField("evil", "x")
	}); status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown part: expected 422, got %d", status)
	}

	// JSON route with lying multipart content type stays capped (A1):
	// build >5MiB body against a JSON route
	bigJSON := `{"name":"` + strings.Repeat("x", 6<<20) + `"}`
	req, _ := http.NewRequest("POST", srv.URL+"/mgmt/v1/spaces/"+spaceID+"/stories", strings.NewReader(bigJSON))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=zz")
	req.Header.Set("Authorization", "Bearer "+rootToken)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("A1 regression: expected 413, got %d", resp.StatusCode)
	}
}
