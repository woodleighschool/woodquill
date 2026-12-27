-- +goose Up

ALTER TABLE usage DROP CONSTRAINT usage_purpose_check;
ALTER TABLE usage ADD CONSTRAINT usage_purpose_check CHECK (purpose IN ('chat', 'title', 'draft'));

-- +goose Down

DELETE FROM usage WHERE purpose='draft';
ALTER TABLE usage DROP CONSTRAINT usage_purpose_check;
ALTER TABLE usage ADD CONSTRAINT usage_purpose_check CHECK (purpose IN ('chat', 'title'));
