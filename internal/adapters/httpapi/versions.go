package httpapi

import (
	"net/http"
	"time"

	"github.com/sunzinet/edigo/internal/domain/story"
)

type versionDTO struct {
	ID        string         `json:"id"`
	StoryID   string         `json:"story_id"`
	Action    string         `json:"action"`
	Content   map[string]any `json:"content,omitempty"`
	CreatedBy string         `json:"created_by"`
	CreatedAt time.Time      `json:"created_at"`
}

func toVersionDTO(v story.Version) versionDTO {
	return versionDTO{ID: v.ID, StoryID: v.StoryID, Action: v.Action, Content: v.Content, CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt}
}

// publishedStoryDTO adds publish metadata to the management story view.
type publishedStoryDTO struct {
	storyDTO
	PublishedAt *time.Time `json:"published_at"`
}

func toPublishedStoryDTO(s story.Story) publishedStoryDTO {
	return publishedStoryDTO{storyDTO: toStoryDTO(s), PublishedAt: s.PublishedAt}
}

func (h *storyHandlers) publish(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Publish(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toPublishedStoryDTO(st))
}

func (h *storyHandlers) unpublish(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Unpublish(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toPublishedStoryDTO(st))
}

func (h *storyHandlers) listVersions(w http.ResponseWriter, r *http.Request) {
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
	versions, total, err := h.svc.ListVersions(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"), page, perPage)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]versionDTO, 0, len(versions))
	for _, v := range versions {
		out = append(out, toVersionDTO(v)) // list view: content omitted by repo
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"versions": out, "total": total, "page": page, "per_page": perPage,
	})
}

func (h *storyHandlers) getVersion(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.GetVersion(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"), r.PathValue("versionId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toVersionDTO(v))
}

func (h *storyHandlers) restore(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Restore(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"), r.PathValue("versionId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toPublishedStoryDTO(st))
}
