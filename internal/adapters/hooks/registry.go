package hooks

import (
	"context"
	"log/slog"

	"github.com/sunzinet/edigo/internal/app"
)

// Registry is the in-memory HookRegistry. Registration happens during main
// wiring before the server starts — there is deliberately no runtime
// registration API and no locking. Hooks execute with full application
// trust; by convention they must not mutate auth-derived command fields
// (SpaceID). Domain validation always runs after the Before chain, so a
// mutated command can never bypass it.
type Registry struct {
	log    *slog.Logger
	before map[string][]app.BeforeHook
	after  map[string][]app.AfterHook
}

func NewRegistry(log *slog.Logger) *Registry {
	return &Registry{
		log:    log,
		before: map[string][]app.BeforeHook{},
		after:  map[string][]app.AfterHook{},
	}
}

func (r *Registry) RegisterBefore(useCase string, fn app.BeforeHook) {
	r.before[useCase] = append(r.before[useCase], fn)
}

func (r *Registry) RegisterAfter(useCase string, fn app.AfterHook) {
	r.after[useCase] = append(r.after[useCase], fn)
}

// RunBefore chains hooks in registration order; each receives the previous
// hook's (possibly mutated) command. The first error vetoes the use case —
// its transaction never opens.
func (r *Registry) RunBefore(ctx context.Context, useCase string, cmd any) (any, error) {
	for _, fn := range r.before[useCase] {
		out, err := fn(ctx, cmd)
		if err != nil {
			return nil, err
		}
		cmd = out
	}
	return cmd, nil
}

// RunAfter notifies observers post-commit. Errors do not exist in the
// AfterHook signature by design; panics are recovered and logged — a broken
// observer cannot fail a committed use case.
func (r *Registry) RunAfter(ctx context.Context, useCase string, result any) {
	for _, fn := range r.after[useCase] {
		r.runObserver(ctx, useCase, fn, result)
	}
}

func (r *Registry) runObserver(ctx context.Context, useCase string, fn app.AfterHook, result any) {
	defer func() {
		if rec := recover(); rec != nil {
			r.log.Error("hooks: after-observer panicked", "use_case", useCase, "panic", rec)
		}
	}()
	fn(ctx, result)
}
