package httpapi

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	appasset "github.com/sunzinet/edigo/internal/app/asset"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/asset"
)

const (
	maxFieldPartBytes = 1 << 10 // non-file multipart parts (A2)
	maxMultipartParts = 10
)

type assetDTO struct {
	ID          string            `json:"id"`
	SpaceID     string            `json:"space_id"`
	FolderID    *string           `json:"folder_id"`
	Filename    string            `json:"filename"`
	ContentType string            `json:"content_type"`
	SizeBytes   int64             `json:"size_bytes"`
	Width       *int              `json:"width"`
	Height      *int              `json:"height"`
	Alt         map[string]string `json:"alt"`
	URL         string            `json:"url"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

func toAssetDTO(a asset.Asset) assetDTO {
	return assetDTO{
		ID: a.ID, SpaceID: a.SpaceID, FolderID: a.FolderID,
		Filename: a.Filename, ContentType: a.ContentType, SizeBytes: a.SizeBytes,
		Width: a.Width, Height: a.Height, Alt: a.Alt,
		URL:       "/cdn/v1/assets/" + a.ID + "/" + a.Filename,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}

type assetHandlers struct {
	svc           *appasset.Service
	maxAssetBytes int64
	log           logger
}

// upload streams a multipart request: optional small field parts first
// (folder_id), then the file part. The asset-size cap is applied here —
// this route is exempt from the global JSON body cap (A1) but never
// uncapped.
func (h *assetHandlers) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, h.maxAssetBytes)
	mr, err := r.MultipartReader()
	if err != nil {
		writeError(w, r, h.log, domain.NewValidation("body", "multipart/form-data required"))
		return
	}
	var folderID *string
	parts := 0
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			writeError(w, r, h.log, domain.NewValidation("file", "file part is required"))
			return
		}
		if err != nil {
			writeError(w, r, h.log, err) // MaxBytesError → 413 via writeError
			return
		}
		parts++
		if parts > maxMultipartParts {
			writeError(w, r, h.log, domain.NewValidation("body", "too many multipart parts"))
			return
		}
		switch part.FormName() {
		case "folder_id":
			data, err := io.ReadAll(io.LimitReader(part, maxFieldPartBytes+1))
			if err != nil {
				writeError(w, r, h.log, err)
				return
			}
			if len(data) > maxFieldPartBytes {
				writeError(w, r, h.log, domain.NewValidation("folder_id", "field too large"))
				return
			}
			val := strings.TrimSpace(string(data))
			if val != "" {
				if _, err := uuid.Parse(val); err != nil {
					writeError(w, r, h.log, domain.NewValidation("folder_id", "must be a UUID"))
					return
				}
				folderID = &val
			}
		case "file":
			a, err := h.svc.Upload(r.Context(), appasset.UploadCmd{
				SpaceID: r.PathValue("spaceId"), FolderID: folderID,
				Filename: part.FileName(), Body: part,
			})
			if err != nil {
				writeError(w, r, h.log, err)
				return
			}
			writeJSON(w, http.StatusCreated, toAssetDTO(a))
			return
		default:
			writeError(w, r, h.log, domain.NewValidation("body", "unexpected part "+part.FormName()))
			return
		}
	}
}

func (h *assetHandlers) update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Filename string            `json:"filename"`
		FolderID *string           `json:"folder_id"`
		Alt      map[string]string `json:"alt"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	a, err := h.svc.Update(r.Context(), appasset.UpdateCmd{
		SpaceID: r.PathValue("spaceId"), ID: r.PathValue("assetId"),
		Filename: body.Filename, FolderID: body.FolderID, Alt: body.Alt,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssetDTO(a))
}

func (h *assetHandlers) get(w http.ResponseWriter, r *http.Request) {
	a, err := h.svc.Get(r.Context(), r.PathValue("spaceId"), r.PathValue("assetId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toAssetDTO(a))
}

func (h *assetHandlers) list(w http.ResponseWriter, r *http.Request) {
	q := appasset.ListQuery{
		SpaceID:           r.PathValue("spaceId"),
		ContentTypePrefix: r.URL.Query().Get("content_type"),
		Search:            r.URL.Query().Get("search"),
	}
	switch folder := r.URL.Query().Get("folder"); folder {
	case "":
	case "root":
		q.RootsOnly = true
	default:
		q.FolderID = &folder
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
	assets, total, err := h.svc.List(r.Context(), q)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]assetDTO, 0, len(assets))
	for _, a := range assets {
		out = append(out, toAssetDTO(a))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"assets": out, "total": total, "page": q.Page, "per_page": q.PerPage,
	})
}

func (h *assetHandlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), r.PathValue("spaceId"), r.PathValue("assetId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
