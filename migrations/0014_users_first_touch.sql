-- +goose Up
-- Where a student came from, saved once when the account is created and never changed: the referrer's hostname, the
-- campaign tags and the landing page (ids folded). All NULL for the accounts created before, or without any touch.
ALTER TABLE users
  ADD COLUMN first_referrer text NULL,
  ADD COLUMN first_utm_source text NULL,
  ADD COLUMN first_utm_medium text NULL,
  ADD COLUMN first_utm_campaign text NULL,
  ADD COLUMN first_landing text NULL;

-- +goose Down
ALTER TABLE users
  DROP COLUMN first_referrer,
  DROP COLUMN first_utm_source,
  DROP COLUMN first_utm_medium,
  DROP COLUMN first_utm_campaign,
  DROP COLUMN first_landing;
