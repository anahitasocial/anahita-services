-- +goose Up
-- Messages with the fediverse (anahita-web roadmap row 123, phase 2).
-- Somebody in a chat who is on another server: a chat with one in it
-- has each message written there sent to them, and one with nobody here
-- left in it is deleted, its key with it.
ALTER TABLE chat_followers
    ADD COLUMN `remote` tinyint(1) NOT NULL DEFAULT 0 AFTER `role`;

-- Each message's ActivityPub id, both ways: the address here a message
-- sent from here is known by, or the id a message from elsewhere came
-- with; and who one sent from here went to, for its deletion to go to
-- them too. activitypub-service's alone, so that nothing of ActivityPub
-- is in message-service. Deleted with the message.
CREATE TABLE activitypub_messages (
    `message_id` bigint unsigned NOT NULL,
    `chat_id` bigint unsigned NOT NULL,
    `uri` varchar(512) NOT NULL,
    `sent_to` json DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`message_id`),
    UNIQUE KEY `idx_activitypub_messages_uri` (`uri`),
    KEY `idx_activitypub_messages_chat` (`chat_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The conversation a chat is known by on other servers: the one it began
-- with there, or the chat's own address here. Its messages go out with it,
-- and one that comes in with it is in that chat.
CREATE TABLE activitypub_chats (
    `chat_id` bigint unsigned NOT NULL,
    `context` varchar(512) NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`chat_id`),
    KEY `idx_activitypub_chats_context` (`context`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE activitypub_chats;
DROP TABLE activitypub_messages;
ALTER TABLE chat_followers DROP COLUMN `remote`;
