package space

import (
	"context"
	"errors"
	"testing"

	"github.com/sunzinet/edigo/internal/app/apptest"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/space"
)

type fakeRepo struct {
	spaces  map[string]space.Space
	inserts int
	content int
}

func newFakeRepo() *fakeRepo { return &fakeRepo{spaces: map[string]space.Space{}} }

func (r *fakeRepo) Insert(_ context.Context, s space.Space) error {
	r.inserts++
	r.spaces[s.ID] = s
	return nil
}

func (r *fakeRepo) Update(_ context.Context, s space.Space) error {
	if _, ok := r.spaces[s.ID]; !ok {
		return domain.ErrNotFound
	}
	r.spaces[s.ID] = s
	return nil
}

func (r *fakeRepo) Delete(_ context.Context, id string) error {
	if _, ok := r.spaces[id]; !ok {
		return domain.ErrNotFound
	}
	delete(r.spaces, id)
	return nil
}

func (r *fakeRepo) Get(_ context.Context, id string) (space.Space, error) {
	s, ok := r.spaces[id]
	if !ok {
		return space.Space{}, domain.ErrNotFound
	}
	return s, nil
}

func (r *fakeRepo) List(context.Context) ([]space.Space, error) { return nil, nil }

func (r *fakeRepo) ListForUser(context.Context, string) ([]space.Space, error) { return nil, nil }

func (r *fakeRepo) CountContent(context.Context, string) (int, error) { return r.content, nil }

func newSvc(repo *fakeRepo, hooks *apptest.Hooks, outbox *apptest.Outbox) *Service {
	return NewService(repo, apptest.Tx{}, apptest.Clock{}, &apptest.IDGen{}, outbox, hooks)
}

func validCreate() CreateCmd {
	return CreateCmd{Name: "Web", Slug: "web", DefaultLanguage: "en", Languages: []string{"en", "de"}}
}

func TestCreateEmitsEvent(t *testing.T) {
	repo, outbox := newFakeRepo(), &apptest.Outbox{}
	svc := newSvc(repo, &apptest.Hooks{}, outbox)

	sp, err := svc.Create(context.Background(), validCreate())
	if err != nil {
		t.Fatal(err)
	}
	if len(outbox.Events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(outbox.Events))
	}
	ev, ok := outbox.Events[0].(event.SpaceCreated)
	if !ok || ev.Space != sp.ID || ev.Type() != "space.created" {
		t.Fatalf("unexpected event %+v", outbox.Events[0])
	}
}

func TestCreateHookVetoPreventsWrite(t *testing.T) {
	repo, outbox := newFakeRepo(), &apptest.Outbox{}
	veto := errors.New("vetoed")
	hooks := &apptest.Hooks{Before: func(useCase string, cmd any) (any, error) {
		return nil, veto
	}}
	svc := newSvc(repo, hooks, outbox)

	if _, err := svc.Create(context.Background(), validCreate()); !errors.Is(err, veto) {
		t.Fatalf("expected veto error, got %v", err)
	}
	if repo.inserts != 0 || len(outbox.Events) != 0 || len(hooks.AfterCalls) != 0 {
		t.Fatal("veto must prevent insert, events, and After observers")
	}
}

func TestCreateHookMutationIsValidated(t *testing.T) {
	// A Before hook injecting an invalid mutation must still hit validation.
	hooks := &apptest.Hooks{Before: func(useCase string, cmd any) (any, error) {
		c := cmd.(CreateCmd)
		c.Slug = "NOT VALID"
		return c, nil
	}}
	repo := newFakeRepo()
	svc := newSvc(repo, hooks, &apptest.Outbox{})

	_, err := svc.Create(context.Background(), validCreate())
	if _, ok := domain.AsValidation(err); !ok {
		t.Fatalf("expected validation error after hook mutation, got %v", err)
	}
	if repo.inserts != 0 {
		t.Fatal("invalid mutated command must not be written")
	}
}

func TestCreateInvalid(t *testing.T) {
	svc := newSvc(newFakeRepo(), &apptest.Hooks{}, &apptest.Outbox{})
	cmd := validCreate()
	cmd.DefaultLanguage = "fr"
	if _, err := svc.Create(context.Background(), cmd); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestDeleteNonEmptySpaceConflicts(t *testing.T) {
	repo, outbox := newFakeRepo(), &apptest.Outbox{}
	svc := newSvc(repo, &apptest.Hooks{}, outbox)
	sp, err := svc.Create(context.Background(), validCreate())
	if err != nil {
		t.Fatal(err)
	}
	repo.content = 3

	if err := svc.Delete(context.Background(), sp.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	repo.content = 0
	if err := svc.Delete(context.Background(), sp.ID); err != nil {
		t.Fatalf("expected delete to succeed, got %v", err)
	}
	last := outbox.Events[len(outbox.Events)-1]
	if last.Type() != "space.deleted" {
		t.Fatalf("expected space.deleted, got %s", last.Type())
	}
}

func TestUpdateValidatesAfterLoad(t *testing.T) {
	repo := newFakeRepo()
	svc := newSvc(repo, &apptest.Hooks{}, &apptest.Outbox{})
	sp, _ := svc.Create(context.Background(), validCreate())

	_, err := svc.Update(context.Background(), UpdateCmd{
		ID: sp.ID, Name: "Web", DefaultLanguage: "fr", Languages: []string{"en"},
	})
	if _, ok := domain.AsValidation(err); !ok {
		t.Fatalf("expected validation error, got %v", err)
	}
}
