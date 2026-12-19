-- +goose Up
ALTER TABLE cars ADD COLUMN seller_id TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_cars_seller_id ON cars (seller_id);

-- +goose Down
DROP INDEX idx_cars_seller_id;
ALTER TABLE cars DROP COLUMN seller_id;
