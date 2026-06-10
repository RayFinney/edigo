package integration

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	pluginDist   = "../../packages/plugin-host/dist/index.js"
	pluginScript = "../../packages/plugin-host/examples/slug-guard/plugin.mjs"
)

// requireNodePlugin skips unless node and the built plugin host are present.
func requireNodePlugin(t *testing.T) string {
	t.Helper()
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not on PATH; skipping cross-language plugin test")
	}
	if _, err := os.Stat(pluginDist); err != nil {
		t.Skip("plugin host not built (run npm test in packages/plugin-host); skipping")
	}
	return nodeBin
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return port
}

// TestSlugGuardPluginEndToEnd drives the real Node plugin through both
// surfaces: remote-hook veto on story.update and signed webhook receipt.
func TestSlugGuardPluginEndToEnd(t *testing.T) {
	nodeBin := requireNodePlugin(t)
	srv := newServer(t)
	spaceID := setupContentSpace(t, srv, "plugin-space")
	pageType := contentTypeID(t, srv, spaceID, "page")
	base := "/mgmt/v1/spaces/" + spaceID

	port := freePort(t)
	pluginURL := fmt.Sprintf("http://127.0.0.1:%d/", port)

	// register both surfaces FIRST — each returns its own secret
	status, wh := doJSON(t, srv, "POST", base+"/webhooks", rootToken, map[string]any{
		"name": "slug-guard", "url": pluginURL, "event_types": []string{"story.published"},
	})
	if status != http.StatusCreated {
		t.Fatalf("register webhook: %d %v", status, wh)
	}
	status, rh := doJSON(t, srv, "POST", base+"/remote-hooks", rootToken, map[string]any{
		"hook_point": "story.update", "url": pluginURL, "failure_mode": "closed", "timeout_ms": 3000,
	})
	if status != http.StatusCreated {
		t.Fatalf("register remote hook: %d %v", status, rh)
	}

	// start the actual Node plugin with both secrets
	eventsFile := filepath.Join(t.TempDir(), "events.txt")
	pluginPath, err := filepath.Abs(pluginScript)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nodeBin, pluginPath)
	cmd.Env = append(os.Environ(),
		"EDIGO_PLUGIN_SECRET="+wh["secret"].(string)+","+rh["secret"].(string),
		fmt.Sprintf("PORT=%d", port),
		"SLUG_GUARD_EVENTS_FILE="+eventsFile,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	waitFor(t, "plugin to listen", 15*time.Second, func() bool {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
		if err != nil {
			return false
		}
		conn.Close()
		return true
	})

	storyID := createStory(t, srv, spaceID, "guarded", nil, pageType, map[string]any{"title": "clean"})

	// 1) the Node plugin vetoes a TODO title through the remote-hook protocol
	status, resp := doJSON(t, srv, "PUT", base+"/stories/"+storyID, rootToken, map[string]any{
		"name": "guarded", "content": map[string]any{"title": "TODO finish this"},
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("plugin veto: expected 422, got %d (%v)", status, resp)
	}
	if details := resp["details"].(map[string]any); !strings.Contains(details["hook"].(string), "TODO") {
		t.Fatalf("veto message: %v", details)
	}

	// 2) clean updates pass through the plugin unchanged
	if status, _ := doJSON(t, srv, "PUT", base+"/stories/"+storyID, rootToken, map[string]any{
		"name": "guarded", "content": map[string]any{"title": "done"},
	}); status != http.StatusOK {
		t.Fatalf("clean update through plugin: %d", status)
	}

	// 3) publishing delivers a signed event the plugin verifies and records
	if status, _ := doJSON(t, srv, "PUT", base+"/stories/"+storyID+"/publish", rootToken, nil); status != http.StatusOK {
		t.Fatalf("publish: %d", status)
	}
	waitFor(t, "plugin to receive story.published", 15*time.Second, func() bool {
		data, err := os.ReadFile(eventsFile)
		return err == nil && strings.Contains(string(data), "story.published")
	})
}
