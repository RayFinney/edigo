package session

import (
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/sunzinet/edigo/internal/app/apptest"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/user"
)

type fakeUsers struct{ byEmail map[string]user.User }

func (f fakeUsers) GetByEmail(_ context.Context, email string) (user.User, error) {
	u, ok := f.byEmail[email]
	if !ok {
		return user.User{}, domain.ErrNotFound
	}
	return u, nil
}

type fakeSessions struct {
	byHash  map[string]Session
	users   map[string]user.User
	deleted []string
}

func newFakeSessions() *fakeSessions {
	return &fakeSessions{byHash: map[string]Session{}, users: map[string]user.User{}}
}

func (f *fakeSessions) Insert(_ context.Context, s Session) error {
	f.byHash[s.TokenHash] = s
	return nil
}

func (f *fakeSessions) Delete(_ context.Context, id string) error {
	f.deleted = append(f.deleted, id)
	for h, s := range f.byHash {
		if s.ID == id {
			delete(f.byHash, h)
		}
	}
	return nil
}

func (f *fakeSessions) DeleteAllForUser(_ context.Context, userID, exceptID string) error {
	for h, s := range f.byHash {
		if s.UserID == userID && s.ID != exceptID {
			delete(f.byHash, h)
		}
	}
	return nil
}

func (f *fakeSessions) GetByTokenHash(_ context.Context, hash string) (Session, user.User, error) {
	s, ok := f.byHash[hash]
	if !ok {
		return Session{}, user.User{}, domain.ErrNotFound
	}
	return s, f.users[s.UserID], nil
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) Now() time.Time { return c.t }

func newLoginService(t *testing.T) (*Service, *fakeSessions, *fakeClock) {
	t.Helper()
	hash, err := user.HashPassword("correct-password", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	alice := user.User{ID: "u1", Email: "alice@example.com", PasswordHash: hash}
	disabledAt := time.Now()
	bob := user.User{ID: "u2", Email: "bob@example.com", PasswordHash: hash, DisabledAt: &disabledAt}
	users := fakeUsers{byEmail: map[string]user.User{"alice@example.com": alice, "bob@example.com": bob}}
	sessions := newFakeSessions()
	sessions.users["u1"] = alice
	sessions.users["u2"] = bob
	clock := &fakeClock{t: time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)}
	svc := NewService(users, sessions, NewGate(2), NewThrottle(clock), clock, &apptest.IDGen{}, rand.Reader, 7*24*time.Hour)
	return svc, sessions, clock
}

func TestLoginSuccess(t *testing.T) {
	svc, sessions, clock := newLoginService(t)
	sess, u, raw, err := svc.Login(context.Background(), "  Alice@Example.com ", "correct-password", "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	if u.ID != "u1" || raw == "" || sess.CSRFToken == "" {
		t.Fatalf("login result: %+v", sess)
	}
	if sess.ExpiresAt != clock.t.Add(7*24*time.Hour) {
		t.Fatalf("expiry: %v", sess.ExpiresAt)
	}
	if _, ok := sessions.byHash[HashSessionToken(raw)]; !ok {
		t.Fatal("session not stored under token hash")
	}
}

func TestLoginUniformFailures(t *testing.T) {
	svc, _, _ := newLoginService(t)
	cases := []struct{ email, pw string }{
		{"alice@example.com", "wrong-password!"},         // wrong password
		{"ghost@example.com", "whatever-password"},       // unknown email (dummy verify)
		{"bob@example.com", "correct-password"},          // disabled user, right password
		{"alice@example.com", string(make([]byte, 600))}, // oversized
	}
	for _, tc := range cases {
		_, _, _, err := svc.Login(context.Background(), tc.email, tc.pw, "1.2.3.4")
		if !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatalf("%s: expected uniform ErrUnauthorized, got %v", tc.email, err)
		}
	}
}

func TestLoginThrottle(t *testing.T) {
	svc, _, clock := newLoginService(t)
	// 10 failures fill the window for both keys (unknown email counts too)
	for range 10 {
		_, _, _, err := svc.Login(context.Background(), "ghost@example.com", "bad-password!", "9.9.9.9")
		if !errors.Is(err, domain.ErrUnauthorized) {
			t.Fatal("expected 401 during ramp-up")
		}
	}
	if _, _, _, err := svc.Login(context.Background(), "ghost@example.com", "bad-password!", "9.9.9.9"); !errors.Is(err, domain.ErrTooManyRequests) {
		t.Fatalf("expected throttle, got %v", err)
	}
	// the IP key also throttles a different (existing!) email — uniform 429
	if _, _, _, err := svc.Login(context.Background(), "alice@example.com", "correct-password", "9.9.9.9"); !errors.Is(err, domain.ErrTooManyRequests) {
		t.Fatalf("expected ip throttle, got %v", err)
	}
	// window expiry restores access
	clock.t = clock.t.Add(16 * time.Minute)
	if _, _, _, err := svc.Login(context.Background(), "alice@example.com", "correct-password", "9.9.9.9"); err != nil {
		t.Fatalf("expected success after window, got %v", err)
	}
}

func TestValidateExpiry(t *testing.T) {
	svc, sessions, clock := newLoginService(t)
	_, _, raw, err := svc.Login(context.Background(), "alice@example.com", "correct-password", "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Validate(context.Background(), raw); err != nil {
		t.Fatalf("fresh session must validate: %v", err)
	}
	clock.t = clock.t.Add(8 * 24 * time.Hour)
	if _, _, err := svc.Validate(context.Background(), raw); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("expired session must 401")
	}
	if len(sessions.deleted) == 0 {
		t.Fatal("expired session must be deleted")
	}
}

func TestValidateDisabledUser(t *testing.T) {
	svc, sessions, _ := newLoginService(t)
	_, _, raw, err := svc.Login(context.Background(), "alice@example.com", "correct-password", "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	// disable alice after login — per-request join must reject immediately
	now := time.Now()
	alice := sessions.users["u1"]
	alice.DisabledAt = &now
	sessions.users["u1"] = alice
	if _, _, err := svc.Validate(context.Background(), raw); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatal("disabled user's session must 401")
	}
}

func TestThrottleEvictionBounded(t *testing.T) {
	clock := &fakeClock{t: time.Now()}
	th := NewThrottle(clock)
	// not feasible to insert 100k in a unit test loop cheaply? it is: ~100k map inserts is fine
	for i := range maxEntries + 50 {
		th.Fail(string(rune(i)) + "-key")
	}
	if len(th.entries) > maxEntries {
		t.Fatalf("throttle map exceeded cap: %d", len(th.entries))
	}
}
