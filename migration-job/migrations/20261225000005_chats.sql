-- +goose Up
-- Conversations become chats (anahita-web roadmap row 123, replanned
-- 2026-12-25): a chat is a group in waiting, its people its followers,
-- some of them its admins, with a name, and an invite link an admin may
-- make. Kept in message-service, apart from the graph, until it becomes a
-- group (plans/direct-messages.md, Part 3).
RENAME TABLE
    conversations TO chats,
    conversation_members TO chat_followers;

ALTER TABLE chats
    ADD COLUMN `direct` tinyint(1) NOT NULL DEFAULT 0 AFTER `network`,
    ADD COLUMN `name` varchar(100) NOT NULL DEFAULT '' AFTER `direct`,
    ADD COLUMN `invite_code` varchar(32) DEFAULT NULL AFTER `started_by`,
    ADD COLUMN `invite_by` bigint unsigned DEFAULT NULL AFTER `invite_code`,
    RENAME INDEX `idx_conversations_key_version` TO `idx_chats_key_version`,
    ADD UNIQUE KEY `idx_chats_invite` (`invite_code`);

ALTER TABLE chat_followers
    RENAME COLUMN `conversation_id` TO `chat_id`,
    ADD COLUMN `role` varchar(16) NOT NULL DEFAULT 'follower' AFTER `person_id`,
    RENAME INDEX `idx_conversation_members_person_state` TO `idx_chat_followers_person_state`;

-- A chat begun with one other person is a chat of two.
UPDATE chats c
SET c.direct = 1
WHERE (
    SELECT
        COUNT(*)
    FROM chat_followers f
    WHERE f.chat_id = c.id
) = 2;

-- Whoever began a chat is its first admin.
UPDATE chat_followers f
JOIN chats c ON c.id = f.chat_id
SET f.role = 'admin'
WHERE f.person_id = c.started_by;

ALTER TABLE messages
    RENAME COLUMN `conversation_id` TO `chat_id`,
    ALTER COLUMN `seal` SET DEFAULT 'chat',
    RENAME INDEX `idx_messages_conversation` TO `idx_messages_chat`;

UPDATE messages
SET seal = 'chat'
WHERE seal = 'conversation';

-- +goose Down
UPDATE messages
SET seal = 'conversation'
WHERE seal = 'chat';

ALTER TABLE messages
    RENAME COLUMN `chat_id` TO `conversation_id`,
    ALTER COLUMN `seal` SET DEFAULT 'conversation',
    RENAME INDEX `idx_messages_chat` TO `idx_messages_conversation`;

ALTER TABLE chat_followers
    RENAME COLUMN `chat_id` TO `conversation_id`,
    DROP COLUMN `role`,
    RENAME INDEX `idx_chat_followers_person_state` TO `idx_conversation_members_person_state`;

ALTER TABLE chats
    DROP INDEX `idx_chats_invite`,
    RENAME INDEX `idx_chats_key_version` TO `idx_conversations_key_version`,
    DROP COLUMN `invite_by`,
    DROP COLUMN `invite_code`,
    DROP COLUMN `name`,
    DROP COLUMN `direct`;

RENAME TABLE
    chats TO conversations,
    chat_followers TO conversation_members;
