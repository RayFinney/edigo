package space

import (
	"strings"
	"testing"

	"github.com/sunzinet/edigo/internal/domain"
)

func validSpace() Space {
	return Space{
		ID: "id", Name: "Marketing", Slug: "marketing",
		DefaultLanguage: "en", Languages: []string{"en", "de", "de-AT"},
	}
}

func TestSpaceValidate(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*Space)
		wantErr string // failing Details key; empty = valid
	}{
		{"valid", func(s *Space) {}, ""},
		{"empty name", func(s *Space) { s.Name = "" }, "name"},
		{"empty slug", func(s *Space) { s.Slug = "" }, "slug"},
		{"uppercase slug", func(s *Space) { s.Slug = "Marketing" }, "slug"},
		{"slug with slash", func(s *Space) { s.Slug = "a/b" }, "slug"},
		{"slug with dots", func(s *Space) { s.Slug = ".." }, "slug"},
		{"no languages", func(s *Space) { s.Languages = nil; s.DefaultLanguage = "" }, "languages"},
		{"default not declared", func(s *Space) { s.DefaultLanguage = "fr" }, "default_language"},
		{"duplicate language", func(s *Space) { s.Languages = []string{"en", "en"} }, "languages"},
		{"underscore language", func(s *Space) { s.Languages = []string{"en", "de_AT"} }, "languages"},
		{"three letter language", func(s *Space) { s.Languages = []string{"en", "deu"} }, "languages"},
		{"region format", func(s *Space) { s.Languages = []string{"en", "de-at7"} }, "languages"},

		{"valid preview target", func(s *Space) {
			s.PreviewTargets = []PreviewTarget{{Name: "demo", Prefix: "", Template: "http://localhost:3000/api/preview?secret=x&slug=/{slug}"}}
		}, ""},
		{"javascript template", func(s *Space) {
			s.PreviewTargets = []PreviewTarget{{Name: "x", Template: "javascript:alert(1)//{slug}"}}
		}, "preview_targets.0.template"},
		{"data template", func(s *Space) {
			s.PreviewTargets = []PreviewTarget{{Name: "x", Template: "data:text/html,{slug}"}}
		}, "preview_targets.0.template"},
		{"template without slug", func(s *Space) {
			s.PreviewTargets = []PreviewTarget{{Name: "x", Template: "https://example.com/preview"}}
		}, "preview_targets.0.template"},
		{"template too long", func(s *Space) {
			s.PreviewTargets = []PreviewTarget{{Name: "x", Template: "https://example.com/{slug}?" + strings.Repeat("a", 500)}}
		}, "preview_targets.0.template"},
		{"bad prefix", func(s *Space) {
			s.PreviewTargets = []PreviewTarget{{Name: "x", Prefix: "../etc", Template: "https://example.com/{slug}"}}
		}, "preview_targets.0.prefix"},
		{"target without name", func(s *Space) {
			s.PreviewTargets = []PreviewTarget{{Template: "https://example.com/{slug}"}}
		}, "preview_targets.0.name"},
		{"too many targets", func(s *Space) {
			for i := 0; i < 21; i++ {
				s.PreviewTargets = append(s.PreviewTargets, PreviewTarget{Name: "t", Template: "https://example.com/{slug}"})
			}
		}, "preview_targets"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := validSpace()
			tc.mutate(&s)
			err := s.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("expected valid, got %v", err)
				}
				return
			}
			v, ok := domain.AsValidation(err)
			if !ok {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if _, found := v.Details[tc.wantErr]; !found {
				t.Fatalf("expected detail on %q, got %v", tc.wantErr, v.Details)
			}
		})
	}
}

func TestHasLanguage(t *testing.T) {
	s := validSpace()
	if !s.HasLanguage("de-AT") || s.HasLanguage("fr") {
		t.Fatal("HasLanguage misbehaves")
	}
}
