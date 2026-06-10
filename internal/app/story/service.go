// Package story implements the Story use cases: CRUD, tree operations, and
// schema-driven content validation.
package story

import (
	"context"
	"errors"
	"strings"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/app/authz"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/contenttype"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/rbac"
	"github.com/sunzinet/edigo/internal/domain/space"
	"github.com/sunzinet/edigo/internal/domain/story"
)

type ListQuery struct {
	SpaceID       string
	ParentID      *string // nil = no parent filter
	RootsOnly     bool    // top-level entries (parent IS NULL)
	ContentTypeID string
	Page          int
	PerPage       int
}

type Repo interface {
	Insert(ctx context.Context, s story.Story) error
	// Update persists name, content, and updated_at.
	Update(ctx context.Context, s story.Story) error
	// UpdateTree persists parent, position, and full_slug of a single node.
	UpdateTree(ctx context.Context, s story.Story) error
	// RecomputeDescendantSlugs rebuilds full_slug for every descendant of
	// the node from parent-child links (space-scoped recursive CTE).
	RecomputeDescendantSlugs(ctx context.Context, spaceID, id string) error
	SoftDelete(ctx context.Context, s story.Story) error
	Get(ctx context.Context, spaceID, id string) (story.Story, error)
	List(ctx context.Context, q ListQuery) ([]story.Story, int, error)
	CountChildren(ctx context.Context, spaceID, id string) (int, error)
}

type ContentTypes interface {
	Get(ctx context.Context, spaceID, id string) (contenttype.ContentType, error)
	GetBySlug(ctx context.Context, spaceID, slug string) (contenttype.ContentType, error)
}

type Spaces interface {
	Get(ctx context.Context, id string) (space.Space, error)
}

// AssetChecker verifies asset references space-scoped; missing contains
// the ids that do not exist (or are deleted, or belong to another space —
// deliberately indistinguishable, A17).
type AssetChecker interface {
	ExistAll(ctx context.Context, spaceID string, ids []string) (missing []string, err error)
}

type Service struct {
	repo     Repo
	versions VersionRepo
	types    ContentTypes
	spaces   Spaces
	assets   AssetChecker
	tx       app.Tx
	clock    app.Clock
	ids      app.IDGenerator
	outbox   app.OutboxAppender
	hooks    app.HookRegistry
}

func NewService(repo Repo, versions VersionRepo, types ContentTypes, spaces Spaces, assets AssetChecker, tx app.Tx, clock app.Clock, ids app.IDGenerator, outbox app.OutboxAppender, hooks app.HookRegistry) *Service {
	return &Service{repo: repo, versions: versions, types: types, spaces: spaces, assets: assets, tx: tx, clock: clock, ids: ids, outbox: outbox, hooks: hooks}
}

// resolver adapts the content-type lookup to the domain Resolver shape,
// space-scoped and restricted to nestable types.
func (s *Service) resolver(ctx context.Context, spaceID string) story.Resolver {
	return func(slug string) (contenttype.Schema, bool, error) {
		ct, err := s.types.GetBySlug(ctx, spaceID, slug)
		if errors.Is(err, domain.ErrNotFound) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		if ct.Kind != contenttype.KindNestable {
			return nil, false, nil
		}
		return ct.Schema, true, nil
	}
}

type CreateCmd struct {
	SpaceID       string
	Name          string
	Slug          string
	ParentID      *string
	IsFolder      bool
	ContentTypeID *string
	Position      int
	Content       map[string]any
}

func (s *Service) Create(ctx context.Context, cmd CreateCmd) (story.Story, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookStoryCreate, cmd)
	if err != nil {
		return story.Story{}, err
	}
	cmd = mutated.(CreateCmd)

	now := s.clock.Now()
	st := story.Story{
		ID: s.ids.NewID(), UUID: s.ids.NewID(), SpaceID: cmd.SpaceID,
		Name: cmd.Name, Slug: cmd.Slug, ParentID: cmd.ParentID,
		IsFolder: cmd.IsFolder, ContentTypeID: cmd.ContentTypeID,
		Position: cmd.Position, Content: cmd.Content,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := st.Validate(); err != nil {
		return story.Story{}, err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		parentSlug, err := s.parentFullSlug(ctx, cmd.SpaceID, cmd.ParentID)
		if err != nil {
			return err
		}
		st.FullSlug = joinSlug(parentSlug, st.Slug)
		ctSlug := ""
		if !st.IsFolder {
			if ctSlug, err = s.validateStoryContent(ctx, &st, story.ModeDraft); err != nil {
				return err
			}
		}
		// U18: the check target is the RESULTING full_slug
		if err := authz.CheckContent(ctx, st.SpaceID, rbac.ContentWrite, st.FullSlug, ctSlug); err != nil {
			return err
		}
		if err := s.repo.Insert(ctx, st); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.StoryCreated{
			Space: st.SpaceID, ID: st.ID, FullSlug: st.FullSlug, IsFolder: st.IsFolder,
		})
	})
	if err != nil {
		return story.Story{}, err
	}
	s.hooks.RunAfter(ctx, app.HookStoryCreate, st)
	return st, nil
}

type UpdateCmd struct {
	SpaceID string
	ID      string
	Name    string
	Content map[string]any
}

func (s *Service) Update(ctx context.Context, cmd UpdateCmd) (story.Story, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookStoryUpdate, cmd)
	if err != nil {
		return story.Story{}, err
	}
	cmd = mutated.(UpdateCmd)

	var st story.Story
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		st, err = s.repo.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		st.Name = cmd.Name
		st.UpdatedAt = s.clock.Now()
		if err := st.Validate(); err != nil {
			return err
		}
		ctSlug := ""
		if !st.IsFolder {
			st.Content = cmd.Content
			if ctSlug, err = s.validateStoryContent(ctx, &st, story.ModeDraft); err != nil {
				return err
			}
		} else if len(cmd.Content) > 0 {
			return domain.NewValidation("content", "folders have no content")
		}
		if err := authz.CheckContent(ctx, st.SpaceID, rbac.ContentWrite, st.FullSlug, ctSlug); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, st); err != nil {
			return err
		}
		if !st.IsFolder {
			if err := s.versions.AppendVersion(ctx, story.Version{
				ID: s.ids.NewID(), StoryID: st.ID, SpaceID: st.SpaceID,
				Action: "save", Content: st.Content, CreatedBy: authz.PrincipalFrom(ctx).Actor(), CreatedAt: st.UpdatedAt,
			}); err != nil {
				return err
			}
		}
		return s.outbox.Append(ctx, event.StoryUpdated{Space: st.SpaceID, ID: st.ID, FullSlug: st.FullSlug})
	})
	if err != nil {
		return story.Story{}, err
	}
	s.hooks.RunAfter(ctx, app.HookStoryUpdate, st)
	return st, nil
}

type MoveCmd struct {
	SpaceID  string
	ID       string
	ParentID *string
	Position int
}

func (s *Service) Move(ctx context.Context, cmd MoveCmd) (story.Story, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookStoryMove, cmd)
	if err != nil {
		return story.Story{}, err
	}
	cmd = mutated.(MoveCmd)

	var st story.Story
	var oldFullSlug string
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		st, err = s.repo.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		oldFullSlug = st.FullSlug
		parentSlug, err := s.parentFullSlug(ctx, cmd.SpaceID, cmd.ParentID)
		if err != nil {
			return err
		}
		// Cycle guard: the new parent must not live inside the moved
		// node's own subtree. full_slug prefixes are unambiguous because
		// slugs cannot contain '/'.
		if cmd.ParentID != nil {
			if parentSlug == st.FullSlug || strings.HasPrefix(parentSlug+"/", st.FullSlug+"/") {
				return domain.NewValidation("parent_id", "cannot move a folder into its own subtree")
			}
		}
		// U18: moving requires write permission on BOTH ends — the current
		// location and the resulting one.
		ctSlug, err := s.typeSlugOf(ctx, &st)
		if err != nil {
			return err
		}
		newFullSlug := joinSlug(parentSlug, st.Slug)
		if err := authz.CheckContent(ctx, st.SpaceID, rbac.ContentWrite, st.FullSlug, ctSlug); err != nil {
			return err
		}
		if err := authz.CheckContent(ctx, st.SpaceID, rbac.ContentWrite, newFullSlug, ctSlug); err != nil {
			return err
		}
		st.ParentID = cmd.ParentID
		st.Position = cmd.Position
		st.FullSlug = newFullSlug
		st.UpdatedAt = s.clock.Now()
		if err := s.repo.UpdateTree(ctx, st); err != nil {
			return err
		}
		if st.IsFolder {
			if err := s.repo.RecomputeDescendantSlugs(ctx, st.SpaceID, st.ID); err != nil {
				return err
			}
		}
		return s.outbox.Append(ctx, event.StoryMoved{
			Space: st.SpaceID, ID: st.ID, OldFullSlug: oldFullSlug, NewFullSlug: st.FullSlug,
		})
	})
	if err != nil {
		return story.Story{}, err
	}
	s.hooks.RunAfter(ctx, app.HookStoryMove, st)
	return st, nil
}

// DeleteCmd is what Before story.delete hooks receive.
type DeleteCmd struct {
	SpaceID string
	ID      string
}

func (s *Service) Delete(ctx context.Context, spaceID, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookStoryDelete, DeleteCmd{SpaceID: spaceID, ID: id})
	if err != nil {
		return err
	}
	cmd := mutated.(DeleteCmd)
	spaceID, id = cmd.SpaceID, cmd.ID

	var st story.Story
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		st, err = s.repo.Get(ctx, spaceID, id)
		if err != nil {
			return err
		}
		ctSlug, err := s.typeSlugOf(ctx, &st)
		if err != nil {
			return err
		}
		if err := authz.CheckContent(ctx, st.SpaceID, rbac.ContentWrite, st.FullSlug, ctSlug); err != nil {
			return err
		}
		if st.IsFolder {
			n, err := s.repo.CountChildren(ctx, spaceID, id)
			if err != nil {
				return err
			}
			if n > 0 {
				return domain.ErrConflict
			}
		}
		now := s.clock.Now()
		st.DeletedAt = &now
		if err := s.repo.SoftDelete(ctx, st); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.StoryDeleted{Space: st.SpaceID, ID: st.ID, FullSlug: st.FullSlug})
	})
	if err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookStoryDelete, st)
	return nil
}

func (s *Service) Get(ctx context.Context, spaceID, id string) (story.Story, error) {
	st, err := s.repo.Get(ctx, spaceID, id)
	if err != nil {
		return story.Story{}, err
	}
	// U19 hardening: single-story reads honor the content.read scope.
	if authz.NeedsContentCheck(ctx, spaceID) {
		ctSlug, err := s.typeSlugOf(ctx, &st)
		if err != nil {
			return story.Story{}, err
		}
		if err := authz.CheckContent(ctx, spaceID, rbac.ContentRead, st.FullSlug, ctSlug); err != nil {
			return story.Story{}, err
		}
	}
	return st, nil
}

// typeSlugOf resolves the content-type slug used for permission scoping;
// folders scope with "". Loads only when a fine check will actually run.
func (s *Service) typeSlugOf(ctx context.Context, st *story.Story) (string, error) {
	if st.IsFolder || st.ContentTypeID == nil {
		return "", nil
	}
	if !authz.NeedsContentCheck(ctx, st.SpaceID) {
		return "", nil
	}
	ct, err := s.types.Get(ctx, st.SpaceID, *st.ContentTypeID)
	if err != nil {
		return "", err
	}
	return ct.Slug, nil
}

func (s *Service) List(ctx context.Context, q ListQuery) ([]story.Story, int, error) {
	if q.Page < 1 {
		return nil, 0, domain.NewValidation("page", "must be >= 1")
	}
	if q.PerPage < 1 || q.PerPage > 100 {
		return nil, 0, domain.NewValidation("per_page", "must be between 1 and 100")
	}
	return s.repo.List(ctx, q)
}

// parentFullSlug resolves and checks the parent: same space, a folder, not
// deleted. Returns "" for root-level nodes.
func (s *Service) parentFullSlug(ctx context.Context, spaceID string, parentID *string) (string, error) {
	if parentID == nil {
		return "", nil
	}
	parent, err := s.repo.Get(ctx, spaceID, *parentID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", domain.NewValidation("parent_id", "parent folder does not exist")
	}
	if err != nil {
		return "", err
	}
	if !parent.IsFolder {
		return "", domain.NewValidation("parent_id", "parent must be a folder")
	}
	return parent.FullSlug, nil
}

// validateStoryContent loads the content type and space, injects _uids, and
// runs schema validation. Mutates st.Content (uid injection). Returns the
// content-type slug for permission scoping.
func (s *Service) validateStoryContent(ctx context.Context, st *story.Story, mode story.Mode) (string, error) {
	ct, err := s.types.Get(ctx, st.SpaceID, *st.ContentTypeID)
	if errors.Is(err, domain.ErrNotFound) {
		return "", domain.NewValidation("content_type_id", "content type does not exist")
	}
	if err != nil {
		return "", err
	}
	if ct.Kind != contenttype.KindRoot {
		return "", domain.NewValidation("content_type_id", "stories require a root content type")
	}
	sp, err := s.spaces.Get(ctx, st.SpaceID)
	if err != nil {
		return "", err
	}
	if st.Content == nil {
		st.Content = map[string]any{}
	}
	resolve := s.resolver(ctx, st.SpaceID)
	if err := story.EnsureUIDs(ct.Schema, resolve, st.Content, s.ids.NewID); err != nil {
		return "", err
	}
	if err := story.ValidateContent(ct.Schema, resolve, sp.Languages, sp.DefaultLanguage, st.Content, mode); err != nil {
		return "", err
	}
	return ct.Slug, s.checkAssetRefs(ctx, st.SpaceID, ct.Schema, resolve, st.Content)
}

// checkAssetRefs verifies every asset field references an existing,
// non-deleted asset in the same space. One undifferentiated message for
// every failure mode — no existence oracle (A17).
func (s *Service) checkAssetRefs(ctx context.Context, spaceID string, schema contenttype.Schema, resolve story.Resolver, content map[string]any) error {
	refs, err := story.CollectAssetRefs(schema, resolve, content)
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(refs))
	for _, ref := range refs {
		ids = append(ids, ref.ID)
	}
	missing, err := s.assets.ExistAll(ctx, spaceID, ids)
	if err != nil {
		return err
	}
	if len(missing) == 0 {
		return nil
	}
	missingSet := map[string]bool{}
	for _, id := range missing {
		missingSet[id] = true
	}
	v := &domain.ValidationError{}
	for _, ref := range refs {
		if missingSet[ref.ID] {
			v.Add(ref.Path, "unknown asset")
		}
	}
	return v
}

func joinSlug(parent, slug string) string {
	if parent == "" {
		return slug
	}
	return parent + "/" + slug
}
