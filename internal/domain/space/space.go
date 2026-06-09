// Package space holds the Space aggregate: the tenancy root every other
// entity is scoped to.
package space

import (
	"regexp"
	"slices"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9-]+$`)
	// Language codes are deliberately strict: an underscore must be
	// impossible so codes can never collide with the __i18n__ key grammar.
	langPattern = regexp.MustCompile(`^[a-z]{2}(-[a-zA-Z]{2})?$`)
)

type Space struct {
	ID              string
	Name            string
	Slug            string
	DefaultLanguage string
	Languages       []string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (s *Space) Validate() error {
	v := &domain.ValidationError{}
	if s.Name == "" {
		v.Add("name", "must not be empty")
	}
	if !slugPattern.MatchString(s.Slug) {
		v.Add("slug", "must match ^[a-z0-9-]+$")
	}
	if len(s.Languages) == 0 {
		v.Add("languages", "at least one language is required")
	}
	seen := map[string]bool{}
	for _, lang := range s.Languages {
		if !langPattern.MatchString(lang) {
			v.Add("languages", "invalid language code "+lang+" (expected e.g. de or de-AT)")
			continue
		}
		if seen[lang] {
			v.Add("languages", "duplicate language code "+lang)
		}
		seen[lang] = true
	}
	if !seen[s.DefaultLanguage] {
		v.Add("default_language", "must be one of the declared languages")
	}
	if v.Empty() {
		return nil
	}
	return v
}

// HasLanguage reports whether lang is declared for the space.
func (s *Space) HasLanguage(lang string) bool {
	return slices.Contains(s.Languages, lang)
}
