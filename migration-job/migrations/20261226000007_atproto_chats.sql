-- +goose Up
-- Each chat on Bluesky kept here: its chat in message-service, and
-- Bluesky's name for it (anahita-web roadmap row 123, phase 5).
CREATE TABLE IF NOT EXISTS atproto_chats (
    `chat_id` bigint unsigned NOT NULL,
    `convo_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`chat_id`),
    UNIQUE KEY `uq_atproto_chats_convo` (`convo_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Each message of a Bluesky chat kept here, by Bluesky's name for it:
-- claimed before it is sent to message-service, so that two people here
-- in one chat do not bring it twice, and its message there once it is
-- kept (0 until then, or when it was not taken).
CREATE TABLE IF NOT EXISTS atproto_chat_messages (
    `convo_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `bsky_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `message_id` bigint unsigned NOT NULL DEFAULT 0,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`convo_id`, `bsky_id`),
    KEY `idx_atproto_chat_messages_message` (`message_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- How far each connected account's chats have been read: where its log
-- of what changed in them was left, whether their recent past was
-- brought in, when they are read next, and when the person last had
-- Messages open here, which reads them sooner.
CREATE TABLE IF NOT EXISTS atproto_chat_logs (
    `person_id` bigint unsigned NOT NULL,
    `log_cursor` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    `imported` tinyint(1) NOT NULL DEFAULT 0,
    `next_at` datetime NOT NULL,
    `looked_at` datetime DEFAULT NULL,
    PRIMARY KEY (`person_id`),
    KEY `idx_atproto_chat_logs_next` (`next_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE atproto_chat_logs;
DROP TABLE atproto_chat_messages;
DROP TABLE atproto_chats;
