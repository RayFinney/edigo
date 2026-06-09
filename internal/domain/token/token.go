// Package token holds the APIToken aggregate. Raw token values exist only
// in memory at creation time; only SHA-256 hashes are stored.
package token

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"time"

	"github.com/sunzinet/edigo/internal/domain"
)

type Grade string

const (
	GradeManagement Grade = "management"
	GradeDelivery   Grade = "delivery"
)

type APIToken struct {
	ID      string
	SpaceID string
	Name    string
	// Hash is the hex SHA-256 of the raw token. Never expose via API or logs.
	Hash          string
	Grade         Grade
	PublishedOnly bool
	CreatedAt     time.Time
}

func (t *APIToken) Validate() error {
	v := &domain.ValidationError{}
	if t.Name == "" {
		v.Add("name", "must not be empty")
	}
	if t.Grade != GradeManagement && t.Grade != GradeDelivery {
		v.Add("grade", "must be management or delivery")
	}
	if t.PublishedOnly && t.Grade != GradeDelivery {
		v.Add("published_only", "only valid for delivery tokens")
	}
	if v.Empty() {
		return nil
	}
	return v
}

const rawTokenBytes = 32

// Generate derives a new raw token from rand (crypto/rand.Reader in
// production, deterministic readers in tests) and returns it with its hash.
func Generate(rand io.Reader) (raw, hash string, err error) {
	b := make([]byte, rawTokenBytes)
	if _, err := io.ReadFull(rand, b); err != nil {
		return "", "", fmt.Errorf("token: read randomness: %w", err)
	}
	raw = "edg_" + base62(b)
	return raw, HashToken(raw), nil
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

const base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

func base62(b []byte) string {
	n := new(big.Int).SetBytes(b)
	base := big.NewInt(62)
	mod := new(big.Int)
	out := make([]byte, 0, 44)
	for n.Sign() > 0 {
		n.DivMod(n, base, mod)
		out = append(out, base62Alphabet[mod.Int64()])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}
