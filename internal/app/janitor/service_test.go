package janitor

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	outboxBefore   time.Time
	deliveryBefore time.Time
	keep           int
	calls          []string
	failOutbox     bool
}

func (f *fakeStore) PurgeOutbox(_ context.Context, before time.Time) (int64, error) {
	f.calls = append(f.calls, "outbox")
	f.outboxBefore = before
	if f.failOutbox {
		return 0, errors.New("boom")
	}
	return 3, nil
}

func (f *fakeStore) PurgeDeliveries(_ context.Context, before time.Time) (int64, error) {
	f.calls = append(f.calls, "deliveries")
	f.deliveryBefore = before
	return 2, nil
}

func (f *fakeStore) PruneSaveVersions(_ context.Context, keep int) (int64, error) {
	f.calls = append(f.calls, "versions")
	f.keep = keep
	return 1, nil
}

type fakeClock struct{ now time.Time }

func (c fakeClock) Now() time.Time { return c.now }

type nopLog struct{}

func (nopLog) Info(string, ...any) {}
func (nopLog) Warn(string, ...any) {}

func TestRunOnceCutoffsAndSkips(t *testing.T) {
	now := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	store := &fakeStore{}
	svc := NewService(store, fakeClock{now}, nopLog{}, Config{
		OutboxAge:   7 * 24 * time.Hour,
		DeliveryAge: 30 * 24 * time.Hour,
		KeepSaves:   50,
	})
	svc.RunOnce(context.Background())

	if !store.outboxBefore.Equal(now.AddDate(0, 0, -7)) {
		t.Fatalf("outbox cutoff %v", store.outboxBefore)
	}
	if !store.deliveryBefore.Equal(now.AddDate(0, 0, -30)) {
		t.Fatalf("delivery cutoff %v", store.deliveryBefore)
	}
	if store.keep != 50 {
		t.Fatalf("keep %d", store.keep)
	}

	// zero windows skip that prune type entirely (R7)
	store2 := &fakeStore{}
	NewService(store2, fakeClock{now}, nopLog{}, Config{}).RunOnce(context.Background())
	if len(store2.calls) != 0 {
		t.Fatalf("all-zero config must skip everything, ran %v", store2.calls)
	}
}

func TestRunOnceFailOpen(t *testing.T) {
	store := &fakeStore{failOutbox: true}
	svc := NewService(store, fakeClock{time.Now()}, nopLog{}, Config{
		OutboxAge: time.Hour, DeliveryAge: time.Hour, KeepSaves: 1,
	})
	svc.RunOnce(context.Background())
	// outbox failure must not abort the remaining prune types
	if len(store.calls) != 3 {
		t.Fatalf("expected all three prune types to run, got %v", store.calls)
	}
}
