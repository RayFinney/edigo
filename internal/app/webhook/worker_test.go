package webhook

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sunzinet/edigo/internal/app/apptest"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

type fakeQueue struct {
	due       []ClaimedDelivery
	delivered []string
	failed    []struct {
		id   string
		dead bool
		err  string
	}
}

func (q *fakeQueue) ClaimDue(context.Context, int, time.Time, time.Duration) ([]ClaimedDelivery, error) {
	out := q.due
	q.due = nil
	return out, nil
}

func (q *fakeQueue) MarkDelivered(_ context.Context, id string, _ int, _ time.Time) error {
	q.delivered = append(q.delivered, id)
	return nil
}

func (q *fakeQueue) MarkFailed(_ context.Context, id string, _ int, lastError string, _ time.Time, dead bool, _ time.Time) error {
	q.failed = append(q.failed, struct {
		id   string
		dead bool
		err  string
	}{id, dead, lastError})
	return nil
}

type fakeSender struct {
	status int
	err    error
	sent   []webhook.Delivery
}

func (s *fakeSender) Send(_ context.Context, _, _ string, d webhook.Delivery) (int, error) {
	s.sent = append(s.sent, d)
	return s.status, s.err
}

type nopLog struct{}

func (nopLog) Warn(string, ...any)  {}
func (nopLog) Error(string, ...any) {}

func claimed(attempts int, disabled bool) ClaimedDelivery {
	return ClaimedDelivery{
		Delivery: webhook.Delivery{ID: "d1", SubscriptionID: "s1", Attempts: attempts, EventType: "story.published"},
		URL:      "https://x.example.com", Secret: "sec", Disabled: disabled,
	}
}

func TestWorkerDelivers(t *testing.T) {
	q := &fakeQueue{due: []ClaimedDelivery{claimed(0, false)}}
	w := NewWorker(q, &fakeSender{status: 204}, apptest.Clock{}, nopLog{}, time.Second)
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(q.delivered) != 1 || len(q.failed) != 0 {
		t.Fatalf("delivered=%v failed=%v", q.delivered, q.failed)
	}
}

func TestWorkerBackoffThenDead(t *testing.T) {
	// first failure → pending retry
	q := &fakeQueue{due: []ClaimedDelivery{claimed(0, false)}}
	w := NewWorker(q, &fakeSender{status: 500}, apptest.Clock{}, nopLog{}, time.Second)
	_ = w.Tick(context.Background())
	if len(q.failed) != 1 || q.failed[0].dead {
		t.Fatalf("first failure must retry: %+v", q.failed)
	}
	// fifth failure (attempts already 4) → still scheduled; sixth → dead
	q = &fakeQueue{due: []ClaimedDelivery{claimed(5, false)}}
	w = NewWorker(q, &fakeSender{err: errors.New("conn refused")}, apptest.Clock{}, nopLog{}, time.Second)
	_ = w.Tick(context.Background())
	if len(q.failed) != 1 || !q.failed[0].dead {
		t.Fatalf("exhausted attempts must go dead: %+v", q.failed)
	}
}

func TestWorkerDisabledSubscriptionGoesDead(t *testing.T) {
	q := &fakeQueue{due: []ClaimedDelivery{claimed(0, true)}}
	sender := &fakeSender{status: 200}
	w := NewWorker(q, sender, apptest.Clock{}, nopLog{}, time.Second)
	_ = w.Tick(context.Background())
	if len(sender.sent) != 0 {
		t.Fatal("disabled subscription must not be called")
	}
	if len(q.failed) != 1 || !q.failed[0].dead {
		t.Fatalf("disabled must mark dead: %+v", q.failed)
	}
}

type fakeSubs struct{ subs []webhook.Subscription }

func (f fakeSubs) Insert(context.Context, webhook.Subscription) error { return nil }
func (f fakeSubs) Update(context.Context, webhook.Subscription) error { return nil }
func (f fakeSubs) Delete(context.Context, string, string) error       { return nil }
func (f fakeSubs) Get(context.Context, string, string) (webhook.Subscription, error) {
	return webhook.Subscription{}, nil
}
func (f fakeSubs) List(context.Context, string) ([]webhook.Subscription, error) { return nil, nil }
func (f fakeSubs) CountBySpace(context.Context, string) (int, error)            { return 0, nil }
func (f fakeSubs) ListEnabledForEvent(context.Context, string, string) ([]webhook.Subscription, error) {
	return f.subs, nil
}

type fakeEnqueue struct{ rows []webhook.Delivery }

func (f *fakeEnqueue) Enqueue(_ context.Context, d webhook.Delivery) error {
	f.rows = append(f.rows, d)
	return nil
}

func TestEnqueueSubscriber(t *testing.T) {
	sink := &fakeEnqueue{}
	handler := NewEnqueueSubscriber(fakeSubs{subs: []webhook.Subscription{{ID: "s1"}, {ID: "s2"}}}, sink, &apptest.IDGen{}, apptest.Clock{})

	// space-less envelope enqueues nothing (W16)
	if err := handler(context.Background(), event.Envelope{Type: "user.created"}); err != nil {
		t.Fatal(err)
	}
	if len(sink.rows) != 0 {
		t.Fatal("space-less event must not enqueue")
	}
	// matching event fans out per subscription
	if err := handler(context.Background(), event.Envelope{ID: "e1", SpaceID: "sp", Type: "story.published"}); err != nil {
		t.Fatal(err)
	}
	if len(sink.rows) != 2 || sink.rows[0].EventID != "e1" || sink.rows[0].Status != webhook.StatusPending {
		t.Fatalf("rows: %+v", sink.rows)
	}
}
