-- +goose Up
-- Reactions to messages with the fediverse (anahita-web roadmap row 123).
-- The ActivityPub id of each person's reaction to a message, both ways:
-- the Like sent from here, with who it went to, for its Undo to go to them
-- too; or the Like or EmojiReact that came from elsewhere, for an Undo of
-- it to find it. The reaction itself is message-service's, sealed; this
-- is activitypub-service's alone. Deleted with the message.
CREATE TABLE activitypub_message_reactions (
    `message_id` bigint unsigned NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    `uri` varchar(512) NOT NULL,
    `sent_to` json DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`message_id`, `person_id`),
    UNIQUE KEY `idx_activitypub_message_reactions_uri` (`uri`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE activitypub_message_reactions;
