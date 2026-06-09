package token

import (
	"bytes"
	"strings"
	"testing"

	"github.com/sunzinet/edigo/internal/domain"
)

func TestGenerate(t *testing.T) {
	rand := bytes.NewReader(bytes.Repeat([]byte{0xAB}, 64))
	raw, hash, err := Generate(rand)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, "edg_") {
		t.Fatalf("raw token missing prefix: %q", raw)
	}
	if hash != HashToken(raw) {
		t.Fatal("returned hash does not match HashToken(raw)")
	}
	if len(hash) != 64 {
		t.Fatalf("expected hex sha256 (64 chars), got %d", len(hash))
	}
	// deterministic reader → deterministic token
	raw2, _, _ := Generate(bytes.NewReader(bytes.Repeat([]byte{0xAB}, 64)))
	if raw != raw2 {
		t.Fatal("same randomness must yield same token")
	}
	// different randomness → different token
	raw3, _, _ := Generate(bytes.NewReader(bytes.Repeat([]byte{0xCD}, 64)))
	if raw == raw3 {
		t.Fatal("different randomness must yield different token")
	}
}

func TestGenerateShortRandomness(t *testing.T) {
	if _, _, err := Generate(bytes.NewReader([]byte{1, 2, 3})); err == nil {
		t.Fatal("expected error on exhausted randomness source")
	}
}

func TestAPITokenValidate(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*APIToken)
		wantKey string
	}{
		{"valid management", func(tk *APIToken) {}, ""},
		{"valid delivery published-only", func(tk *APIToken) { tk.Grade = GradeDelivery; tk.PublishedOnly = true }, ""},
		{"empty name", func(tk *APIToken) { tk.Name = "" }, "name"},
		{"bad grade", func(tk *APIToken) { tk.Grade = "admin" }, "grade"},
		{"published_only on management", func(tk *APIToken) { tk.PublishedOnly = true }, "published_only"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tk := APIToken{ID: "id", SpaceID: "sp", Name: "ci", Grade: GradeManagement}
			tc.mutate(&tk)
			err := tk.Validate()
			if tc.wantKey == "" {
				if err != nil {
					t.Fatalf("expected valid, got %v", err)
				}
				return
			}
			v, ok := domain.AsValidation(err)
			if !ok {
				t.Fatalf("expected ValidationError, got %v", err)
			}
			if _, found := v.Details[tc.wantKey]; !found {
				t.Fatalf("expected detail on %q, got %v", tc.wantKey, v.Details)
			}
		})
	}
}
