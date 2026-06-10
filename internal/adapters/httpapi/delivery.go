package httpapi

import (
	"net/http"
	"time"

	"github.com/sunzinet/edigo/internal/app/authz"
	appdelivery "github.com/sunzinet/edigo/internal/app/delivery"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/token"
)

type deliveryStoryDTO struct {
	UUID        string         `json:"uuid"`
	Name        string         `json:"name"`
	Slug        string         `json:"slug"`
	FullSlug    string         `json:"full_slug"`
	ContentType string         `json:"content_type"`
	PublishedAt *time.Time     `json:"published_at"`
	Content     map[string]any `json:"content"`
}

func toDeliveryDTO(s appdelivery.Story) deliveryStoryDTO {
	return deliveryStoryDTO{
		UUID: s.UUID, Name: s.Name, Slug: s.Slug, FullSlug: s.FullSlug,
		ContentType: s.ContentTypeSlug, PublishedAt: s.PublishedAt, Content: s.Content,
	}
}

type deliveryHandlers struct {
	svc *appdelivery.Service
	log logger
}

// deliveryAuth resolves the space from the token (no space in the path) and
// enforces version permissions: published-only delivery tokens may not read
// drafts. Only token principals are valid here — root carries no space and
// user sessions are never honored on delivery routes (U13).
func (h *deliveryHandlers) deliveryAuth(r *http.Request) (spaceID, version string, err error) {
	p := authz.PrincipalFrom(r.Context())
	if p.Kind != authz.KindToken || p.SpaceID == "" {
		return "", "", domain.ErrForbidden
	}
	version = r.URL.Query().Get("version")
	if version == appdelivery.VersionDraft && p.Grade == token.GradeDelivery && p.PublishedOnly {
		return "", "", domain.ErrForbidden
	}
	return p.SpaceID, version, nil
}

func (h *deliveryHandlers) get(w http.ResponseWriter, r *http.Request) {
	spaceID, version, err := h.deliveryAuth(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	st, err := h.svc.GetStory(r.Context(), spaceID, r.PathValue("fullSlug"), version, r.URL.Query().Get("language"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"story": toDeliveryDTO(st)})
}

func (h *deliveryHandlers) list(w http.ResponseWriter, r *http.Request) {
	spaceID, version, err := h.deliveryAuth(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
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
	stories, total, err := h.svc.ListStories(r.Context(), appdelivery.ListQuery{
		SpaceID:         spaceID,
		StartsWith:      r.URL.Query().Get("starts_with"),
		ContentTypeSlug: r.URL.Query().Get("content_type"),
		Version:         version,
		Language:        r.URL.Query().Get("language"),
		Page:            page,
		PerPage:         perPage,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]deliveryStoryDTO, 0, len(stories))
	for _, s := range stories {
		out = append(out, toDeliveryDTO(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"stories": out, "total": total, "page": page, "per_page": perPage,
	})
}
