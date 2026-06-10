package remotehooks

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appstory "github.com/sunzinet/edigo/internal/app/story"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/webhook"
)

type fakeSource struct{ hooks []webhook.RemoteHook }

func (f fakeSource) ListEnabled(context.Context, string, string) ([]webhook.RemoteHook, error) {
	return f.hooks, nil
}

func testDispatcher(hooks ...webhook.RemoteHook) *Dispatcher {
	return NewDispatcher(fakeSource{hooks: hooks},
		&http.Client{Timeout: 10 * time.Second},
		slog.New(slog.NewTextHandler(io.Discard, nil)), true)
}

func hookFor(url, mode string) webhook.RemoteHook {
	return webhook.RemoteHook{ID: "h1", SpaceID: "sp", URL: url, Secret: "sec",
		TimeoutMS: 1000, FailureMode: mode}
}

// hookServer responds with a canned wire response after verifying the
// request signature.
func hookServer(t *testing.T, respond func(req wireRequest) any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !webhook.VerifySignature("sec", body, r.Header.Get("X-Edigo-Signature")) {
			t.Error("dispatcher request signature invalid")
		}
		var req wireRequest
		_ = json.Unmarshal(body, &req)
		_ = json.NewEncoder(w).Encode(respond(req))
	}))
}

func updateCmd() appstory.UpdateCmd {
	return appstory.UpdateCmd{SpaceID: "sp", ID: "st1", Name: "Old", Content: map[string]any{"title": "x"}}
}

func TestDispatcherMutates(t *testing.T) {
	srv := hookServer(t, func(req wireRequest) any {
		var cmd map[string]any
		_ = json.Unmarshal(req.Cmd, &cmd)
		cmd["Name"] = "Mutated"
		return map[string]any{"action": "continue", "cmd": cmd}
	})
	defer srv.Close()

	out, err := testDispatcher(hookFor(srv.URL, "closed")).Before("story.update")(context.Background(), updateCmd())
	if err != nil {
		t.Fatal(err)
	}
	got := out.(appstory.UpdateCmd)
	if got.Name != "Mutated" || got.SpaceID != "sp" || got.ID != "st1" {
		t.Fatalf("mutation result: %+v", got)
	}
}

func TestDispatcherPinsAuthFields(t *testing.T) {
	// hostile hook tries to retarget the command (W5)
	srv := hookServer(t, func(req wireRequest) any {
		return map[string]any{"action": "continue", "cmd": map[string]any{
			"SpaceID": "victim-space", "ID": "victim-story", "Name": "Sneaky",
		}}
	})
	defer srv.Close()

	out, err := testDispatcher(hookFor(srv.URL, "closed")).Before("story.update")(context.Background(), updateCmd())
	if err != nil {
		t.Fatal(err)
	}
	got := out.(appstory.UpdateCmd)
	if got.SpaceID != "sp" || got.ID != "st1" {
		t.Fatalf("auth-derived fields must be pinned: %+v", got)
	}
	if got.Name != "Sneaky" {
		t.Fatal("allowlisted field must still merge")
	}
}

func TestDispatcherVeto(t *testing.T) {
	srv := hookServer(t, func(wireRequest) any {
		return map[string]any{"action": "veto", "message": "title \x00contains TODO\n" + strings.Repeat("x", 500)}
	})
	defer srv.Close()

	_, err := testDispatcher(hookFor(srv.URL, "open")).Before("story.update")(context.Background(), updateCmd())
	v, ok := domain.AsValidation(err)
	if !ok {
		t.Fatalf("expected validation veto, got %v", err)
	}
	msg := v.Details["hook"]
	if strings.ContainsAny(msg, "\x00\n") || len(msg) > 200 {
		t.Fatalf("veto message not sanitized: %q", msg)
	}
}

func TestDispatcherFailureModes(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second) // exceeds the 200ms hook timeout
	}))
	defer dead.Close()

	slow := hookFor(dead.URL, webhook.FailureOpen)
	slow.TimeoutMS = 200
	out, err := testDispatcher(slow).Before("story.update")(context.Background(), updateCmd())
	if err != nil {
		t.Fatalf("fail-open must continue: %v", err)
	}
	if out.(appstory.UpdateCmd).Name != "Old" {
		t.Fatal("fail-open must keep the original cmd")
	}

	slow.FailureMode = webhook.FailureClosed
	_, err = testDispatcher(slow).Before("story.update")(context.Background(), updateCmd())
	if _, ok := domain.AsValidation(err); !ok {
		t.Fatalf("fail-closed must veto: %v", err)
	}
}

func TestDispatcherChainsOrderedMutations(t *testing.T) {
	first := hookServer(t, func(req wireRequest) any {
		var cmd map[string]any
		_ = json.Unmarshal(req.Cmd, &cmd)
		cmd["Name"] = cmd["Name"].(string) + "+1"
		return map[string]any{"action": "continue", "cmd": cmd}
	})
	defer first.Close()
	second := hookServer(t, func(req wireRequest) any {
		var cmd map[string]any
		_ = json.Unmarshal(req.Cmd, &cmd)
		cmd["Name"] = cmd["Name"].(string) + "+2"
		return map[string]any{"action": "continue", "cmd": cmd}
	})
	defer second.Close()

	h1, h2 := hookFor(first.URL, "closed"), hookFor(second.URL, "closed")
	h2.ID = "h2"
	out, err := testDispatcher(h1, h2).Before("story.update")(context.Background(), updateCmd())
	if err != nil {
		t.Fatal(err)
	}
	if got := out.(appstory.UpdateCmd).Name; got != "Old+1+2" {
		t.Fatalf("chain order broken: %q", got)
	}
}

func TestDispatcherRejectsGarbage(t *testing.T) {
	cases := []http.HandlerFunc{
		func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("not json")) },
		func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"action":"explode"}`)) },
		func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) },
		func(w http.ResponseWriter, r *http.Request) { // oversized body (W8)
			_, _ = w.Write([]byte(`{"action":"continue","message":"`))
			_, _ = w.Write([]byte(strings.Repeat("x", maxResponseBytes+10)))
			_, _ = w.Write([]byte(`"}`))
		},
	}
	for i, handler := range cases {
		srv := httptest.NewServer(handler)
		h := hookFor(srv.URL, webhook.FailureClosed)
		_, err := testDispatcher(h).Before("story.update")(context.Background(), updateCmd())
		srv.Close()
		if _, ok := domain.AsValidation(err); !ok {
			t.Fatalf("case %d: closed mode must veto on garbage, got %v", i, err)
		}
	}
}

func TestDispatcherPassThroughWithoutHooks(t *testing.T) {
	out, err := testDispatcher().Before("story.update")(context.Background(), updateCmd())
	got := out.(appstory.UpdateCmd)
	if err != nil || got.Name != "Old" {
		t.Fatalf("no hooks must pass through: %+v %v", got, err)
	}
}

func TestDispatcherUnknownPointPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("non-allowlisted point must panic at wiring time")
		}
	}()
	_ = testDispatcher().Before("user.create")
}
