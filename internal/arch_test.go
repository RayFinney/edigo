// Architecture guard (NFR1): domain packages import only the standard
// library (plus other domain packages); app packages additionally may import
// domain. Any violation fails the build.
package internal

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

const module = "github.com/sunzinet/edigo"

// NFR1 forbids transport/persistence concerns in the core even when they
// live in the standard library.
var forbiddenStdlib = []string{"net/http", "database/sql"}

func TestArchitectureBoundaries(t *testing.T) {
	// golang.org/x/crypto is extended stdlib (argon2 for password hashing)
	// — pure computation, no transport/persistence concern.
	cases := []struct {
		dir             string
		allowedPrefixes []string
	}{
		{"domain", []string{module + "/internal/domain", "golang.org/x/crypto"}},
		{"app", []string{module + "/internal/domain", module + "/internal/app", "golang.org/x/crypto"}},
	}
	for _, c := range cases {
		err := filepath.WalkDir(c.dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
				return err
			}
			// The boundary governs shipped code; test files may use any
			// stdlib (e.g. http.DetectContentType as a fake sniffer).
			if strings.HasSuffix(path, "_test.go") {
				return nil
			}
			f, perr := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if perr != nil {
				t.Fatalf("parse %s: %v", path, perr)
			}
			for _, imp := range f.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				if hasAnyPrefix(p, forbiddenStdlib) {
					t.Errorf("%s imports forbidden package %q", path, p)
					continue
				}
				if isStdlib(p) || hasAnyPrefix(p, c.allowedPrefixes) {
					continue
				}
				t.Errorf("%s imports forbidden package %q", path, p)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", c.dir, err)
		}
	}
}

// Stdlib import paths have no dot in their first segment.
func isStdlib(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

func hasAnyPrefix(path string, prefixes []string) bool {
	for _, p := range prefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}
