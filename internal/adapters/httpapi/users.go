package httpapi

import (
	"net/http"

	appuser "github.com/sunzinet/edigo/internal/app/user"
)

type userHandlers struct {
	svc *appuser.Service
	log logger
}

func (h *userHandlers) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		IsAdmin  bool   `json:"is_admin"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	u, err := h.svc.Create(r.Context(), appuser.CreateCmd{
		Email: body.Email, Name: body.Name, Password: body.Password, IsAdmin: body.IsAdmin,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toUserDTO(u))
}

// update deliberately has no password field; is_admin lives ONLY here, on
// the admin-guarded DTO (U17).
func (h *userHandlers) update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		IsAdmin  bool   `json:"is_admin"`
		Disabled bool   `json:"disabled"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	u, err := h.svc.Update(r.Context(), appuser.UpdateCmd{
		ID: r.PathValue("userId"), Email: body.Email, Name: body.Name,
		IsAdmin: body.IsAdmin, Disabled: body.Disabled,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(u))
}

func (h *userHandlers) setPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.svc.SetPassword(r.Context(), r.PathValue("userId"), body.Password); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *userHandlers) get(w http.ResponseWriter, r *http.Request) {
	u, err := h.svc.Get(r.Context(), r.PathValue("userId"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(u))
}

func (h *userHandlers) list(w http.ResponseWriter, r *http.Request) {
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
	users, total, err := h.svc.List(r.Context(), page, perPage)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]userDTO, 0, len(users))
	for _, u := range users {
		out = append(out, toUserDTO(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": out, "total": total, "page": page, "per_page": perPage})
}

func (h *userHandlers) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), r.PathValue("userId")); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
