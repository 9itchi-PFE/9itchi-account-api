-- +goose Up
-- Real use of the product, as opposed to users.last_login_at (any sign-in or silent token renewal): the client reports
-- batches of clicks, which land here per student and per Tunis day. Kept until the account is erased.
ALTER TABLE users ADD COLUMN last_active_at timestamptz NULL;

CREATE TABLE user_activity_days (
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  day date NOT NULL,
  interactions integer NOT NULL DEFAULT 0,
  pages integer NOT NULL DEFAULT 0,
  last_page text NOT NULL DEFAULT '',
  last_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, day)
);

-- +goose Down
DROP TABLE user_activity_days;
ALTER TABLE users DROP COLUMN last_active_at;
