package httpapi

import (
	"net/http"
	"time"

	appct "github.com/sunzinet/edigo/internal/app/contenttype"
	"github.com/sunzinet/edigo/internal/domain/contenttype"
)

type fieldDTO struct {
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Required      bool     `json:"required,omitempty"`
	Translatable  bool     `json:"translatable,omitempty"`
	Default       any      `json:"default,omitempty"`
	Options       []string `json:"options,omitempty"`
	BlokWhitelist []string `json:"blok_whitelist,omitempty"`
}

type contentTypeDTO struct {
	ID        string     `json:"id"`
	SpaceID   string     `json:"space_id"`
	Name      string     `json:"name"`
	Slug      string     `json:"slug"`
	Kind      string     `json:"kind"`
	Schema    []fieldDTO `json:"schema"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

func toSchema(fields []fieldDTO) contenttype.Schema {
	out := make(contenttype.Schema, len(fields))
	for i, f := range fields {
		out[i] = contenttype.Field{
			Name: f.Name, Type: contenttype.FieldType(f.Type), Required: f.Required,
			Translatable: f.Translatable, Default: f.Default,
			Options: f.Options, BlokWhitelist: f.BlokWhitelist,
		}
	}
	return out
}

func toContentTypeDTO(ct contenttype.ContentType) contentTypeDTO {
	schema := make([]fieldDTO, len(ct.Schema))
	for i, f := range ct.Schema {
		schema[i] = fieldDTO{
			Name: f.Name, Type: string(f.Type), Required: f.Required,
			Translatable: f.Translatable, Default: f.Default,
			Options: f.Options, BlokWhitelist: f.BlokWhitelist,
		}
	}
	return contentTypeDTO{
		ID: ct.ID, SpaceID: ct.SpaceID, Name: ct.Name, Slug: ct.Slug,
		Kind: string(ct.Kind), Schema: schema,
		CreatedAt: ct.CreatedAt, UpdatedAt: ct.UpdatedAt,
	}
}

type contentTypeHandlers struct {
	svc *appct.Service
	log logger
}

func (h *contentTypeHandlers) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string     `json:"name"`
		Slug   string     `json:"slug"`
		Kind   string     `json:"kind"`
		Schema []fieldDTO `json:"schema"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ct, err := h.svc.Create(r.Context(), appct.CreateCmd{
		SpaceID: r.PathValue("spaceId"), Name: body.Name, Slug: body.Slug,
		Kind: contenttype.Kind(body.Kind), Schema: toSchema(body.Schema),
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toContentTypeDTO(ct))
}

func (h *contentTypeHandlers) update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name   string     `json:"name"`
		Schema []fieldDTO `json:"schema"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	ct, err := h.svc.Update(r.Context(), appct.UpdateCmd{
		SpaceID: r.PathValue("spaceId"), ID: r.PathValue("typeId"),
		Name: body.Name, Schema: toSchema(body.Schema),
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toContentTypeDTO(ct))
}

func (h *contentTypeHandlers) get(w http.ResponseWriter, r *http.Request) {
	ct, err := h.svc.Get(r.Context(), r.PathValue("spaceId"), r.PathValue("typeId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toContentTypeDTO(ct))
}

func (h *contentTypeHandlers) list(w http.ResponseWriter, r *http.Request) {
	cts, err := h.svc.List(r.Context(), r.PathValue("spaceId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]contentTypeDTO, 0, len(cts))
	for _, ct := range cts {
		out = append(out, toContentTypeDTO(ct))
	}
	writeJSON(w, http.StatusOK, map[string]any{"content_types": out})
}

func (h *contentTypeHandlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), r.PathValue("spaceId"), r.PathValue("typeId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
