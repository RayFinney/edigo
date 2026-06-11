// Package delivery implements the read-side use cases behind /cdn/v1:
// published (or draft) stories with server-side language resolution.
package delivery

import (
	"context"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/space"
	"github.com/sunzinet/edigo/internal/domain/story"
)

const (
	VersionPublished = "published"
	VersionDraft     = "draft"
)

// Story is the delivery read model (content type joined by slug).
type Story struct {
	UUID            string
	Name            string
	Slug            string
	FullSlug        string
	ContentTypeSlug string
	PublishedAt     *time.Time
	Content         map[string]any
}

type ListQuery struct {
	SpaceID         string
	StartsWith      string
	ContentTypeSlug string
	Version         string
	Language        string
	Page            int
	PerPage         int
}

type Repo interface {
	// GetBySlug returns a non-deleted, non-folder story by full slug.
	GetBySlug(ctx context.Context, spaceID, fullSlug string) (story.Story, string, error)
	// List returns non-deleted, non-folder stories; publishedOnly filters
	// to stories with a published version.
	List(ctx context.Context, q ListQuery, publishedOnly bool) ([]story.Story, []string, int, error)
}

type Spaces interface {
	Get(ctx context.Context, id string) (space.Space, error)
}

type Service struct {
	repo   Repo
	spaces Spaces
	types  ContentTypes
	assets AssetLookup
}

func NewService(repo Repo, spaces Spaces, types ContentTypes, assets AssetLookup) *Service {
	return &Service{repo: repo, spaces: spaces, types: types, assets: assets}
}

// resolveParams normalizes version/language against the space config.
func (s *Service) resolveParams(ctx context.Context, spaceID, version, language string) (space.Space, string, string, error) {
	sp, err := s.spaces.Get(ctx, spaceID)
	if err != nil {
		return space.Space{}, "", "", err
	}
	switch version {
	case "":
		version = VersionPublished
	case VersionPublished, VersionDraft:
	default:
		return space.Space{}, "", "", domain.NewValidation("version", "must be draft or published")
	}
	if language == "" {
		language = sp.DefaultLanguage
	} else if !sp.HasLanguage(language) {
		return space.Space{}, "", "", domain.NewValidation("language", "is not declared for this space")
	}
	return sp, version, language, nil
}

func (s *Service) GetStory(ctx context.Context, spaceID, fullSlug, version, language string) (Story, error) {
	sp, version, language, err := s.resolveParams(ctx, spaceID, version, language)
	if err != nil {
		return Story{}, err
	}
	st, ctSlug, err := s.repo.GetBySlug(ctx, spaceID, fullSlug)
	if err != nil {
		return Story{}, err
	}
	out, ok := s.assemble(st, ctSlug, version, language, sp)
	if !ok {
		// unpublished and nonexistent are indistinguishable (no oracle)
		return Story{}, domain.ErrNotFound
	}
	if err := s.resolveAssets(ctx, spaceID, language, sp.DefaultLanguage, []*Story{&out}); err != nil {
		return Story{}, err
	}
	return out, nil
}

func (s *Service) ListStories(ctx context.Context, q ListQuery) ([]Story, int, error) {
	if q.Page < 1 {
		return nil, 0, domain.NewValidation("page", "must be >= 1")
	}
	if q.PerPage < 1 || q.PerPage > 100 {
		return nil, 0, domain.NewValidation("per_page", "must be between 1 and 100")
	}
	sp, version, language, err := s.resolveParams(ctx, q.SpaceID, q.Version, q.Language)
	if err != nil {
		return nil, 0, err
	}
	stories, ctSlugs, total, err := s.repo.List(ctx, q, version == VersionPublished)
	if err != nil {
		return nil, 0, err
	}
	out := make([]Story, 0, len(stories))
	for i, st := range stories {
		if d, ok := s.assemble(st, ctSlugs[i], version, language, sp); ok {
			out = append(out, d)
		}
	}
	refs := make([]*Story, len(out))
	for i := range out {
		refs[i] = &out[i]
	}
	if err := s.resolveAssets(ctx, q.SpaceID, language, sp.DefaultLanguage, refs); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// assemble builds the delivery view. Published responses are assembled
// exclusively from PublishedContent/PublishedAt (T7) — never from the draft.
func (s *Service) assemble(st story.Story, ctSlug, version, language string, sp space.Space) (Story, bool) {
	var content map[string]any
	switch version {
	case VersionPublished:
		if st.PublishedAt == nil {
			return Story{}, false
		}
		content = st.PublishedContent
	case VersionDraft:
		content = st.Content
	}
	if content == nil {
		content = map[string]any{}
	}
	return Story{
		UUID:            st.UUID,
		Name:            st.Name,
		Slug:            st.Slug,
		FullSlug:        st.FullSlug,
		ContentTypeSlug: ctSlug,
		PublishedAt:     st.PublishedAt,
		Content:         story.ResolveLanguage(content, language, sp.DefaultLanguage),
	}, true
}
