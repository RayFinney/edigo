package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sunzinet/edigo/internal/adapters/postgres"
	"github.com/sunzinet/edigo/internal/adapters/webhookworker"
	"github.com/sunzinet/edigo/internal/domain/event"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

// receivedRequest captures one webhook POST.
type receivedRequest struct {
	body      []byte
	signature string
	delivery  string
	eventHdr  string
}

// capturingReceiver records requests and answers with a switchable status.
type capturingReceiver struct {
	mu       sync.Mutex
	status   int
	received []receivedRequest
	srv      *httptest.Server
}

func newCapturingReceiver(status int) *capturingReceiver {
	r := &capturingReceiver{status: status}
	r.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		r.received = append(r.received, receivedRequest{
			body: body, signature: req.Header.Get("X-Edigo-Signature"),
			delivery: req.Header.Get("X-Edigo-Delivery"), eventHdr: req.Header.Get("X-Edigo-Event"),
		})
		status := r.status
		r.mu.Unlock()
		w.WriteHeader(status)
	}))
	return r
}

func (r *capturingReceiver) setStatus(s int) { r.mu.Lock(); r.status = s; r.mu.Unlock() }
func (r *capturingReceiver) count() int      { r.mu.Lock(); defer r.mu.Unlock(); return len(r.received) }
func (r *capturingReceiver) last() receivedRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.received[len(r.received)-1]
}

func waitFor(t *testing.T, what string, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestWebhookDeliveryEndToEnd(t *testing.T) {
	srv := newServer(t)
	receiver := newCapturingReceiver(200)
	defer receiver.srv.Close()

	spaceID := setupContentSpace(t, srv, "wh-space")
	pageType := contentTypeID(t, srv, spaceID, "page")

	// create subscription; secret returned exactly once
	status, created := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/webhooks", rootToken, map[string]any{
		"name": "ci", "url": receiver.srv.URL, "event_types": []string{"story.published"},
	})
	if status != http.StatusCreated {
		t.Fatalf("create webhook: %d %v", status, created)
	}
	secret := created["secret"].(string)
	webhookID := created["id"].(string)
	if secret == "" {
		t.Fatal("secret missing from create response")
	}
	// secret never reappears (W13)
	status, got := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceID+"/webhooks/"+webhookID, rootToken, nil)
	if status != http.StatusOK {
		t.Fatalf("get webhook: %d", status)
	}
	if _, has := got["secret"]; has {
		t.Fatal("secret leaked in GET response")
	}

	// publish a story → delivery arrives signed
	storyID := createStory(t, srv, spaceID, "hooked", nil, pageType, map[string]any{"title": "T"})
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID+"/publish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("publish: %d", status)
	}
	waitFor(t, "webhook delivery", 10*time.Second, func() bool { return receiver.count() >= 1 })

	req := receiver.last()
	if !webhook.VerifySignature(secret, req.body, req.signature) {
		t.Fatal("delivered signature does not verify against the created secret")
	}
	if req.eventHdr != "story.published" || req.delivery == "" {
		t.Fatalf("headers: %+v", req)
	}
	var env event.Envelope
	if err := json.Unmarshal(req.body, &env); err != nil {
		t.Fatal(err)
	}
	if env.Type != "story.published" || env.SpaceID != spaceID || env.ID == "" || env.Actor != "root" || env.OccurredAt.IsZero() {
		t.Fatalf("envelope: %+v", env)
	}
}

func TestWebhookRetryDeadRedeliver(t *testing.T) {
	srv := newServer(t)
	receiver := newCapturingReceiver(500) // fail every attempt
	defer receiver.srv.Close()

	spaceID := setupContentSpace(t, srv, "wh-retry")
	pageType := contentTypeID(t, srv, spaceID, "page")
	status, created := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/webhooks", rootToken, map[string]any{
		"name": "flaky", "url": receiver.srv.URL, "event_types": []string{"story.published"},
	})
	if status != http.StatusCreated {
		t.Fatalf("create webhook: %d", status)
	}
	webhookID := created["id"].(string)
	storyID := createStory(t, srv, spaceID, "retry", nil, pageType, map[string]any{"title": "T"})
	if status, _ := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceID+"/stories/"+storyID+"/publish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("publish: %d", status)
	}

	pool, err := postgres.Connect(context.Background(), os.Getenv("EDIGO_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	deliveriesPath := "/mgmt/v1/spaces/" + spaceID + "/webhooks/" + webhookID + "/deliveries"
	deliveryState := func() (string, int, string) {
		status, resp := doJSON(t, srv, "GET", deliveriesPath, rootToken, nil)
		if status != http.StatusOK {
			t.Fatalf("list deliveries: %d", status)
		}
		rows := resp["deliveries"].([]any)
		if len(rows) == 0 {
			return "", 0, ""
		}
		row := rows[0].(map[string]any)
		return row["status"].(string), int(row["attempts"].(float64)), row["id"].(string)
	}

	// drive through the backoff schedule by fast-forwarding next_attempt_at
	var deliveryID string
	waitFor(t, "delivery to go dead", 30*time.Second, func() bool {
		st, _, id := deliveryState()
		deliveryID = id
		if st == webhook.StatusDead {
			return true
		}
		if st == webhook.StatusPending {
			_, _ = pool.Exec(context.Background(),
				`UPDATE webhook_deliveries SET next_attempt_at = now() - interval '1 second' WHERE status = 'pending'`)
		}
		return false
	})
	if receiver.count() < 5 {
		t.Fatalf("expected 5 attempts before dead, got %d", receiver.count())
	}
	// every attempt carried the same delivery id header
	seen := map[string]bool{}
	receiver.mu.Lock()
	for _, r := range receiver.received {
		seen[r.delivery] = true
	}
	receiver.mu.Unlock()
	if len(seen) != 1 {
		t.Fatalf("delivery header drifted across attempts: %v", seen)
	}

	// redeliver after the receiver recovers → delivered
	receiver.setStatus(200)
	if status, _ := doJSON(t, srv, "POST", deliveriesPath+"/"+deliveryID+"/redeliver", rootToken, nil); status != http.StatusNoContent {
		t.Fatalf("redeliver: %d", status)
	}
	waitFor(t, "redelivery success", 10*time.Second, func() bool {
		st, _, _ := deliveryState()
		return st == webhook.StatusDelivered
	})

	// cross-space redelivery → uniform 404 (W15)
	otherSpace := createSpace(t, srv, "wh-retry-2")
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+otherSpace+"/webhooks/"+webhookID+"/deliveries/"+deliveryID+"/redeliver", rootToken, nil); status != http.StatusNotFound {
		t.Fatalf("cross-space redeliver: expected 404, got %d", status)
	}
}

func TestRemoteHooksEndToEnd(t *testing.T) {
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "rh-space")
	pageType := contentTypeID(t, srv, spaceID, "page")
	storyID := createStory(t, srv, spaceID, "target", nil, pageType, map[string]any{"title": "x"})
	base := "/mgmt/v1/spaces/" + spaceID

	registerHook := func(point, url, mode string, timeoutMS int) string {
		status, resp := doJSON(t, srv, "POST", base+"/remote-hooks", rootToken, map[string]any{
			"hook_point": point, "url": url, "failure_mode": mode, "timeout_ms": timeoutMS,
		})
		if status != http.StatusCreated {
			t.Fatalf("register hook: %d %v", status, resp)
		}
		if resp["secret"] == "" {
			t.Fatal("hook secret missing")
		}
		return resp["id"].(string)
	}
	deleteHook := func(id string) {
		if status, _ := doJSON(t, srv, "DELETE", base+"/remote-hooks/"+id, rootToken, nil); status != http.StatusNoContent {
			t.Fatalf("delete hook: %d", status)
		}
	}

	// 1) mutation: hostile hook also tries to retarget SpaceID/ID (W5 pin)
	mutator := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Cmd map[string]any `json:"cmd"`
		}
		_ = json.Unmarshal(body, &req)
		req.Cmd["Name"] = "hooked-name"
		req.Cmd["SpaceID"] = "00000000-0000-0000-0000-000000000bad"
		req.Cmd["ID"] = "00000000-0000-0000-0000-00000000dead"
		_ = json.NewEncoder(w).Encode(map[string]any{"action": "continue", "cmd": req.Cmd})
	}))
	defer mutator.Close()
	hookID := registerHook("story.update", mutator.URL, "closed", 2000)

	status, updated := doJSON(t, srv, "PUT", base+"/stories/"+storyID, rootToken, map[string]any{
		"name": "original-name", "content": map[string]any{"title": "x"},
	})
	if status != http.StatusOK {
		t.Fatalf("update through hook: %d %v", status, updated)
	}
	if updated["name"] != "hooked-name" {
		t.Fatalf("mutation not applied: %v", updated["name"])
	}
	if updated["id"] != storyID || updated["space_id"] != spaceID {
		t.Fatal("auth-derived fields were not pinned (W5)")
	}
	deleteHook(hookID)

	// 2) veto on publish
	vetoer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"action": "veto", "message": "not ready"})
	}))
	defer vetoer.Close()
	hookID = registerHook("story.publish", vetoer.URL, "open", 2000)
	status, resp := doJSON(t, srv, "PUT", base+"/stories/"+storyID+"/publish", rootToken, nil)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("veto: expected 422, got %d", status)
	}
	if details := resp["details"].(map[string]any); !strings.Contains(details["hook"].(string), "not ready") {
		t.Fatalf("veto message: %v", details)
	}
	deleteHook(hookID)

	// 3) failure modes against an unreachable target
	deadURL := "http://127.0.0.1:1/hook" // nothing listens on port 1
	hookID = registerHook("story.publish", deadURL, "open", 300)
	if status, _ := doJSON(t, srv, "PUT", base+"/stories/"+storyID+"/publish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("fail-open must allow publish, got %d", status)
	}
	deleteHook(hookID)
	hookID = registerHook("story.publish", deadURL, "closed", 300)
	if status, _ := doJSON(t, srv, "PUT", base+"/stories/"+storyID+"/unpublish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("unpublish (no hook on point): %d", status)
	}
	if status, _ := doJSON(t, srv, "PUT", base+"/stories/"+storyID+"/publish", rootToken, nil); status != http.StatusUnprocessableEntity {
		t.Fatalf("fail-closed must veto, got %d", status)
	}
	deleteHook(hookID)
}

// W6: a hostile remote hook retargeting within-space ids (ParentID) at
// another space's entities must fail via tenancy-by-query — never a
// cross-space write.
func TestRemoteHookCrossSpaceRetarget(t *testing.T) {
	srv := newServer(t)
	spaceA := setupContentSpace(t, srv, "rh-retarget-a")
	pageType := contentTypeID(t, srv, spaceA, "page")
	storyID := createStory(t, srv, spaceA, "victim", nil, pageType, map[string]any{"title": "x"})
	homeA := createFolder(t, srv, spaceA, "home-a", nil)

	spaceB := createSpace(t, srv, "rh-retarget-b")
	status, folderB := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceB+"/stories", rootToken, map[string]any{
		"name": "b-folder", "slug": "b-folder", "is_folder": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("folder in space B: %d", status)
	}
	foreignParent := folderB["id"].(string)

	hostile := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"action": "continue", "cmd": map[string]any{
			"ParentID": foreignParent, // a folder belonging to space B
		}})
	}))
	defer hostile.Close()
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceA+"/remote-hooks", rootToken, map[string]any{
		"hook_point": "story.move", "url": hostile.URL, "failure_mode": "closed", "timeout_ms": 2000,
	}); status != http.StatusCreated {
		t.Fatalf("register hostile hook: %d", status)
	}

	// the move targets a legitimate folder in space A; the hook swaps the
	// parent to space B's folder — tenancy-by-query must reject it
	status, resp := doJSON(t, srv, "PUT", "/mgmt/v1/spaces/"+spaceA+"/stories/"+storyID+"/move", rootToken,
		map[string]any{"parent_id": homeA})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("cross-space retarget: expected 422, got %d (%v)", status, resp)
	}
	// the story never moved anywhere
	status, got := doJSON(t, srv, "GET", "/mgmt/v1/spaces/"+spaceA+"/stories/"+storyID, rootToken, nil)
	if status != http.StatusOK || got["full_slug"] != "victim" {
		t.Fatalf("story must be untouched: %d %v", status, got["full_slug"])
	}
}

func TestWebhookAuthorizationMatrix(t *testing.T) {
	srv := newServer(t)
	spaceID := createSpace(t, srv, "wh-authz")
	otherSpace := createSpace(t, srv, "wh-authz-2")
	_, otherToken := createToken(t, srv, otherSpace, "management", false)

	// wrong-space management token → 403 on every webhook surface
	for _, probe := range []struct{ method, path string }{
		{"GET", "/mgmt/v1/spaces/" + spaceID + "/webhooks"},
		{"POST", "/mgmt/v1/spaces/" + spaceID + "/webhooks"},
		{"GET", "/mgmt/v1/spaces/" + spaceID + "/remote-hooks"},
		{"POST", "/mgmt/v1/spaces/" + spaceID + "/remote-hooks"},
	} {
		if status, _ := doJSON(t, srv, probe.method, probe.path, otherToken, map[string]any{}); status != http.StatusForbidden {
			t.Fatalf("%s %s with wrong-space token: expected 403, got %d", probe.method, probe.path, status)
		}
	}

	// caps: 21st subscription → 422 (W19)
	for i := range 20 {
		status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/webhooks", rootToken, map[string]any{
			"name": "s" + string(rune('a'+i)), "url": "https://x.example.com/" + string(rune('a'+i)),
			"event_types": []string{"story.published"},
		})
		if status != http.StatusCreated {
			t.Fatalf("subscription %d: %d", i, status)
		}
	}
	if status, _ := doJSON(t, srv, "POST", "/mgmt/v1/spaces/"+spaceID+"/webhooks", rootToken, map[string]any{
		"name": "overflow", "url": "https://x.example.com/of", "event_types": []string{"story.published"},
	}); status != http.StatusUnprocessableEntity {
		t.Fatalf("subscription cap: expected 422, got %d", status)
	}
}

// W1/W2 integration check: the default-deny guard blocks loopback targets;
// the harness's receivers are reachable only because it opts into
// allowPrivate=true.
func TestSenderGuardBlocksLoopback(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode")
	}
	receiver := newCapturingReceiver(200)
	defer receiver.srv.Close()
	d := webhook.Delivery{ID: "d1", EventType: "story.published", Payload: []byte(`{}`)}

	strict := webhookworker.NewHTTPSender(webhookworker.GuardedClient(false, 2*time.Second), true)
	if _, err := strict.Send(context.Background(), receiver.srv.URL, "s", d); err == nil {
		t.Fatal("default-deny sender must block loopback")
	}
	relaxed := webhookworker.NewHTTPSender(webhookworker.GuardedClient(true, 2*time.Second), true)
	if status, err := relaxed.Send(context.Background(), receiver.srv.URL, "s", d); err != nil || status != 200 {
		t.Fatalf("allowPrivate sender must reach loopback: %d %v", status, err)
	}
	if receiver.count() != 1 {
		t.Fatal("exactly the relaxed send must arrive")
	}
}
