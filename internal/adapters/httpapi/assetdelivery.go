package httpapi

import (
	"fmt"
	"io"
	"net/http"
	"strings"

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
	if len(r.URL.Query()) > 0 {
		h.serveTransformed(w, r, assetID)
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
	h.stream(w, r, body, a.ID)
}

func (h *assetDeliveryHandlers) serveTransformed(w http.ResponseWriter, r *http.Request, assetID string) {
	tr, err := appassetdelivery.ParseTransform(r.URL.Query())
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	accept := r.Header.Get("Accept")
	acceptWebP := strings.Contains(accept, "image/webp")
	acceptAVIF := strings.Contains(accept, "image/avif")
	res, a, err := h.svc.OpenTransformed(r.Context(), assetID, r.PathValue("filename"), tr, acceptWebP, acceptAVIF)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	defer res.Body.Close()

	hdr := w.Header()
	hdr.Set("Content-Type", res.ContentType)
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	hdr.Set("Cache-Control", "public, max-age=31536000, immutable")
	if tr.Format == "" {
		// auto-negotiated responses differ by Accept (A18)
		hdr.Set("Vary", "Accept")
	}
	if res.ContentLength > 0 {
		hdr.Set("Content-Length", fmt.Sprint(res.ContentLength))
	}
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	h.stream(w, r, res.Body, a.ID)
}

func (h *assetDeliveryHandlers) stream(w http.ResponseWriter, r *http.Request, body io.Reader, assetID string) {
	if _, err := io.Copy(w, body); err != nil {
		// headers are gone; just log
		h.log.WarnContext(r.Context(), "asset delivery: stream aborted",
			"request_id", requestIDFrom(r.Context()), "asset_id", assetID, "err", err)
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
