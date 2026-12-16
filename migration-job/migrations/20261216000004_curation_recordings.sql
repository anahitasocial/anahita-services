-- +goose Up
-- The recorded timelines (anahita-web roadmap rows 206 and 220): each made
-- with terms, a start and, if its maker says, an end, and gathered again,
-- every hour or every day, while it records. Record runs it for its days,
-- Stop stops it; the row stays until the timeline goes.
CREATE TABLE IF NOT EXISTS curation_recordings (
    `timeline_id` bigint unsigned NOT NULL,
    -- Who made it: its posts are gathered as they may see them.
    `maker_id` bigint unsigned NOT NULL,
    -- Its terms, a custom feed's definition (feeds.md).
    `definition` json NOT NULL,
    -- Its window: from its start, until its end or, with none, now.
    `start_at` datetime NOT NULL,
    `end_at` datetime NULL,
    -- How many days each Record runs.
    `days` smallint unsigned NOT NULL,
    -- 'hourly' or 'daily'.
    `every` varchar(8) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- The run under way, and its next gathering; NULL while stopped.
    `run_starts_at` datetime NULL,
    `run_ends_at` datetime NULL,
    `next_at` datetime NULL,
    -- The posts gathered into it so far, so that one taken out stays out.
    `gathered` json NOT NULL,
    -- Whether its draft is published when a run ends by itself.
    `publish_when_done` tinyint(1) NOT NULL DEFAULT '0',
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`timeline_id`),
    KEY `next_at` (`next_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS curation_recordings;
