// Package integration wires the full stack (real Postgres, real HTTP
// handlers) and exercises it end-to-end. Tests require a database:
//
//	docker compose up -d
//	$env:EDIGO_TEST_DATABASE_URL = "postgres://edigo:edigo@localhost:5432/edigo?sslmode=disable"
//	go test ./internal/integration/
//
// Without EDIGO_TEST_DATABASE_URL (or with -short) every test skips.
package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/sunzinet/edigo/internal/domain"

	"github.com/sunzinet/edigo/internal/adapters/bus"
	editlockadapter "github.com/sunzinet/edigo/internal/adapters/editlock"
	"github.com/sunzinet/edigo/internal/adapters/hooks"
	"github.com/sunzinet/edigo/internal/adapters/hooks/examples"
	"github.com/sunzinet/edigo/internal/adapters/httpapi"
	"github.com/sunzinet/edigo/internal/adapters/imgproxy"
	"github.com/sunzinet/edigo/internal/adapters/postgres"
	"github.com/sunzinet/edigo/internal/adapters/remotehooks"
	"github.com/sunzinet/edigo/internal/adapters/s3"
	"github.com/sunzinet/edigo/internal/adapters/system"
	"github.com/sunzinet/edigo/internal/adapters/webhookworker"
	"github.com/sunzinet/edigo/internal/app"
	appasset "github.com/sunzinet/edigo/internal/app/asset"
	appassetdelivery "github.com/sunzinet/edigo/internal/app/assetdelivery"
	"github.com/sunzinet/edigo/internal/app/auth"
	appct "github.com/sunzinet/edigo/internal/app/contenttype"
	appdelivery "github.com/sunzinet/edigo/internal/app/delivery"
	"github.com/sunzinet/edigo/internal/app/editlock"
	apprbac "github.com/sunzinet/edigo/internal/app/rbac"
	appsession "github.com/sunzinet/edigo/internal/app/session"
	appspace "github.com/sunzinet/edigo/internal/app/space"
	appstory "github.com/sunzinet/edigo/internal/app/story"
	apptoken "github.com/sunzinet/edigo/internal/app/token"
	appuser "github.com/sunzinet/edigo/internal/app/user"
	appwebhook "github.com/sunzinet/edigo/internal/app/webhook"
	"github.com/sunzinet/edigo/internal/domain/event"
	webhookdomain "github.com/sunzinet/edigo/internal/domain/webhook"
)

const rootToken = "integration-root-token-0123456789abcdef"

type serverCfg struct {
	requireField string // registers the example require-field publish hook
}

type serverOption func(*serverCfg)

func withRequireFieldHook(field string) serverOption {
	return func(c *serverCfg) { c.requireField = field }
}

func newServer(t *testing.T, opts ...serverOption) *httptest.Server {
	srv, _ := newServerWithBus(t, opts...)
	return srv
}

func newServerWithBus(t *testing.T, opts ...serverOption) (*httptest.Server, *bus.Bus) {
	t.Helper()
	var cfg serverCfg
	for _, opt := range opts {
		opt(&cfg)
	}
	if testing.Short() {
		t.Skip("integration tests skipped in -short mode")
	}
	url := os.Getenv("EDIGO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("EDIGO_TEST_DATABASE_URL not set; skipping integration test")
	}
	if err := postgres.Migrate(url); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := postgres.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	// Fresh state per test; CASCADE clears all space-referencing tables.
	// The outbox has no FK and is truncated explicitly.
	if _, err := pool.Exec(context.Background(), `TRUNCATE spaces CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	if _, err := pool.Exec(context.Background(), `TRUNCATE outbox`); err != nil {
		t.Fatalf("truncate outbox: %v", err)
	}
	// users sit outside the space tree; cascade clears sessions/memberships
	if _, err := pool.Exec(context.Background(), `TRUNCATE users CASCADE`); err != nil {
		t.Fatalf("truncate users: %v", err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	idGen := system.IDGen{}
	clock := system.Clock{}
	tm := postgres.NewTxManager(pool)
	hookReg := hooks.NewRegistry(log)
	outbox := postgres.NewOutbox(tm, idGen, clock)

	eventBus := bus.New(log)
	t.Cleanup(func() { eventBus.Close() })
	fwdCtx, fwdCancel := context.WithCancel(context.Background())
	t.Cleanup(fwdCancel)
	go bus.NewForwarder(outbox, tm, clock, eventBus, log).Run(fwdCtx)

	spaceRepo := postgres.NewSpaceRepo(tm)
	tokenRepo := postgres.NewTokenRepo(tm)
	ctRepo := postgres.NewContentTypeRepo(tm)
	spaceSvc := appspace.NewService(spaceRepo, tm, clock, idGen, outbox, hookReg)
	tokenSvc := apptoken.NewService(tokenRepo, spaceRepo, tm, clock, idGen, hookReg, rand.Reader)
	ctSvc := appct.NewService(ctRepo, tm, clock, idGen, outbox, hookReg)
	storyRepo := postgres.NewStoryRepo(tm)
	assetRepo := postgres.NewAssetRepo(tm)
	storySvc := appstory.NewService(storyRepo, storyRepo, ctRepo, spaceRepo, assetRepo, tm, clock, idGen, outbox, hookReg)
	deliverySvc := appdelivery.NewService(postgres.NewDeliveryRepo(tm), spaceRepo, ctRepo, assetRepo)
	authSvc := auth.NewService(tokenRepo, rootToken)

	if cfg.requireField != "" {
		hookReg.RegisterBefore(app.HookStoryPublish, examples.RequireFieldOnPublish(cfg.requireField, storyRepo))
	}

	gate := appsession.NewGate(4)
	throttle := appsession.NewThrottle(clock)
	userRepo := postgres.NewUserRepo(tm)
	sessionRepo := postgres.NewSessionRepo(tm)
	sessionSvc := appsession.NewService(userRepo, sessionRepo, gate, throttle, clock, idGen, rand.Reader, 7*24*time.Hour)
	userSvc := appuser.NewService(userRepo, sessionSvc, tm, clock, idGen, outbox, hookReg, rand.Reader)
	roleRepo := postgres.NewRoleRepo(tm)
	memberRepo := postgres.NewMembershipRepo(tm)
	rbacSvc := apprbac.NewService(roleRepo, memberRepo, userRepo.Exists, tm, clock, idGen, outbox, hookReg)
	webhookRepo := postgres.NewWebhookRepo(tm)
	remoteHookRepo := postgres.NewRemoteHookRepo(tm)
	// allowHTTP=true: integration receivers are local httptest servers
	webhookSvc := appwebhook.NewService(webhookRepo, webhookRepo, remoteHookRepo, tm, clock, idGen, outbox, hookReg, rand.Reader, true)
	enqueue := appwebhook.NewEnqueueSubscriber(webhookRepo, webhookRepo, idGen, clock)
	for _, eventType := range event.SpaceScopedTypes {
		if err := eventBus.Subscribe(eventType, enqueue); err != nil {
			t.Fatalf("subscribe enqueue: %v", err)
		}
	}
	// allowPrivate=true so httptest (loopback) receivers are reachable —
	// the default-deny guard itself is covered by dedicated tests.
	guarded := webhookworker.GuardedClient(true, 5*time.Second)
	sender := webhookworker.NewHTTPSender(guarded, true)
	go appwebhook.NewWorker(webhookRepo, sender, clock, slogWorker{log}, 100*time.Millisecond).Run(fwdCtx)
	dispatcher := remotehooks.NewDispatcher(remoteHookRepo, guarded, log, true)
	for _, point := range webhookdomain.AllowedHookPoints {
		hookReg.RegisterBefore(point, dispatcher.Before(point))
	}

	// Assets: real S3 when EDIGO_TEST_S3_ENDPOINT is set (compose MinIO),
	// in-memory blob store otherwise — the full HTTP+DB path runs either way.
	var blob app.BlobStore = newMemBlob()
	if endpoint := os.Getenv("EDIGO_TEST_S3_ENDPOINT"); endpoint != "" {
		s3Store, err := s3.New(context.Background(), endpoint,
			os.Getenv("EDIGO_TEST_S3_ACCESS_KEY"), os.Getenv("EDIGO_TEST_S3_SECRET_KEY"),
			os.Getenv("EDIGO_TEST_S3_BUCKET"), false)
		if err != nil {
			t.Fatalf("s3 store: %v", err)
		}
		blob = s3Store
	}
	assetFolderRepo := postgres.NewAssetFolderRepo(tm)
	assetSvc := appasset.NewService(assetRepo, assetFolderRepo, spaceRepo, blob, tm, clock, idGen, outbox, hookReg, http.DetectContentType, slogWarn{log})
	var imageProxy appassetdelivery.ImageProxy
	if u := os.Getenv("EDIGO_TEST_IMGPROXY_URL"); u != "" {
		client, err := imgproxy.New(u,
			os.Getenv("EDIGO_TEST_IMGPROXY_KEY"), os.Getenv("EDIGO_TEST_IMGPROXY_SALT"),
			os.Getenv("EDIGO_TEST_S3_BUCKET"))
		if err != nil {
			t.Fatalf("imgproxy client: %v", err)
		}
		imageProxy = client
	}
	assetDeliverySvc := appassetdelivery.NewService(assetRepo, blob, imageProxy)

	srv := httptest.NewServer(httpapi.New(httpapi.Deps{
		Log: log, DB: pool, Auth: authSvc,
		Spaces: spaceSvc, Tokens: tokenSvc, ContentTypes: ctSvc, Stories: storySvc, Delivery: deliverySvc,
		Assets:          assetSvc,
		AssetDelivery:   assetDeliverySvc,
		Sessions:        sessionSvc,
		Roles:           memberRepo,
		Memberships:     memberRepo,
		Users:           userSvc,
		RBAC:            rbacSvc,
		Webhooks:        webhookSvc,
		// short TTL so the lock-expiry test stays cheap
		Locks:           editlock.NewService(editlockadapter.NewMemoryStore(), clock, 2*time.Second),
		InsecureCookies: true, // httptest serves plain HTTP
		NewRequestID:    idGen.NewID, MaxBodyBytes: 5 << 20,
		MaxAssetBytes: 256 << 10, // small cap so oversize tests stay cheap
	}))
	t.Cleanup(srv.Close)
	return srv, eventBus
}

// memBlob is the in-memory BlobStore used when no S3 endpoint is configured.
type memBlob struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func newMemBlob() *memBlob { return &memBlob{objects: map[string][]byte{}} }

func (b *memBlob) Put(_ context.Context, key, _ string, _ int64, r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.objects[key] = data
	return nil
}

func (b *memBlob) Get(_ context.Context, key string) (io.ReadCloser, int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	data, ok := b.objects[key]
	if !ok {
		return nil, 0, domain.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(data)), int64(len(data)), nil
}

func (b *memBlob) Delete(_ context.Context, key string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.objects, key)
	return nil
}

// slogWarn adapts *slog.Logger to the asset service's Logger port.
type slogWarn struct{ l *slog.Logger }

func (s slogWarn) Warn(msg string, args ...any) { s.l.Warn(msg, args...) }

// slogWorker adapts *slog.Logger to the webhook worker's logger port.
type slogWorker struct{ l *slog.Logger }

func (s slogWorker) Warn(msg string, args ...any)  { s.l.Warn(msg, args...) }
func (s slogWorker) Error(msg string, args ...any) { s.l.Error(msg, args...) }

// doJSON sends a request and decodes the JSON response (nil for 204/empty).
func doJSON(t *testing.T, srv *httptest.Server, method, path, bearer string, body any) (int, map[string]any) {
	t.Helper()
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, srv.URL+path, reqBody)
	if err != nil {
		t.Fatal(err)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var decoded map[string]any
	if len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatalf("%s %s: invalid JSON response %q", method, path, raw)
		}
	}
	return resp.StatusCode, decoded
}

// createSpace provisions a space via the API and returns its id.
func createSpace(t *testing.T, srv *httptest.Server, slug string) string {
	t.Helper()
	status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces", rootToken, map[string]any{
		"name": slug, "slug": slug,
		"default_language": "en", "languages": []string{"en", "de"},
	})
	if status != http.StatusCreated {
		t.Fatalf("create space: status %d, resp %v", status, resp)
	}
	return resp["id"].(string)
}

// createToken provisions a token and returns its id and raw value.
func createToken(t *testing.T, srv *httptest.Server, spaceID, grade string, publishedOnly bool) (id, raw string) {
	t.Helper()
	status, resp := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/tokens", rootToken, map[string]any{
		"name": "test-" + grade, "grade": grade, "published_only": publishedOnly,
	})
	if status != http.StatusCreated {
		t.Fatalf("create token: status %d, resp %v", status, resp)
	}
	return resp["id"].(string), resp["token"].(string)
}
