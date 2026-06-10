package story

import (
	"context"
	"errors"
	"testing"

	"github.com/sunzinet/edigo/internal/app/apptest"
	"github.com/sunzinet/edigo/internal/app/authz"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/contenttype"
	"github.com/sunzinet/edigo/internal/domain/space"
	"github.com/sunzinet/edigo/internal/domain/story"
)

type fakeRepo struct {
	stories    map[string]story.Story
	recomputed []string
	versions   []story.Version
}

func newFakeRepo() *fakeRepo { return &fakeRepo{stories: map[string]story.Story{}} }

func (r *fakeRepo) SetPublished(_ context.Context, s story.Story) error {
	r.stories[s.ID] = s
	return nil
}

func (r *fakeRepo) AppendVersion(_ context.Context, v story.Version) error {
	r.versions = append(r.versions, v)
	return nil
}

func (r *fakeRepo) ListVersions(_ context.Context, _, storyID string, _, _ int) ([]story.Version, int, error) {
	var out []story.Version
	for _, v := range r.versions {
		if v.StoryID == storyID {
			out = append(out, v)
		}
	}
	return out, len(out), nil
}

func (r *fakeRepo) GetVersion(_ context.Context, _, storyID, versionID string) (story.Version, error) {
	for _, v := range r.versions {
		if v.StoryID == storyID && v.ID == versionID {
			return v, nil
		}
	}
	return story.Version{}, domain.ErrNotFound
}

func (r *fakeRepo) Insert(_ context.Context, s story.Story) error {
	r.stories[s.ID] = s
	return nil
}

func (r *fakeRepo) Update(_ context.Context, s story.Story) error {
	r.stories[s.ID] = s
	return nil
}

func (r *fakeRepo) UpdateTree(_ context.Context, s story.Story) error {
	r.stories[s.ID] = s
	return nil
}

func (r *fakeRepo) RecomputeDescendantSlugs(_ context.Context, _, id string) error {
	r.recomputed = append(r.recomputed, id)
	return nil
}

func (r *fakeRepo) SoftDelete(_ context.Context, s story.Story) error {
	r.stories[s.ID] = s
	return nil
}

func (r *fakeRepo) Get(_ context.Context, _, id string) (story.Story, error) {
	s, ok := r.stories[id]
	if !ok || s.DeletedAt != nil {
		return story.Story{}, domain.ErrNotFound
	}
	return s, nil
}

func (r *fakeRepo) List(context.Context, ListQuery) ([]story.Story, int, error) {
	return nil, 0, nil
}

func (r *fakeRepo) CountChildren(_ context.Context, _, id string) (int, error) {
	n := 0
	for _, s := range r.stories {
		if s.ParentID != nil && *s.ParentID == id && s.DeletedAt == nil {
			n++
		}
	}
	return n, nil
}

type fakeTypes struct {
	types map[string]contenttype.ContentType
}

func (f fakeTypes) Get(_ context.Context, _, id string) (contenttype.ContentType, error) {
	for _, ct := range f.types {
		if ct.ID == id {
			return ct, nil
		}
	}
	return contenttype.ContentType{}, domain.ErrNotFound
}

func (f fakeTypes) GetBySlug(_ context.Context, _, slug string) (contenttype.ContentType, error) {
	ct, ok := f.types[slug]
	if !ok {
		return contenttype.ContentType{}, domain.ErrNotFound
	}
	return ct, nil
}

type fakeSpaces struct{}

func (fakeSpaces) Get(context.Context, string) (space.Space, error) {
	return space.Space{ID: "sp", Slug: "sp", Name: "sp", DefaultLanguage: "en", Languages: []string{"en", "de"}}, nil
}

// fakeAssets reports the configured ids as missing.
type fakeAssets struct{ missing map[string]bool }

func (f *fakeAssets) ExistAll(_ context.Context, _ string, ids []string) ([]string, error) {
	var out []string
	for _, id := range ids {
		if f.missing[id] {
			out = append(out, id)
		}
	}
	return out, nil
}

func newTestService() (*Service, *fakeRepo, *apptest.Outbox) {
	svc, repo, outbox, _ := newTestServiceWithAssets()
	return svc, repo, outbox
}

func newTestServiceWithAssets() (*Service, *fakeRepo, *apptest.Outbox, *fakeAssets) {
	repo := newFakeRepo()
	outbox := &apptest.Outbox{}
	assets := &fakeAssets{missing: map[string]bool{}}
	types := fakeTypes{types: map[string]contenttype.ContentType{
		"page": {ID: "ct-page", SpaceID: "sp", Slug: "page", Kind: contenttype.KindRoot,
			Schema: contenttype.Schema{
				{Name: "title", Type: contenttype.FieldText, Required: true, Translatable: true},
				{Name: "image", Type: contenttype.FieldAsset},
				{Name: "body", Type: contenttype.FieldBloks},
			}},
		"hero": {ID: "ct-hero", SpaceID: "sp", Slug: "hero", Kind: contenttype.KindNestable,
			Schema: contenttype.Schema{
				{Name: "headline", Type: contenttype.FieldText},
				{Name: "background", Type: contenttype.FieldAsset},
			}},
	}}
	svc := NewService(repo, repo, types, fakeSpaces{}, assets, apptest.Tx{}, apptest.Clock{}, &apptest.IDGen{}, outbox, &apptest.Hooks{})
	return svc, repo, outbox, assets
}

// newTestServiceWithHooks mirrors newTestService but with a observable
// hook registry.
func newTestServiceWithHooks(hooks *apptest.Hooks) (*Service, *fakeRepo) {
	repo := newFakeRepo()
	types := fakeTypes{types: map[string]contenttype.ContentType{
		"page": {ID: "ct-page", SpaceID: "sp", Slug: "page", Kind: contenttype.KindRoot,
			Schema: contenttype.Schema{
				{Name: "title", Type: contenttype.FieldText, Required: true, Translatable: true},
				{Name: "body", Type: contenttype.FieldBloks},
			}},
	}}
	svc := NewService(repo, repo, types, fakeSpaces{}, &fakeAssets{missing: map[string]bool{}}, apptest.Tx{}, apptest.Clock{}, &apptest.IDGen{}, &apptest.Outbox{}, hooks)
	return svc, repo
}

func ptr(s string) *string { return &s }

// rootCtx carries a root principal — unit tests exercise domain/use-case
// logic; RBAC scoping has its own dedicated tests.
func rootCtx() context.Context {
	return authz.WithPrincipal(context.Background(), authz.Principal{Kind: authz.KindRoot})
}

func TestCreateFolderAndStory(t *testing.T) {
	svc, _, outbox := newTestService()
	folder, err := svc.Create(rootCtx(), CreateCmd{
		SpaceID: "sp", Name: "Blog", Slug: "blog", IsFolder: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if folder.FullSlug != "blog" {
		t.Fatalf("folder full_slug = %q", folder.FullSlug)
	}
	st, err := svc.Create(rootCtx(), CreateCmd{
		SpaceID: "sp", Name: "Post", Slug: "post-1", ParentID: &folder.ID,
		ContentTypeID: ptr("ct-page"),
		Content:       map[string]any{"title": "Hi", "body": []any{map[string]any{"component": "hero", "headline": "h"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if st.FullSlug != "blog/post-1" {
		t.Fatalf("full_slug = %q", st.FullSlug)
	}
	// _uid was injected into the blok
	blok := st.Content["body"].([]any)[0].(map[string]any)
	if blok["_uid"] == nil || blok["_uid"] == "" {
		t.Fatal("expected _uid injection")
	}
	if len(outbox.Events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(outbox.Events))
	}
}

func TestCreateRejects(t *testing.T) {
	svc, _, _ := newTestService()
	folder, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "F", Slug: "f", IsFolder: true})
	st, _ := svc.Create(rootCtx(), CreateCmd{
		SpaceID: "sp", Name: "S", Slug: "s", ContentTypeID: ptr("ct-page"), Content: map[string]any{"title": "x"},
	})

	cases := []struct {
		name string
		cmd  CreateCmd
		key  string
	}{
		{"folder with content type", CreateCmd{SpaceID: "sp", Name: "x", Slug: "x", IsFolder: true, ContentTypeID: ptr("ct-page")}, "content_type_id"},
		{"story without content type", CreateCmd{SpaceID: "sp", Name: "x", Slug: "x"}, "content_type_id"},
		{"nestable as story type", CreateCmd{SpaceID: "sp", Name: "x", Slug: "x", ContentTypeID: ptr("ct-hero")}, "content_type_id"},
		{"unknown content type", CreateCmd{SpaceID: "sp", Name: "x", Slug: "x", ContentTypeID: ptr("ct-nope")}, "content_type_id"},
		{"bad slug", CreateCmd{SpaceID: "sp", Name: "x", Slug: "Bad Slug", ContentTypeID: ptr("ct-page")}, "slug"},
		{"parent not a folder", CreateCmd{SpaceID: "sp", Name: "x", Slug: "x", ParentID: &st.ID, ContentTypeID: ptr("ct-page")}, "parent_id"},
		{"parent missing", CreateCmd{SpaceID: "sp", Name: "x", Slug: "x", ParentID: ptr("ghost"), ContentTypeID: ptr("ct-page")}, "parent_id"},
		{"invalid content", CreateCmd{SpaceID: "sp", Name: "x", Slug: "x", ContentTypeID: ptr("ct-page"), Content: map[string]any{"nope": 1}}, "nope"},
	}
	_ = folder
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Create(rootCtx(), tc.cmd)
			v, ok := domain.AsValidation(err)
			if !ok {
				t.Fatalf("expected validation error, got %v", err)
			}
			if _, found := v.Details[tc.key]; !found {
				t.Fatalf("expected detail on %q, got %v", tc.key, v.Details)
			}
		})
	}
}

func TestMoveCycleRejected(t *testing.T) {
	svc, repo, _ := newTestService()
	top, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "A", Slug: "a", IsFolder: true})
	mid, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "B", Slug: "b", IsFolder: true, ParentID: &top.ID})

	// moving A under its own child B → cycle
	_, err := svc.Move(rootCtx(), MoveCmd{SpaceID: "sp", ID: top.ID, ParentID: &mid.ID})
	v, ok := domain.AsValidation(err)
	if !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
	if _, found := v.Details["parent_id"]; !found {
		t.Fatalf("expected parent_id detail, got %v", v.Details)
	}
	// moving A under itself → cycle
	if _, err := svc.Move(rootCtx(), MoveCmd{SpaceID: "sp", ID: top.ID, ParentID: &top.ID}); err == nil {
		t.Fatal("expected self-move rejection")
	}
	if len(repo.recomputed) != 0 {
		t.Fatal("rejected moves must not recompute descendants")
	}
}

func TestMoveFolderRecomputesDescendants(t *testing.T) {
	svc, repo, outbox := newTestService()
	a, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "A", Slug: "a", IsFolder: true})
	b, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "B", Slug: "b", IsFolder: true})

	moved, err := svc.Move(rootCtx(), MoveCmd{SpaceID: "sp", ID: a.ID, ParentID: &b.ID})
	if err != nil {
		t.Fatal(err)
	}
	if moved.FullSlug != "b/a" {
		t.Fatalf("full_slug = %q", moved.FullSlug)
	}
	if len(repo.recomputed) != 1 || repo.recomputed[0] != a.ID {
		t.Fatalf("expected descendant recompute for %s, got %v", a.ID, repo.recomputed)
	}
	last := outbox.Events[len(outbox.Events)-1]
	mv, ok := last.(interface{ Type() string })
	if !ok || mv.Type() != "story.moved" {
		t.Fatalf("expected story.moved, got %v", last)
	}
}

func TestDeleteNonEmptyFolderConflicts(t *testing.T) {
	svc, _, _ := newTestService()
	folder, _ := svc.Create(rootCtx(), CreateCmd{SpaceID: "sp", Name: "F", Slug: "f", IsFolder: true})
	_, _ = svc.Create(rootCtx(), CreateCmd{
		SpaceID: "sp", Name: "S", Slug: "s", ParentID: &folder.ID, ContentTypeID: ptr("ct-page"), Content: map[string]any{"title": "x"},
	})
	if err := svc.Delete(rootCtx(), "sp", folder.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func TestListBounds(t *testing.T) {
	svc, _, _ := newTestService()
	if _, _, err := svc.List(rootCtx(), ListQuery{SpaceID: "sp", Page: 0, PerPage: 10}); err == nil {
		t.Fatal("expected page bound error")
	}
	if _, _, err := svc.List(rootCtx(), ListQuery{SpaceID: "sp", Page: 1, PerPage: 101}); err == nil {
		t.Fatal("expected per_page bound error")
	}
}
