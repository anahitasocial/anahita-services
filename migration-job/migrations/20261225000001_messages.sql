-- +goose Up
-- Direct messages (anahita-web roadmap row 123, phase 1): conversations,
-- who is in them, their messages, and who may message whom. Owned by
-- message-service.
CREATE TABLE conversations (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The network it is on, never both (docs/messages.md):
    -- 'activitypub', here and the fediverse, or 'atproto', Bluesky.
    `network` varchar(16) NOT NULL DEFAULT 'activitypub',
    -- Its own key, which seals its messages, itself sealed under the
    -- server's key (CRYPT_BACKEND). Deleted with the conversation, which
    -- leaves its messages unreadable, but for backups taken before.
    `sealed_key` varchar(512) NOT NULL,
    -- Which server key sealed it (anahita-libs/crypt.Version), so that it
    -- can be sealed again under a new one.
    `key_version` varchar(128) NOT NULL,
    -- Who began it.
    `started_by` bigint unsigned NOT NULL,
    -- Its newest message, for the list of conversations and what is unread.
    `last_message_id` bigint unsigned NOT NULL DEFAULT 0,
    `last_message_at` datetime DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_conversations_key_version` (`key_version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Who is in each conversation, and where they stand in it.
CREATE TABLE conversation_members (
    `conversation_id` bigint unsigned NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    -- 'accepted', 'request' (waiting for them to accept), 'declined' or
    -- 'left'.
    `state` varchar(16) NOT NULL,
    -- The newest message they have read: theirs alone, never shown to
    -- the others.
    `last_read_id` bigint unsigned NOT NULL DEFAULT 0,
    `joined_at` datetime NOT NULL,
    PRIMARY KEY (`conversation_id`, `person_id`),
    KEY `idx_conversation_members_person_state` (`person_id`, `state`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The messages, each sealed with its conversation's key and bound to its
-- conversation and its author.
CREATE TABLE messages (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `conversation_id` bigint unsigned NOT NULL,
    `author_id` bigint unsigned NOT NULL,
    -- What seals the body: 'conversation', its conversation's key. An
    -- encrypted conversation's would be 'mls' (plans/direct-messages.md,
    -- Part 5), beside it, with nothing to migrate.
    `seal` varchar(16) NOT NULL DEFAULT 'conversation',
    -- Its words and the post it shares, if any, sealed.
    `body` blob NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_messages_conversation` (`conversation_id`, `id`),
    KEY `idx_messages_author` (`author_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Who may message each person; a person with no row has the default,
-- people they follow.
CREATE TABLE message_settings (
    `person_id` bigint unsigned NOT NULL,
    -- 'following', 'following_followers', 'anyone' or 'nobody'.
    `allow` varchar(24) NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE message_settings;
DROP TABLE messages;
DROP TABLE conversation_members;
DROP TABLE conversations;
