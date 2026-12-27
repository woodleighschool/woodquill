-- +goose Up

-- Remove the account fields from the generated header of existing snapshots.
UPDATE chats SET instructions = regexp_replace(instructions,
    '(\n\nSet: "(?:[^"\\]|\\.)*"\.) User: "(?:[^"\\]|\\.)*"\. Role: (?:manager|member)\. Context: "(?:[^"\\]|\\.)*"\.(\n\nAssistant instructions:\n)',
    '\1\2')
WHERE instructions LIKE '%. User: %. Role: %. Context: %';

-- +goose Down

-- A snapshot cannot recover an account's original name or role.
