// Package session implements login, logout, and session validation.
package session

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/sunzinet/edigo/internal/app"
	"github.com/sunzinet/edigo/internal/domain"
	"github.com/sunzinet/edigo/internal/domain/user"
)

// Session is the server-side record; the raw token exists only in the
// cookie, SHA-256-hashed at rest (U8).
type Session struct {
	ID        string
	UserID    string
	TokenHash string
	CSRFToken string
	CreatedAt time.Time
	ExpiresAt time.Time
}

type Users interface {
	GetByEmail(ctx context.Context, email string) (user.User, error)
}

type Repo interface {
	Insert(ctx context.Context, s Session) error
	Delete(ctx context.Context, id string) error
	DeleteAllForUser(ctx context.Context, userID, exceptID string) error
	// GetByTokenHash joins the user row (per-request join: disable/demote
	// take effect immediately, U17).
	GetByTokenHash(ctx context.Context, hash string) (Session, user.User, error)
}

type Service struct {
	users    Users
	repo     Repo
	gate     *Gate
	throttle *Throttle
	clock    app.Clock
	ids      app.IDGenerator
	rand     io.Reader
	ttl      time.Duration
}

func NewService(users Users, repo Repo, gate *Gate, throttle *Throttle, clock app.Clock, ids app.IDGenerator, rand io.Reader, ttl time.Duration) *Service {
	// Pre-warm the dummy hash so its one-time argon2 derivation happens
	// here, sequentially, instead of ungated inside a hostile login (U1).
	user.DummyHash()
	return &Service{users: users, repo: repo, gate: gate, throttle: throttle, clock: clock, ids: ids, rand: rand, ttl: ttl}
}

func HashSessionToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func emailKey(email string) string { return "login-email:" + email }
func ipKey(ip string) string       { return "login-ip:" + ip }

// UserFailKey throttles authenticated current-password attempts (U22).
func UserFailKey(userID string) string { return "pwcheck-user:" + userID }

// Login order (U3/U4): throttle → load-or-dummy → verify → disabled →
// create. Every failure mode returns the same ErrUnauthorized; both
// throttle keys count every failure regardless of account existence.
func (s *Service) Login(ctx context.Context, email, password, remoteIP string) (Session, user.User, string, error) {
	email = user.NormalizeEmail(email)
	keys := []string{emailKey(email), ipKey(remoteIP)}
	if !s.throttle.Allowed(keys...) {
		return Session{}, user.User{}, "", domain.ErrTooManyRequests
	}
	fail := func() (Session, user.User, string, error) {
		s.throttle.Fail(keys...)
		return Session{}, user.User{}, "", domain.ErrUnauthorized
	}
	if len(password) > user.MaxPasswordBytes { // U2: never hash oversized input
		return fail()
	}
	u, err := s.users.GetByEmail(ctx, email)
	unknown := errors.Is(err, domain.ErrNotFound)
	if err != nil && !unknown {
		return Session{}, user.User{}, "", err
	}
	hash := u.PasswordHash
	if unknown {
		hash = user.DummyHash() // U3: identical work for unknown emails
	}
	var ok bool
	if err := s.gate.Do(ctx, func() { ok = user.VerifyPassword(hash, password) }); err != nil {
		return Session{}, user.User{}, "", err
	}
	if unknown || !ok {
		return fail()
	}
	if u.Disabled() { // U3: checked after verify
		return fail()
	}
	s.throttle.Success(emailKey(email))

	// U7: fresh tokens every login; nothing inbound is ever reused.
	rawToken, err := randomHex(s.rand)
	if err != nil {
		return Session{}, user.User{}, "", err
	}
	csrf, err := randomHex(s.rand)
	if err != nil {
		return Session{}, user.User{}, "", err
	}
	now := s.clock.Now()
	sess := Session{
		ID: s.ids.NewID(), UserID: u.ID,
		TokenHash: HashSessionToken(rawToken), CSRFToken: csrf,
		CreatedAt: now, ExpiresAt: now.Add(s.ttl),
	}
	if err := s.repo.Insert(ctx, sess); err != nil {
		return Session{}, user.User{}, "", err
	}
	return sess, u, rawToken, nil
}

// Validate is the single expiry/disable chokepoint (U10, U17).
func (s *Service) Validate(ctx context.Context, rawToken string) (Session, user.User, error) {
	sess, u, err := s.repo.GetByTokenHash(ctx, HashSessionToken(rawToken))
	if err != nil {
		return Session{}, user.User{}, domain.ErrUnauthorized
	}
	if !sess.ExpiresAt.After(s.clock.Now()) {
		_ = s.repo.Delete(ctx, sess.ID)
		return Session{}, user.User{}, domain.ErrUnauthorized
	}
	if u.Disabled() {
		return Session{}, user.User{}, domain.ErrUnauthorized
	}
	return sess, u, nil
}

func (s *Service) Logout(ctx context.Context, sessionID string) error {
	return s.repo.Delete(ctx, sessionID)
}

func (s *Service) DeleteAllForUser(ctx context.Context, userID, exceptID string) error {
	return s.repo.DeleteAllForUser(ctx, userID, exceptID)
}

// Gate and Throttle accessors for the user service (password operations
// share the same argon2 bound and failure accounting).
func (s *Service) Gate() *Gate         { return s.gate }
func (s *Service) Throttle() *Throttle { return s.throttle }

func randomHex(rand io.Reader) (string, error) {
	b := make([]byte, 32)
	if _, err := io.ReadFull(rand, b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
