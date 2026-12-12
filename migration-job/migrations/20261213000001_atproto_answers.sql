-- +goose Up
-- Which event each answer heard from Bluesky was to (roadmap row 200): an
-- RSVP record taken away names nothing but itself.
CREATE TABLE IF NOT EXISTS atproto_answers (
    -- Who answered: the node of somebody on Bluesky.
    `actor_id` bigint unsigned NOT NULL,
    -- The name of the answer among their records.
    `rkey` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- The event here it answers.
    `event_id` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`actor_id`, `rkey`),
    KEY `event_actor` (`event_id`, `actor_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS atproto_answers;
