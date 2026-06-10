// Package user implements user management use cases (admin-driven) plus
// self-service password change.
package user

import (
	"context"
	"io"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/app/session"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/user"
)

type Repo interface {
	Insert(ctx context.Context, u user.User) error
	Update(ctx context.Context, u user.User) error
	UpdatePassword(ctx context.Context, id, hash string) error
	Delete(ctx context.Context, id string) error
	Get(ctx context.Context, id string) (user.User, error)
	GetByEmail(ctx context.Context, email string) (user.User, error)
	List(ctx context.Context, page, perPage int) ([]user.User, int, error)
}

type Sessions interface {
	DeleteAllForUser(ctx context.Context, userID, exceptID string) error
	Gate() *session.Gate
	Throttle() *session.Throttle
}

type Service struct {
	repo     Repo
	sessions Sessions
	tx       app.Tx
	clock    app.Clock
	ids      app.IDGenerator
	outbox   app.OutboxAppender
	hooks    app.HookRegistry
	rand     io.Reader
}

func NewService(repo Repo, sessions Sessions, tx app.Tx, clock app.Clock, ids app.IDGenerator, outbox app.OutboxAppender, hooks app.HookRegistry, rand io.Reader) *Service {
	return &Service{repo: repo, sessions: sessions, tx: tx, clock: clock, ids: ids, outbox: outbox, hooks: hooks, rand: rand}
}

type CreateCmd struct {
	Email    string
	Name     string
	Password string
	IsAdmin  bool
}

func (s *Service) Create(ctx context.Context, cmd CreateCmd) (user.User, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookUserCreate, cmd)
	if err != nil {
		return user.User{}, err
	}
	cmd = mutated.(CreateCmd)

	var hash string
	if err := s.sessions.Gate().Do(ctx, func() {
		hash, err = user.HashPassword(cmd.Password, s.rand)
	}); err != nil {
		return user.User{}, err
	}
	if err != nil {
		return user.User{}, err
	}
	now := s.clock.Now()
	u := user.User{
		ID: s.ids.NewID(), Email: user.NormalizeEmail(cmd.Email), Name: cmd.Name,
		PasswordHash: hash, IsAdmin: cmd.IsAdmin, CreatedAt: now, UpdatedAt: now,
	}
	if err := u.Validate(); err != nil {
		return user.User{}, err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.Insert(ctx, u); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.UserCreated{ID: u.ID})
	})
	if err != nil {
		return user.User{}, err
	}
	after := u
	after.PasswordHash = "" // observers never see the hash
	s.hooks.RunAfter(ctx, app.HookUserCreate, after)
	return u, nil
}

type UpdateCmd struct {
	ID       string
	Email    string
	Name     string
	IsAdmin  bool // settable only through this admin-guarded use case (U17)
	Disabled bool
}

func (s *Service) Update(ctx context.Context, cmd UpdateCmd) (user.User, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookUserUpdate, cmd)
	if err != nil {
		return user.User{}, err
	}
	cmd = mutated.(UpdateCmd)

	var u user.User
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		u, err = s.repo.Get(ctx, cmd.ID)
		if err != nil {
			return err
		}
		u.Email = user.NormalizeEmail(cmd.Email)
		u.Name = cmd.Name
		u.IsAdmin = cmd.IsAdmin
		now := s.clock.Now()
		if cmd.Disabled && u.DisabledAt == nil {
			u.DisabledAt = &now
		} else if !cmd.Disabled {
			u.DisabledAt = nil
		}
		u.UpdatedAt = now
		if err := u.Validate(); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, u); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.UserUpdated{ID: u.ID})
	})
	if err != nil {
		return user.User{}, err
	}
	after := u
	after.PasswordHash = ""
	s.hooks.RunAfter(ctx, app.HookUserUpdate, after)
	return u, nil
}

// SetPassword is the admin path; it kills ALL of the target's sessions —
// account-takeover recovery must evict the attacker too (U21).
func (s *Service) SetPassword(ctx context.Context, id, password string) error {
	var hash string
	var err error
	if gateErr := s.sessions.Gate().Do(ctx, func() {
		hash, err = user.HashPassword(password, s.rand)
	}); gateErr != nil {
		return gateErr
	}
	if err != nil {
		return err
	}
	if err := s.repo.UpdatePassword(ctx, id, hash); err != nil {
		return err
	}
	return s.sessions.DeleteAllForUser(ctx, id, "")
}

// ChangeOwnPassword verifies the current password (failures throttled
// under the user id, U22) and invalidates every other session.
func (s *Service) ChangeOwnPassword(ctx context.Context, userID, currentSessionID, current, newPassword string) error {
	key := session.UserFailKey(userID)
	if !s.sessions.Throttle().Allowed(key) {
		return domain.ErrTooManyRequests
	}
	u, err := s.repo.Get(ctx, userID)
	if err != nil {
		return err
	}
	var ok bool
	if len(current) <= user.MaxPasswordBytes {
		if err := s.sessions.Gate().Do(ctx, func() {
			ok = user.VerifyPassword(u.PasswordHash, current)
		}); err != nil {
			return err
		}
	}
	if !ok {
		s.sessions.Throttle().Fail(key)
		return domain.NewValidation("current_password", "is incorrect")
	}
	s.sessions.Throttle().Success(key)
	var hash string
	if gateErr := s.sessions.Gate().Do(ctx, func() {
		hash, err = user.HashPassword(newPassword, s.rand)
	}); gateErr != nil {
		return gateErr
	}
	if err != nil {
		return err
	}
	if err := s.repo.UpdatePassword(ctx, userID, hash); err != nil {
		return err
	}
	return s.sessions.DeleteAllForUser(ctx, userID, currentSessionID)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookUserDelete, id)
	if err != nil {
		return err
	}
	id = mutated.(string)
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		// sessions + memberships fall via FK CASCADE
		if err := s.repo.Delete(ctx, id); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.UserDeleted{ID: id})
	})
	if err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookUserDelete, id)
	return nil
}

func (s *Service) Get(ctx context.Context, id string) (user.User, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) List(ctx context.Context, page, perPage int) ([]user.User, int, error) {
	if page < 1 {
		return nil, 0, domain.NewValidation("page", "must be >= 1")
	}
	if perPage < 1 || perPage > 100 {
		return nil, 0, domain.NewValidation("per_page", "must be between 1 and 100")
	}
	return s.repo.List(ctx, page, perPage)
}
