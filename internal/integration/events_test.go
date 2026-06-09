package integration

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/sunzinet/edigo/internal/adapters/bus"
	"github.com/sunzinet/edigo/internal/adapters/postgres"
	"github.com/sunzinet/edigo/internal/adapters/system"
	"github.com/sunzinet/edigo/internal/domain/event"
)

// eventStack provisions the event-side components against the test database
// without the HTTP server: bus + outbox + (optional) forwarder.
type eventStack struct {
	tm     *postgres.TxManager
	outbox *postgres.Outbox
	bus    *bus.Bus
}

func newEventStack(t *testing.T) *eventStack {
	t.Helper()
	if testing.Short() {
		t.Skip("integration tests skipped in -short mode")
	}
	url := os.Getenv("EDIGO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("EDIGO_TEST_DATABASE_URL not set; skipping integration test")
	}
	if err := postgres.Migrate(url); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := postgres.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(), `TRUNCATE outbox`); err != nil {
		t.Fatalf("truncate outbox: %v", err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm := postgres.NewTxManager(pool)
	b := bus.New(log)
	t.Cleanup(func() { b.Close() })
	return &eventStack{
		tm:     tm,
		outbox: postgres.NewOutbox(tm, &system.IDGen{}, system.Clock{}),
		bus:    b,
	}
}

func (s *eventStack) startForwarder(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	go bus.NewForwarder(s.outbox, s.tm, system.Clock{}, s.bus, log).Run(ctx)
}

const testSpaceUUID = "0197a3a3-0000-7000-8000-000000000001"

func TestOutboxDeliversCommittedEvents(t *testing.T) {
	s := newEventStack(t)
	got := make(chan event.Envelope, 1)
	if err := s.bus.Subscribe("space.created", func(_ context.Context, env event.Envelope) error {
		got <- env
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.startForwarder(t)

	err := s.tm.WithinTx(context.Background(), func(ctx context.Context) error {
		return s.outbox.Append(ctx, event.SpaceCreated{Space: testSpaceUUID, Slug: "committed"})
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case env := <-got:
		if env.SpaceID != testSpaceUUID || env.Type != "space.created" {
			t.Fatalf("unexpected envelope %+v", env)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("committed event was not delivered")
	}
}

func TestOutboxRollbackMeansNoEvent(t *testing.T) {
	s := newEventStack(t)
	got := make(chan event.Envelope, 1)
	if err := s.bus.Subscribe("space.created", func(_ context.Context, env event.Envelope) error {
		got <- env
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	s.startForwarder(t)

	// the use case fails after the outbox append → the whole tx rolls back
	boom := errors.New("boom")
	err := s.tm.WithinTx(context.Background(), func(ctx context.Context) error {
		if err := s.outbox.Append(ctx, event.SpaceCreated{Space: testSpaceUUID, Slug: "phantom"}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	select {
	case env := <-got:
		t.Fatalf("phantom event delivered: %+v", env)
	case <-time.After(2 * time.Second):
		// silence is success
	}
}

func TestOutboxRestartSafety(t *testing.T) {
	s := newEventStack(t)
	// commit an event while NO forwarder is running
	err := s.tm.WithinTx(context.Background(), func(ctx context.Context) error {
		return s.outbox.Append(ctx, event.SpaceCreated{Space: testSpaceUUID, Slug: "survivor"})
	})
	if err != nil {
		t.Fatal(err)
	}

	got := make(chan event.Envelope, 1)
	if err := s.bus.Subscribe("space.created", func(_ context.Context, env event.Envelope) error {
		got <- env
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// a fresh forwarder instance picks the row up
	s.startForwarder(t)
	select {
	case <-got:
	case <-time.After(10 * time.Second):
		t.Fatal("pending outbox row was not picked up by a new forwarder")
	}
}

// TestEndToEndEventFlow drives the full HTTP stack and observes the audit
// path: API write → outbox → forwarder → bus subscriber.
func TestEndToEndEventFlow(t *testing.T) {
	srv, b := newServerWithBus(t)
	got := make(chan event.Envelope, 8)
	if err := b.Subscribe("story.created", func(_ context.Context, env event.Envelope) error {
		got <- env
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	spaceID := setupContentSpace(t, srv, "events-space")
	pageType := contentTypeID(t, srv, spaceID, "page")
	storyID := createStory(t, srv, spaceID, "evt", nil, pageType, map[string]any{"title": "x"})

	select {
	case env := <-got:
		if env.SpaceID != spaceID || env.EntityID != storyID {
			t.Fatalf("unexpected envelope %+v", env)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("story.created never reached the subscriber")
	}
}
