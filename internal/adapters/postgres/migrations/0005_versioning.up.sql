ALTER TABLE stories
    ADD COLUMN published_content jsonb,
    ADD COLUMN published_at timestamptz;

CREATE TABLE story_versions (
    id         uuid PRIMARY KEY,
    story_id   uuid NOT NULL REFERENCES stories(id) ON DELETE CASCADE,
    space_id   uuid NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    action     text NOT NULL CHECK (action IN ('save', 'publish')),
    content    jsonb NOT NULL,
    created_at timestamptz NOT NULL
);

CREATE INDEX story_versions_story_idx ON story_versions (story_id, created_at DESC);
