package httpapi

import (
	"net/http"
	"time"

	"github.com/sunzinet/edigo/internal/app/authz"
	appspace "github.com/sunzinet/edigo/internal/app/space"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/space"
)

type spaceDTO struct {
	ID              string                `json:"id"`
	Name            string                `json:"name"`
	Slug            string                `json:"slug"`
	DefaultLanguage string                `json:"default_language"`
	Languages       []string              `json:"languages"`
	PreviewTargets  []space.PreviewTarget `json:"preview_targets"`
	CreatedAt       time.Time             `json:"created_at"`
	UpdatedAt       time.Time             `json:"updated_at"`
}

func toSpaceDTO(s space.Space) spaceDTO {
	targets := s.PreviewTargets
	if targets == nil {
		targets = []space.PreviewTarget{}
	}
	return spaceDTO{
		ID: s.ID, Name: s.Name, Slug: s.Slug,
		DefaultLanguage: s.DefaultLanguage, Languages: s.Languages,
		PreviewTargets: targets,
		CreatedAt:      s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

type spaceHandlers struct {
	svc *appspace.Service
	log logger
}

func (h *spaceHandlers) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name            string   `json:"name"`
		Slug            string   `json:"slug"`
		DefaultLanguage string   `json:"default_language"`
		Languages       []string `json:"languages"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	sp, err := h.svc.Create(r.Context(), appspace.CreateCmd{
		Name: body.Name, Slug: body.Slug,
		DefaultLanguage: body.DefaultLanguage, Languages: body.Languages,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSpaceDTO(sp))
}

func (h *spaceHandlers) update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name            string                `json:"name"`
		DefaultLanguage string                `json:"default_language"`
		Languages       []string              `json:"languages"`
		PreviewTargets  []space.PreviewTarget `json:"preview_targets"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	sp, err := h.svc.Update(r.Context(), appspace.UpdateCmd{
		ID: r.PathValue("spaceId"), Name: body.Name,
		DefaultLanguage: body.DefaultLanguage, Languages: body.Languages,
		PreviewTargets: body.PreviewTargets,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toSpaceDTO(sp))
}

func (h *spaceHandlers) get(w http.ResponseWriter, r *http.Request) {
	sp, err := h.svc.Get(r.Context(), r.PathValue("spaceId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toSpaceDTO(sp))
}

// list is principal-scoped (S18): root and instance admins see every space,
// member users see their member spaces, machine tokens are refused.
func (h *spaceHandlers) list(w http.ResponseWriter, r *http.Request) {
	var (
		sps []space.Space
		err error
	)
	switch p := authz.PrincipalFrom(r.Context()); {
	case p.Kind == authz.KindRoot:
		sps, err = h.svc.List(r.Context())
	case p.Kind == authz.KindUser && p.IsAdmin:
		sps, err = h.svc.List(r.Context())
	case p.Kind == authz.KindUser:
		sps, err = h.svc.ListForUser(r.Context(), p.ID)
	default:
		writeError(w, r, h.log, domain.ErrForbidden)
		return
	}
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]spaceDTO, 0, len(sps))
	for _, s := range sps {
		out = append(out, toSpaceDTO(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{"spaces": out})
}

func (h *spaceHandlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), r.PathValue("spaceId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
