-- +goose Up
ALTER TABLE converter_profiles ADD COLUMN selection jsonb NOT NULL DEFAULT '{}'::jsonb;

-- +goose Down
ALTER TABLE converter_profiles DROP COLUMN selection;
