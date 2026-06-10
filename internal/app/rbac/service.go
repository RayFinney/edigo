// Package rbac implements role and membership management use cases.
package rbac

import (
	"context"
	"errors"
	"time"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/rbac"
)

type Membership struct {
	ID        string
	SpaceID   string
	UserID    string
	RoleID    string
	CreatedAt time.Time
	// joined display fields (list views)
	UserEmail string
	UserName  string
	RoleName  string
}

type RoleRepo interface {
	Insert(ctx context.Context, r rbac.Role) error
	Update(ctx context.Context, r rbac.Role) error
	Delete(ctx context.Context, spaceID, id string) error
	// Get is space-scoped (U16): cross-space role ids fail uniformly.
	Get(ctx context.Context, spaceID, id string) (rbac.Role, error)
	List(ctx context.Context, spaceID string) ([]rbac.Role, error)
	CountMemberships(ctx context.Context, spaceID, roleID string) (int, error)
}

type MembershipRepo interface {
	Insert(ctx context.Context, m Membership) error
	Delete(ctx context.Context, spaceID, id string) error
	ListBySpace(ctx context.Context, spaceID string) ([]Membership, error)
}

type Service struct {
	roles   RoleRepo
	members MembershipRepo
	userOK  func(ctx context.Context, id string) error
	tx      app.Tx
	clock   app.Clock
	ids     app.IDGenerator
	outbox  app.OutboxAppender
	hooks   app.HookRegistry
}

func NewService(roles RoleRepo, members MembershipRepo, userOK func(ctx context.Context, id string) error, tx app.Tx, clock app.Clock, ids app.IDGenerator, outbox app.OutboxAppender, hooks app.HookRegistry) *Service {
	return &Service{roles: roles, members: members, userOK: userOK, tx: tx, clock: clock, ids: ids, outbox: outbox, hooks: hooks}
}

type RoleCmd struct {
	SpaceID string
	ID      string // empty on create
	Name    string
	Rules   []rbac.Rule
}

func (s *Service) CreateRole(ctx context.Context, cmd RoleCmd) (rbac.Role, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookRoleCreate, cmd)
	if err != nil {
		return rbac.Role{}, err
	}
	cmd = mutated.(RoleCmd)
	now := s.clock.Now()
	r := rbac.Role{ID: s.ids.NewID(), SpaceID: cmd.SpaceID, Name: cmd.Name, Rules: cmd.Rules, CreatedAt: now, UpdatedAt: now}
	if err := r.Validate(); err != nil {
		return rbac.Role{}, err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.roles.Insert(ctx, r); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.RoleCreated{Space: r.SpaceID, ID: r.ID})
	})
	if err != nil {
		return rbac.Role{}, err
	}
	s.hooks.RunAfter(ctx, app.HookRoleCreate, r)
	return r, nil
}

func (s *Service) UpdateRole(ctx context.Context, cmd RoleCmd) (rbac.Role, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookRoleUpdate, cmd)
	if err != nil {
		return rbac.Role{}, err
	}
	cmd = mutated.(RoleCmd)
	var r rbac.Role
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		r, err = s.roles.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		r.Name = cmd.Name
		r.Rules = cmd.Rules
		r.UpdatedAt = s.clock.Now()
		if err := r.Validate(); err != nil {
			return err
		}
		if err := s.roles.Update(ctx, r); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.RoleUpdated{Space: r.SpaceID, ID: r.ID})
	})
	if err != nil {
		return rbac.Role{}, err
	}
	s.hooks.RunAfter(ctx, app.HookRoleUpdate, r)
	return r, nil
}

func (s *Service) DeleteRole(ctx context.Context, spaceID, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookRoleDelete, id)
	if err != nil {
		return err
	}
	id = mutated.(string)
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		n, err := s.roles.CountMemberships(ctx, spaceID, id)
		if err != nil {
			return err
		}
		if n > 0 {
			return domain.ErrConflict
		}
		if err := s.roles.Delete(ctx, spaceID, id); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.RoleDeleted{Space: spaceID, ID: id})
	})
	if err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookRoleDelete, id)
	return nil
}

func (s *Service) GetRole(ctx context.Context, spaceID, id string) (rbac.Role, error) {
	return s.roles.Get(ctx, spaceID, id)
}

func (s *Service) ListRoles(ctx context.Context, spaceID string) ([]rbac.Role, error) {
	return s.roles.List(ctx, spaceID)
}

type AddMemberCmd struct {
	SpaceID string
	UserID  string
	RoleID  string
}

func (s *Service) AddMember(ctx context.Context, cmd AddMemberCmd) (Membership, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookMembershipCreate, cmd)
	if err != nil {
		return Membership{}, err
	}
	cmd = mutated.(AddMemberCmd)
	m := Membership{ID: s.ids.NewID(), SpaceID: cmd.SpaceID, UserID: cmd.UserID, RoleID: cmd.RoleID, CreatedAt: s.clock.Now()}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		// U16: role must exist in THIS space; cross-space ids fail the same
		// way as nonexistent ones.
		if _, err := s.roles.Get(ctx, cmd.SpaceID, cmd.RoleID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewValidation("role_id", "unknown role")
			}
			return err
		}
		if err := s.userOK(ctx, cmd.UserID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return domain.NewValidation("user_id", "unknown user")
			}
			return err
		}
		if err := s.members.Insert(ctx, m); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.MembershipCreated{Space: m.SpaceID, ID: m.ID, UserID: m.UserID, RoleID: m.RoleID})
	})
	if err != nil {
		return Membership{}, err
	}
	s.hooks.RunAfter(ctx, app.HookMembershipCreate, m)
	return m, nil
}

func (s *Service) RemoveMember(ctx context.Context, spaceID, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookMembershipDelete, id)
	if err != nil {
		return err
	}
	id = mutated.(string)
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.members.Delete(ctx, spaceID, id); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.MembershipDeleted{Space: spaceID, ID: id})
	})
	if err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookMembershipDelete, id)
	return nil
}

func (s *Service) ListMembers(ctx context.Context, spaceID string) ([]Membership, error) {
	return s.members.ListBySpace(ctx, spaceID)
}
