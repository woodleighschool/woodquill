-- +goose Up

ALTER TABLE chats ADD COLUMN preview_sources BOOLEAN NOT NULL DEFAULT FALSE;

CREATE OR REPLACE VIEW accessible_chats AS
    SELECT c.id, c.set_id, c.account_id, c.assistant_id, c.assistant_name, c.instructions,
        c.provider, c.model, c.image_model, c.destination, c.title, c.preview, c.closed, c.updated_at,
        CASE WHEN c.preview THEN c.preview_sources ELSE m.manager OR EXISTS (
        SELECT 1 FROM set_assistants a
        WHERE a.set_id = c.set_id AND a.assistant_id = c.assistant_id AND a.show_sources
    ) END AS show_sources
    FROM chats c
    JOIN members m USING (set_id, account_id)
    WHERE NOT c.preview OR m.manager;

-- +goose Down

CREATE OR REPLACE VIEW accessible_chats AS
    SELECT c.id, c.set_id, c.account_id, c.assistant_id, c.assistant_name, c.instructions,
        c.provider, c.model, c.image_model, c.destination, c.title, c.preview, c.closed, c.updated_at,
        m.manager OR EXISTS (
        SELECT 1 FROM set_assistants a
        WHERE a.set_id = c.set_id AND a.assistant_id = c.assistant_id AND a.show_sources
    ) AS show_sources
    FROM chats c
    JOIN members m USING (set_id, account_id)
    WHERE NOT c.preview OR m.manager;

ALTER TABLE chats DROP COLUMN preview_sources;
