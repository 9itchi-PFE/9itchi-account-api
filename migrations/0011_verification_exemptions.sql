-- +goose Up
-- Email domains whose signups skip the verification code, kept by the admins (some school mail servers junk our
-- codes). Not per-user data: account erasure leaves it alone. The email stays unverified (no student discount).
CREATE TABLE verification_exemptions (
  domain text PRIMARY KEY,
  created_by uuid NULL REFERENCES users (id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE verification_exemptions;
