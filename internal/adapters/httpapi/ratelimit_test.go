package httpapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimiterBucketMath(t *testing.T) {
	l := newRateLimiter(10, 20)
	now := time.Now()
	l.now = func() time.Time { return now }

	// full burst, then dry
	for i := 0; i < 20; i++ {
		if !l.allow("k") {
			t.Fatalf("request %d should pass within burst", i)
		}
	}
	if l.allow("k") {
		t.Fatal("21st immediate request should be limited")
	}

	// refill: 100ms at 10 rps = 1 token
	now = now.Add(100 * time.Millisecond)
	if !l.allow("k") {
		t.Fatal("should pass after refill")
	}
	if l.allow("k") {
		t.Fatal("only one token refilled")
	}
}

func TestRateLimiterKeyIsolation(t *testing.T) {
	l := newRateLimiter(1, 1)
	now := time.Now()
	l.now = func() time.Time { return now }
	if !l.allow("a") {
		t.Fatal("a should pass")
	}
	if !l.allow("b") {
		t.Fatal("b has its own bucket")
	}
	if l.allow("a") {
		t.Fatal("a is dry")
	}
}

func TestRateLimiterRegistryBounded(t *testing.T) {
	l := newRateLimiter(1, 1)
	now := time.Now()
	l.now = func() time.Time { return now }
	l.maxBuckets = 100

	for i := 0; i < 10_000; i++ {
		l.allow(fmt.Sprintf("ip:10.0.%d.%d", i/256, i%256))
	}
	if len(l.buckets) > 100 {
		t.Fatalf("registry grew to %d, cap is 100 (R1)", len(l.buckets))
	}
	// past the cap untracked keys fail open (R4)
	if !l.allow("ip:fresh-key") {
		t.Fatal("untracked key past cap must fail open")
	}

	// idle sweep reclaims
	now = now.Add(sweepEvery + idleAfter)
	l.allow("survivor")
	if len(l.buckets) != 1 {
		t.Fatalf("sweep should leave only the fresh key, got %d", len(l.buckets))
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	l := newRateLimiter(1, 2)
	now := time.Now()
	l.now = func() time.Time { return now }
	h := rateLimit(l, func(r *http.Request) string { return "fixed" }, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	status := func() (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
		return rec.Code, rec.Header().Get("Retry-After")
	}
	if code, _ := status(); code != http.StatusOK {
		t.Fatalf("first: %d", code)
	}
	if code, _ := status(); code != http.StatusOK {
		t.Fatalf("second (burst): %d", code)
	}
	code, retry := status()
	if code != http.StatusTooManyRequests || retry != "1" {
		t.Fatalf("third: %d retry-after %q, want 429/1", code, retry)
	}

	// nil limiter (disabled) is a passthrough
	off := rateLimit(nil, nil, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	rec := httptest.NewRecorder()
	off.ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
	if rec.Code != 200 {
		t.Fatalf("disabled limiter: %d", rec.Code)
	}
}
