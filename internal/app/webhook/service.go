// Package webhook implements subscription, delivery, and remote-hook
// management use cases.
package webhook

import (
	"context"
	"encoding/hex"
	"io"
	"time"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

type SubscriptionRepo interface {
	Insert(ctx context.Context, s webhook.Subscription) error
	Update(ctx context.Context, s webhook.Subscription) error
	Delete(ctx context.Context, spaceID, id string) error
	Get(ctx context.Context, spaceID, id string) (webhook.Subscription, error)
	List(ctx context.Context, spaceID string) ([]webhook.Subscription, error)
	CountBySpace(ctx context.Context, spaceID string) (int, error)
	// ListEnabledForEvent backs the enqueue subscriber.
	ListEnabledForEvent(ctx context.Context, spaceID, eventType string) ([]webhook.Subscription, error)
}

type DeliveryRepo interface {
	Enqueue(ctx context.Context, d webhook.Delivery) error
	// ListBySubscription is space-scoped via the subscription join (W15).
	ListBySubscription(ctx context.Context, spaceID, subscriptionID string, page, perPage int) ([]webhook.Delivery, int, error)
	// Redeliver resets a delivered/failed/dead row to pending (space-scoped).
	Redeliver(ctx context.Context, spaceID, deliveryID string, now time.Time) error
}

type RemoteHookRepo interface {
	Insert(ctx context.Context, h webhook.RemoteHook) error
	Update(ctx context.Context, h webhook.RemoteHook) error
	Delete(ctx context.Context, spaceID, id string) error
	Get(ctx context.Context, spaceID, id string) (webhook.RemoteHook, error)
	List(ctx context.Context, spaceID string) ([]webhook.RemoteHook, error)
	CountEnabled(ctx context.Context, spaceID, hookPoint string) (int, error)
}

type Service struct {
	subs       SubscriptionRepo
	deliveries DeliveryRepo
	remote     RemoteHookRepo
	tx         app.Tx
	clock      app.Clock
	ids        app.IDGenerator
	outbox     app.OutboxAppender
	hooks      app.HookRegistry
	rand       io.Reader
	allowHTTP  bool
}

func NewService(subs SubscriptionRepo, deliveries DeliveryRepo, remote RemoteHookRepo, tx app.Tx, clock app.Clock, ids app.IDGenerator, outbox app.OutboxAppender, hooks app.HookRegistry, rand io.Reader, allowHTTP bool) *Service {
	return &Service{subs: subs, deliveries: deliveries, remote: remote, tx: tx, clock: clock, ids: ids, outbox: outbox, hooks: hooks, rand: rand, allowHTTP: allowHTTP}
}

func (s *Service) newSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := io.ReadFull(s.rand, b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type SubscriptionCmd struct {
	SpaceID      string
	ID           string // empty on create
	Name         string
	URL          string
	EventTypes   []string
	Disabled     bool
	RotateSecret bool // update only: returns a fresh secret once
}

// CreateSubscription returns the subscription and its secret — the only
// time the secret ever leaves the system (W13).
func (s *Service) CreateSubscription(ctx context.Context, cmd SubscriptionCmd) (webhook.Subscription, string, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookWebhookCreate, cmd)
	if err != nil {
		return webhook.Subscription{}, "", err
	}
	cmd = mutated.(SubscriptionCmd)
	secret, err := s.newSecret()
	if err != nil {
		return webhook.Subscription{}, "", err
	}
	now := s.clock.Now()
	sub := webhook.Subscription{
		ID: s.ids.NewID(), SpaceID: cmd.SpaceID, Name: cmd.Name, URL: cmd.URL,
		EventTypes: cmd.EventTypes, Secret: secret, Disabled: cmd.Disabled,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := sub.Validate(s.allowHTTP); err != nil {
		return webhook.Subscription{}, "", err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		n, err := s.subs.CountBySpace(ctx, cmd.SpaceID)
		if err != nil {
			return err
		}
		if n >= webhook.MaxSubscriptionsPerSpace {
			return domain.Validationf("subscriptions", "space limit of %d reached", webhook.MaxSubscriptionsPerSpace)
		}
		if err := s.subs.Insert(ctx, sub); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.WebhookCreated{Space: sub.SpaceID, ID: sub.ID})
	})
	if err != nil {
		return webhook.Subscription{}, "", err
	}
	after := sub
	after.Secret = ""
	s.hooks.RunAfter(ctx, app.HookWebhookCreate, after)
	return sub, secret, nil
}

// UpdateSubscription returns a fresh secret only when RotateSecret was set.
func (s *Service) UpdateSubscription(ctx context.Context, cmd SubscriptionCmd) (webhook.Subscription, string, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookWebhookUpdate, cmd)
	if err != nil {
		return webhook.Subscription{}, "", err
	}
	cmd = mutated.(SubscriptionCmd)

	var sub webhook.Subscription
	rotated := ""
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		sub, err = s.subs.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		sub.Name = cmd.Name
		sub.URL = cmd.URL
		sub.EventTypes = cmd.EventTypes
		sub.Disabled = cmd.Disabled
		if cmd.RotateSecret {
			if rotated, err = s.newSecret(); err != nil {
				return err
			}
			sub.Secret = rotated
		}
		sub.UpdatedAt = s.clock.Now()
		if err := sub.Validate(s.allowHTTP); err != nil {
			return err
		}
		if err := s.subs.Update(ctx, sub); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.WebhookUpdated{Space: sub.SpaceID, ID: sub.ID})
	})
	if err != nil {
		return webhook.Subscription{}, "", err
	}
	after := sub
	after.Secret = ""
	s.hooks.RunAfter(ctx, app.HookWebhookUpdate, after)
	return sub, rotated, nil
}

func (s *Service) DeleteSubscription(ctx context.Context, spaceID, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookWebhookDelete, id)
	if err != nil {
		return err
	}
	id = mutated.(string)
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.subs.Delete(ctx, spaceID, id); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.WebhookDeleted{Space: spaceID, ID: id})
	})
	if err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookWebhookDelete, id)
	return nil
}

func (s *Service) GetSubscription(ctx context.Context, spaceID, id string) (webhook.Subscription, error) {
	return s.subs.Get(ctx, spaceID, id)
}

func (s *Service) ListSubscriptions(ctx context.Context, spaceID string) ([]webhook.Subscription, error) {
	return s.subs.List(ctx, spaceID)
}

func (s *Service) ListDeliveries(ctx context.Context, spaceID, subscriptionID string, page, perPage int) ([]webhook.Delivery, int, error) {
	if page < 1 {
		return nil, 0, domain.NewValidation("page", "must be >= 1")
	}
	if perPage < 1 || perPage > 100 {
		return nil, 0, domain.NewValidation("per_page", "must be between 1 and 100")
	}
	return s.deliveries.ListBySubscription(ctx, spaceID, subscriptionID, page, perPage)
}

func (s *Service) Redeliver(ctx context.Context, spaceID, deliveryID string) error {
	return s.deliveries.Redeliver(ctx, spaceID, deliveryID, s.clock.Now())
}

type RemoteHookCmd struct {
	SpaceID      string
	ID           string // empty on create
	HookPoint    string
	URL          string
	TimeoutMS    int
	FailureMode  string
	Position     int
	Disabled     bool
	RotateSecret bool
}

func (s *Service) CreateRemoteHook(ctx context.Context, cmd RemoteHookCmd) (webhook.RemoteHook, string, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookRemoteHookCreate, cmd)
	if err != nil {
		return webhook.RemoteHook{}, "", err
	}
	cmd = mutated.(RemoteHookCmd)
	secret, err := s.newSecret()
	if err != nil {
		return webhook.RemoteHook{}, "", err
	}
	if cmd.TimeoutMS == 0 {
		cmd.TimeoutMS = 2000
	}
	now := s.clock.Now()
	h := webhook.RemoteHook{
		ID: s.ids.NewID(), SpaceID: cmd.SpaceID, HookPoint: cmd.HookPoint,
		URL: cmd.URL, Secret: secret, TimeoutMS: cmd.TimeoutMS,
		FailureMode: cmd.FailureMode, Position: cmd.Position, Disabled: cmd.Disabled,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := h.Validate(s.allowHTTP); err != nil {
		return webhook.RemoteHook{}, "", err
	}
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if !h.Disabled {
			if err := s.checkHookCap(ctx, h.SpaceID, h.HookPoint, 0); err != nil {
				return err
			}
		}
		if err := s.remote.Insert(ctx, h); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.RemoteHookCreated{Space: h.SpaceID, ID: h.ID})
	})
	if err != nil {
		return webhook.RemoteHook{}, "", err
	}
	after := h
	after.Secret = ""
	s.hooks.RunAfter(ctx, app.HookRemoteHookCreate, after)
	return h, secret, nil
}

func (s *Service) UpdateRemoteHook(ctx context.Context, cmd RemoteHookCmd) (webhook.RemoteHook, string, error) {
	mutated, err := s.hooks.RunBefore(ctx, app.HookRemoteHookUpdate, cmd)
	if err != nil {
		return webhook.RemoteHook{}, "", err
	}
	cmd = mutated.(RemoteHookCmd)

	var h webhook.RemoteHook
	rotated := ""
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		h, err = s.remote.Get(ctx, cmd.SpaceID, cmd.ID)
		if err != nil {
			return err
		}
		enabling := h.Disabled && !cmd.Disabled
		h.HookPoint = cmd.HookPoint
		h.URL = cmd.URL
		h.TimeoutMS = cmd.TimeoutMS
		h.FailureMode = cmd.FailureMode
		h.Position = cmd.Position
		h.Disabled = cmd.Disabled
		if cmd.RotateSecret {
			if rotated, err = s.newSecret(); err != nil {
				return err
			}
			h.Secret = rotated
		}
		h.UpdatedAt = s.clock.Now()
		if err := h.Validate(s.allowHTTP); err != nil {
			return err
		}
		if enabling {
			if err := s.checkHookCap(ctx, h.SpaceID, h.HookPoint, 0); err != nil {
				return err
			}
		}
		if err := s.remote.Update(ctx, h); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.RemoteHookUpdated{Space: h.SpaceID, ID: h.ID})
	})
	if err != nil {
		return webhook.RemoteHook{}, "", err
	}
	after := h
	after.Secret = ""
	s.hooks.RunAfter(ctx, app.HookRemoteHookUpdate, after)
	return h, rotated, nil
}

func (s *Service) DeleteRemoteHook(ctx context.Context, spaceID, id string) error {
	mutated, err := s.hooks.RunBefore(ctx, app.HookRemoteHookDelete, id)
	if err != nil {
		return err
	}
	id = mutated.(string)
	err = s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.remote.Delete(ctx, spaceID, id); err != nil {
			return err
		}
		return s.outbox.Append(ctx, event.RemoteHookDeleted{Space: spaceID, ID: id})
	})
	if err != nil {
		return err
	}
	s.hooks.RunAfter(ctx, app.HookRemoteHookDelete, id)
	return nil
}

func (s *Service) ListRemoteHooks(ctx context.Context, spaceID string) ([]webhook.RemoteHook, error) {
	return s.remote.List(ctx, spaceID)
}

// checkHookCap enforces the per-point latency budget cap (W7).
func (s *Service) checkHookCap(ctx context.Context, spaceID, hookPoint string, slack int) error {
	n, err := s.remote.CountEnabled(ctx, spaceID, hookPoint)
	if err != nil {
		return err
	}
	if n-slack >= webhook.MaxEnabledHooksPerPoint {
		return domain.Validationf("hook_point", "limit of %d enabled hooks per point reached", webhook.MaxEnabledHooksPerPoint)
	}
	return nil
}
