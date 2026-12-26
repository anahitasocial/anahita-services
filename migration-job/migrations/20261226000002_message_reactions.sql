-- +goose Up
-- What each person reacted to a message with: one emoji each, sealed
-- with the chat's key and bound to the chat, the message and the person.
-- Another replaces it. Deleted with the message, the chat, or the person.
CREATE TABLE message_reactions (
    `message_id` bigint unsigned NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    `chat_id` bigint unsigned NOT NULL,
    `body` varbinary(255) NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`message_id`, `person_id`),
    KEY `idx_message_reactions_chat` (`chat_id`),
    KEY `idx_message_reactions_person` (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE message_reactions;
