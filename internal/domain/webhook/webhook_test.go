package webhook

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sunzinet/edigo/internal/domain/event"
)

func validSub() Subscription {
	return Subscription{
		ID: "w1", SpaceID: "sp", Name: "ci", URL: "https://hooks.example.com/edigo",
		EventTypes: []string{"story.published"}, Secret: "s",
	}
}

func TestSubscriptionValidate(t *testing.T) {
	cases := []struct {
		name      string
		mutate    func(*Subscription)
		allowHTTP bool
		valid     bool
	}{
		{"valid https", func(s *Subscription) {}, false, true},
		{"http denied by default", func(s *Subscription) { s.URL = "http://x.example.com" }, false, false},
		{"http allowed by flag", func(s *Subscription) { s.URL = "http://x.example.com" }, true, true},
		{"ftp never", func(s *Subscription) { s.URL = "ftp://x.example.com" }, true, false},
		{"relative url", func(s *Subscription) { s.URL = "/hooks" }, false, false},
		{"no events", func(s *Subscription) { s.EventTypes = nil }, false, false},
		{"unknown event", func(s *Subscription) { s.EventTypes = []string{"story.exploded"} }, false, false},
		{"user events not deliverable", func(s *Subscription) { s.EventTypes = []string{"user.created"} }, false, false},
		{"duplicate event", func(s *Subscription) { s.EventTypes = []string{"story.published", "story.published"} }, false, false},
		{"empty name", func(s *Subscription) { s.Name = " " }, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := validSub()
			tc.mutate(&s)
			if err := s.Validate(tc.allowHTTP); (err == nil) != tc.valid {
				t.Fatalf("valid=%v err=%v", tc.valid, err)
			}
		})
	}
}

// W16: the deliverable catalog must never contain instance-level events.
func TestSpaceScopedTypesExcludeUserEvents(t *testing.T) {
	for _, et := range event.SpaceScopedTypes {
		if strings.HasPrefix(et, "user.") {
			t.Fatalf("user event %q leaked into the deliverable catalog", et)
		}
	}
	for _, et := range event.InstanceTypes {
		if slices.Contains(event.SpaceScopedTypes, et) {
			t.Fatalf("instance type %q duplicated in SpaceScopedTypes", et)
		}
	}
}

func TestRemoteHookValidate(t *testing.T) {
	valid := RemoteHook{HookPoint: "story.publish", URL: "https://p.example.com", TimeoutMS: 2000, FailureMode: FailureClosed}
	if err := valid.Validate(false); err != nil {
		t.Fatal(err)
	}
	cases := []func(*RemoteHook){
		func(h *RemoteHook) { h.HookPoint = "user.create" },  // privilege-bearing, never dispatchable
		func(h *RemoteHook) { h.HookPoint = "asset.upload" }, // io.Reader cmd (W4)
		func(h *RemoteHook) { h.HookPoint = "space.delete" },
		func(h *RemoteHook) { h.TimeoutMS = 50 },
		func(h *RemoteHook) { h.TimeoutMS = 10000 },
		func(h *RemoteHook) { h.FailureMode = "maybe" },
		func(h *RemoteHook) { h.URL = "http://x.example.com" },
	}
	for i, mutate := range cases {
		h := valid
		mutate(&h)
		if err := h.Validate(false); err == nil {
			t.Fatalf("case %d must be invalid", i)
		}
	}
}

func TestBackoff(t *testing.T) {
	wants := []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, time.Hour, 6 * time.Hour}
	for i, want := range wants {
		d, dead := Backoff(i + 1)
		if dead || d != want {
			t.Fatalf("attempt %d: %v dead=%v", i+1, d, dead)
		}
	}
	if _, dead := Backoff(6); !dead {
		t.Fatal("attempt 6 must be dead")
	}
}

func TestSignVerify(t *testing.T) {
	body := []byte(`{"id":"e1","type":"story.published"}`)
	sig := Sign("secret-1", body)
	if !strings.HasPrefix(sig, "sha256=") {
		t.Fatalf("signature format: %s", sig)
	}
	if !VerifySignature("secret-1", body, sig) {
		t.Fatal("valid signature must verify")
	}
	if VerifySignature("secret-2", body, sig) {
		t.Fatal("wrong secret must fail")
	}
	if VerifySignature("secret-1", []byte(`tampered`), sig) {
		t.Fatal("tampered body must fail")
	}
	if VerifySignature("secret-1", body, "sha256=zz") || VerifySignature("secret-1", body, "md5=abc") {
		t.Fatal("malformed signatures must fail")
	}
}
