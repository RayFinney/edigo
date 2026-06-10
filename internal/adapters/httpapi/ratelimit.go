package httpapi

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/sunzinet/edigo/internal/app/authz"
)

// rateLimiter is a keyed token bucket. In-memory and single-instance (same
// posture as edit locks); front with a CDN/WAF for distributed limiting.
// The registry is bounded: idle keys are swept every sweepEvery, and past
// maxBuckets new keys are admitted WITHOUT tracking (fail-open, R1/R4 —
// availability over strictness).
type rateLimiter struct {
	mu         sync.Mutex
	buckets    map[string]*bucket
	rps        float64
	burst      float64
	lastSweep  time.Time
	now        func() time.Time // test seam
	maxBuckets int
}

type bucket struct {
	tokens float64
	last   time.Time
}

const (
	sweepEvery        = 5 * time.Minute
	idleAfter         = 5 * time.Minute
	defaultMaxBuckets = 100_000
)

// newRateLimiter returns nil when rps <= 0 (disabled).
func newRateLimiter(rps, burst int) *rateLimiter {
	if rps <= 0 {
		return nil
	}
	if burst < rps {
		burst = rps
	}
	return &rateLimiter{
		buckets:    map[string]*bucket{},
		rps:        float64(rps),
		burst:      float64(burst),
		now:        time.Now,
		maxBuckets: defaultMaxBuckets,
		lastSweep:  time.Now(),
	}
}

func (l *rateLimiter) allow(key string) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.lastSweep) >= sweepEvery {
		l.sweepLocked(now)
	}
	b, ok := l.buckets[key]
	if !ok {
		if len(l.buckets) >= l.maxBuckets {
			return true // registry full: fail open rather than collapse (R1/R4)
		}
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	}
	// refill from the elapsed time; b.last only ever moves forward, so a
	// request can never reset another's accounting (R4)
	b.tokens = min(l.burst, b.tokens+now.Sub(b.last).Seconds()*l.rps)
	b.last = now
	if b.tokens >= 1 {
		b.tokens--
		return true
	}
	return false
}

func (l *rateLimiter) sweepLocked(now time.Time) {
	for k, b := range l.buckets {
		if now.Sub(b.last) >= idleAfter {
			delete(l.buckets, k)
		}
	}
	l.lastSweep = now
}

// principalKey buckets by stable identity: machine token, user, or — for
// unauthenticated/unresolved requests — the peer host. RemoteAddr only, no
// X-Forwarded-For (R2, consistent with the login throttle).
func principalKey(r *http.Request) string {
	switch p := authz.PrincipalFrom(r.Context()); p.Kind {
	case authz.KindToken:
		return "token:" + p.ID
	case authz.KindUser:
		return "user:" + p.ID
	case authz.KindRoot:
		return "root"
	default:
		return "ip:" + remoteHostOf(r)
	}
}

func remoteHostOf(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// rateLimit wraps next; key derivation runs per request so it can read the
// principal that withAuth resolved earlier in the chain.
func rateLimit(l *rateLimiter, keyOf func(*http.Request) string, next http.Handler) http.Handler {
	if l == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(keyOf(r)) {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, errorBody{Error: "rate_limited"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
