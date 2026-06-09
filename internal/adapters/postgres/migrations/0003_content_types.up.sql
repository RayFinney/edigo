CREATE TABLE content_types (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    name       text NOT NULL,
    slug       text NOT NULL,
    kind       text NOT NULL CHECK (kind IN ('root', 'nestable')),
    schema     jsonb NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE (space_id, slug)
);

CREATE INDEX content_types_space_idx ON content_types (space_id);
