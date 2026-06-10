package postgres

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	appwebhook "github.com/sunzinet/edigo/internal/app/webhook"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

type WebhookRepo struct {
	tm *TxManager
}

func NewWebhookRepo(tm *TxManager) *WebhookRepo { return &WebhookRepo{tm: tm} }

const subColumns = `id, space_id, name, url, event_types, secret, disabled, created_at, updated_at`

func scanSub(row interface{ Scan(...any) error }) (webhook.Subscription, error) {
	var s webhook.Subscription
	if err := row.Scan(&s.ID, &s.SpaceID, &s.Name, &s.URL, &s.EventTypes, &s.Secret, &s.Disabled, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return webhook.Subscription{}, mapError(err)
	}
	return s, nil
}

func (r *WebhookRepo) Insert(ctx context.Context, s webhook.Subscription) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO webhook_subscriptions (id, space_id, name, url, event_types, secret, disabled, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		s.ID, s.SpaceID, s.Name, s.URL, s.EventTypes, s.Secret, s.Disabled, s.CreatedAt, s.UpdatedAt)
	return mapError(err)
}

func (r *WebhookRepo) Update(ctx context.Context, s webhook.Subscription) error {
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE webhook_subscriptions SET name = $3, url = $4, event_types = $5, secret = $6, disabled = $7, updated_at = $8
		WHERE id = $1 AND space_id = $2`,
		s.ID, s.SpaceID, s.Name, s.URL, s.EventTypes, s.Secret, s.Disabled, s.UpdatedAt)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *WebhookRepo) Delete(ctx context.Context, spaceID, id string) error {
	tag, err := r.tm.DB(ctx).Exec(ctx,
		`DELETE FROM webhook_subscriptions WHERE id = $1 AND space_id = $2`, id, spaceID)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *WebhookRepo) Get(ctx context.Context, spaceID, id string) (webhook.Subscription, error) {
	return scanSub(r.tm.DB(ctx).QueryRow(ctx,
		`SELECT `+subColumns+` FROM webhook_subscriptions WHERE id = $1 AND space_id = $2`, id, spaceID))
}

func (r *WebhookRepo) List(ctx context.Context, spaceID string) ([]webhook.Subscription, error) {
	rows, err := r.tm.DB(ctx).Query(ctx,
		`SELECT `+subColumns+` FROM webhook_subscriptions WHERE space_id = $1 ORDER BY name`, spaceID)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []webhook.Subscription
	for rows.Next() {
		s, err := scanSub(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *WebhookRepo) CountBySpace(ctx context.Context, spaceID string) (int, error) {
	var n int
	err := r.tm.DB(ctx).QueryRow(ctx,
		`SELECT count(*) FROM webhook_subscriptions WHERE space_id = $1`, spaceID).Scan(&n)
	if err != nil {
		return 0, mapError(err)
	}
	return n, nil
}

func (r *WebhookRepo) ListEnabledForEvent(ctx context.Context, spaceID, eventType string) ([]webhook.Subscription, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT `+subColumns+` FROM webhook_subscriptions
		WHERE space_id = $1 AND disabled = false AND $2 = ANY(event_types)`, spaceID, eventType)
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []webhook.Subscription
	for rows.Next() {
		s, err := scanSub(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// --- deliveries ---

const whDeliveryColumns = `d.id, d.subscription_id, d.event_id, d.event_type, d.payload, d.status,
	d.attempts, d.next_attempt_at, d.last_error, d.response_status, d.created_at, d.updated_at`

func scanDelivery(row interface{ Scan(...any) error }) (webhook.Delivery, error) {
	var d webhook.Delivery
	if err := row.Scan(&d.ID, &d.SubscriptionID, &d.EventID, &d.EventType, &d.Payload, &d.Status,
		&d.Attempts, &d.NextAttemptAt, &d.LastError, &d.ResponseStatus, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return webhook.Delivery{}, mapError(err)
	}
	return d, nil
}

func (r *WebhookRepo) Enqueue(ctx context.Context, d webhook.Delivery) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		INSERT INTO webhook_deliveries (id, subscription_id, event_id, event_type, payload, status,
		                                attempts, next_attempt_at, last_error, response_status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		d.ID, d.SubscriptionID, d.EventID, d.EventType, d.Payload, d.Status,
		d.Attempts, d.NextAttemptAt, d.LastError, d.ResponseStatus, d.CreatedAt, d.UpdatedAt)
	return mapError(err)
}

// ListBySubscription joins through the subscription with the path space —
// cross-tenant delivery ids fail uniformly (W15).
func (r *WebhookRepo) ListBySubscription(ctx context.Context, spaceID, subscriptionID string, page, perPage int) ([]webhook.Delivery, int, error) {
	var total int
	if err := r.tm.DB(ctx).QueryRow(ctx, `
		SELECT count(*) FROM webhook_deliveries d
		JOIN webhook_subscriptions s ON s.id = d.subscription_id
		WHERE d.subscription_id = $1 AND s.space_id = $2`, subscriptionID, spaceID).Scan(&total); err != nil {
		return nil, 0, mapError(err)
	}
	rows, err := r.tm.DB(ctx).Query(ctx, `
		SELECT `+whDeliveryColumns+` FROM webhook_deliveries d
		JOIN webhook_subscriptions s ON s.id = d.subscription_id
		WHERE d.subscription_id = $1 AND s.space_id = $2
		ORDER BY d.created_at DESC, d.id DESC
		LIMIT $3 OFFSET $4`, subscriptionID, spaceID, perPage, (page-1)*perPage)
	if err != nil {
		return nil, 0, mapError(err)
	}
	defer rows.Close()
	var out []webhook.Delivery
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, d)
	}
	return out, total, rows.Err()
}

func (r *WebhookRepo) Redeliver(ctx context.Context, spaceID, deliveryID string, now time.Time) error {
	tag, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE webhook_deliveries d
		SET status = 'pending', attempts = 0, next_attempt_at = $3, last_error = '', updated_at = $3
		FROM webhook_subscriptions s
		WHERE d.id = $1 AND d.subscription_id = s.id AND s.space_id = $2
		  AND d.status IN ('delivered', 'dead')`,
		deliveryID, spaceID, now)
	if err != nil {
		return mapError(err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ClaimDue claims due pending rows plus stuck inflight rows (reclaim window
// must exceed worst-case batch wall time, W9) and returns them with their
// subscription's current url/secret/disabled state (send-time reads, W13).
func (r *WebhookRepo) ClaimDue(ctx context.Context, limit int, now time.Time, reclaimAfter time.Duration) ([]appwebhook.ClaimedDelivery, error) {
	rows, err := r.tm.DB(ctx).Query(ctx, `
		WITH claimed AS (
			SELECT id FROM webhook_deliveries
			WHERE (status = 'pending' AND next_attempt_at <= $2)
			   OR (status = 'inflight' AND updated_at <= $3)
			ORDER BY next_attempt_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE webhook_deliveries d
		SET status = 'inflight', updated_at = $2
		FROM claimed, webhook_subscriptions s
		WHERE d.id = claimed.id AND s.id = d.subscription_id
		RETURNING `+whDeliveryColumns+`, s.url, s.secret, s.disabled`,
		limit, now, now.Add(-reclaimAfter))
	if err != nil {
		return nil, mapError(err)
	}
	defer rows.Close()
	var out []appwebhook.ClaimedDelivery
	for rows.Next() {
		var c appwebhook.ClaimedDelivery
		d := &c.Delivery
		if err := rows.Scan(&d.ID, &d.SubscriptionID, &d.EventID, &d.EventType, &d.Payload, &d.Status,
			&d.Attempts, &d.NextAttemptAt, &d.LastError, &d.ResponseStatus, &d.CreatedAt, &d.UpdatedAt,
			&c.URL, &c.Secret, &c.Disabled); err != nil {
			return nil, mapError(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// MarkDelivered / MarkFailed are CAS updates (W9): a row reclaimed by a
// newer worker pass cannot be stomped by a late writer.
func (r *WebhookRepo) MarkDelivered(ctx context.Context, id string, responseStatus int, now time.Time) error {
	_, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE webhook_deliveries
		SET status = 'delivered', attempts = attempts + 1, response_status = $2, last_error = '', updated_at = $3
		WHERE id = $1 AND status = 'inflight'`, id, responseStatus, now)
	return mapError(err)
}

func (r *WebhookRepo) MarkFailed(ctx context.Context, id string, responseStatus int, lastError string, nextAttempt time.Time, dead bool, now time.Time) error {
	status := webhook.StatusPending
	if dead {
		status = webhook.StatusDead
	}
	_, err := r.tm.DB(ctx).Exec(ctx, `
		UPDATE webhook_deliveries
		SET status = $2, attempts = attempts + 1, response_status = $3, last_error = $4, next_attempt_at = $5, updated_at = $6
		WHERE id = $1 AND status = 'inflight'`,
		id, status, responseStatus, sanitizeError(lastError), nextAttempt, now)
	return mapError(err)
}

// sanitizeError truncates to 1 KiB (on a rune boundary) and strips control
// characters before receiver-controlled bytes are persisted (W24).
func sanitizeError(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if len(s) > 1024 {
		cut := 1024
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	return s
}
