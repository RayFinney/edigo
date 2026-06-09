// Package asset holds the Asset and Folder aggregates plus the filename /
// content-type rules the upload pipeline enforces.
package asset

import (
	"mime"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
)

type Asset struct {
	ID          string
	SpaceID     string
	FolderID    *string
	Filename    string // sanitized; part of the public URL and storage key
	ContentType string // derived from the extension allowlist, never client-supplied
	SizeBytes   int64
	Width       *int              // raster images only
	Height      *int              //
	Alt         map[string]string // language code -> alt text
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
}

type Folder struct {
	ID        string
	SpaceID   string
	ParentID  *string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (a *Asset) Validate(allowedLangs []string) error {
	v := &domain.ValidationError{}
	if a.Filename == "" {
		v.Add("filename", "must not be empty")
	}
	if _, ok := AllowedContentTypes[a.ContentType]; !ok {
		v.Add("content_type", a.ContentType+" is not an allowed type")
	}
	if a.SizeBytes <= 0 {
		v.Add("file", "must not be empty")
	}
	validateAltInto(v, a.Alt, allowedLangs)
	if v.Empty() {
		return nil
	}
	return v
}

// ValidateAlt checks alt-text language keys against the space's declared
// languages.
func ValidateAlt(alt map[string]string, allowedLangs []string) error {
	v := &domain.ValidationError{}
	validateAltInto(v, alt, allowedLangs)
	if v.Empty() {
		return nil
	}
	return v
}

func validateAltInto(v *domain.ValidationError, alt map[string]string, allowedLangs []string) {
	for lang := range alt {
		if !slices.Contains(allowedLangs, lang) {
			v.Add("alt", "language "+lang+" is not declared for this space")
		}
	}
}

func (f *Folder) Validate() error {
	name := strings.TrimSpace(f.Name)
	if name == "" || len(name) > 100 {
		return domain.NewValidation("name", "must be 1-100 characters")
	}
	return nil
}

// StorageKey is the only way blob keys are built: two server-generated
// UUIDs plus the sanitized filename — traversal-free by construction.
func StorageKey(spaceID, assetID, filename string) string {
	return spaceID + "/" + assetID + "/" + filename
}

var disallowedFilenameRunes = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

const maxFilenameLen = 200

// SanitizeFilename strips any path components, maps disallowed runes to
// "-", and truncates to 200 chars preserving the extension. Names that are
// empty after sanitization, consist only of dots, or begin with a dot are
// rejected — never passed through.
func SanitizeFilename(name string) (string, error) {
	// strip path components from either separator family
	name = name[strings.LastIndexByte(name, '/')+1:]
	name = name[strings.LastIndexByte(name, '\\')+1:]
	name = disallowedFilenameRunes.ReplaceAllString(name, "-")
	if len(name) > maxFilenameLen {
		ext := path.Ext(name)
		if len(ext) >= maxFilenameLen {
			ext = ""
		}
		name = name[:maxFilenameLen-len(ext)] + ext
	}
	if name == "" || strings.Trim(name, ".") == "" || strings.HasPrefix(name, ".") {
		return "", domain.NewValidation("filename", "invalid filename")
	}
	return name, nil
}

// AllowedContentTypes is the closed set of storable types. text/html and
// xhtml MUST never be added without a new security review (stored XSS).
var AllowedContentTypes = map[string]struct{}{
	"image/png": {}, "image/jpeg": {}, "image/gif": {}, "image/webp": {},
	"image/svg+xml": {}, "image/avif": {},
	"application/pdf": {}, "text/plain": {}, "text/csv": {},
	"video/mp4": {}, "video/webm": {},
	"font/woff2": {}, "application/zip": {},
}

// extension -> stored content type. The client's declared type is never
// consulted; the extension decides, cross-checked against the sniff.
var extContentTypes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml",
	".avif": "image/avif", ".pdf": "application/pdf", ".txt": "text/plain",
	".csv": "text/csv", ".mp4": "video/mp4", ".webm": "video/webm",
	".woff2": "font/woff2", ".zip": "application/zip",
}

// ContentTypeForFilename derives the stored content type from the file
// extension. ok is false for unknown/missing extensions.
func ContentTypeForFilename(filename string) (string, bool) {
	ct, ok := extContentTypes[strings.ToLower(path.Ext(filename))]
	return ct, ok
}

// sniffCompatible lists, per stored type, the sniffed media types that are
// plausible for it. http.DetectContentType cannot identify every format
// (avif, woff2, csv → octet-stream/text), so compatibility is a set, but a
// confidently-wrong sniff (HTML inside a .gif) always fails.
var sniffCompatible = map[string][]string{
	"image/png":       {"image/png"},
	"image/jpeg":      {"image/jpeg"},
	"image/gif":       {"image/gif"},
	"image/webp":      {"image/webp"},
	"image/avif":      {"image/avif", "application/octet-stream"},
	"image/svg+xml":   {"image/svg+xml", "text/xml", "text/plain"},
	"application/pdf": {"application/pdf"},
	"text/plain":      {"text/plain", "application/octet-stream"},
	"text/csv":        {"text/plain", "application/octet-stream"},
	"video/mp4":       {"video/mp4", "application/octet-stream"},
	"video/webm":      {"video/webm", "application/octet-stream"},
	"font/woff2":      {"font/woff2", "application/octet-stream"},
	"application/zip": {"application/zip"},
}

// SniffCompatible reports whether the sniffed type (parameters stripped)
// is plausible for the stored type.
func SniffCompatible(stored, sniffed string) bool {
	media, _, err := mime.ParseMediaType(sniffed)
	if err != nil {
		return false
	}
	return slices.Contains(sniffCompatible[stored], media)
}

func IsImage(contentType string) bool { return strings.HasPrefix(contentType, "image/") }

// Transformable reports whether the image-optimization engine may process
// the type. Raster only — SVG is deliberately excluded.
func Transformable(contentType string) bool {
	switch contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif":
		return true
	}
	return false
}

// SafeInline lists types delivery may serve without Content-Disposition:
// attachment. SVG is NOT safe inline (stored XSS on the API origin).
func SafeInline(contentType string) bool {
	switch contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/avif",
		"application/pdf", "video/mp4", "video/webm", "font/woff2":
		return true
	}
	return false
}
