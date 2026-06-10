package user

import (
	cryptorand "crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"

	"github.com/sunzinet/edigo/internal/domain"
)

// Production argon2id parameters (OWASP-aligned). PHC encoding keeps them
// per-hash, so they can be raised later without invalidating stored hashes.
const (
	argonTime    = 1
	argonMemory  = 64 * 1024 // KiB = 64 MiB
	argonThreads = 4
	argonKeyLen  = 32
	saltLen      = 16

	MinPasswordLen   = 10
	MaxPasswordBytes = 512 // U2: bound argon2 input on every path
)

// Parse bounds for stored hashes (U24): a tampered PHC string must never
// drive a giant allocation.
const (
	maxParseMemory  = 256 * 1024 // KiB
	maxParseTime    = 16
	maxParseThreads = 8
)

// HashPassword derives a PHC-encoded argon2id hash. rand supplies the salt
// (crypto/rand.Reader in production, deterministic in tests).
func HashPassword(pw string, rand io.Reader) (string, error) {
	if len(pw) < MinPasswordLen {
		return "", domain.Validationf("password", "must be at least %d characters", MinPasswordLen)
	}
	if len(pw) > MaxPasswordBytes {
		return "", domain.Validationf("password", "must be at most %d bytes", MaxPasswordBytes)
	}
	salt := make([]byte, saltLen)
	if _, err := io.ReadFull(rand, salt); err != nil {
		return "", fmt.Errorf("password: read salt: %w", err)
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword checks pw against a PHC string. Malformed or out-of-bounds
// hashes verify as false (U24); the derived-key compare is constant-time.
func VerifyPassword(phc, pw string) bool {
	if len(pw) > MaxPasswordBytes {
		return false
	}
	parts := strings.Split(phc, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	var m, t, p uint32
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	if m == 0 || m > maxParseMemory || t == 0 || t > maxParseTime || p == 0 || p > maxParseThreads {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 || len(salt) > 64 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) != argonKeyLen {
		return false
	}
	got := argon2.IDKey([]byte(pw), salt, t, m, uint8(p), uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

var (
	dummyOnce sync.Once
	dummyHash string
)

// DummyHash returns a hash with exact production parameters, used to
// equalize timing when no user matches the login email (U3).
func DummyHash() string {
	dummyOnce.Do(func() {
		h, err := HashPassword("edigo-dummy-timing-equalizer", cryptorand.Reader)
		if err != nil {
			panic(err) // crypto/rand failure: nothing sensible to do
		}
		dummyHash = h
	})
	return dummyHash
}
