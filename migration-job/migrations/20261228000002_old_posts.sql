-- +goose Up
-- Each person's choice to delete their old posts (roadmap row 132): off
-- until they turn it on. A row only for somebody who has chosen.
CREATE TABLE old_posts (
    `person_id` bigint unsigned NOT NULL,
    -- Posts older than this many days go; 0 for off.
    `after_days` int unsigned NOT NULL DEFAULT 0,
    -- What is kept, whatever its age: pinned posts, posts they saved
    -- themselves, articles, and posts with at least min_interactions likes
    -- and reposts together (0 for none kept by that).
    `keep_pinned` tinyint(1) NOT NULL DEFAULT 1,
    `keep_saved` tinyint(1) NOT NULL DEFAULT 1,
    `keep_articles` tinyint(1) NOT NULL DEFAULT 1,
    `min_interactions` int unsigned NOT NULL DEFAULT 10,
    -- Nothing is deleted before this: a day after it was turned on or
    -- last changed.
    `starts_at` datetime DEFAULT NULL,
    -- When the sweeper last worked on it, so that each takes their turn.
    `swept_at` datetime DEFAULT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`),
    KEY `idx_old_posts_due` (`after_days`, `starts_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE old_posts;
