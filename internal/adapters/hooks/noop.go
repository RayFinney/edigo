// Package hooks provides HookRegistry implementations. Task 07 adds the
// real in-memory registry; Noop keeps use cases wired from day one.
package hooks

import "context"

type Noop struct{}

func (Noop) RunBefore(_ context.Context, _ string, cmd any) (any, error) { return cmd, nil }

func (Noop) RunAfter(context.Context, string, any) {}
