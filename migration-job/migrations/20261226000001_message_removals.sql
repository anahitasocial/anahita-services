-- +goose Up
-- Messages somebody removed from their own view of a chat: somebody
-- else's, from an account they did not want to hear from. The others
-- still see them. Deleted with the message, the chat, or the person.
CREATE TABLE message_removals (
    `person_id` bigint unsigned NOT NULL,
    `message_id` bigint unsigned NOT NULL,
    `chat_id` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`, `message_id`),
    KEY `idx_message_removals_message` (`message_id`),
    KEY `idx_message_removals_chat` (`chat_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE message_removals;
