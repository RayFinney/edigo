package webhook

import (
	"context"
	"time"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

// ClaimedDelivery is a due delivery joined with its subscription's
// CURRENT url/secret/disabled state (send-time reads, W13).
type ClaimedDelivery struct {
	Delivery webhook.Delivery
	URL      string
	Secret   string
	Disabled bool
}

type DeliveryQueue interface {
	ClaimDue(ctx context.Context, limit int, now time.Time, reclaimAfter time.Duration) ([]ClaimedDelivery, error)
	MarkDelivered(ctx context.Context, id string, responseStatus int, now time.Time) error
	MarkFailed(ctx context.Context, id string, responseStatus int, lastError string, nextAttempt time.Time, dead bool, now time.Time) error
}

// Sender performs the actual signed HTTP POST (adapter; keeps net/http out
// of the app layer).
type Sender interface {
	Send(ctx context.Context, url, secret string, d webhook.Delivery) (status int, err error)
}

type WorkerLogger interface {
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

// Worker drains the delivery queue. Reclaim window must exceed worst-case
// batch wall time (W9): batch 20 × 10s timeout < 5 min.
type Worker struct {
	queue    DeliveryQueue
	sender   Sender
	clock    app.Clock
	log      WorkerLogger
	interval time.Duration
	batch    int
	reclaim  time.Duration
}

func NewWorker(queue DeliveryQueue, sender Sender, clock app.Clock, log WorkerLogger, interval time.Duration) *Worker {
	return &Worker{queue: queue, sender: sender, clock: clock, log: log,
		interval: interval, batch: 20, reclaim: 5 * time.Minute}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := w.Tick(ctx); err != nil && ctx.Err() == nil {
				w.log.Error("webhook worker: tick failed", "err", err)
			}
		}
	}
}

// Tick claims one batch and processes it (exported for tests).
func (w *Worker) Tick(ctx context.Context) error {
	claimed, err := w.queue.ClaimDue(ctx, w.batch, w.clock.Now(), w.reclaim)
	if err != nil {
		return err
	}
	for _, c := range claimed {
		w.process(ctx, c)
	}
	return nil
}

func (w *Worker) process(ctx context.Context, c ClaimedDelivery) {
	now := w.clock.Now()
	if c.Disabled {
		_ = w.queue.MarkFailed(ctx, c.Delivery.ID, 0, "subscription disabled", now, true, now)
		return
	}
	status, err := w.sender.Send(ctx, c.URL, c.Secret, c.Delivery)
	if err == nil && status >= 200 && status < 300 {
		if mErr := w.queue.MarkDelivered(ctx, c.Delivery.ID, status, now); mErr != nil {
			w.log.Error("webhook worker: mark delivered failed", "delivery_id", c.Delivery.ID, "err", mErr)
		}
		return
	}
	errMsg := "unexpected response status"
	if err != nil {
		errMsg = err.Error()
	}
	wait, dead := webhook.Backoff(c.Delivery.Attempts + 1)
	next := now.Add(wait)
	if mErr := w.queue.MarkFailed(ctx, c.Delivery.ID, status, errMsg, next, dead, now); mErr != nil {
		w.log.Error("webhook worker: mark failed failed", "delivery_id", c.Delivery.ID, "err", mErr)
	}
	// W13: never log secrets/signatures — ids and status only.
	w.log.Warn("webhook delivery failed",
		"delivery_id", c.Delivery.ID, "subscription_id", c.Delivery.SubscriptionID,
		"attempt", c.Delivery.Attempts+1, "status", status, "dead", dead)
}
