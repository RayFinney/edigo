-- user events are space-less; entity ids stay uuid
ALTER TABLE outbox ALTER COLUMN space_id DROP NOT NULL;
