package integration

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// getRaw performs an unauthenticated GET and returns status, headers, body.
func getRaw(t *testing.T, srv *httptest.Server, path string) (int, http.Header, []byte) {
	t.Helper()
	resp, err := srv.Client().Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, body
}

func TestPublicAssetDelivery(t *testing.T) {
	srv := newServer(t)
	spaceID := createSpace(t, srv, "deliver-assets")
	content := pngFixture(t, 6, 3)
	status, up := uploadAsset(t, srv, spaceID, rootToken, "logo.png", content, "")
	if status != http.StatusCreated {
		t.Fatalf("upload: %d", status)
	}
	assetID := up["id"].(string)
	url := up["url"].(string)

	// raw delivery, no token: bytes + headers
	status, hdr, body := getRaw(t, srv, url)
	if status != http.StatusOK {
		t.Fatalf("raw get: %d", status)
	}
	if !bytes.Equal(body, content) {
		t.Fatal("delivered bytes differ from upload")
	}
	if hdr.Get("Content-Type") != "image/png" ||
		hdr.Get("X-Content-Type-Options") != "nosniff" ||
		hdr.Get("Content-Security-Policy") != "default-src 'none'; sandbox" ||
		hdr.Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Fatalf("headers: %v", hdr)
	}
	if hdr.Get("Content-Disposition") != "" {
		t.Fatal("png must be inline")
	}

	// no-oracle 404s: wrong filename, unknown id, malformed id — identical bodies
	s1, _, b1 := getRaw(t, srv, "/cdn/v1/assets/"+assetID+"/other.png")
	s2, _, b2 := getRaw(t, srv, "/cdn/v1/assets/0197a3a3-9999-7999-8999-999999999999/logo.png")
	s3, _, b3 := getRaw(t, srv, "/cdn/v1/assets/not-a-uuid/logo.png")
	if s1 != 404 || s2 != 404 || s3 != 404 {
		t.Fatalf("404s: %d %d %d", s1, s2, s3)
	}
	if !reflect.DeepEqual(b1, b2) || !reflect.DeepEqual(b2, b3) {
		t.Fatalf("404 bodies must be identical: %s / %s / %s", b1, b2, b3)
	}

	// svg is always attachment
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	status, upSvg := uploadAsset(t, srv, spaceID, rootToken, "evil.svg", svg, "")
	if status != http.StatusCreated {
		t.Fatalf("svg upload: %d (%v)", status, upSvg)
	}
	status, hdr, _ = getRaw(t, srv, upSvg["url"].(string))
	if status != http.StatusOK {
		t.Fatalf("svg get: %d", status)
	}
	if got := hdr.Get("Content-Disposition"); got == "" || got[:10] != "attachment" {
		t.Fatalf("svg must be attachment, got %q", got)
	}

	// soft-delete → 404
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/assets/"+assetID, rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	if status, _, _ := getRaw(t, srv, url); status != http.StatusNotFound {
		t.Fatalf("deleted asset delivery: expected 404, got %d", status)
	}

	// A19 regression: the stories delivery route is still authenticated
	if status, _, _ := getRaw(t, srv, "/cdn/v1/stories"); status != http.StatusUnauthorized {
		t.Fatalf("A19 regression: /cdn/v1/stories without token must 401, got %d", status)
	}

	// HEAD works and carries no body
	req, _ := http.NewRequest(http.MethodHead, srv.URL+upSvg["url"].(string), nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HEAD: %d", resp.StatusCode)
	}
}
