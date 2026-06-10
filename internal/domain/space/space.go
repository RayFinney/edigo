// Package space holds the Space aggregate: the tenancy root every other
// entity is scoped to.
package space

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
)

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9-]+$`)
	// Language codes are deliberately strict: an underscore must be
	// impossible so codes can never collide with the __i18n__ key grammar.
	langPattern = regexp.MustCompile(`^[a-z]{2}(-[a-zA-Z]{2})?$`)
	// Preview prefixes scope a target to a folder subtree (full_slug grammar).
	prefixPattern = regexp.MustCompile(`^[a-z0-9-/]*$`)
)

const maxPreviewTargets = 20

// PreviewTarget maps a folder subtree (Prefix, ""=default) to a preview URL
// template; Template must contain {slug} and be http(s) (V1).
type PreviewTarget struct {
	Name     string `json:"name"`
	Prefix   string `json:"prefix"`
	Template string `json:"template"`
}

type Space struct {
	ID              string
	Name            string
	Slug            string
	DefaultLanguage string
	Languages       []string
	PreviewTargets  []PreviewTarget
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
	if len(s.PreviewTargets) > maxPreviewTargets {
		v.Add("preview_targets", "at most 20 targets")
	}
	for i, t := range s.PreviewTargets {
		key := fmt.Sprintf("preview_targets.%d", i)
		if t.Name == "" {
			v.Add(key+".name", "must not be empty")
		}
		if len(t.Prefix) > 100 || !prefixPattern.MatchString(t.Prefix) {
			v.Add(key+".prefix", "must match ^[a-z0-9-/]*$ (max 100 chars)")
		}
		if len(t.Template) > 500 {
			v.Add(key+".template", "max 500 chars")
		} else if u, err := url.Parse(t.Template); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			v.Add(key+".template", "must be an absolute http(s) URL")
		} else if !strings.Contains(t.Template, "{slug}") {
			v.Add(key+".template", "must contain {slug}")
		}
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
