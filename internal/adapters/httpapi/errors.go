package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/sunzinet/edigo/internal/domain"
)

type logger = *slog.Logger

type errorBody struct {
	Error   string            `json:"error"`
	Details map[string]string `json:"details,omitempty"`
}

// writeError maps known domain sentinels to status codes. Anything unknown
// becomes a generic 500 — internal error details never reach the client.
func writeError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	if v, ok := domain.AsValidation(err); ok {
		writeJSON(w, http.StatusUnprocessableEntity, errorBody{Error: "validation", Details: v.Details})
		return
	}
	var maxBytes *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytes):
		writeJSON(w, http.StatusRequestEntityTooLarge, errorBody{Error: "request body too large"})
	case errors.Is(err, domain.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorBody{Error: "not found"})
	case errors.Is(err, domain.ErrConflict):
		writeJSON(w, http.StatusConflict, errorBody{Error: "conflict"})
	case errors.Is(err, domain.ErrForbidden):
		writeJSON(w, http.StatusForbidden, errorBody{Error: "forbidden"})
	case errors.Is(err, domain.ErrUnauthorized):
		writeJSON(w, http.StatusUnauthorized, errorBody{Error: "unauthorized"})
	case errors.Is(err, domain.ErrNotImplemented):
		writeJSON(w, http.StatusNotImplemented, errorBody{Error: "not implemented"})
	case errors.Is(err, domain.ErrTooManyRequests):
		writeJSON(w, http.StatusTooManyRequests, errorBody{Error: "too many requests"})
	case errors.Is(err, domain.ErrUpstream):
		log.ErrorContext(r.Context(), "upstream failure",
			"request_id", requestIDFrom(r.Context()), "err", err)
		writeJSON(w, http.StatusBadGateway, errorBody{Error: "upstream image processing failed"})
	default:
		log.ErrorContext(r.Context(), "internal error",
			"request_id", requestIDFrom(r.Context()), "err", err)
		writeJSON(w, http.StatusInternalServerError, errorBody{Error: "internal"})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// decodeJSON strictly decodes a request body into dst. Unknown fields are
// rejected; body-limit overruns pass through as *http.MaxBytesError.
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxBytes *http.MaxBytesError
		if errors.As(err, &maxBytes) {
			return err
		}
		return domain.NewValidation("body", "invalid JSON: "+err.Error())
	}
	return nil
}
