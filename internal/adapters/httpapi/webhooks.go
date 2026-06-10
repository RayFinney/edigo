package httpapi

import (
	"net/http"
	"time"

	appwebhook "github.com/sunzinet/edigo/internal/app/webhook"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

// subscriptionDTO never carries the secret (W13); create/rotate responses
// add it via the wrapper below, exactly once.
type subscriptionDTO struct {
	ID         string    `json:"id"`
	SpaceID    string    `json:"space_id"`
	Name       string    `json:"name"`
	URL        string    `json:"url"`
	EventTypes []string  `json:"event_types"`
	Disabled   bool      `json:"disabled"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func toSubscriptionDTO(s webhook.Subscription) subscriptionDTO {
	return subscriptionDTO{ID: s.ID, SpaceID: s.SpaceID, Name: s.Name, URL: s.URL,
		EventTypes: s.EventTypes, Disabled: s.Disabled, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt}
}

type webhookHandlers struct {
	svc *appwebhook.Service
	log logger
}

type subscriptionBody struct {
	Name         string   `json:"name"`
	URL          string   `json:"url"`
	EventTypes   []string `json:"event_types"`
	Disabled     bool     `json:"disabled"`
	RotateSecret bool     `json:"rotate_secret"`
}

func (h *webhookHandlers) create(w http.ResponseWriter, r *http.Request) {
	var body subscriptionBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	sub, secret, err := h.svc.CreateSubscription(r.Context(), appwebhook.SubscriptionCmd{
		SpaceID: r.PathValue("spaceId"), Name: body.Name, URL: body.URL,
		EventTypes: body.EventTypes, Disabled: body.Disabled,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		subscriptionDTO
		Secret string `json:"secret"` // shown exactly once
	}{toSubscriptionDTO(sub), secret})
}

func (h *webhookHandlers) update(w http.ResponseWriter, r *http.Request) {
	var body subscriptionBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	sub, rotated, err := h.svc.UpdateSubscription(r.Context(), appwebhook.SubscriptionCmd{
		SpaceID: r.PathValue("spaceId"), ID: r.PathValue("webhookId"),
		Name: body.Name, URL: body.URL, EventTypes: body.EventTypes,
		Disabled: body.Disabled, RotateSecret: body.RotateSecret,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if rotated != "" {
		writeJSON(w, http.StatusOK, struct {
			subscriptionDTO
			Secret string `json:"secret"`
		}{toSubscriptionDTO(sub), rotated})
		return
	}
	writeJSON(w, http.StatusOK, toSubscriptionDTO(sub))
}

func (h *webhookHandlers) get(w http.ResponseWriter, r *http.Request) {
	sub, err := h.svc.GetSubscription(r.Context(), r.PathValue("spaceId"), r.PathValue("webhookId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toSubscriptionDTO(sub))
}

func (h *webhookHandlers) list(w http.ResponseWriter, r *http.Request) {
	subs, err := h.svc.ListSubscriptions(r.Context(), r.PathValue("spaceId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]subscriptionDTO, 0, len(subs))
	for _, s := range subs {
		out = append(out, toSubscriptionDTO(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": out})
}

func (h *webhookHandlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteSubscription(r.Context(), r.PathValue("spaceId"), r.PathValue("webhookId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// deliveryDTO excludes the payload blob (W18).
type deliveryDTO struct {
	ID             string    `json:"id"`
	EventID        string    `json:"event_id"`
	EventType      string    `json:"event_type"`
	Status         string    `json:"status"`
	Attempts       int       `json:"attempts"`
	NextAttemptAt  time.Time `json:"next_attempt_at"`
	LastError      string    `json:"last_error,omitempty"`
	ResponseStatus int       `json:"response_status,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (h *webhookHandlers) listDeliveries(w http.ResponseWriter, r *http.Request) {
	page, err := queryInt(r, "page", 1)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	perPage, err := queryInt(r, "per_page", 25)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	deliveries, total, err := h.svc.ListDeliveries(r.Context(), r.PathValue("spaceId"), r.PathValue("webhookId"), page, perPage)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]deliveryDTO, 0, len(deliveries))
	for _, d := range deliveries {
		out = append(out, deliveryDTO{ID: d.ID, EventID: d.EventID, EventType: d.EventType,
			Status: d.Status, Attempts: d.Attempts, NextAttemptAt: d.NextAttemptAt,
			LastError: d.LastError, ResponseStatus: d.ResponseStatus, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"deliveries": out, "total": total, "page": page, "per_page": perPage})
}

func (h *webhookHandlers) redeliver(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Redeliver(r.Context(), r.PathValue("spaceId"), r.PathValue("deliveryId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// --- remote hooks ---

type remoteHookDTO struct {
	ID          string    `json:"id"`
	SpaceID     string    `json:"space_id"`
	HookPoint   string    `json:"hook_point"`
	URL         string    `json:"url"`
	TimeoutMS   int       `json:"timeout_ms"`
	FailureMode string    `json:"failure_mode"`
	Position    int       `json:"position"`
	Disabled    bool      `json:"disabled"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func toRemoteHookDTO(h webhook.RemoteHook) remoteHookDTO {
	return remoteHookDTO{ID: h.ID, SpaceID: h.SpaceID, HookPoint: h.HookPoint, URL: h.URL,
		TimeoutMS: h.TimeoutMS, FailureMode: h.FailureMode, Position: h.Position,
		Disabled: h.Disabled, CreatedAt: h.CreatedAt, UpdatedAt: h.UpdatedAt}
}

type remoteHookBody struct {
	HookPoint    string `json:"hook_point"`
	URL          string `json:"url"`
	TimeoutMS    int    `json:"timeout_ms"`
	FailureMode  string `json:"failure_mode"`
	Position     int    `json:"position"`
	Disabled     bool   `json:"disabled"`
	RotateSecret bool   `json:"rotate_secret"`
}

func (h *webhookHandlers) createRemote(w http.ResponseWriter, r *http.Request) {
	var body remoteHookBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	rh, secret, err := h.svc.CreateRemoteHook(r.Context(), appwebhook.RemoteHookCmd{
		SpaceID: r.PathValue("spaceId"), HookPoint: body.HookPoint, URL: body.URL,
		TimeoutMS: body.TimeoutMS, FailureMode: body.FailureMode, Position: body.Position, Disabled: body.Disabled,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		remoteHookDTO
		Secret string `json:"secret"`
	}{toRemoteHookDTO(rh), secret})
}

func (h *webhookHandlers) updateRemote(w http.ResponseWriter, r *http.Request) {
	var body remoteHookBody
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	rh, rotated, err := h.svc.UpdateRemoteHook(r.Context(), appwebhook.RemoteHookCmd{
		SpaceID: r.PathValue("spaceId"), ID: r.PathValue("hookId"),
		HookPoint: body.HookPoint, URL: body.URL, TimeoutMS: body.TimeoutMS,
		FailureMode: body.FailureMode, Position: body.Position, Disabled: body.Disabled,
		RotateSecret: body.RotateSecret,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if rotated != "" {
		writeJSON(w, http.StatusOK, struct {
			remoteHookDTO
			Secret string `json:"secret"`
		}{toRemoteHookDTO(rh), rotated})
		return
	}
	writeJSON(w, http.StatusOK, toRemoteHookDTO(rh))
}

func (h *webhookHandlers) listRemote(w http.ResponseWriter, r *http.Request) {
	hooks, err := h.svc.ListRemoteHooks(r.Context(), r.PathValue("spaceId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]remoteHookDTO, 0, len(hooks))
	for _, rh := range hooks {
		out = append(out, toRemoteHookDTO(rh))
	}
	writeJSON(w, http.StatusOK, map[string]any{"remote_hooks": out})
}

func (h *webhookHandlers) deleteRemote(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteRemoteHook(r.Context(), r.PathValue("spaceId"), r.PathValue("hookId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
