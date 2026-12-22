-- +goose Up
-- The exact sequence of pages and clicks of a student (user_activity_days only keeps per-day counters). `label` is
-- privacy-filtered by the client (fixed data-track-label strings or exact app UI strings) and re-validated by the
-- API. Kept until the account is erased.
CREATE TABLE user_activity_events (
  id bigserial PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  at timestamptz NOT NULL,
  page text NOT NULL,
  kind text NOT NULL,
  label text NOT NULL DEFAULT ''
);

CREATE INDEX user_activity_events_user_at_idx ON user_activity_events (user_id, at);

-- +goose Down
DROP TABLE user_activity_events;
