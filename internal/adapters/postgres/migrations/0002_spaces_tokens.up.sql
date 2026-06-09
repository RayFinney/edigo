CREATE TABLE spaces (
    id               uuid PRIMARY KEY,
    name             text NOT NULL,
    slug             text NOT NULL UNIQUE,
    default_language text NOT NULL,
    languages        text[] NOT NULL,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL
);

CREATE TABLE api_tokens (
    id             uuid PRIMARY KEY,
    space_id       uuid NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    name           text NOT NULL,
    token_hash     text NOT NULL UNIQUE,
    grade          text NOT NULL CHECK (grade IN ('management', 'delivery')),
    published_only boolean NOT NULL DEFAULT false,
    created_at     timestamptz NOT NULL
);

CREATE INDEX api_tokens_space_idx ON api_tokens (space_id);
