package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	appasset "github.com/sunzinet/edigo/internal/app/asset"
	appassetdelivery "github.com/sunzinet/edigo/internal/app/assetdelivery"
	appct "github.com/sunzinet/edigo/internal/app/contenttype"
	appdelivery "github.com/sunzinet/edigo/internal/app/delivery"
	appspace "github.com/sunzinet/edigo/internal/app/space"
	appstory "github.com/sunzinet/edigo/internal/app/story"
	apptoken "github.com/sunzinet/edigo/internal/app/token"
)

// Pinger is what the health endpoint needs from the database.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Deps carries everything the HTTP layer is wired with. Later tasks extend
// this struct with further use cases.
type Deps struct {
	Log           *slog.Logger
	DB            Pinger
	Auth          Authenticator
	Spaces        *appspace.Service
	Tokens        *apptoken.Service
	ContentTypes  *appct.Service
	Stories       *appstory.Service
	Delivery      *appdelivery.Service
	Assets        *appasset.Service
	AssetDelivery *appassetdelivery.Service
	NewRequestID  func() string
	MaxBodyBytes  int64
	// MaxAssetBytes caps the upload route, which is exempt from MaxBodyBytes.
	MaxAssetBytes int64
}

// New assembles the full handler chain: request-id → logging → json headers →
// body limit → routes. Management routes additionally run auth resolution
// and per-route space guards.
func New(d Deps) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := d.DB.Ping(r.Context()); err != nil {
			d.Log.ErrorContext(r.Context(), "health: db ping failed",
				"request_id", requestIDFrom(r.Context()), "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "down"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	// Management API: everything under /mgmt/v1 requires a resolved
	// principal; route guards narrow further.
	mgmt := http.NewServeMux()
	sh := &spaceHandlers{svc: d.Spaces, log: d.Log}
	th := &tokenHandlers{svc: d.Tokens, log: d.Log}

	mgmt.HandleFunc("POST /mgmt/v1/spaces", requireRoot(d.Log, sh.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces", requireRoot(d.Log, sh.list))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}", requireSpaceManage(d.Log, sh.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}", requireSpaceManage(d.Log, sh.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}", requireSpaceManage(d.Log, sh.delete))

	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/tokens", requireSpaceManage(d.Log, th.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/tokens", requireSpaceManage(d.Log, th.list))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/tokens/{tokenId}", requireSpaceManage(d.Log, th.revoke))

	cth := &contentTypeHandlers{svc: d.ContentTypes, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/content-types", requireSpaceManage(d.Log, cth.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/content-types", requireSpaceManage(d.Log, cth.list))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/content-types/{typeId}", requireSpaceManage(d.Log, cth.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/content-types/{typeId}", requireSpaceManage(d.Log, cth.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/content-types/{typeId}", requireSpaceManage(d.Log, cth.delete))

	sth := &storyHandlers{svc: d.Stories, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/stories", requireSpaceManage(d.Log, sth.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/stories", requireSpaceManage(d.Log, sth.list))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/stories/{storyId}", requireSpaceManage(d.Log, sth.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/stories/{storyId}", requireSpaceManage(d.Log, sth.update))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/stories/{storyId}/move", requireSpaceManage(d.Log, sth.move))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/stories/{storyId}", requireSpaceManage(d.Log, sth.delete))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/stories/{storyId}/publish", requireSpaceManage(d.Log, sth.publish))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/stories/{storyId}/unpublish", requireSpaceManage(d.Log, sth.unpublish))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/stories/{storyId}/versions", requireSpaceManage(d.Log, sth.listVersions))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/stories/{storyId}/versions/{versionId}", requireSpaceManage(d.Log, sth.getVersion))
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/stories/{storyId}/versions/{versionId}/restore", requireSpaceManage(d.Log, sth.restore))

	ah := &assetHandlers{svc: d.Assets, maxAssetBytes: d.MaxAssetBytes, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/assets", requireSpaceManage(d.Log, ah.upload))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/assets", requireSpaceManage(d.Log, ah.list))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/assets/{assetId}", requireSpaceManage(d.Log, ah.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/assets/{assetId}", requireSpaceManage(d.Log, ah.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/assets/{assetId}", requireSpaceManage(d.Log, ah.delete))

	afh := &assetFolderHandlers{svc: d.Assets, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/asset-folders", requireSpaceManage(d.Log, afh.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/asset-folders", requireSpaceManage(d.Log, afh.list))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/asset-folders/{folderId}", requireSpaceManage(d.Log, afh.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/asset-folders/{folderId}", requireSpaceManage(d.Log, afh.delete))

	mux.Handle("/mgmt/v1/", withAuth(d.Auth, d.Log, mgmt))

	// Delivery API: read-only, space inferred from the token.
	cdn := http.NewServeMux()
	dh := &deliveryHandlers{svc: d.Delivery, log: d.Log}
	cdn.HandleFunc("GET /cdn/v1/stories", dh.list)
	cdn.HandleFunc("GET /cdn/v1/stories/{fullSlug...}", dh.get)
	mux.Handle("/cdn/v1/", withAuth(d.Auth, d.Log, cdn))

	// Public asset delivery: the ONLY unauthenticated route, registered as
	// an exact pattern on the outer mux so the /cdn/v1/ auth wrapper above
	// stays intact for stories (A19). ServeMux picks the more specific
	// pattern for asset paths.
	adh := &assetDeliveryHandlers{svc: d.AssetDelivery, log: d.Log}
	mux.HandleFunc("GET /cdn/v1/assets/{assetId}/{filename}", adh.serve)

	var h http.Handler = mux
	h = MaxBody(d.MaxBodyBytes)(h)
	h = JSONHeaders(h)
	h = Logging(d.Log)(h)
	h = RequestID(d.NewRequestID)(h)
	return h
}
