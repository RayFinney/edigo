package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunzinet/edigo/internal/domain"
)

// A1: the upload exemption is keyed by route, never by content type — a
// JSON route declaring multipart must still hit the global cap.
func TestMaxBodyExemptionIsRouteKeyed(t *testing.T) {
	log := testLog()
	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var dst map[string]any
		if err := decodeJSON(r, &dst); err != nil {
			writeError(w, r, log, err)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	h := MaxBody(64)(echo)

	bigBody := `{"a":"` + strings.Repeat("x", 200) + `"}`

	// JSON route with a lying multipart content type → still capped → 413
	r := httptest.NewRequest(http.MethodPost, "/mgmt/v1/spaces/sp1/stories", strings.NewReader(bigBody))
	r.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("lying content type must not bypass the cap: %d", rec.Code)
	}

	// the upload route is exempt from the GLOBAL cap (its handler applies
	// its own) — the middleware passes the body through untouched
	passthrough := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n, _ := r.Body.Read(make([]byte, 1024))
		if n < 100 {
			writeError(w, r, log, domain.ErrNotFound) // signal: body was capped
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	r = httptest.NewRequest(http.MethodPost, "/mgmt/v1/spaces/sp1/assets", strings.NewReader(strings.Repeat("y", 500)))
	rec = httptest.NewRecorder()
	MaxBody(64)(passthrough).ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload route must bypass the global cap: %d", rec.Code)
	}
}

func TestIsAssetUploadRoute(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		{"POST", "/mgmt/v1/spaces/abc/assets", true},
		{"GET", "/mgmt/v1/spaces/abc/assets", false},
		{"POST", "/mgmt/v1/spaces/abc/assets/extra", false},
		{"POST", "/mgmt/v1/spaces/abc/stories", false},
		{"POST", "/mgmt/v1/spaces//assets", false},
		{"POST", "/cdn/v1/assets/abc/file.png", false},
	}
	for _, tc := range cases {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		if got := isAssetUploadRoute(r); got != tc.want {
			t.Fatalf("isAssetUploadRoute(%s %s) = %v, want %v", tc.method, tc.path, got, tc.want)
		}
	}
}
