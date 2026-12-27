-- +goose Up

CREATE TABLE turn_documents (
    turn_id UUID NOT NULL REFERENCES turns ON DELETE CASCADE,
    position SMALLINT NOT NULL,
    object_id BIGINT NOT NULL REFERENCES storage_objects,
    content TEXT NOT NULL,
    PRIMARY KEY (turn_id, position)
);

CREATE INDEX turn_documents_object_idx ON turn_documents (object_id);

-- +goose Down

DROP TABLE turn_documents;
