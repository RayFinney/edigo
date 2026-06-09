package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sunzinet/edigo/internal/domain"
)

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// T15: unknown errors must surface as a generic 500 — no internal detail
// may pass through to the client.
func TestWriteErrorUnknownIsGeneric500(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)

	writeError(rec, req, testLog(), errors.New("pgx: secret internal detail"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "secret") || strings.Contains(body, "pgx") {
		t.Fatalf("internal detail leaked: %s", body)
	}
	var parsed errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil || parsed.Error != "internal" {
		t.Fatalf("expected {\"error\":\"internal\"}, got %s", body)
	}
}

func TestWriteErrorSentinelMapping(t *testing.T) {
	cases := []struct {
		err    error
		status int
	}{
		{domain.ErrNotFound, http.StatusNotFound},
		{domain.ErrConflict, http.StatusConflict},
		{domain.ErrForbidden, http.StatusForbidden},
		{domain.ErrUnauthorized, http.StatusUnauthorized},
		{domain.NewValidation("field", "bad"), http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		writeError(rec, httptest.NewRequest(http.MethodGet, "/x", nil), testLog(), tc.err)
		if rec.Code != tc.status {
			t.Fatalf("%v: status = %d, want %d", tc.err, rec.Code, tc.status)
		}
	}
	// validation details reach the client
	rec := httptest.NewRecorder()
	writeError(rec, httptest.NewRequest(http.MethodGet, "/x", nil), testLog(), domain.NewValidation("slug", "must match"))
	var parsed errorBody
	_ = json.Unmarshal(rec.Body.Bytes(), &parsed)
	if parsed.Details["slug"] != "must match" {
		t.Fatalf("validation details missing: %+v", parsed)
	}
}

// T11: bodies over the configured limit must yield a structured 413.
func TestMaxBodyLimitReturns413(t *testing.T) {
	log := testLog()
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var dst map[string]any
		if err := decodeJSON(r, &dst); err != nil {
			writeError(w, r, log, err)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	h := MaxBody(64)(inner)

	// under the limit → 200
	small := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"a":"b"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, small)
	if rec.Code != http.StatusOK {
		t.Fatalf("small body: status = %d", rec.Code)
	}

	// over the limit → 413 structured JSON
	big := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`{"a":"`+strings.Repeat("x", 200)+`"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, big)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body: status = %d", rec.Code)
	}
	var parsed errorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil || parsed.Error == "" {
		t.Fatalf("413 must be structured JSON, got %s", rec.Body.String())
	}

	// GET is exempt from the body cap
	get := httptest.NewRequest(http.MethodGet, "/x", strings.NewReader(strings.Repeat("x", 200)))
	rec = httptest.NewRecorder()
	MaxBody(64)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rec, get)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET must bypass body cap: %d", rec.Code)
	}
}
