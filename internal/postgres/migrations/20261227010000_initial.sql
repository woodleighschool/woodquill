-- +goose Up

CREATE TABLE sessions (
    token TEXT PRIMARY KEY,
    data BYTEA NOT NULL,
    expiry TIMESTAMPTZ NOT NULL
);

CREATE INDEX sessions_expiry_idx ON sessions (expiry);

CREATE TABLE accounts (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    issuer TEXT NOT NULL,
    subject TEXT NOT NULL,
    name TEXT NOT NULL CHECK (btrim(name) <> ''),
    context TEXT NOT NULL DEFAULT '',
    password_hash TEXT,
    admin BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (issuer, subject)
);

CREATE TABLE sets (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL CHECK (btrim(name) <> '')
);

CREATE TABLE members (
    set_id BIGINT NOT NULL REFERENCES sets ON DELETE CASCADE,
    account_id BIGINT NOT NULL REFERENCES accounts ON DELETE CASCADE,
    manager BOOLEAN NOT NULL,
    PRIMARY KEY (set_id, account_id)
);

CREATE INDEX members_account_idx ON members (account_id);

CREATE TABLE assistants (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    author_id BIGINT NOT NULL REFERENCES accounts,
    name TEXT NOT NULL CHECK (btrim(name) <> ''),
    description TEXT NOT NULL,
    instructions TEXT NOT NULL CHECK (btrim(instructions) <> ''),
    starters TEXT[] NOT NULL DEFAULT '{}'
);

CREATE TABLE set_assistants (
    set_id BIGINT NOT NULL REFERENCES sets ON DELETE CASCADE,
    assistant_id BIGINT NOT NULL REFERENCES assistants ON DELETE CASCADE,
    provider TEXT NOT NULL,
    show_sources BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (set_id, assistant_id)
);

CREATE TABLE resources (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    set_id BIGINT NOT NULL REFERENCES sets ON DELETE CASCADE,
    UNIQUE (set_id, id)
);

CREATE TABLE resource_versions (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    resource_id BIGINT NOT NULL REFERENCES resources ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (btrim(name) <> ''),
    kind TEXT NOT NULL CHECK (kind IN ('note', 'markdown', 'pdf', 'image')),
    content TEXT NOT NULL,
    warning TEXT NOT NULL,
    object_id BIGINT UNIQUE REFERENCES storage_objects,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX resource_versions_current_idx ON resource_versions (resource_id, id DESC);

CREATE VIEW current_resources AS
    SELECT r.set_id, v.*
    FROM resources r
    CROSS JOIN LATERAL (
        SELECT * FROM resource_versions WHERE resource_id = r.id ORDER BY id DESC LIMIT 1
    ) v;

CREATE TABLE assistant_resources (
    set_id BIGINT NOT NULL,
    assistant_id BIGINT NOT NULL,
    resource_id BIGINT NOT NULL,
    PRIMARY KEY (set_id, assistant_id, resource_id),
    FOREIGN KEY (set_id, assistant_id) REFERENCES set_assistants ON DELETE CASCADE,
    FOREIGN KEY (set_id, resource_id) REFERENCES resources (set_id, id) ON DELETE CASCADE
);

CREATE TABLE uploads (
    object_id BIGINT PRIMARY KEY REFERENCES storage_objects ON DELETE CASCADE,
    set_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    FOREIGN KEY (set_id, account_id) REFERENCES members ON DELETE CASCADE
);

CREATE TABLE chats (
    id UUID PRIMARY KEY DEFAULT uuidv7(),
    set_id BIGINT NOT NULL REFERENCES sets ON DELETE CASCADE,
    account_id BIGINT NOT NULL REFERENCES accounts ON DELETE CASCADE,
    assistant_id BIGINT REFERENCES assistants ON DELETE SET NULL,
    assistant_name TEXT NOT NULL,
    instructions TEXT NOT NULL,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    image_model TEXT NOT NULL,
    destination TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    preview BOOLEAN NOT NULL,
    closed BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX chats_recent_idx ON chats (set_id, account_id, updated_at DESC);

CREATE TABLE chat_sources (
    chat_id UUID NOT NULL REFERENCES chats ON DELETE CASCADE,
    version_id BIGINT NOT NULL REFERENCES resource_versions ON DELETE CASCADE,
    PRIMARY KEY (chat_id, version_id)
);

CREATE INDEX chat_sources_version_idx ON chat_sources (version_id);

-- Streamed text is persisted once, with the terminal status.
CREATE TABLE turns (
    id UUID PRIMARY KEY,
    chat_id UUID NOT NULL REFERENCES chats ON DELETE CASCADE,
    seq BIGINT GENERATED ALWAYS AS IDENTITY,
    prompt TEXT NOT NULL,
    reply TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('running', 'complete', 'cancelled', 'blocked', 'failed')),
    error TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    retry_of UUID UNIQUE REFERENCES turns ON DELETE SET NULL,
    UNIQUE (chat_id, seq)
);

CREATE UNIQUE INDEX turns_running_idx ON turns (chat_id) WHERE status = 'running';

CREATE TABLE turn_images (
    turn_id UUID NOT NULL REFERENCES turns ON DELETE CASCADE,
    generated BOOLEAN NOT NULL,
    position SMALLINT NOT NULL,
    object_id BIGINT NOT NULL REFERENCES storage_objects,
    PRIMARY KEY (turn_id, generated, position)
);

CREATE INDEX turn_images_object_idx ON turn_images (object_id);

-- Deleting a conversation removes the link but preserves metering.
CREATE TABLE usage (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    turn_id UUID UNIQUE REFERENCES turns ON DELETE SET NULL,
    set_id BIGINT NOT NULL REFERENCES sets,
    provider TEXT NOT NULL,
    model TEXT NOT NULL,
    input_tokens BIGINT NOT NULL,
    cached_tokens BIGINT NOT NULL,
    output_tokens BIGINT NOT NULL,
    duration_ms BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Source selection is pinned to the chat, but permission to read the files
-- follows the assistant's current settings in this set.
CREATE VIEW accessible_chats AS
    SELECT c.*, m.manager OR EXISTS (
        SELECT 1 FROM set_assistants a
        WHERE a.set_id = c.set_id AND a.assistant_id = c.assistant_id AND a.show_sources
    ) AS show_sources
    FROM chats c
    JOIN members m USING (set_id, account_id)
    WHERE NOT c.preview OR m.manager;

CREATE VIEW accessible_versions AS
    SELECT m.account_id, r.id AS version_id
    FROM current_resources r
    JOIN members m ON m.set_id = r.set_id
    WHERE m.manager OR EXISTS (
        SELECT 1 FROM assistant_resources ar
        JOIN set_assistants a USING (set_id, assistant_id)
        WHERE ar.resource_id = r.resource_id AND a.show_sources
    )
    UNION ALL
    SELECT c.account_id, s.version_id FROM accessible_chats c
    JOIN chat_sources s ON s.chat_id = c.id
    WHERE NOT c.closed AND c.show_sources;

-- +goose Down

DROP VIEW accessible_versions, accessible_chats;

DROP TABLE usage, turn_images, turns, chat_sources, chats, uploads, assistant_resources;
DROP VIEW current_resources;
DROP TABLE resource_versions, resources, set_assistants, assistants, members, sets, accounts, sessions;
