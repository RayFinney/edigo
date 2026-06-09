CREATE TABLE stories (
    id              uuid PRIMARY KEY,
    uuid            uuid NOT NULL UNIQUE,
    space_id        uuid NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    name            text NOT NULL,
    slug            text NOT NULL,
    full_slug       text NOT NULL,
    parent_id       uuid REFERENCES stories(id) ON DELETE RESTRICT,
    is_folder       boolean NOT NULL DEFAULT false,
    content_type_id uuid REFERENCES content_types(id) ON DELETE RESTRICT,
    position        integer NOT NULL DEFAULT 0,
    content         jsonb,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    deleted_at      timestamptz
);

-- Sibling slug uniqueness among live rows; NULLS NOT DISTINCT makes two
-- root-level (parent_id IS NULL) duplicates conflict as well.
CREATE UNIQUE INDEX stories_sibling_slug_idx
    ON stories (space_id, parent_id, slug) NULLS NOT DISTINCT
    WHERE deleted_at IS NULL;

CREATE INDEX stories_full_slug_idx ON stories (space_id, full_slug) WHERE deleted_at IS NULL;
CREATE INDEX stories_parent_idx ON stories (space_id, parent_id);
CREATE INDEX stories_content_type_idx ON stories (space_id, content_type_id);
