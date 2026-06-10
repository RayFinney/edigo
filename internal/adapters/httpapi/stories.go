package httpapi

import (
	"net/http"
	"strconv"
	"time"

	appstory "github.com/sunzinet/edigo/internal/app/story"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/story"
)

type storyDTO struct {
	ID            string         `json:"id"`
	UUID          string         `json:"uuid"`
	SpaceID       string         `json:"space_id"`
	Name          string         `json:"name"`
	Slug          string         `json:"slug"`
	FullSlug      string         `json:"full_slug"`
	ParentID      *string        `json:"parent_id"`
	IsFolder      bool           `json:"is_folder"`
	ContentTypeID *string        `json:"content_type_id"`
	Position      int            `json:"position"`
	Content       map[string]any `json:"content,omitempty"`
	PublishedAt   *time.Time     `json:"published_at"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
}

func toStoryDTO(s story.Story) storyDTO {
	return storyDTO{
		ID: s.ID, UUID: s.UUID, SpaceID: s.SpaceID, Name: s.Name,
		Slug: s.Slug, FullSlug: s.FullSlug, ParentID: s.ParentID,
		IsFolder: s.IsFolder, ContentTypeID: s.ContentTypeID,
		Position: s.Position, Content: s.Content,
		PublishedAt: s.PublishedAt,
		CreatedAt:   s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

type storyHandlers struct {
	svc *appstory.Service
	log logger
}

func (h *storyHandlers) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name          string         `json:"name"`
		Slug          string         `json:"slug"`
		ParentID      *string        `json:"parent_id"`
		IsFolder      bool           `json:"is_folder"`
		ContentTypeID *string        `json:"content_type_id"`
		Position      int            `json:"position"`
		Content       map[string]any `json:"content"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	st, err := h.svc.Create(r.Context(), appstory.CreateCmd{
		SpaceID: r.PathValue("spaceId"), Name: body.Name, Slug: body.Slug,
		ParentID: body.ParentID, IsFolder: body.IsFolder,
		ContentTypeID: body.ContentTypeID, Position: body.Position, Content: body.Content,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toStoryDTO(st))
}

func (h *storyHandlers) update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name    string         `json:"name"`
		Content map[string]any `json:"content"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	st, err := h.svc.Update(r.Context(), appstory.UpdateCmd{
		SpaceID: r.PathValue("spaceId"), ID: r.PathValue("storyId"),
		Name: body.Name, Content: body.Content,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toStoryDTO(st))
}

func (h *storyHandlers) move(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ParentID *string `json:"parent_id"`
		Position int     `json:"position"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	st, err := h.svc.Move(r.Context(), appstory.MoveCmd{
		SpaceID: r.PathValue("spaceId"), ID: r.PathValue("storyId"),
		ParentID: body.ParentID, Position: body.Position,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toStoryDTO(st))
}

func (h *storyHandlers) get(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Get(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toStoryDTO(st))
}

func (h *storyHandlers) list(w http.ResponseWriter, r *http.Request) {
	q := appstory.ListQuery{
		SpaceID:       r.PathValue("spaceId"),
		ContentTypeID: r.URL.Query().Get("content_type"),
		Page:          1,
		PerPage:       25,
	}
	switch folder := r.URL.Query().Get("folder"); folder {
	case "":
	case "root":
		q.RootsOnly = true
	default:
		q.ParentID = &folder
	}
	var err error
	if q.Page, err = queryInt(r, "page", 1); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if q.PerPage, err = queryInt(r, "per_page", 25); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	stories, total, err := h.svc.List(r.Context(), q)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]storyDTO, 0, len(stories))
	for _, s := range stories {
		out = append(out, toStoryDTO(s))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"stories": out, "total": total, "page": q.Page, "per_page": q.PerPage,
	})
}

func (h *storyHandlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// queryInt parses an integer query parameter with a default; non-numeric
// values are a validation error (never silently coerced).
func queryInt(r *http.Request, name string, def int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, domain.NewValidation(name, "must be an integer")
	}
	return n, nil
}
