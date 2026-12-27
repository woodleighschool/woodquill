-- +goose Up

ALTER TABLE turns
    ADD COLUMN review_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN reported BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN reviewed_at TIMESTAMPTZ,
    ADD COLUMN reviewed_by BIGINT REFERENCES accounts;

CREATE UNIQUE INDEX turns_seq_idx ON turns (seq);

CREATE INDEX turns_review_idx ON turns (seq DESC)
    WHERE (review_reason <> '' OR reported) AND reviewed_at IS NULL;

-- +goose Down

DROP INDEX turns_review_idx;
DROP INDEX turns_seq_idx;

ALTER TABLE turns
    DROP COLUMN review_reason,
    DROP COLUMN reported,
    DROP COLUMN reviewed_at,
    DROP COLUMN reviewed_by;
