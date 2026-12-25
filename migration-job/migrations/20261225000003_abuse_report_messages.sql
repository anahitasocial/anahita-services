-- +goose Up
-- The messages a person reports, and the five before them, copied into
-- the report and sealed under the server's key (anahita-web roadmap row
-- 123): what an administrator sees of a conversation, and all.
ALTER TABLE abuse_reports
    ADD COLUMN `messages` mediumtext NULL AFTER `created_ip`;

-- +goose Down
ALTER TABLE abuse_reports
    DROP COLUMN `messages`;
