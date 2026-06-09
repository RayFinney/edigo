package contenttype

import (
	"context"
	"errors"
	"testing"

	"github.com/sunzinet/edigo/internal/app/apptest"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/contenttype"
)

type fakeRepo struct {
	types        map[string]contenttype.ContentType
	nestable     []string
	storiesUsing int
}

func newFakeRepo() *fakeRepo { return &fakeRepo{types: map[string]contenttype.ContentType{}} }

func (r *fakeRepo) Insert(_ context.Context, ct contenttype.ContentType) error {
	r.types[ct.ID] = ct
	return nil
}

func (r *fakeRepo) Update(_ context.Context, ct contenttype.ContentType) error {
	r.types[ct.ID] = ct
	return nil
}

func (r *fakeRepo) Delete(_ context.Context, _, id string) error {
	if _, ok := r.types[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.types, id)
	return nil
}

func (r *fakeRepo) Get(_ context.Context, _, id string) (contenttype.ContentType, error) {
	ct, ok := r.types[id]
	if !ok {
		return contenttype.ContentType{}, domain.ErrNotFound
	}
	return ct, nil
}

func (r *fakeRepo) List(context.Context, string) ([]contenttype.ContentType, error) { return nil, nil }

func (r *fakeRepo) NestableSlugs(context.Context, string) ([]string, error) { return r.nestable, nil }

func (r *fakeRepo) CountStoriesUsing(context.Context, string, string) (int, error) {
	return r.storiesUsing, nil
}

func newSvc(repo *fakeRepo) (*Service, *apptest.Outbox) {
	outbox := &apptest.Outbox{}
	return NewService(repo, apptest.Tx{}, apptest.Clock{}, &apptest.IDGen{}, outbox, &apptest.Hooks{}), outbox
}

func TestCreateWhitelistMustExist(t *testing.T) {
	repo := newFakeRepo()
	repo.nestable = []string{"hero"}
	svc, _ := newSvc(repo)

	// whitelist referencing an existing nestable type → ok
	_, err := svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "Page", Slug: "page", Kind: contenttype.KindRoot,
		Schema: contenttype.Schema{{Name: "body", Type: contenttype.FieldBloks, BlokWhitelist: []string{"hero"}}},
	})
	if err != nil {
		t.Fatalf("expected ok, got %v", err)
	}

	// whitelist referencing an unknown type → 422
	_, err = svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "Post", Slug: "post", Kind: contenttype.KindRoot,
		Schema: contenttype.Schema{{Name: "body", Type: contenttype.FieldBloks, BlokWhitelist: []string{"gallery"}}},
	})
	v, ok := domain.AsValidation(err)
	if !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
	if _, found := v.Details["schema.0.blok_whitelist"]; !found {
		t.Fatalf("expected whitelist detail, got %v", v.Details)
	}
}

func TestCreateNestableMayReferenceItself(t *testing.T) {
	svc, _ := newSvc(newFakeRepo())
	_, err := svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "List", Slug: "list", Kind: contenttype.KindNestable,
		Schema: contenttype.Schema{{Name: "items", Type: contenttype.FieldBloks, BlokWhitelist: []string{"list"}}},
	})
	if err != nil {
		t.Fatalf("self-referencing nestable should be valid, got %v", err)
	}
}

func TestDeleteInUseConflicts(t *testing.T) {
	repo := newFakeRepo()
	svc, outbox := newSvc(repo)
	ct, err := svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "Page", Slug: "page", Kind: contenttype.KindRoot,
		Schema: contenttype.Schema{{Name: "title", Type: contenttype.FieldText}},
	})
	if err != nil {
		t.Fatal(err)
	}

	repo.storiesUsing = 2
	if err := svc.Delete(context.Background(), "sp", ct.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	repo.storiesUsing = 0
	if err := svc.Delete(context.Background(), "sp", ct.ID); err != nil {
		t.Fatalf("expected delete ok, got %v", err)
	}
	last := outbox.Events[len(outbox.Events)-1]
	if last.Type() != "contenttype.deleted" {
		t.Fatalf("expected contenttype.deleted, got %s", last.Type())
	}
}

func TestUpdateRevalidatesWhitelist(t *testing.T) {
	repo := newFakeRepo()
	repo.nestable = []string{"hero"}
	svc, _ := newSvc(repo)
	ct, err := svc.Create(context.Background(), CreateCmd{
		SpaceID: "sp", Name: "Page", Slug: "page", Kind: contenttype.KindRoot,
		Schema: contenttype.Schema{{Name: "body", Type: contenttype.FieldBloks, BlokWhitelist: []string{"hero"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Update(context.Background(), UpdateCmd{
		SpaceID: "sp", ID: ct.ID, Name: "Page",
		Schema: contenttype.Schema{{Name: "body", Type: contenttype.FieldBloks, BlokWhitelist: []string{"vanished"}}},
	})
	if _, ok := domain.AsValidation(err); !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
}
