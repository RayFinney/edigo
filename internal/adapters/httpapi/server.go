package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/sunzinet/edigo/internal/domain/rbac"

	appasset "github.com/sunzinet/edigo/internal/app/asset"
	appassetdelivery "github.com/sunzinet/edigo/internal/app/assetdelivery"
	appct "github.com/sunzinet/edigo/internal/app/contenttype"
	appdelivery "github.com/sunzinet/edigo/internal/app/delivery"
	apprbac "github.com/sunzinet/edigo/internal/app/rbac"
	appspace "github.com/sunzinet/edigo/internal/app/space"
	appeditlock "github.com/sunzinet/edigo/internal/app/editlock"
	appstory "github.com/sunzinet/edigo/internal/app/story"
	apptoken "github.com/sunzinet/edigo/internal/app/token"
	appuser "github.com/sunzinet/edigo/internal/app/user"
	appwebhook "github.com/sunzinet/edigo/internal/app/webhook"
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
	Sessions      SessionService
	Roles         RoleResolver
	Memberships   MembershipLister
	Users         *appuser.Service
	RBAC          *apprbac.Service
	Webhooks      *appwebhook.Service
	Locks         *appeditlock.Service
	// InsecureCookies drops the Secure cookie flag (plain-HTTP dev only).
	InsecureCookies bool
	NewRequestID    func() string
	MaxBodyBytes    int64
	// MaxAssetBytes caps the upload route, which is exempt from MaxBodyBytes.
	MaxAssetBytes int64
	// RateLimitRPS/Burst configure the per-principal limiter; RPS 0 disables.
	RateLimitRPS   int
	RateLimitBurst int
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
	// principal; route guards apply the RBAC action matrix (FR4).
	mgmt := http.NewServeMux()
	g := &guard{log: d.Log, roles: d.Roles}
	sh := &spaceHandlers{svc: d.Spaces, log: d.Log}
	th := &tokenHandlers{svc: d.Tokens, log: d.Log}

	mgmt.HandleFunc("POST /mgmt/v1/spaces", g.requireRoot(sh.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces", sh.list) // principal-scoped inside the handler (S18)
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}", g.spaceMember(sh.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}", g.space(rbac.SpaceManage, sh.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}", g.space(rbac.SpaceManage, sh.delete))

	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/tokens", g.space(rbac.SpaceManage, th.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/tokens", g.space(rbac.SpaceManage, th.list))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/tokens/{tokenId}", g.space(rbac.SpaceManage, th.revoke))

	cth := &contentTypeHandlers{svc: d.ContentTypes, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/content-types", g.space(rbac.TypesManage, cth.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/content-types", g.spaceMember(cth.list))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/content-types/{typeId}", g.spaceMember(cth.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/content-types/{typeId}", g.space(rbac.TypesManage, cth.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/content-types/{typeId}", g.space(rbac.TypesManage, cth.delete))

	sth := &storyHandlers{svc: d.Stories, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/stories", g.space(rbac.ContentWrite, sth.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/stories", g.space(rbac.ContentRead, sth.list))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/stories/{storyId}", g.space(rbac.ContentRead, sth.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/stories/{storyId}", g.space(rbac.ContentWrite, sth.update))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/stories/{storyId}/move", g.space(rbac.ContentWrite, sth.move))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/stories/{storyId}", g.space(rbac.ContentWrite, sth.delete))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/stories/{storyId}/publish", g.space(rbac.ContentPublish, sth.publish))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/stories/{storyId}/unpublish", g.space(rbac.ContentPublish, sth.unpublish))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/stories/{storyId}/versions", g.space(rbac.ContentRead, sth.listVersions))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/stories/{storyId}/versions/{versionId}", g.space(rbac.ContentRead, sth.getVersion))
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/stories/{storyId}/versions/{versionId}/restore", g.space(rbac.ContentWrite, sth.restore))

	lh := &lockHandlers{locks: d.Locks, stories: d.Stories, log: d.Log}
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/stories/{storyId}/lock", g.space(rbac.ContentWrite, lh.acquire))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/stories/{storyId}/lock", g.space(rbac.ContentRead, lh.get))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/stories/{storyId}/lock", g.space(rbac.ContentWrite, lh.release))

	ah := &assetHandlers{svc: d.Assets, maxAssetBytes: d.MaxAssetBytes, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/assets", g.space(rbac.AssetsWrite, ah.upload))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/assets", g.spaceMember(ah.list))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/assets/{assetId}", g.spaceMember(ah.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/assets/{assetId}", g.space(rbac.AssetsWrite, ah.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/assets/{assetId}", g.space(rbac.AssetsWrite, ah.delete))

	afh := &assetFolderHandlers{svc: d.Assets, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/asset-folders", g.space(rbac.AssetsWrite, afh.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/asset-folders", g.spaceMember(afh.list))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/asset-folders/{folderId}", g.space(rbac.AssetsWrite, afh.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/asset-folders/{folderId}", g.space(rbac.AssetsWrite, afh.delete))

	anh := &authnHandlers{sessions: d.Sessions, members: d.Memberships, passwords: d.Users, insecureCookies: d.InsecureCookies, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/auth/logout", anh.logout)
	mgmt.HandleFunc("GET /mgmt/v1/auth/me", anh.me)
	mgmt.HandleFunc("PUT /mgmt/v1/auth/password", anh.changePassword)

	uh := &userHandlers{svc: d.Users, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/users", g.requireAdmin(uh.create))
	mgmt.HandleFunc("GET /mgmt/v1/users", g.requireAdmin(uh.list))
	mgmt.HandleFunc("GET /mgmt/v1/users/{userId}", g.requireAdmin(uh.get))
	mgmt.HandleFunc("PUT /mgmt/v1/users/{userId}", g.requireAdmin(uh.update))
	mgmt.HandleFunc("PUT /mgmt/v1/users/{userId}/password", g.requireAdmin(uh.setPassword))
	mgmt.HandleFunc("DELETE /mgmt/v1/users/{userId}", g.requireAdmin(uh.delete))

	rh := &roleHandlers{svc: d.RBAC, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/roles", g.space(rbac.SpaceManage, rh.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/roles", g.space(rbac.SpaceManage, rh.list))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/roles/{roleId}", g.space(rbac.SpaceManage, rh.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/roles/{roleId}", g.space(rbac.SpaceManage, rh.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/roles/{roleId}", g.space(rbac.SpaceManage, rh.delete))

	wh := &webhookHandlers{svc: d.Webhooks, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/webhooks", g.space(rbac.SpaceManage, wh.create))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/webhooks", g.space(rbac.SpaceManage, wh.list))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/webhooks/{webhookId}", g.space(rbac.SpaceManage, wh.get))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/webhooks/{webhookId}", g.space(rbac.SpaceManage, wh.update))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/webhooks/{webhookId}", g.space(rbac.SpaceManage, wh.delete))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/webhooks/{webhookId}/deliveries", g.space(rbac.SpaceManage, wh.listDeliveries))
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/webhooks/{webhookId}/deliveries/{deliveryId}/redeliver", g.space(rbac.SpaceManage, wh.redeliver))

	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/remote-hooks", g.space(rbac.SpaceManage, wh.createRemote))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/remote-hooks", g.space(rbac.SpaceManage, wh.listRemote))
	mgmt.HandleFunc("PUT /mgmt/v1/spaces/{spaceId}/remote-hooks/{hookId}", g.space(rbac.SpaceManage, wh.updateRemote))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/remote-hooks/{hookId}", g.space(rbac.SpaceManage, wh.deleteRemote))

	mh := &memberHandlers{svc: d.RBAC, log: d.Log}
	mgmt.HandleFunc("POST /mgmt/v1/spaces/{spaceId}/members", g.space(rbac.SpaceManage, mh.add))
	mgmt.HandleFunc("GET /mgmt/v1/spaces/{spaceId}/members", g.space(rbac.SpaceManage, mh.list))
	mgmt.HandleFunc("DELETE /mgmt/v1/spaces/{spaceId}/members/{memberId}", g.space(rbac.SpaceManage, mh.remove))

	// One limiter, disjoint key prefixes (token:/user:/root/ip:) [R1,R2].
	limiter := newRateLimiter(d.RateLimitRPS, d.RateLimitBurst)
	if limiter != nil {
		d.Log.Info("rate limiter enabled", "rps", d.RateLimitRPS, "burst", d.RateLimitBurst)
	} else {
		d.Log.Warn("rate limiter disabled (EDIGO_RATE_LIMIT_RPS=0)")
	}
	ipKey := func(r *http.Request) string { return "ip:" + remoteHostOf(r) }

	mux.Handle("/mgmt/v1/", withAuth(d.Auth, d.Sessions, d.Log, rateLimit(limiter, principalKey, csrfGuard(d.Log, mgmt))))

	// Login: the only unauthenticated mgmt route, exact pattern (U12); it
	// still passes the outer middleware chain (request-id, logging, body cap).
	// IP-keyed limit on top of the credential throttle (double limiting is fine).
	mux.Handle("POST /mgmt/v1/auth/login", rateLimit(limiter, ipKey, http.HandlerFunc(anh.login)))

	// Delivery API: read-only, space inferred from the token.
	cdn := http.NewServeMux()
	dh := &deliveryHandlers{svc: d.Delivery, log: d.Log}
	cdn.HandleFunc("GET /cdn/v1/stories", dh.list)
	cdn.HandleFunc("GET /cdn/v1/stories/{fullSlug...}", dh.get)
	// nil SessionValidator: a session cookie is never honored on /cdn (U13)
	mux.Handle("/cdn/v1/", withAuth(d.Auth, nil, d.Log, rateLimit(limiter, principalKey, cdn)))

	// Public asset delivery: the ONLY unauthenticated route, registered as
	// an exact pattern on the outer mux so the /cdn/v1/ auth wrapper above
	// stays intact for stories (A19). ServeMux picks the more specific
	// pattern for asset paths.
	adh := &assetDeliveryHandlers{svc: d.AssetDelivery, log: d.Log}
	mux.Handle("GET /cdn/v1/assets/{assetId}/{filename}", rateLimit(limiter, ipKey, http.HandlerFunc(adh.serve)))

	var h http.Handler = mux
	h = MaxBody(d.MaxBodyBytes)(h)
	h = JSONHeaders(h)
	h = Logging(d.Log)(h)
	h = RequestID(d.NewRequestID)(h)
	return h
}
