-- +goose Up
-- The video tutorials the team publishes. The files live at Mux: a row keeps the direct upload that created the video,
-- then the asset and public playback id once Mux has prepared it.
CREATE TABLE tutorials (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
  description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
  welcome boolean NOT NULL DEFAULT false,
  position integer NOT NULL DEFAULT 0,
  upload_id text NOT NULL,
  asset_id text NOT NULL DEFAULT '',
  playback_id text NOT NULL DEFAULT '',
  duration integer NOT NULL DEFAULT 0 CHECK (duration >= 0),
  errored boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
-- At most one video greets new students.
CREATE UNIQUE INDEX tutorials_one_welcome ON tutorials (welcome) WHERE welcome;

-- How far each student got. Erasing an account erases it.
CREATE TABLE tutorial_progress (
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  tutorial_id uuid NOT NULL REFERENCES tutorials (id) ON DELETE CASCADE,
  position integer NOT NULL DEFAULT 0,
  percent integer NOT NULL DEFAULT 0 CHECK (percent BETWEEN 0 AND 100),
  completed boolean NOT NULL DEFAULT false,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, tutorial_id)
);

-- Which popup videos a student closed. A video is popped up once per student, whenever their account was created.
CREATE TABLE tutorial_welcomes (
  user_id uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
  tutorial_id uuid NOT NULL REFERENCES tutorials (id) ON DELETE CASCADE,
  seen_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (user_id, tutorial_id)
);

-- +goose Down
DROP TABLE tutorial_welcomes;
DROP TABLE tutorial_progress;
DROP TABLE tutorials;
