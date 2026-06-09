package httpapi

import (
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"

	appassetdelivery "github.com/sunzinet/edigo/internal/app/assetdelivery"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/asset"
)

type assetDeliveryHandlers struct {
	svc *appassetdelivery.Service
	log logger
}

// serve handles GET/HEAD /cdn/v1/assets/{assetId}/{filename} — the only
// unauthenticated route. Mounted on the outer mux, outside withAuth (A19).
func (h *assetDeliveryHandlers) serve(w http.ResponseWriter, r *http.Request) {
	assetID := r.PathValue("assetId")
	// malformed ids 404 exactly like unknown ones — no oracle, no 500 (A16)
	if _, err := uuid.Parse(assetID); err != nil {
		writeError(w, r, h.log, domain.ErrNotFound)
		return
	}
	body, a, err := h.svc.Open(r.Context(), assetID, r.PathValue("filename"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	defer body.Close()

	setAssetHeaders(w, a)
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	if _, err := io.Copy(w, body); err != nil {
		// headers are gone; just log
		h.log.WarnContext(r.Context(), "asset delivery: stream aborted",
			"request_id", requestIDFrom(r.Context()), "asset_id", a.ID, "err", err)
	}
}

func setAssetHeaders(w http.ResponseWriter, a asset.Asset) {
	hdr := w.Header()
	hdr.Set("Content-Type", a.ContentType) // overrides the JSON middleware
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hdr.Set("Cache-Control", "public, max-age=31536000, immutable")
	hdr.Set("ETag", `"`+a.ID+`"`)
	hdr.Set("Content-Length", fmt.Sprint(a.SizeBytes))
	if !asset.SafeInline(a.ContentType) {
		// SVG and other risky types are never rendered on this origin
		hdr.Set("Content-Disposition", `attachment; filename="`+a.Filename+`"`)
	}
}
