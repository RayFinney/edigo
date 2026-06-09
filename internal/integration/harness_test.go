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
	"testing"

	"github.com/sunzinet/edigo/internal/adapters/bus"
	"github.com/sunzinet/edigo/internal/adapters/hooks"
	"github.com/sunzinet/edigo/internal/adapters/hooks/examples"
	"github.com/sunzinet/edigo/internal/adapters/httpapi"
	"github.com/sunzinet/edigo/internal/adapters/postgres"
	"github.com/sunzinet/edigo/internal/adapters/system"
	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/app/auth"
	appct "github.com/sunzinet/edigo/internal/app/contenttype"
	appdelivery "github.com/sunzinet/edigo/internal/app/delivery"
	appspace "github.com/sunzinet/edigo/internal/app/space"
	appstory "github.com/sunzinet/edigo/internal/app/story"
	apptoken "github.com/sunzinet/edigo/internal/app/token"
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
	storySvc := appstory.NewService(storyRepo, storyRepo, ctRepo, spaceRepo, tm, clock, idGen, outbox, hookReg)
	deliverySvc := appdelivery.NewService(postgres.NewDeliveryRepo(tm), spaceRepo)
	authSvc := auth.NewService(tokenRepo, rootToken)

	if cfg.requireField != "" {
		hookReg.RegisterBefore(app.HookStoryPublish, examples.RequireFieldOnPublish(cfg.requireField, storyRepo))
	}

	srv := httptest.NewServer(httpapi.New(httpapi.Deps{
		Log: log, DB: pool, Auth: authSvc,
		Spaces: spaceSvc, Tokens: tokenSvc, ContentTypes: ctSvc, Stories: storySvc, Delivery: deliverySvc,
		NewRequestID: idGen.NewID, MaxBodyBytes: 5 << 20,
	}))
	t.Cleanup(srv.Close)
	return srv, eventBus
}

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
