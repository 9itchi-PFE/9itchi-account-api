-- +goose Up
-- Set when a refresh token is spent by a rotation (not by a logout or a suspension). For a short grace window the same
-- token is still accepted, so a student whose browser lost the rotation response is not signed out.
ALTER TABLE refresh_tokens ADD COLUMN rotated_at timestamptz NULL;

-- +goose Down
ALTER TABLE refresh_tokens DROP COLUMN rotated_at;
