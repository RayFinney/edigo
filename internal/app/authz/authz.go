// Package authz carries the acting principal through request context and
// makes the authorization decisions. Principal-in-context is the second
// sanctioned ctx value (after the transaction); everything fails closed:
// the zero Principal is denied everywhere (U14).
package authz

import (
	"context"

	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/rbac"
	"github.com/sunzinet/edigo/internal/domain/token"
)

type Kind string

const (
	KindNone  Kind = ""
	KindRoot  Kind = "root"
	KindToken Kind = "token"
	KindUser  Kind = "user"
)

type Principal struct {
	Kind Kind
	ID   string // token id or user id

	// user-kind fields
	Email        string // display identity (edit-lock banners); never used for authz
	SessionID    string
	CSRFToken    string
	CookieAuthed bool // true when established from the session cookie (U11)
	IsAdmin      bool
	// Role is the membership role for the space the guard resolved; nil
	// until resolved. HasMembership distinguishes "not resolved/none".
	Role          *rbac.Role
	HasMembership bool

	// token-kind fields
	SpaceID       string
	Grade         token.Grade
	PublishedOnly bool
}

// Actor is the attribution string (T22). Always server-derived (U24).
func (p Principal) Actor() string {
	switch p.Kind {
	case KindRoot:
		return "root"
	case KindToken:
		return "token:" + p.ID
	case KindUser:
		return "user:" + p.ID
	default:
		return "system"
	}
}

type ctxKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

func PrincipalFrom(ctx context.Context) Principal {
	p, _ := ctx.Value(ctxKey{}).(Principal)
	return p
}

// bypasses reports whether the principal skips RBAC entirely: the root
// token, instance admins, and management API tokens of the space.
func bypasses(p Principal, spaceID string) bool {
	switch p.Kind {
	case KindRoot:
		return true
	case KindUser:
		return p.IsAdmin
	case KindToken:
		return p.Grade == token.GradeManagement && p.SpaceID == spaceID
	}
	return false
}

// AllowsInSpace is the route-guard (coarse) decision for a space-scoped
// action. The caller must have resolved the membership role for user-kind
// principals.
func AllowsInSpace(p Principal, spaceID string, action rbac.Action) bool {
	if bypasses(p, spaceID) {
		return true
	}
	if p.Kind == KindUser && p.HasMembership && p.Role != nil {
		return p.Role.AllowsAction(action)
	}
	return false
}

// HasAnyMembership is the guard for read-only space resources that any
// member may see.
func HasAnyMembership(p Principal, spaceID string) bool {
	if bypasses(p, spaceID) {
		return true
	}
	return p.Kind == KindUser && p.HasMembership
}

// NeedsContentCheck lets callers skip loading scoping inputs (e.g. the
// content-type slug) for principals that bypass RBAC anyway.
func NeedsContentCheck(ctx context.Context, spaceID string) bool {
	return !bypasses(PrincipalFrom(ctx), spaceID)
}

// CheckContent is the fine-grained decision used inside story use cases:
// subtree/type scoping for content actions (U18). Fails closed (U14).
func CheckContent(ctx context.Context, spaceID string, action rbac.Action, fullSlug, ctSlug string) error {
	p := PrincipalFrom(ctx)
	if bypasses(p, spaceID) {
		return nil
	}
	if p.Kind == KindUser && p.HasMembership && p.Role != nil && p.Role.SpaceID == spaceID && p.Role.Allows(action, fullSlug, ctSlug) {
		return nil
	}
	return domain.ErrForbidden
}
