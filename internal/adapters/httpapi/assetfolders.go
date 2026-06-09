package httpapi

import (
	"net/http"
	"time"

	appasset "github.com/sunzinet/edigo/internal/app/asset"
	"github.com/sunzinet/edigo/internal/domain/asset"
)

type assetFolderDTO struct {
	ID        string    `json:"id"`
	SpaceID   string    `json:"space_id"`
	ParentID  *string   `json:"parent_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toAssetFolderDTO(f asset.Folder) assetFolderDTO {
	return assetFolderDTO{ID: f.ID, SpaceID: f.SpaceID, ParentID: f.ParentID, Name: f.Name, CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt}
}

type assetFolderHandlers struct {
	svc *appasset.Service
	log logger
}

func (h *assetFolderHandlers) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	f, err := h.svc.CreateFolder(r.Context(), appasset.FolderCreateCmd{
		SpaceID: r.PathValue("spaceId"), Name: body.Name, ParentID: body.ParentID,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toAssetFolderDTO(f))
}

func (h *assetFolderHandlers) update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string  `json:"name"`
		ParentID *string `json:"parent_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	f, err := h.svc.UpdateFolder(r.Context(), appasset.FolderUpdateCmd{
		SpaceID: r.PathValue("spaceId"), ID: r.PathValue("folderId"),
		Name: body.Name, ParentID: body.ParentID,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssetFolderDTO(f))
}

func (h *assetFolderHandlers) list(w http.ResponseWriter, r *http.Request) {
	folders, err := h.svc.ListFolders(r.Context(), r.PathValue("spaceId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]assetFolderDTO, 0, len(folders))
	for _, f := range folders {
		out = append(out, toAssetFolderDTO(f))
	}
	writeJSON(w, http.StatusOK, map[string]any{"folders": out})
}

func (h *assetFolderHandlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteFolder(r.Context(), r.PathValue("spaceId"), r.PathValue("folderId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
