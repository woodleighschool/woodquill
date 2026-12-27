-- +goose Up

ALTER TABLE chats ADD COLUMN pinned_at TIMESTAMPTZ;

-- +goose Down

ALTER TABLE chats DROP COLUMN pinned_at;
