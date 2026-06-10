package user

import (
	"crypto/rand"
	"strings"
	"testing"
)

func TestHashVerifyRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=1,p=4$") {
		t.Fatalf("unexpected PHC prefix: %s", h)
	}
	if !VerifyPassword(h, "correct horse battery") {
		t.Fatal("correct password must verify")
	}
	if VerifyPassword(h, "wrong password!!") {
		t.Fatal("wrong password must fail")
	}
}

func TestHashPasswordBounds(t *testing.T) {
	if _, err := HashPassword("short", rand.Reader); err == nil {
		t.Fatal("short password must be rejected")
	}
	if _, err := HashPassword(strings.Repeat("x", 513), rand.Reader); err == nil {
		t.Fatal("oversized password must be rejected")
	}
}

func TestVerifyPasswordHostileHashes(t *testing.T) {
	cases := []string{
		"",
		"not-a-phc",
		"$argon2id$v=19$m=4194304,t=1,p=4$AAAA$AAAA",                    // 4 GiB memory bomb
		"$argon2id$v=19$m=65536,t=99,p=4$AAAA$AAAA",                     // excessive time
		"$argon2id$v=18$m=65536,t=1,p=4$AAAA$AAAA",                      // wrong version
		"$argon2i$v=19$m=65536,t=1,p=4$AAAA$AAAA",                       // wrong variant
		"$argon2id$v=19$m=65536,t=1,p=4$!!notb64$AAAA",                  // bad salt
		"$argon2id$v=19$m=65536,t=1,p=4$AAAA$" + strings.Repeat("A", 8), // wrong key length
	}
	for _, phc := range cases {
		if VerifyPassword(phc, "whatever-password") {
			t.Fatalf("hostile hash verified: %q", phc)
		}
	}
}

func TestVerifyOversizedPasswordShortCircuits(t *testing.T) {
	h, _ := HashPassword("valid-password", rand.Reader)
	if VerifyPassword(h, strings.Repeat("x", 600)) {
		t.Fatal("oversized password must fail")
	}
}

func TestDummyHashHasProductionParams(t *testing.T) {
	if !strings.HasPrefix(DummyHash(), "$argon2id$v=19$m=65536,t=1,p=4$") {
		t.Fatalf("dummy hash params drifted: %s", DummyHash())
	}
	if VerifyPassword(DummyHash(), "some random guess") {
		t.Fatal("dummy hash must not verify arbitrary input")
	}
}

func TestUserValidate(t *testing.T) {
	u := User{Email: "kevin@example.com", Name: "Kevin"}
	if err := u.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []User{
		{Email: "not-an-email", Name: "x"},
		{Email: "Upper@Example.com", Name: "x"}, // not normalized
		{Email: "a@b.co", Name: ""},
	} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("expected rejection for %+v", bad)
		}
	}
	if NormalizeEmail("  Kevin.Szabo@SUNZINET.com ") != "kevin.szabo@sunzinet.com" {
		t.Fatal("normalize broken")
	}
}
