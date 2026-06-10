// Package webhookworker implements the outbound HTTP side of webhook
// delivery and the SSRF-guarded client shared with the remote-hook
// dispatcher.
package webhookworker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"time"
)

// forbiddenPrefixes extends netip's built-in classifications with ranges
// they don't cover (W2). netip.Addr.IsPrivate already covers RFC1918 and
// fc00::/7 (ULA).
var forbiddenPrefixes = []netip.Prefix{
	netip.MustParsePrefix("fec0::/10"),          // deprecated site-local
	netip.MustParsePrefix("64:ff9b::/96"),       // NAT64
	netip.MustParsePrefix("100.64.0.0/10"),      // CGNAT
	netip.MustParsePrefix("192.0.0.0/24"),       // IETF protocol assignments
	netip.MustParsePrefix("255.255.255.255/32"), // broadcast
}

func forbiddenAddr(a netip.Addr) bool {
	a = a.Unmap() // ::ffff:10.0.0.1 → 10.0.0.1 before any check (W2)
	if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() ||
		a.IsLinkLocalMulticast() || a.IsMulticast() || a.IsUnspecified() {
		return true
	}
	for _, p := range forbiddenPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

var errPrivateTarget = errors.New("target resolves to a forbidden address range")

// guardedDialContext resolves the host ITSELF, vets every address, and
// dials a vetted IP literal — the hostname is never handed to a dialer
// after the check, so DNS cannot flip between check and connect (W1).
func guardedDialContext(allowPrivate bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		var lastErr error = errPrivateTarget
		for _, ip := range ips {
			if !allowPrivate && forbiddenAddr(ip) {
				continue
			}
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		return nil, fmt.Errorf("webhook dial %s: %w", host, lastErr)
	}
}

// GuardedClient is the only client that may perform webhook/remote-hook
// egress. Proxy is explicitly nil (a proxy would bypass the dial guard,
// W3); redirects are refused outright (downgrade/redirect bypass).
func GuardedClient(allowPrivate bool, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           guardedDialContext(allowPrivate),
			MaxIdleConns:          20,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("webhook targets must not redirect")
		},
	}
}
