package bus

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sunzinet/edigo/internal/domain/event"
)

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func envelope(t *testing.T, id string) event.Envelope {
	t.Helper()
	payload, err := json.Marshal(event.SpaceCreated{Space: "sp-1", Slug: "web"})
	if err != nil {
		t.Fatal(err)
	}
	return event.Envelope{
		ID: id, Type: "space.created", SpaceID: "sp-1", EntityID: "sp-1",
		OccurredAt: time.Date(2026, 6, 9, 12, 0, 0, 0, time.UTC), Payload: payload,
	}
}

func TestPublishSubscribeRoundTrip(t *testing.T) {
	b := New(discardLog())
	defer b.Close()

	got := make(chan event.Envelope, 1)
	if err := b.Subscribe("space.created", func(_ context.Context, env event.Envelope) error {
		got <- env
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := envelope(t, "ev-1")
	if err := b.Publish(want); err != nil {
		t.Fatal(err)
	}
	select {
	case env := <-got:
		if env.ID != want.ID || env.Type != want.Type || env.SpaceID != want.SpaceID || !env.OccurredAt.Equal(want.OccurredAt) {
			t.Fatalf("envelope did not round-trip: %+v", env)
		}
		var payload event.SpaceCreated
		if err := json.Unmarshal(env.Payload, &payload); err != nil || payload.Slug != "web" {
			t.Fatalf("payload did not round-trip: %s", env.Payload)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("event not delivered")
	}
}

func TestRetryThenDrop(t *testing.T) {
	b := New(discardLog())
	defer b.Close()

	var attempts atomic.Int32
	done := make(chan struct{}, 1)
	if err := b.Subscribe("space.created", func(context.Context, event.Envelope) error {
		if attempts.Add(1) == maxAttempts {
			done <- struct{}{}
		}
		return errors.New("always failing")
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.Publish(envelope(t, "ev-retry")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("expected %d attempts, got %d", maxAttempts, attempts.Load())
	}
	// give a possible extra attempt time to happen, then assert the cap
	time.Sleep(200 * time.Millisecond)
	if got := attempts.Load(); got != maxAttempts {
		t.Fatalf("expected exactly %d attempts, got %d", maxAttempts, got)
	}
}

func TestSubscriberPanicIsContained(t *testing.T) {
	b := New(discardLog())
	defer b.Close()

	var panics atomic.Int32
	survived := make(chan event.Envelope, 1)
	if err := b.Subscribe("space.created", func(_ context.Context, env event.Envelope) error {
		// delivery order between the two publishes is not guaranteed —
		// panic behavior is keyed to the envelope, not call order
		if env.ID == "ev-panic" {
			panics.Add(1)
			panic("subscriber bug")
		}
		survived <- env
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// this event panics through all attempts and is dropped…
	if err := b.Publish(envelope(t, "ev-panic")); err != nil {
		t.Fatal(err)
	}
	// …while this one must still be delivered: the process survived
	if err := b.Publish(envelope(t, "ev-after")); err != nil {
		t.Fatal(err)
	}
	select {
	case env := <-survived:
		if env.ID != "ev-after" {
			t.Fatalf("unexpected envelope %s", env.ID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("bus did not survive subscriber panic")
	}
	// the panicking envelope was retried, capped, and dropped
	deadline := time.Now().Add(10 * time.Second)
	for panics.Load() < maxAttempts && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if got := panics.Load(); got != maxAttempts {
		t.Fatalf("expected %d panic attempts, got %d", maxAttempts, got)
	}
}
