package httpapi

import (
	"net/http"
	"time"

	"github.com/sunzinet/edigo/internal/app/authz"
	appeditlock "github.com/sunzinet/edigo/internal/app/editlock"
	appstory "github.com/sunzinet/edigo/internal/app/story"
	"github.com/sunzinet/edigo/internal/domain"
)

type lockDTO struct {
	LockedBy  lockHolderDTO `json:"locked_by"`
	ExpiresAt time.Time     `json:"expires_at"`
	Mine      bool          `json:"mine"`
}

type lockHolderDTO struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

func toLockDTO(l appeditlock.Lock, holderID string) lockDTO {
	return lockDTO{
		LockedBy:  lockHolderDTO{ID: l.Holder.ID, Email: l.Holder.Email},
		ExpiresAt: l.ExpiresAt,
		Mine:      l.Holder.ID == holderID,
	}
}

type lockHandlers struct {
	locks   *appeditlock.Service
	stories *appstory.Service
	log     logger
}

// lockHolder maps the principal to a lock holder. Locks exist for humans:
// user principals (and root for ops) only — machine tokens get 403 (V9).
func lockHolder(r *http.Request) (appeditlock.Holder, error) {
	switch p := authz.PrincipalFrom(r.Context()); p.Kind {
	case authz.KindUser:
		return appeditlock.Holder{ID: p.ID, Email: p.Email}, nil
	case authz.KindRoot:
		return appeditlock.Holder{ID: "root", Email: "root"}, nil
	default:
		return appeditlock.Holder{}, domain.ErrForbidden
	}
}

// storyExists 404s lock operations on unknown stories (scope-checked Get).
func (h *lockHandlers) storyExists(r *http.Request) error {
	_, err := h.stories.Get(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"))
	return err
}

func (h *lockHandlers) acquire(w http.ResponseWriter, r *http.Request) {
	holder, err := lockHolder(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.storyExists(r); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	var body struct {
		Force bool `json:"force"`
	}
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, r, h.log, err)
			return
		}
	}
	lock, mine := h.locks.Acquire(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"), holder, body.Force)
	status := http.StatusOK
	if !mine {
		status = http.StatusConflict
	}
	writeJSON(w, status, toLockDTO(lock, holder.ID))
}

func (h *lockHandlers) get(w http.ResponseWriter, r *http.Request) {
	holder, err := lockHolder(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.storyExists(r); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	lock, held := h.locks.Get(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"))
	if !held {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, toLockDTO(lock, holder.ID))
}

func (h *lockHandlers) release(w http.ResponseWriter, r *http.Request) {
	holder, err := lockHolder(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	h.locks.Release(r.Context(), r.PathValue("spaceId"), r.PathValue("storyId"), holder.ID)
	w.WriteHeader(http.StatusNoContent)
}
