-- +goose Up

CREATE UNIQUE INDEX sets_name_idx ON sets (lower(btrim(name)));

-- +goose Down

DROP INDEX sets_name_idx;
