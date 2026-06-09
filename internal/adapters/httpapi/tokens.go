package httpapi

import (
	"net/http"
	"time"

	apptoken "github.com/sunzinet/edigo/internal/app/token"
	"github.com/sunzinet/edigo/internal/domain/token"
)

// tokenDTO deliberately has no hash field; the raw token appears only in
// the create response.
type tokenDTO struct {
	ID            string    `json:"id"`
	SpaceID       string    `json:"space_id"`
	Name          string    `json:"name"`
	Grade         string    `json:"grade"`
	PublishedOnly bool      `json:"published_only"`
	CreatedAt     time.Time `json:"created_at"`
}

func toTokenDTO(t token.APIToken) tokenDTO {
	return tokenDTO{
		ID: t.ID, SpaceID: t.SpaceID, Name: t.Name,
		Grade: string(t.Grade), PublishedOnly: t.PublishedOnly, CreatedAt: t.CreatedAt,
	}
}

type tokenHandlers struct {
	svc *apptoken.Service
	log logger
}

func (h *tokenHandlers) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name          string `json:"name"`
		Grade         string `json:"grade"`
		PublishedOnly bool   `json:"published_only"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	t, raw, err := h.svc.Create(r.Context(), apptoken.CreateCmd{
		SpaceID: r.PathValue("spaceId"), Name: body.Name,
		Grade: token.Grade(body.Grade), PublishedOnly: body.PublishedOnly,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		tokenDTO
		Token string `json:"token"` // shown exactly once
	}{toTokenDTO(t), raw})
}

func (h *tokenHandlers) list(w http.ResponseWriter, r *http.Request) {
	ts, err := h.svc.List(r.Context(), r.PathValue("spaceId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]tokenDTO, 0, len(ts))
	for _, t := range ts {
		out = append(out, toTokenDTO(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

func (h *tokenHandlers) revoke(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Revoke(r.Context(), r.PathValue("spaceId"), r.PathValue("tokenId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
