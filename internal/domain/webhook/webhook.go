// Package webhook holds the async (subscription/delivery) and sync
// (remote hook) extension aggregates.
package webhook

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/event"
)

// Caps (W7, W19).
const (
	MaxEnabledHooksPerPoint  = 5
	MaxSubscriptionsPerSpace = 20
)

type Subscription struct {
	ID         string
	SpaceID    string
	Name       string
	URL        string
	EventTypes []string
	// Secret is stored plaintext (HMAC signing needs the raw value, W13 —
	// accepted risk). Returned exactly once; never in DTOs, logs, events.
	Secret    string
	Disabled  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (s *Subscription) Validate(allowHTTP bool) error {
	v := &domain.ValidationError{}
	if strings.TrimSpace(s.Name) == "" || len(s.Name) > 100 {
		v.Add("name", "must be 1-100 characters")
	}
	validateURLInto(v, "url", s.URL, allowHTTP)
	if len(s.EventTypes) == 0 {
		v.Add("event_types", "at least one event type is required")
	}
	seen := map[string]bool{}
	for _, et := range s.EventTypes {
		if !slices.Contains(event.SpaceScopedTypes, et) {
			v.Add("event_types", et+" is not a deliverable event type")
		}
		if seen[et] {
			v.Add("event_types", "duplicate event type "+et)
		}
		seen[et] = true
	}
	if v.Empty() {
		return nil
	}
	return v
}

const (
	StatusPending   = "pending"
	StatusInflight  = "inflight"
	StatusDelivered = "delivered"
	StatusDead      = "dead"
)

type Delivery struct {
	ID             string
	SubscriptionID string
	EventID        string
	EventType      string
	Payload        []byte // the signed envelope JSON
	Status         string
	Attempts       int
	NextAttemptAt  time.Time
	LastError      string
	ResponseStatus int
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// BackoffSchedule: attempt N failure waits schedule[N-1]; exhaustion → dead.
var BackoffSchedule = []time.Duration{
	30 * time.Second, 2 * time.Minute, 10 * time.Minute, time.Hour, 6 * time.Hour,
}

// Backoff returns the wait after the given (1-based) failed attempt, or
// dead=true when the schedule is exhausted.
func Backoff(attempt int) (time.Duration, bool) {
	if attempt < 1 || attempt > len(BackoffSchedule) {
		return 0, true
	}
	return BackoffSchedule[attempt-1], false
}

const (
	FailureOpen   = "open"   // hook unreachable → continue (enrichment hooks)
	FailureClosed = "closed" // hook unreachable → veto (enforcement hooks)
)

type RemoteHook struct {
	ID        string
	SpaceID   string
	HookPoint string
	URL       string
	Secret    string // same hygiene as Subscription.Secret
	TimeoutMS int
	// FailureMode decides what an unreachable/erroring hook means.
	FailureMode string
	Position    int
	Disabled    bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AllowedHookPoints: the dispatchable subset of hook points. Values must
// match the app-layer hook name constants (cross-checked by an app test).
// Deliberately absent: every user/role/membership/space/token point
// (privilege-bearing) and asset.upload (its command carries an io.Reader
// body that must never cross a JSON boundary, W4).
var AllowedHookPoints = []string{
	"story.create", "story.update", "story.move", "story.delete",
	"story.publish", "story.unpublish",
	"contenttype.create", "contenttype.update", "contenttype.delete",
	"asset.update", "asset.delete",
	"assetfolder.create", "assetfolder.update", "assetfolder.delete",
}

func (h *RemoteHook) Validate(allowHTTP bool) error {
	v := &domain.ValidationError{}
	if !slices.Contains(AllowedHookPoints, h.HookPoint) {
		v.Add("hook_point", "is not a dispatchable hook point")
	}
	validateURLInto(v, "url", h.URL, allowHTTP)
	if h.TimeoutMS < 100 || h.TimeoutMS > 5000 {
		v.Add("timeout_ms", "must be between 100 and 5000")
	}
	if h.FailureMode != FailureOpen && h.FailureMode != FailureClosed {
		v.Add("failure_mode", "must be open or closed")
	}
	if v.Empty() {
		return nil
	}
	return v
}

func validateURLInto(v *domain.ValidationError, field, raw string, allowHTTP bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		v.Add(field, "must be a valid absolute URL")
		return
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !allowHTTP {
			v.Add(field, "must use https (set EDIGO_ALLOW_HTTP_WEBHOOKS for development)")
		}
	default:
		v.Add(field, "must use https")
	}
}
