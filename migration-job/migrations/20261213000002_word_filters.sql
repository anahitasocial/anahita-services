-- +goose Up
-- Each person's word filters (roadmap row 211): words and phrases that
-- fold, blur or hide the posts they read. Theirs alone, never sent.
CREATE TABLE IF NOT EXISTS word_filters (
    `person_id` bigint unsigned NOT NULL,
    -- As JSON, a list of filters (anahita-libs entities.WordFilter), each
    -- with its name, words, places, action, end and posts: twenty at most.
    `filters` text NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS word_filters;
