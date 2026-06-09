package hooks

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

func testRegistry() *Registry {
	return NewRegistry(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestBeforeChainOrderAndMutation(t *testing.T) {
	r := testRegistry()
	r.RegisterBefore("x", func(_ context.Context, cmd any) (any, error) {
		return cmd.(string) + "+first", nil
	})
	r.RegisterBefore("x", func(_ context.Context, cmd any) (any, error) {
		// second hook sees the first hook's mutation
		return cmd.(string) + "+second", nil
	})
	out, err := r.RunBefore(context.Background(), "x", "cmd")
	if err != nil {
		t.Fatal(err)
	}
	if out != "cmd+first+second" {
		t.Fatalf("chain output = %v", out)
	}
}

func TestBeforeVetoShortCircuits(t *testing.T) {
	r := testRegistry()
	veto := errors.New("vetoed")
	secondRan := false
	r.RegisterBefore("x", func(context.Context, any) (any, error) { return nil, veto })
	r.RegisterBefore("x", func(_ context.Context, cmd any) (any, error) {
		secondRan = true
		return cmd, nil
	})
	if _, err := r.RunBefore(context.Background(), "x", "cmd"); !errors.Is(err, veto) {
		t.Fatalf("expected veto, got %v", err)
	}
	if secondRan {
		t.Fatal("veto must short-circuit the chain")
	}
}

func TestUnknownUseCasePassesThrough(t *testing.T) {
	r := testRegistry()
	out, err := r.RunBefore(context.Background(), "nothing-registered", 42)
	if err != nil || out != 42 {
		t.Fatalf("expected pass-through, got %v / %v", out, err)
	}
}

func TestAfterPanicIsRecovered(t *testing.T) {
	r := testRegistry()
	reached := false
	r.RegisterAfter("x", func(context.Context, any) { panic("observer bug") })
	r.RegisterAfter("x", func(context.Context, any) { reached = true })
	r.RunAfter(context.Background(), "x", "result") // must not panic the caller
	if !reached {
		t.Fatal("panicking observer must not prevent later observers")
	}
}
