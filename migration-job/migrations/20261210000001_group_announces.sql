-- +goose Up
-- Which groups here announced a post made in them, to other servers (roadmap
-- row 73, phase 3): the group's Announce is undone when the post goes.
CREATE TABLE IF NOT EXISTS activitypub_group_announces (
    -- The post here, in the group.
    `node_id` bigint unsigned NOT NULL,
    -- The group here that announced it.
    `group_id` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`node_id`),
    KEY `group_id` (`group_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS activitypub_group_announces;
