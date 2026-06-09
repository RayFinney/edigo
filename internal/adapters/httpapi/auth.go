package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/sunzinet/edigo/internal/app/auth"
	"github.com/sunzinet/edigo/internal/domain"
)

type authCtxKey struct{}

type Authenticator interface {
	Authenticate(ctx context.Context, bearer string) (auth.Auth, error)
}

// withAuth resolves the bearer token and stores the auth context. 401 on
// anything unresolvable. The raw bearer value is never logged.
func withAuth(a Authenticator, log logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			writeError(w, r, log, domain.ErrUnauthorized)
			return
		}
		ac, err := a.Authenticate(r.Context(), strings.TrimSpace(bearer))
		if err != nil {
			writeError(w, r, log, domain.ErrUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), authCtxKey{}, ac)))
	})
}

func authFrom(ctx context.Context) auth.Auth {
	ac, _ := ctx.Value(authCtxKey{}).(auth.Auth)
	return ac
}

// requireRoot guards root-only management routes (space creation/listing).
func requireRoot(log logger, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authFrom(r.Context()).IsRoot {
			writeError(w, r, log, domain.ErrForbidden)
			return
		}
		next(w, r)
	}
}

// requireSpaceManage guards space-scoped management routes: root, or a
// management token whose space matches the {spaceId} path segment.
// Mismatches are 403 uniformly (T5).
func requireSpaceManage(log logger, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !authFrom(r.Context()).CanManage(r.PathValue("spaceId")) {
			writeError(w, r, log, domain.ErrForbidden)
			return
		}
		next(w, r)
	}
}
