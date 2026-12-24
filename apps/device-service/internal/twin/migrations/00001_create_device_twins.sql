-- +goose Up
CREATE TABLE device_twins (
    device_id   TEXT PRIMARY KEY,
    device_type TEXT        NOT NULL,
    state       JSONB       NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE device_twins;
