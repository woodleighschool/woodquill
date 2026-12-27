-- +goose Up

ALTER TABLE chats ADD COLUMN title_edited BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE usage DROP CONSTRAINT usage_turn_id_key;
ALTER TABLE usage ADD COLUMN purpose TEXT NOT NULL DEFAULT 'chat' CHECK (purpose IN ('chat', 'title'));
ALTER TABLE usage ADD UNIQUE (turn_id, purpose);

-- +goose Down

UPDATE usage SET turn_id = NULL WHERE purpose = 'title';

ALTER TABLE usage DROP COLUMN purpose;
ALTER TABLE usage ADD UNIQUE (turn_id);

ALTER TABLE chats DROP COLUMN title_edited;
