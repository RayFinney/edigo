// Package story holds the Story aggregate: schema-validated component trees
// in a folder hierarchy with materialized full slugs.
package story

import (
	"regexp"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

type Story struct {
	ID      string
	UUID    string // public identity; reference fields point at this
	SpaceID string
	Name    string
	Slug    string
	// FullSlug is materialized from the ancestor path. Slug characters are
	// restricted to [a-z0-9-], so full slugs are traversal-free by
	// construction.
	FullSlug      string
	ParentID      *string
	IsFolder      bool
	ContentTypeID *string
	Position      int
	Content       map[string]any
	// PublishedContent is the frozen copy served under version=published;
	// the Delivery API must never assemble published responses from Content.
	PublishedContent map[string]any
	PublishedAt      *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	DeletedAt        *time.Time
}

// Version is an append-only snapshot of story content written on every save
// and publish.
type Version struct {
	ID      string
	StoryID string
	SpaceID string
	Action  string // "save" or "publish"
	Content map[string]any
	// CreatedBy is the actor attribution ("root", "token:<id>",
	// "user:<id>", "system") — id-strings only, never PII.
	CreatedBy string
	CreatedAt time.Time
}

// Validate checks structural invariants (content is validated separately
// against the content-type schema).
func (s *Story) Validate() error {
	v := &domain.ValidationError{}
	if s.Name == "" {
		v.Add("name", "must not be empty")
	}
	if !slugPattern.MatchString(s.Slug) {
		v.Add("slug", "must match ^[a-z0-9-]+$")
	}
	if s.IsFolder {
		if s.ContentTypeID != nil {
			v.Add("content_type_id", "folders have no content type")
		}
		if len(s.Content) > 0 {
			v.Add("content", "folders have no content")
		}
	} else if s.ContentTypeID == nil {
		v.Add("content_type_id", "stories require a content type")
	}
	if v.Empty() {
		return nil
	}
	return v
}
