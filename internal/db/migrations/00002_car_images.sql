-- +goose Up
ALTER TABLE cars ADD COLUMN image_url TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE cars DROP COLUMN image_url;
