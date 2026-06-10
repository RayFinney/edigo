package httpapi

import (
	"context"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/sunzinet/edigo/internal/app/authz"
	apprbac "github.com/sunzinet/edigo/internal/app/rbac"
	appsession "github.com/sunzinet/edigo/internal/app/session"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/user"
)

// SessionService is the full login surface (app/session.Service).
type SessionService interface {
	SessionValidator
	Login(ctx context.Context, email, password, remoteIP string) (appsession.Session, user.User, string, error)
	Logout(ctx context.Context, sessionID string) error
}

type MembershipLister interface {
	ListForUser(ctx context.Context, userID string) ([]apprbac.Membership, error)
}

type PasswordChanger interface {
	ChangeOwnPassword(ctx context.Context, userID, currentSessionID, current, newPassword string) error
	Get(ctx context.Context, id string) (user.User, error)
}

type userDTO struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	IsAdmin  bool   `json:"is_admin"`
	Disabled bool   `json:"disabled"`
}

func toUserDTO(u user.User) userDTO {
	return userDTO{ID: u.ID, Email: u.Email, Name: u.Name, IsAdmin: u.IsAdmin, Disabled: u.Disabled()}
}

type authnHandlers struct {
	sessions        SessionService
	members         MembershipLister
	passwords       PasswordChanger
	insecureCookies bool
	log             logger
}

// login is the only unauthenticated mgmt route, mounted as an exact
// pattern on the outer mux (U12). JSON content type is required — it
// forces a CORS preflight for cross-origin scripts (U11).
func (h *authnHandlers) login(w http.ResponseWriter, r *http.Request) {
	if mediaType := r.Header.Get("Content-Type"); !strings.HasPrefix(mediaType, "application/json") {
		writeError(w, r, h.log, domain.NewValidation("content_type", "application/json required"))
		return
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	sess, u, rawToken, err := h.sessions.Login(r.Context(), body.Email, body.Password, remoteHost(r))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	http.SetCookie(w, h.sessionCookie(rawToken, sess.ExpiresAt))
	writeJSON(w, http.StatusOK, map[string]any{"user": toUserDTO(u), "csrf_token": sess.CSRFToken})
}

func (h *authnHandlers) logout(w http.ResponseWriter, r *http.Request) {
	p := authz.PrincipalFrom(r.Context())
	if p.Kind != authz.KindUser || !p.CookieAuthed {
		writeError(w, r, h.log, domain.ErrForbidden)
		return
	}
	if err := h.sessions.Logout(r.Context(), p.SessionID); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	cleared := h.sessionCookie("", time.Time{})
	cleared.MaxAge = -1
	http.SetCookie(w, cleared)
	w.WriteHeader(http.StatusNoContent)
}

func (h *authnHandlers) me(w http.ResponseWriter, r *http.Request) {
	p := authz.PrincipalFrom(r.Context())
	if p.Kind != authz.KindUser {
		writeError(w, r, h.log, domain.ErrForbidden)
		return
	}
	u, err := h.passwords.Get(r.Context(), p.ID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	memberships, err := h.members.ListForUser(r.Context(), p.ID)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]map[string]any, 0, len(memberships))
	for _, m := range memberships {
		out = append(out, map[string]any{"space_id": m.SpaceID, "role_id": m.RoleID, "role_name": m.RoleName})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user": toUserDTO(u), "memberships": out, "csrf_token": p.CSRFToken,
	})
}

func (h *authnHandlers) changePassword(w http.ResponseWriter, r *http.Request) {
	p := authz.PrincipalFrom(r.Context())
	if p.Kind != authz.KindUser || !p.CookieAuthed {
		writeError(w, r, h.log, domain.ErrForbidden)
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.passwords.ChangeOwnPassword(r.Context(), p.ID, p.SessionID, body.CurrentPassword, body.NewPassword); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// sessionCookie builds the auth cookie: HttpOnly, SameSite=Lax, Path=/, no
// Domain attribute; Secure unless the dev-only insecure flag is set (U9).
func (h *authnHandlers) sessionCookie(value string, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name: sessionCookieName, Value: value, Path: "/",
		Expires: expires, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: !h.insecureCookies,
	}
}

// remoteHost extracts the connection peer for throttle keying — never
// X-Forwarded-For (U6).
func remoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
