CREATE TABLE asset_folders (
    id         uuid PRIMARY KEY,
    space_id   uuid NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    parent_id  uuid REFERENCES asset_folders(id) ON DELETE RESTRICT,
    name       text NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    UNIQUE NULLS NOT DISTINCT (space_id, parent_id, name)
);

CREATE TABLE assets (
    id           uuid PRIMARY KEY,
    space_id     uuid NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    folder_id    uuid REFERENCES asset_folders(id) ON DELETE SET NULL,
    filename     text NOT NULL,
    content_type text NOT NULL,
    size_bytes   bigint NOT NULL,
    width        integer,
    height       integer,
    alt          jsonb NOT NULL DEFAULT '{}',
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    deleted_at   timestamptz
);

CREATE INDEX assets_space_folder_idx ON assets (space_id, folder_id) WHERE deleted_at IS NULL;
CREATE INDEX assets_space_type_idx ON assets (space_id, content_type) WHERE deleted_at IS NULL;
CREATE INDEX asset_folders_space_idx ON asset_folders (space_id);
