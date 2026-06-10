package httpapi

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/sunzinet/edigo/internal/app/auth"
	"github.com/sunzinet/edigo/internal/app/authz"
	appsession "github.com/sunzinet/edigo/internal/app/session"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/rbac"
	"github.com/sunzinet/edigo/internal/domain/user"
)

const sessionCookieName = "edigo_session"

type Authenticator interface {
	Authenticate(ctx context.Context, bearer string) (auth.Auth, error)
}

// SessionValidator is the cookie-auth path (app/session.Service).
type SessionValidator interface {
	Validate(ctx context.Context, rawToken string) (appsession.Session, user.User, error)
}

// RoleResolver resolves a user's membership role in a space (one query per
// request, done by the space guard).
type RoleResolver interface {
	GetRoleForUser(ctx context.Context, spaceID, userID string) (rbac.Role, error)
}

// withAuth resolves the principal. Bearer takes precedence and never falls
// back to the cookie (U11: an invalid bearer is a 401, full stop). The
// cookie path runs only when sessions is non-nil — the delivery wrapper
// passes nil so a session cookie is never honored on /cdn (U13).
func withAuth(a Authenticator, sessions SessionValidator, log logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p authz.Principal
		if header := r.Header.Get("Authorization"); header != "" {
			bearer, ok := strings.CutPrefix(header, "Bearer ")
			if !ok {
				writeError(w, r, log, domain.ErrUnauthorized)
				return
			}
			ac, err := a.Authenticate(r.Context(), strings.TrimSpace(bearer))
			if err != nil {
				writeError(w, r, log, domain.ErrUnauthorized)
				return
			}
			p = principalFromAuth(ac)
		} else if sessions != nil {
			cookie, err := r.Cookie(sessionCookieName)
			if err != nil {
				writeError(w, r, log, domain.ErrUnauthorized)
				return
			}
			sess, u, err := sessions.Validate(r.Context(), cookie.Value)
			if err != nil {
				writeError(w, r, log, domain.ErrUnauthorized)
				return
			}
			p = authz.Principal{
				Kind: authz.KindUser, ID: u.ID, Email: u.Email, SessionID: sess.ID,
				CSRFToken: sess.CSRFToken, CookieAuthed: true, IsAdmin: u.IsAdmin,
			}
		} else {
			writeError(w, r, log, domain.ErrUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(authz.WithPrincipal(r.Context(), p)))
	})
}

func principalFromAuth(ac auth.Auth) authz.Principal {
	if ac.IsRoot {
		return authz.Principal{Kind: authz.KindRoot}
	}
	return authz.Principal{
		Kind: authz.KindToken, ID: ac.TokenID, SpaceID: ac.SpaceID,
		Grade: ac.Grade, PublishedOnly: ac.PublishedOnly,
	}
}

// csrfGuard enforces the synchronizer token on mutating requests whose
// principal was established from the cookie (U11). Bearer principals are
// exempt — they carry no ambient credential.
func csrfGuard(log logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			p := authz.PrincipalFrom(r.Context())
			if p.CookieAuthed {
				header := r.Header.Get("X-CSRF-Token")
				if header == "" || subtle.ConstantTimeCompare([]byte(header), []byte(p.CSRFToken)) != 1 {
					writeJSON(w, http.StatusForbidden, errorBody{Error: "csrf"})
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// guard bundles the route-level authorization checks.
type guard struct {
	log   logger
	roles RoleResolver
}

// requireRoot: the root token only (space creation/listing).
func (g *guard) requireRoot(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if authz.PrincipalFrom(r.Context()).Kind != authz.KindRoot {
			writeError(w, r, g.log, domain.ErrForbidden)
			return
		}
		next(w, r)
	}
}

// requireAdmin: root or an instance-admin user (user management).
func (g *guard) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := authz.PrincipalFrom(r.Context())
		if p.Kind != authz.KindRoot && !(p.Kind == authz.KindUser && p.IsAdmin) {
			writeError(w, r, g.log, domain.ErrForbidden)
			return
		}
		next(w, r)
	}
}

// resolveMembership loads the user's role for the path space (one query)
// and stores it on the principal. Resolution failure = no membership —
// fail closed (U14).
func (g *guard) resolveMembership(r *http.Request, p authz.Principal, spaceID string) (authz.Principal, *http.Request) {
	if p.Kind != authz.KindUser || p.IsAdmin {
		return p, r
	}
	role, err := g.roles.GetRoleForUser(r.Context(), spaceID, p.ID)
	if err == nil {
		p.Role = &role
		p.HasMembership = true
		r = r.WithContext(authz.WithPrincipal(r.Context(), p))
	}
	return p, r
}

// space guards a space-scoped route with an RBAC action. Wrong-space
// tokens and non-member users get a uniform 403 (T5 carries over).
func (g *guard) space(action rbac.Action, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		spaceID := r.PathValue("spaceId")
		p, r := g.resolveMembership(r, authz.PrincipalFrom(r.Context()), spaceID)
		if !authz.AllowsInSpace(p, spaceID, action) {
			writeError(w, r, g.log, domain.ErrForbidden)
			return
		}
		next(w, r)
	}
}

// spaceMember guards read-only space resources any member may access.
func (g *guard) spaceMember(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		spaceID := r.PathValue("spaceId")
		p, r := g.resolveMembership(r, authz.PrincipalFrom(r.Context()), spaceID)
		if !authz.HasAnyMembership(p, spaceID) {
			writeError(w, r, g.log, domain.ErrForbidden)
			return
		}
		next(w, r)
	}
}
