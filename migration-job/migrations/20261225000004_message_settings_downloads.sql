-- +goose Up
-- Whether the messages a person writes go in the downloads of the others
-- in their conversations (anahita-web roadmap row 123): not unless they
-- say so.
ALTER TABLE message_settings
    ADD COLUMN `in_downloads` tinyint(1) NOT NULL DEFAULT 0 AFTER `allow`;

-- +goose Down
ALTER TABLE message_settings
    DROP COLUMN `in_downloads`;
