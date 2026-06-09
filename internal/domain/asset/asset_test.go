package asset

import (
	"strings"
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		in   string
		want string // "" = expect rejection
	}{
		{"photo.jpg", "photo.jpg"},
		{"My Photo (1).JPG", "My-Photo-1-.JPG"},
		{"über straße.png", "-ber-stra-e.png"},
		{"a/b/c/evil.png", "evil.png"},
		{`C:\Users\x\evil.png`, "evil.png"},
		{"..", ""},
		{"...", ""},
		{".env", ""},
		{".hidden.png", ""},
		{"", ""},
		{"name with 'quotes\"@%.svg", "name-with-quotes-.svg"},
		{"../../../etc/passwd", "passwd"},
		{"..\\..\\boot.ini", "boot.ini"},
	}
	for _, tc := range cases {
		got, err := SanitizeFilename(tc.in)
		if tc.want == "" {
			if err == nil {
				t.Fatalf("SanitizeFilename(%q): expected rejection, got %q", tc.in, got)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("SanitizeFilename(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
		for _, r := range got {
			if !strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789._-", r) {
				t.Fatalf("disallowed rune %q survived in %q", r, got)
			}
		}
	}
}

func TestSanitizeFilenameTruncates(t *testing.T) {
	long := strings.Repeat("a", 300) + ".png"
	got, err := SanitizeFilename(long)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 200 || !strings.HasSuffix(got, ".png") {
		t.Fatalf("truncation broken: len=%d suffix ok=%v", len(got), strings.HasSuffix(got, ".png"))
	}
}

func TestContentTypeForFilename(t *testing.T) {
	if ct, ok := ContentTypeForFilename("a.JPG"); !ok || ct != "image/jpeg" {
		t.Fatalf("jpg: %q %v", ct, ok)
	}
	if _, ok := ContentTypeForFilename("a.exe"); ok {
		t.Fatal("exe must not be allowed")
	}
	if _, ok := ContentTypeForFilename("noext"); ok {
		t.Fatal("missing extension must not be allowed")
	}
	if _, ok := ContentTypeForFilename("page.html"); ok {
		t.Fatal("html must never be storable")
	}
}

func TestSniffCompatible(t *testing.T) {
	cases := []struct {
		stored, sniffed string
		want            bool
	}{
		{"image/png", "image/png", true},
		{"image/png", "text/html; charset=utf-8", false},
		{"image/gif", "text/html; charset=utf-8", false}, // gif+html polyglot named .gif but sniffed html
		{"image/svg+xml", "text/xml; charset=utf-8", true},
		{"image/avif", "application/octet-stream", true},
		{"text/csv", "text/plain; charset=utf-8", true},
		{"application/pdf", "application/pdf", true},
		{"application/pdf", "application/zip", false},
		{"font/woff2", "application/octet-stream", true},
	}
	for _, tc := range cases {
		if got := SniffCompatible(tc.stored, tc.sniffed); got != tc.want {
			t.Fatalf("SniffCompatible(%q, %q) = %v, want %v", tc.stored, tc.sniffed, got, tc.want)
		}
	}
}

func TestTransformableAndSafeInline(t *testing.T) {
	if Transformable("image/svg+xml") {
		t.Fatal("svg must not be transformable")
	}
	if !Transformable("image/png") || !Transformable("image/avif") {
		t.Fatal("raster types must be transformable")
	}
	if SafeInline("image/svg+xml") || SafeInline("application/zip") || SafeInline("text/plain") {
		t.Fatal("svg/zip/plain must not be safe-inline")
	}
	if !SafeInline("image/jpeg") || !SafeInline("application/pdf") {
		t.Fatal("raster/pdf are safe-inline")
	}
}

func TestValidateAlt(t *testing.T) {
	langs := []string{"en", "de"}
	if err := ValidateAlt(map[string]string{"en": "x", "de": "y"}, langs); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAlt(map[string]string{"fr": "z"}, langs); err == nil {
		t.Fatal("undeclared alt language must be rejected")
	}
}

func TestAssetValidate(t *testing.T) {
	a := Asset{Filename: "a.png", ContentType: "image/png", SizeBytes: 10}
	if err := a.Validate([]string{"en"}); err != nil {
		t.Fatal(err)
	}
	bad := Asset{Filename: "a.html", ContentType: "text/html", SizeBytes: 10}
	if err := bad.Validate([]string{"en"}); err == nil {
		t.Fatal("disallowed content type must fail validation")
	}
}

func TestFolderValidate(t *testing.T) {
	f := Folder{Name: "Heroes"}
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "   ", strings.Repeat("x", 101)} {
		f := Folder{Name: name}
		if err := f.Validate(); err == nil {
			t.Fatalf("folder name %q must be rejected", name)
		}
	}
}

func TestStorageKey(t *testing.T) {
	key := StorageKey("sp-uuid", "asset-uuid", "file.png")
	if key != "sp-uuid/asset-uuid/file.png" {
		t.Fatalf("key = %q", key)
	}
	// hostile filenames cannot reach StorageKey unsanitized in production,
	// but even sanitized output never contains a separator
	if name, err := SanitizeFilename("../..//evil.png"); err != nil || strings.ContainsAny(name, `/\`) {
		t.Fatalf("sanitized name unsafe: %q %v", name, err)
	}
}
