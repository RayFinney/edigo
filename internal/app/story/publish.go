package story

import (
	"context"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/app/authz"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/rbac"
	"github.com/sunzinet/edigo/internal/domain/story"
)

// VersionRepo extends the story persistence with publish state and the
// append-only version history.
type VersionRepo interface {
	// SetPublished persists PublishedContent/PublishedAt (nil clears).
	SetPublished(ctx context.Context, s story.Story) error
	AppendVersion(ctx context.Context, v story.Version) error
	// ListVersions returns versions newest-first without content snapshots.
	ListVersions(ctx context.Context, spaceID, storyID string, page, perPage int) ([]story.Version, int, error)
	GetVersion(ctx context.Context, spaceID, storyID, versionID string) (story.Version, error)
}

// PublishCmd is what Before story.publish hooks receive: enough context to
// load and inspect the draft (see hooks/examples).
type PublishCmd struct {
	SpaceID string
	ID      string
}

// Publish validates the draft with full (publish-mode) rules, freezes it as
// the published version, and records a history entry.
func (s *Service) Publish(ctx context.Context, spaceID, id string) (story.Story, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookStoryPublish, PublishCmd{SpaceID: spaceID, ID: id})
	if err != nil {
		return story.Story{}, err
	}
	cmd := mutated.(PublishCmd)

	var st story.Story
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		st, err = s.repo.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		if st.IsFolder {
			return domain.NewValidation("id", "folders cannot be published")
		}
		ctSlug, err := s.validateStoryContent(ctx, &st, story.ModePublish)
		if err != nil {
			return err
		}
		if err := authz.CheckContent(ctx, st.SpaceID, rbac.ContentPublish, st.FullSlug, ctSlug); err != nil {
			return err
		}
		now := s.clock.Now()
		// Deep clone: the published snapshot must never alias nested maps or
		// slices of the live draft (run-1 backlog; in-process hook mutations
		// after publish must not leak into the frozen copy).
		st.PublishedContent = deepCloneContent(st.Content)
		st.PublishedAt = &now
		st.UpdatedAt = now
		if err := s.versions.SetPublished(ctx, st); err != nil {
			return err
		}
		if err := s.versions.AppendVersion(ctx, story.Version{
			ID: s.ids.NewID(), StoryID: st.ID, SpaceID: st.SpaceID,
			Action: "publish", Content: st.Content, CreatedBy: authz.PrincipalFrom(ctx).Actor(), CreatedAt: now,
		}); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.StoryPublished{
			Space: st.SpaceID, ID: st.ID, FullSlug: st.FullSlug,
			Languages: story.ContentLanguages(st.PublishedContent),
		})
	})
	if err != nil {
		return story.Story{}, err
	}
	s.hooks.RunAfter(ctx, app.HookStoryPublish, st)
	return st, nil
}

func (s *Service) Unpublish(ctx context.Context, spaceID, id string) (story.Story, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookStoryUnpublish, PublishCmd{SpaceID: spaceID, ID: id})
	if err != nil {
		return story.Story{}, err
	}
	cmd := mutated.(PublishCmd)

	var st story.Story
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		st, err = s.repo.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		ctSlug, err := s.typeSlugOf(ctx, &st)
		if err != nil {
			return err
		}
		if err := authz.CheckContent(ctx, st.SpaceID, rbac.ContentPublish, st.FullSlug, ctSlug); err != nil {
			return err
		}
		st.PublishedContent = nil
		st.PublishedAt = nil
		st.UpdatedAt = s.clock.Now()
		if err := s.versions.SetPublished(ctx, st); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.StoryUnpublished{Space: st.SpaceID, ID: st.ID, FullSlug: st.FullSlug})
	})
	if err != nil {
		return story.Story{}, err
	}
	s.hooks.RunAfter(ctx, app.HookStoryUnpublish, st)
	return st, nil
}

func (s *Service) ListVersions(ctx context.Context, spaceID, storyID string, page, perPage int) ([]story.Version, int, error) {
	if page < 1 {
		return nil, 0, domain.NewValidation("page", "must be >= 1")
	}
	if perPage < 1 || perPage > 100 {
		return nil, 0, domain.NewValidation("per_page", "must be between 1 and 100")
	}
	// Ensure the story exists in this space and the principal may read it
	// (U19 hardening: version reads honor the content.read scope).
	if _, err := s.Get(ctx, spaceID, storyID); err != nil {
		return nil, 0, err
	}
	return s.versions.ListVersions(ctx, spaceID, storyID, page, perPage)
}

func (s *Service) GetVersion(ctx context.Context, spaceID, storyID, versionID string) (story.Version, error) {
	// U19 hardening: version reads honor the content.read scope.
	if _, err := s.Get(ctx, spaceID, storyID); err != nil {
		return story.Version{}, err
	}
	return s.versions.GetVersion(ctx, spaceID, storyID, versionID)
}

// deepCloneContent returns a fully independent copy of a content tree
// (JSON-shaped: maps, slices, scalars).
func deepCloneContent(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = deepCloneValue(v)
	}
	return out
}

func deepCloneValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return deepCloneContent(t)
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = deepCloneValue(e)
		}
		return out
	default:
		return v
	}
}

// Restore loads a snapshot and writes it as a new draft through the normal
// Update path, so hooks, validation, and version recording all apply.
func (s *Service) Restore(ctx context.Context, spaceID, storyID, versionID string) (story.Story, error) {
	ver, err := s.versions.GetVersion(ctx, spaceID, storyID, versionID)
	if err != nil {
		return story.Story{}, err
	}
	current, err := s.repo.Get(ctx, spaceID, storyID)
	if err != nil {
		return story.Story{}, err
	}
	return s.Update(ctx, UpdateCmd{
		SpaceID: spaceID, ID: storyID, Name: current.Name, Content: ver.Content,
	})
}
