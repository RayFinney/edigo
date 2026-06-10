package integration

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/sunzinet/edigo/internal/adapters/postgres"
	"github.com/sunzinet/edigo/internal/adapters/system"
	"github.com/sunzinet/edigo/internal/app/janitor"
)

type slogJanitor struct{ l *slog.Logger }

func (s slogJanitor) Info(msg string, args ...any) { s.l.Info(msg, args...) }
func (s slogJanitor) Warn(msg string, args ...any) { s.l.Warn(msg, args...) }

// TestJanitorPruning seeds aged rows directly and asserts the retention
// guarantees: dispatched-only outbox purge, settled-only delivery purge,
// and the publish-versions-never-pruned invariant (R5).
func TestJanitorPruning(t *testing.T) {
	if testing.Short() {
		t.Skip("integration tests skipped in -short mode")
	}
	url := os.Getenv("EDIGO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("EDIGO_TEST_DATABASE_URL not set")
	}
	if err := postgres.Migrate(url); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := postgres.Connect(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	ctx := context.Background()
	for _, q := range []string{`TRUNCATE spaces CASCADE`, `TRUNCATE outbox`} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("truncate: %v", err)
		}
	}

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatalf("exec %s: %v", q, err)
		}
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", q, err)
		}
		return n
	}

	now := time.Now().UTC()
	old := now.AddDate(0, 0, -40)
	uid := func(n int) string { return fmt.Sprintf("019e0000-0000-7000-8000-%012d", n) }

	// space + story + subscription scaffolding
	exec(`INSERT INTO spaces (id, name, slug, default_language, languages, preview_targets, created_at, updated_at)
	      VALUES ($1, 'j', 'janitor-space', 'en', '{en}', '[]', $2, $2)`, uid(1), now)
	exec(`INSERT INTO stories (id, uuid, space_id, name, slug, full_slug, is_folder, created_at, updated_at)
	      VALUES ($1, $2, $3, 's', 's', 's', false, $4, $4)`, uid(2), uid(3), uid(1), now)
	exec(`INSERT INTO webhook_subscriptions (id, space_id, name, url, event_types, secret, created_at, updated_at)
	      VALUES ($1, $2, 'sub', 'https://example.com', '{story.published}', 'x', $3, $3)`, uid(4), uid(1), now)

	// outbox: 2 old dispatched, 1 recent dispatched, 1 old UNdispatched
	for i, row := range []struct {
		published any
		occurred  time.Time
	}{{old, old}, {old, old}, {now, now}, {nil, old}} {
		exec(`INSERT INTO outbox (id, event_type, space_id, entity_id, payload, occurred_at, published_at)
		      VALUES ($1, 'story.updated', $2, $3, '{}', $4, $5)`, uid(10+i), uid(1), uid(2), row.occurred, row.published)
	}

	// deliveries: old delivered, old dead, old PENDING, recent delivered
	for i, row := range []struct {
		status  string
		updated time.Time
	}{{"delivered", old}, {"dead", old}, {"pending", old}, {"delivered", now}} {
		exec(`INSERT INTO webhook_deliveries (id, subscription_id, event_id, event_type, payload, status, next_attempt_at, created_at, updated_at)
		      VALUES ($1, $2, $3, 'story.published', '{}', $4, $5, $5, $6)`, uid(20+i), uid(4), uid(30+i), row.status, now, row.updated)
	}

	// versions: 60 saves + 3 publishes (publishes are the OLDEST rows)
	for i := 0; i < 3; i++ {
		exec(`INSERT INTO story_versions (id, story_id, space_id, action, content, created_at)
		      VALUES ($1, $2, $3, 'publish', '{}', $4)`, uid(100+i), uid(2), uid(1), old.Add(time.Duration(i)*time.Minute))
	}
	for i := 0; i < 60; i++ {
		exec(`INSERT INTO story_versions (id, story_id, space_id, action, content, created_at)
		      VALUES ($1, $2, $3, 'save', '{}', $4)`, uid(200+i), uid(2), uid(1), now.Add(time.Duration(i)*time.Second))
	}

	store := postgres.NewJanitorStore(postgres.NewTxManager(pool))
	svc := janitor.NewService(store, system.Clock{}, slogJanitor{slog.New(slog.NewTextHandler(io.Discard, nil))}, janitor.Config{
		OutboxAge:   7 * 24 * time.Hour,
		DeliveryAge: 30 * 24 * time.Hour,
		KeepSaves:   50,
	})
	svc.RunOnce(ctx)

	if n := count(`SELECT count(*) FROM outbox`); n != 2 {
		t.Fatalf("outbox rows after purge = %d, want 2 (recent dispatched + old undispatched)", n)
	}
	if n := count(`SELECT count(*) FROM outbox WHERE published_at IS NULL`); n != 1 {
		t.Fatal("undispatched outbox row must survive")
	}
	if n := count(`SELECT count(*) FROM webhook_deliveries`); n != 2 {
		t.Fatalf("deliveries after purge = %d, want 2 (pending + recent)", n)
	}
	if n := count(`SELECT count(*) FROM webhook_deliveries WHERE status = 'pending'`); n != 1 {
		t.Fatal("pending delivery must survive")
	}
	if n := count(`SELECT count(*) FROM story_versions WHERE action = 'publish'`); n != 3 {
		t.Fatalf("publish versions = %d, want 3 — NEVER pruned (R5)", n)
	}
	if n := count(`SELECT count(*) FROM story_versions WHERE action = 'save'`); n != 50 {
		t.Fatalf("save versions = %d, want newest 50", n)
	}
	// the survivors are the NEWEST 50 (oldest 10 of the 60 are gone)
	if n := count(`SELECT count(*) FROM story_versions WHERE action = 'save' AND created_at < $1`, now.Add(10*time.Second)); n != 0 {
		t.Fatalf("oldest saves should be pruned, %d remain", n)
	}
}
