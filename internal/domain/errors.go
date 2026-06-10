// Package domain holds the sentinel errors shared by all domain aggregates.
// Domain and app packages may import only the standard library and other
// domain packages (enforced by internal/arch_test.go).
package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrForbidden    = errors.New("forbidden")
	ErrUnauthorized = errors.New("unauthorized")
	// ErrNotImplemented maps to 501 (e.g. transforms without imgproxy).
	ErrNotImplemented = errors.New("not implemented")
	// ErrTooManyRequests maps to 429 (login throttling). The response body
	// must stay uniform regardless of account existence (U4).
	ErrTooManyRequests = errors.New("too many requests")
	// ErrUpstream maps to a generic 502 — upstream detail never leaks.
	ErrUpstream = errors.New("upstream failure")
)

// ValidationError carries per-field problems. Field keys may be JSON paths
// into nested content (e.g. "body.0.title").
type ValidationError struct {
	Details map[string]string
}

func NewValidation(field, msg string) *ValidationError {
	return &ValidationError{Details: map[string]string{field: msg}}
}

func Validationf(field, format string, args ...any) *ValidationError {
	return NewValidation(field, fmt.Sprintf(format, args...))
}

func (e *ValidationError) Add(field, msg string) {
	if e.Details == nil {
		e.Details = map[string]string{}
	}
	e.Details[field] = msg
}

func (e *ValidationError) Empty() bool { return len(e.Details) == 0 }

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Details))
	for k := range e.Details {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e.Details[k])
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

// AsValidation unwraps err into a *ValidationError if it is one.
func AsValidation(err error) (*ValidationError, bool) {
	var v *ValidationError
	if errors.As(err, &v) {
		return v, true
	}
	return nil, false
}
