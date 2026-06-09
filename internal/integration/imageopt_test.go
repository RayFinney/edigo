package integration

import (
	"bytes"
	"image/png"
	"net/http"
	"os"
	"testing"
)

// requireImgproxy skips unless the full S3+imgproxy stack is configured
// (compose: minio + imgproxy with the dev override publishing 127.0.0.1:8081).
func requireImgproxy(t *testing.T) {
	t.Helper()
	if os.Getenv("EDIGO_TEST_S3_ENDPOINT") == "" || os.Getenv("EDIGO_TEST_IMGPROXY_URL") == "" {
		t.Skip("EDIGO_TEST_S3_* and EDIGO_TEST_IMGPROXY_* not set; skipping image optimization test")
	}
}

func TestImageOptimization(t *testing.T) {
	requireImgproxy(t)
	srv := newServer(t)
	spaceID := createSpace(t, srv, "imgopt")
	status, up := uploadAsset(t, srv, spaceID, rootToken, "photo.png", pngFixture(t, 100, 50), "")
	if status != http.StatusCreated {
		t.Fatalf("upload: %d", status)
	}
	url := up["url"].(string)

	// resize to width 10, explicit png → decodable, width 10
	status, hdr, body := getRaw(t, srv, url+"?w=10&format=png")
	if status != http.StatusOK {
		t.Fatalf("transform: %d (%s)", status, body)
	}
	if hdr.Get("Content-Type") != "image/png" {
		t.Fatalf("content type: %s", hdr.Get("Content-Type"))
	}
	img, err := png.Decode(bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 10 {
		t.Fatalf("width = %d, want 10", img.Bounds().Dx())
	}

	// explicit webp → webp content type
	status, hdr, _ = getRaw(t, srv, url+"?w=10&format=webp")
	if status != http.StatusOK || hdr.Get("Content-Type") != "image/webp" {
		t.Fatalf("webp: %d %s", status, hdr.Get("Content-Type"))
	}
	if hdr.Get("Vary") != "" {
		t.Fatal("explicit format must not vary on Accept")
	}

	// auto format varies on Accept
	status, hdr, _ = getRaw(t, srv, url+"?w=10&format=auto")
	if status != http.StatusOK || hdr.Get("Vary") != "Accept" {
		t.Fatalf("auto: %d vary=%q", status, hdr.Get("Vary"))
	}

	// deleted asset → 404 on the transform path too (A15)
	if status, _ := doJSON(t, srv, "DELETE", "/mgmt/v1/spaces/"+spaceID+"/assets/"+up["id"].(string), rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("delete: %d", status)
	}
	if status, _, _ := getRaw(t, srv, url+"?w=10"); status != http.StatusNotFound {
		t.Fatalf("deleted transform: expected 404, got %d", status)
	}
}

// Param validation and non-raster rejection need no imgproxy: they fail
// before any upstream contact.
func TestTransformValidationWithoutEngine(t *testing.T) {
	srv := newServer(t)
	spaceID := createSpace(t, srv, "imgopt-validate")
	status, up := uploadAsset(t, srv, spaceID, rootToken, "pic.png", pngFixture(t, 4, 4), "")
	if status != http.StatusCreated {
		t.Fatalf("upload: %d", status)
	}
	url := up["url"].(string)

	if status, _, _ := getRaw(t, srv, url+"?w=99999"); status != http.StatusUnprocessableEntity {
		t.Fatalf("oversized w: expected 422, got %d", status)
	}
	if status, _, _ := getRaw(t, srv, url+"?sharpen=5"); status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown param: expected 422, got %d", status)
	}
	// transforms on non-raster types → 422
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)
	status, upSvg := uploadAsset(t, srv, spaceID, rootToken, "v.svg", svg, "")
	if status != http.StatusCreated {
		t.Fatalf("svg upload: %d", status)
	}
	if status, _, _ := getRaw(t, srv, upSvg["url"].(string)+"?w=10"); status != http.StatusUnprocessableEntity {
		t.Fatalf("svg transform: expected 422, got %d", status)
	}
	// engine unconfigured (no EDIGO_TEST_IMGPROXY_URL) → valid params on a
	// raster asset yield 501
	if os.Getenv("EDIGO_TEST_IMGPROXY_URL") == "" {
		if status, _, _ := getRaw(t, srv, url+"?w=10"); status != http.StatusNotImplemented {
			t.Fatalf("unconfigured engine: expected 501, got %d", status)
		}
	}
}
