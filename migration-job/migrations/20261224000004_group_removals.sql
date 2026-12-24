-- +goose Up
-- A group's admins removing what somebody else wrote in it (anahita-web
-- roadmap row 158, item 9), here or as a group of another server: what its
-- author is told of, removed_by_group. Not the server's decision, so not in
-- moderation_log. Written by graph-grpc-service; a row goes once no
-- notification tells of it (notification-service, NOTIFICATIONS_KEEP_DAYS).
CREATE TABLE group_removals (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The post or the reply removed; gone once it is purged.
    `node_id` bigint unsigned NOT NULL,
    -- The group, or the event, it was removed from.
    `group_id` bigint unsigned NOT NULL,
    -- Who wrote it, who is told.
    `author_id` bigint unsigned NOT NULL,
    -- Who removed it: an admin here, or the group itself, from elsewhere.
    `removed_by` bigint unsigned NOT NULL,
    -- Its opening words, as the moderation log names a post.
    `target_name` varchar(255) NOT NULL DEFAULT '',
    -- Why, as a group of another server said it (its Delete's summary).
    `reason` varchar(1000) NOT NULL DEFAULT '',
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_group_removals_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE group_removals;
