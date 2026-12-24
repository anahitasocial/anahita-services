-- +goose Up
-- Appeals (anahita-web roadmap row 158): somebody a decision in the
-- moderation log was about asks for it to be looked at again, once, and an
-- administrator accepts or rejects. Owned by abuse-report-service, kept for
-- good as cases are.
CREATE TABLE appeals (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The decision, in moderation_log. Unique: one appeal for each.
    `log_id` bigint unsigned NOT NULL,
    -- Who appealed: the person it was about, or an admin of the group or
    -- event it was about.
    `person_id` bigint unsigned NOT NULL,
    -- Their words.
    `text` varchar(1000) NOT NULL,
    -- 'open', 'accepted' or 'rejected'.
    `status` varchar(16) NOT NULL DEFAULT 'open',
    -- The answer, once an administrator gives one.
    `decided_by` bigint unsigned DEFAULT NULL,
    `decided_at` datetime DEFAULT NULL,
    `note` text NOT NULL DEFAULT (''),
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_appeals_log` (`log_id`),
    KEY `idx_appeals_status_created_at` (`status`, `created_at`),
    KEY `idx_appeals_person` (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE appeals;
