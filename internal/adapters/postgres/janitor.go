package postgres

import (
	"context"
	"time"
)

// JanitorStore implements the retention-pruning port. Deletes run in
// bounded chunks so a large backlog never holds long table locks (R6).
type JanitorStore struct {
	tm *TxManager
}

func NewJanitorStore(tm *TxManager) *JanitorStore { return &JanitorStore{tm: tm} }

const janitorChunk = 1000

func (s *JanitorStore) chunkedDelete(ctx context.Context, query string, args ...any) (int64, error) {
	var total int64
	for {
		tag, err := s.tm.DB(ctx).Exec(ctx, query, args...)
		if err != nil {
			return total, mapError(err)
		}
		total += tag.RowsAffected()
		if tag.RowsAffected() < janitorChunk {
			return total, nil
		}
	}
}

// PurgeOutbox removes DISPATCHED rows (published_at set) older than the
// cutoff; undispatched rows are never touched.
func (s *JanitorStore) PurgeOutbox(ctx context.Context, before time.Time) (int64, error) {
	return s.chunkedDelete(ctx, `
		DELETE FROM outbox WHERE id IN (
			SELECT id FROM outbox
			WHERE published_at IS NOT NULL AND published_at < $1
			LIMIT `+chunkLimit+`)`, before)
}

// PurgeDeliveries removes settled (delivered/dead) webhook delivery rows
// older than the cutoff; pending/inflight rows are never touched.
func (s *JanitorStore) PurgeDeliveries(ctx context.Context, before time.Time) (int64, error) {
	return s.chunkedDelete(ctx, `
		DELETE FROM webhook_deliveries WHERE id IN (
			SELECT id FROM webhook_deliveries
			WHERE status IN ('delivered', 'dead') AND updated_at < $1
			LIMIT `+chunkLimit+`)`, before)
}

// PruneSaveVersions keeps the newest `keep` save versions per story and
// deletes the rest. The WHERE action = 'save' filter inside the ranking
// window means publish versions are structurally excluded (R5).
func (s *JanitorStore) PruneSaveVersions(ctx context.Context, keep int) (int64, error) {
	return s.chunkedDelete(ctx, `
		DELETE FROM story_versions WHERE id IN (
			SELECT id FROM (
				SELECT id, row_number() OVER (PARTITION BY story_id ORDER BY created_at DESC) AS rn
				FROM story_versions
				WHERE action = 'save'
			) ranked
			WHERE rn > $1
			LIMIT `+chunkLimit+`)`, keep)
}

const chunkLimit = "1000"
