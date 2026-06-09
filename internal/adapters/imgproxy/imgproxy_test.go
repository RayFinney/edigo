package imgproxy

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	appassetdelivery "github.com/sunzinet/edigo/internal/app/assetdelivery"
)

const (
	testKeyHex  = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testSaltHex = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
)

func testClient(t *testing.T) *Client {
	t.Helper()
	c, err := New("http://imgproxy:8080", testKeyHex, testSaltHex, "edigo-assets")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSignedPathLayoutAndSignature(t *testing.T) {
	c := testClient(t)
	tr := appassetdelivery.Transform{Width: 800, Fit: "cover", Quality: 80, Format: "webp"}
	got := c.signedPath("sp/asset/pic.png", tr)

	wantPath := "/rs:fill:800:0/q:80/plain/s3://edigo-assets/sp/asset/pic.png@webp"
	sig, path, ok := strings.Cut(got[1:], "/")
	if !ok || "/"+path != wantPath {
		t.Fatalf("path = %q, want %q", "/"+path, wantPath)
	}
	// signature: HMAC-SHA256(key, salt || path), base64 raw-url
	key, _ := hex.DecodeString(testKeyHex)
	salt, _ := hex.DecodeString(testSaltHex)
	mac := hmac.New(sha256.New, key)
	mac.Write(salt)
	mac.Write([]byte(wantPath))
	want := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if sig != want {
		t.Fatalf("signature = %q, want %q", sig, want)
	}
}

func TestSignedPathAutoFormatOmitsExtension(t *testing.T) {
	c := testClient(t)
	got := c.signedPath("sp/a/p.png", appassetdelivery.Transform{Width: 100, Fit: "contain"})
	if strings.Contains(got, "@") {
		t.Fatalf("auto format must omit the extension segment: %q", got)
	}
	if !strings.Contains(got, "/rs:fit:100:0/") {
		t.Fatalf("contain must map to fit: %q", got)
	}
}

func TestFitMappingComplete(t *testing.T) {
	for _, fit := range []string{"cover", "contain", "fill"} {
		if fitMapping[fit] == "" {
			t.Fatalf("fit %q unmapped", fit)
		}
	}
}
