-- +goose Up

ALTER TABLE resource_versions DROP CONSTRAINT resource_versions_kind_check;
ALTER TABLE resource_versions ADD CONSTRAINT resource_versions_kind_check CHECK (kind IN ('note', 'markdown', 'pdf', 'image', 'link'));

-- +goose Down

UPDATE resource_versions SET kind = 'note' WHERE kind = 'link';
ALTER TABLE resource_versions DROP CONSTRAINT resource_versions_kind_check;
ALTER TABLE resource_versions ADD CONSTRAINT resource_versions_kind_check CHECK (kind IN ('note', 'markdown', 'pdf', 'image'));
