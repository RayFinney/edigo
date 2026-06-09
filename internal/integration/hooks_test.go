package integration

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sunzinet/edigo/internal/domain/event"
)

func TestRequireFieldHookVetoesPublish(t *testing.T) {
	srv, b := newServerWithBus(t, withRequireFieldHook("seo_title"))

	published := make(chan event.Envelope, 8)
	if err := b.Subscribe("story.published", func(_ context.Context, env event.Envelope) error {
		published <- env
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	spaceID := createSpace(t, srv, "hook-space")
	createContentType(t, srv, spaceID, map[string]any{
		"name": "Page", "slug": "page", "kind": "root",
		"schema": []map[string]any{
			{"name": "title", "type": "text", "required": true},
			{"name": "seo_title", "type": "text"},
		},
	})
	pageType := contentTypeID(t, srv, spaceID, "page")

	storyID := createStory(t, srv, spaceID, "hooked", nil, pageType, map[string]any{"title": "T"})
	base := "/mgmt/v1/spaces/" + spaceID + "/stories/" + storyID

	// without seo_title the hook vetoes: 422 mentioning the hook
	status, resp := doJSON(t, srv, "PUT", base+"/publish", rootToken, nil)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("hook veto: expected 422, got %d (%v)", status, resp)
	}
	details, _ := resp["details"].(map[string]any)
	msg, _ := details["seo_title"].(string)
	if !strings.Contains(msg, "hook") {
		t.Fatalf("expected hook mention in veto detail, got %v", resp)
	}
	// the vetoed publish produced no event — the tx never opened
	select {
	case env := <-published:
		t.Fatalf("vetoed publish emitted event %+v", env)
	case <-time.After(1 * time.Second):
	}

	// with the field present the publish succeeds
	if status, _ := doJSON(t, srv, "PUT", base, rootToken, map[string]any{
		"name": "hooked", "content": map[string]any{"title": "T", "seo_title": "SEO"},
	}); status != http.StatusOK {
		t.Fatalf("update: %d", status)
	}
	if status, resp := doJSON(t, srv, "PUT", base+"/publish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("publish with field: expected 200, got %d (%v)", status, resp)
	}
	// the successful publish does emit its event
	select {
	case env := <-published:
		if env.EntityID != storyID {
			t.Fatalf("unexpected published event %+v", env)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("successful publish emitted no event")
	}
}
