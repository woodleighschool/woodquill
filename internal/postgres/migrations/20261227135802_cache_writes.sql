-- +goose Up

ALTER TABLE usage ADD COLUMN cache_write_tokens BIGINT;

-- +goose Down

ALTER TABLE usage DROP COLUMN cache_write_tokens;
