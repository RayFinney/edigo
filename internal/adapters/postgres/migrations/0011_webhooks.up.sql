CREATE TABLE webhook_subscriptions (
    id          uuid PRIMARY KEY,
    space_id    uuid NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    name        text NOT NULL,
    url         text NOT NULL,
    event_types text[] NOT NULL,
    secret      text NOT NULL,
    disabled    boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    UNIQUE (space_id, name)
);

CREATE TABLE webhook_deliveries (
    id              uuid PRIMARY KEY,
    subscription_id uuid NOT NULL REFERENCES webhook_subscriptions(id) ON DELETE CASCADE,
    event_id        uuid NOT NULL,
    event_type      text NOT NULL,
    payload         jsonb NOT NULL,
    status          text NOT NULL CHECK (status IN ('pending', 'inflight', 'delivered', 'dead')),
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL,
    last_error      text NOT NULL DEFAULT '',
    response_status integer NOT NULL DEFAULT 0,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL
);
CREATE INDEX webhook_deliveries_due_idx ON webhook_deliveries (status, next_attempt_at);
CREATE INDEX webhook_deliveries_sub_idx ON webhook_deliveries (subscription_id, created_at DESC);

CREATE TABLE remote_hooks (
    id           uuid PRIMARY KEY,
    space_id     uuid NOT NULL REFERENCES spaces(id) ON DELETE RESTRICT,
    hook_point   text NOT NULL,
    url          text NOT NULL,
    secret       text NOT NULL,
    timeout_ms   integer NOT NULL,
    failure_mode text NOT NULL CHECK (failure_mode IN ('open', 'closed')),
    position     integer NOT NULL DEFAULT 0,
    disabled     boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL,
    UNIQUE (space_id, hook_point, url)
);
CREATE INDEX remote_hooks_point_idx ON remote_hooks (space_id, hook_point, position);
