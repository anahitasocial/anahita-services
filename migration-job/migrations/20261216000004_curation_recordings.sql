-- +goose Up
-- The timelines being recorded (anahita-web roadmap row 206): each gathered
-- again, every hour or every day, until its end.
CREATE TABLE IF NOT EXISTS curation_recordings (
    `timeline_id` bigint unsigned NOT NULL,
    -- Who made it: its posts are gathered as they may see them.
    `maker_id` bigint unsigned NOT NULL,
    -- Its terms, a custom feed's definition (feeds.md).
    `definition` json NOT NULL,
    `start_at` datetime NOT NULL,
    `end_at` datetime NOT NULL,
    -- 'hourly' or 'daily'.
    `every` varchar(8) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `next_at` datetime NOT NULL,
    -- The posts gathered into it so far, so that one taken out stays out.
    `gathered` json NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`timeline_id`),
    KEY `next_at` (`next_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS curation_recordings;
