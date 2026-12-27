-- +goose Up

-- Keep literal matches and excerpt offsets independent of the database locale.
CREATE FUNCTION search_position(body text, term text) RETURNS integer
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    RETURN strpos(lower(body COLLATE pg_c_utf8), lower(term COLLATE pg_c_utf8));

DROP INDEX sets_name_idx;
CREATE UNIQUE INDEX sets_name_idx ON sets (lower(btrim(name) COLLATE pg_c_utf8));

-- +goose Down

DROP INDEX sets_name_idx;
CREATE UNIQUE INDEX sets_name_idx ON sets (lower(btrim(name)));

DROP FUNCTION search_position(text, text);
