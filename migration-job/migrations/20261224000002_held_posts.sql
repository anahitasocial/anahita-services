-- +goose Up
-- Posts an administrator deleted (anahita-web roadmap row 158): turned
-- off, with their threads, and kept until the time to appeal ends, when the
-- sweeper deletes them. An accepted appeal turns them on again.
CREATE TABLE held_posts (
    -- A post or a reply turned off, and each node under it.
    `node_id` bigint unsigned NOT NULL,
    -- The post the administrator deleted, which took this one with it:
    -- the same as node_id for that post.
    `hold_id` bigint unsigned NOT NULL,
    -- The decision, in moderation_log.
    `log_id` bigint unsigned DEFAULT NULL,
    -- Until when it can be appealed (APPEAL_DAYS); the sweeper deletes it
    -- after.
    `appeal_ends_at` datetime NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`node_id`),
    KEY `idx_held_posts_hold` (`hold_id`),
    KEY `idx_held_posts_appeal_ends_at` (`appeal_ends_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE held_posts;
