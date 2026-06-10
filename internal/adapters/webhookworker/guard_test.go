package webhookworker

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestForbiddenAddr(t *testing.T) {
	forbidden := []string{
		"127.0.0.1", "::1",
		"10.1.2.3", "172.16.0.1", "192.168.1.1",
		"169.254.169.254", "fe80::1",
		"fc00::1", "fd12::1",
		"fec0::1",
		"64:ff9b::a00:1", // NAT64-wrapped 10.0.0.1
		"100.64.0.1",     // CGNAT
		"192.0.0.1",
		"255.255.255.255",
		"0.0.0.0", "::",
		"::ffff:10.0.0.1", // v4-mapped v6 (W2)
		"224.0.0.1", "ff02::1",
	}
	for _, raw := range forbidden {
		if !forbiddenAddr(netip.MustParseAddr(raw)) {
			t.Fatalf("%s must be forbidden", raw)
		}
	}
	allowed := []string{"93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946", "8.8.8.8"}
	for _, raw := range allowed {
		if forbiddenAddr(netip.MustParseAddr(raw)) {
			t.Fatalf("%s must be allowed", raw)
		}
	}
}

func TestGuardedClientBlocksLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	blocked := GuardedClient(false, 5*time.Second)
	if _, err := blocked.Get(srv.URL); err == nil {
		t.Fatal("loopback target must be blocked by default")
	}
	permitted := GuardedClient(true, 5*time.Second)
	resp, err := permitted.Get(srv.URL)
	if err != nil {
		t.Fatalf("allowPrivate must permit loopback: %v", err)
	}
	resp.Body.Close()
}

func TestGuardedClientRefusesRedirects(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://example.com/elsewhere", http.StatusFound)
	}))
	defer target.Close()
	client := GuardedClient(true, 5*time.Second)
	if _, err := client.Get(target.URL); err == nil {
		t.Fatal("redirects must be refused")
	}
}
