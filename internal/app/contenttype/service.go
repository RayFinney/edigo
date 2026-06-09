// Package contenttype implements the content-type use cases.
package contenttype

import (
	"context"
	"fmt"
	"slices"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/contenttype"
	"github.com/sunzinet/edigo/internal/domain/event"
)

type Repo interface {
	Insert(ctx context.Context, ct contenttype.ContentType) error
	Update(ctx context.Context, ct contenttype.ContentType) error
	Delete(ctx context.Context, spaceID, id string) error
	Get(ctx context.Context, spaceID, id string) (contenttype.ContentType, error)
	List(ctx context.Context, spaceID string) ([]contenttype.ContentType, error)
	// NestableSlugs returns the slugs of nestable types in the space.
	NestableSlugs(ctx context.Context, spaceID string) ([]string, error)
	// CountStoriesUsing reports stories bound to the type; deleting a type
	// in use is forbidden.
	CountStoriesUsing(ctx context.Context, spaceID, id string) (int, error)
}

type Service struct {
	repo   Repo
	tx     app.Tx
	clock  app.Clock
	ids    app.IDGenerator
	outbox app.OutboxAppender
	hooks  app.HookRegistry
}

func NewService(repo Repo, tx app.Tx, clock app.Clock, ids app.IDGenerator, outbox app.OutboxAppender, hooks app.HookRegistry) *Service {
	return &Service{repo: repo, tx: tx, clock: clock, ids: ids, outbox: outbox, hooks: hooks}
}

type CreateCmd struct {
	SpaceID string
	Name    string
	Slug    string
	Kind    contenttype.Kind
	Schema  contenttype.Schema
}

func (s *Service) Create(ctx context.Context, cmd CreateCmd) (contenttype.ContentType, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookContentTypeCreate, cmd)
	if err != nil {
		return contenttype.ContentType{}, err
	}
	cmd = mutated.(CreateCmd)

	now := s.clock.Now()
	ct := contenttype.ContentType{
		ID: s.ids.NewID(), SpaceID: cmd.SpaceID,
		Name: cmd.Name, Slug: cmd.Slug, Kind: cmd.Kind, Schema: cmd.Schema,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := ct.Validate(); err != nil {
		return contenttype.ContentType{}, err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.checkWhitelists(ctx, ct); err != nil {
			return err
		}
		if err := s.repo.Insert(ctx, ct); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.ContentTypeCreated{Space: ct.SpaceID, ID: ct.ID, Slug: ct.Slug})
	})
	if err != nil {
		return contenttype.ContentType{}, err
	}
	s.hooks.RunAfter(ctx, app.HookContentTypeCreate, ct)
	return ct, nil
}

type UpdateCmd struct {
	SpaceID string
	ID      string
	Name    string
	Schema  contenttype.Schema
}

// Update changes name and schema. Slug and kind are immutable: the slug is
// referenced by component values inside story content, the kind by
// whitelist semantics.
func (s *Service) Update(ctx context.Context, cmd UpdateCmd) (contenttype.ContentType, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookContentTypeUpdate, cmd)
	if err != nil {
		return contenttype.ContentType{}, err
	}
	cmd = mutated.(UpdateCmd)

	var ct contenttype.ContentType
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		ct, err = s.repo.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		ct.Name = cmd.Name
		ct.Schema = cmd.Schema
		ct.UpdatedAt = s.clock.Now()
		if err := ct.Validate(); err != nil {
			return err
		}
		if err := s.checkWhitelists(ctx, ct); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, ct); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.ContentTypeUpdated{Space: ct.SpaceID, ID: ct.ID, Slug: ct.Slug})
	})
	if err != nil {
		return contenttype.ContentType{}, err
	}
	s.hooks.RunAfter(ctx, app.HookContentTypeUpdate, ct)
	return ct, nil
}

// DeleteCmd is what Before contenttype.delete hooks receive.
type DeleteCmd struct {
	SpaceID string
	ID      string
}

func (s *Service) Delete(ctx context.Context, spaceID, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookContentTypeDelete, DeleteCmd{SpaceID: spaceID, ID: id})
	if err != nil {
		return err
	}
	cmd := mutated.(DeleteCmd)
	spaceID, id = cmd.SpaceID, cmd.ID

	var ct contenttype.ContentType
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		ct, err = s.repo.Get(ctx, spaceID, id)
		if err != nil {
			return err
		}
		n, err := s.repo.CountStoriesUsing(ctx, spaceID, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return domain.ErrConflict
		}
		if err := s.repo.Delete(ctx, spaceID, id); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.ContentTypeDeleted{Space: spaceID, ID: id, Slug: ct.Slug})
	})
	if err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookContentTypeDelete, ct)
	return nil
}

func (s *Service) Get(ctx context.Context, spaceID, id string) (contenttype.ContentType, error) {
	return s.repo.Get(ctx, spaceID, id)
}

func (s *Service) List(ctx context.Context, spaceID string) ([]contenttype.ContentType, error) {
	return s.repo.List(ctx, spaceID)
}

// checkWhitelists verifies every bloks whitelist entry references an
// existing nestable type in the same space. A nestable type may reference
// itself (recursive components).
func (s *Service) checkWhitelists(ctx context.Context, ct contenttype.ContentType) error {
	var wanted []string
	for _, f := range ct.Schema {
		wanted = append(wanted, f.BlokWhitelist...)
	}
	if len(wanted) == 0 {
		return nil
	}
	existing, err := s.repo.NestableSlugs(ctx, ct.SpaceID)
	if err != nil {
		return err
	}
	if ct.Kind == contenttype.KindNestable {
		existing = append(existing, ct.Slug)
	}
	v := &domain.ValidationError{}
	for i, f := range ct.Schema {
		for _, slug := range f.BlokWhitelist {
			if !slices.Contains(existing, slug) {
				v.Add(fmt.Sprintf("schema.%d.blok_whitelist", i), slug+" is not an existing nestable type")
			}
		}
	}
	if v.Empty() {
		return nil
	}
	return v
}
