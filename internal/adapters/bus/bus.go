package bus

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"

	"github.com/sunzinet/edigo/internal/domain/event"
)

// TopicPrefix + event type is the bus topic; this naming is public contract
// for subscribers (and survives a swap to NATS unchanged).
const TopicPrefix = "edigo.events."

const (
	maxAttempts  = 5
	retryBackoff = 100 * time.Millisecond
)

type Handler func(ctx context.Context, env event.Envelope) error

// Bus is the in-process event bus: a Watermill GoChannel pub/sub with
// per-event-type subscriptions. Swapping GoChannel for NATS only touches
// this file. Subscribe before the forwarder starts — GoChannel does not
// retain messages published before a subscription exists.
type Bus struct {
	pubsub *gochannel.GoChannel
	log    *slog.Logger
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func New(log *slog.Logger) *Bus {
	ctx, cancel := context.WithCancel(context.Background())
	return &Bus{
		pubsub: gochannel.NewGoChannel(gochannel.Config{}, watermill.NopLogger{}),
		log:    log,
		ctx:    ctx,
		cancel: cancel,
	}
}

func (b *Bus) Publish(env event.Envelope) error {
	payload, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("bus: marshal envelope: %w", err)
	}
	msg := message.NewMessage(env.ID, payload)
	return b.pubsub.Publish(TopicPrefix+env.Type, msg)
}

// Subscribe registers a handler for one event type. Handler errors are
// retried up to maxAttempts; exhaustion drops the event with an ERROR log
// carrying its id and type (recoverable from the outbox table). Panics in
// handlers are recovered — one broken subscriber cannot kill the process.
func (b *Bus) Subscribe(eventType string, h Handler) error {
	msgs, err := b.pubsub.Subscribe(b.ctx, TopicPrefix+eventType)
	if err != nil {
		return fmt.Errorf("bus: subscribe %s: %w", eventType, err)
	}
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		for msg := range msgs {
			b.dispatch(msg, h)
			msg.Ack()
		}
	}()
	return nil
}

func (b *Bus) dispatch(msg *message.Message, h Handler) {
	var env event.Envelope
	if err := json.Unmarshal(msg.Payload, &env); err != nil {
		b.log.Error("bus: malformed envelope dropped", "message_id", msg.UUID, "err", err)
		return
	}
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err = b.handleSafely(h, env); err == nil {
			return
		}
		if attempt < maxAttempts {
			time.Sleep(time.Duration(attempt) * retryBackoff)
		}
	}
	b.log.Error("bus: event dropped after retries",
		"event_id", env.ID, "event_type", env.Type, "attempts", maxAttempts, "err", err)
}

func (b *Bus) handleSafely(h Handler, env event.Envelope) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("subscriber panic: %v", r)
		}
	}()
	return h(b.ctx, env)
}

// Close stops subscriptions and waits for in-flight handlers.
func (b *Bus) Close() error {
	err := b.pubsub.Close()
	b.cancel()
	b.wg.Wait()
	return err
}
