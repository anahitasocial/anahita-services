-- +goose Up
-- Vanishing messages (roadmap row 132 of anahita-web): a chat's timer,
-- and when each message goes. A message takes its time when it is sent or
-- arrives, from the chat's timer then, so that a timer set or changed later
-- changes nothing sent before it.
ALTER TABLE chats
    ADD COLUMN `vanish_after` int unsigned NOT NULL DEFAULT 0 AFTER `group_keep`;
ALTER TABLE messages
    ADD COLUMN `vanish_at` datetime DEFAULT NULL AFTER `created_at`,
    ADD KEY `idx_messages_vanish` (`vanish_at`);

-- +goose Down
ALTER TABLE messages
    DROP KEY `idx_messages_vanish`,
    DROP COLUMN `vanish_at`;
ALTER TABLE chats
    DROP COLUMN `vanish_after`;
