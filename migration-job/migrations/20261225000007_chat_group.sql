-- +goose Up
-- A chat becoming a group (anahita-web roadmap row 123,
-- plans/direct-messages.md, Part 3, item 17): who asked, when, and whether
-- its messages are kept; and, for each follower, whether they took their
-- own messages out of what is kept.
ALTER TABLE chats
    ADD COLUMN `group_asked_by` bigint unsigned DEFAULT NULL AFTER `invite_by`,
    ADD COLUMN `group_asked_at` datetime DEFAULT NULL AFTER `group_asked_by`,
    ADD COLUMN `group_keep` tinyint(1) NOT NULL DEFAULT 0 AFTER `group_asked_at`;

ALTER TABLE chat_followers
    ADD COLUMN `kept_out` tinyint(1) NOT NULL DEFAULT 0 AFTER `state`;

-- +goose Down
ALTER TABLE chat_followers
    DROP COLUMN `kept_out`;

ALTER TABLE chats
    DROP COLUMN `group_keep`,
    DROP COLUMN `group_asked_at`,
    DROP COLUMN `group_asked_by`;
