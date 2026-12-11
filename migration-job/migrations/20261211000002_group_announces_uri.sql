-- +goose Up
-- The address of a post from another server that a group here repeated
-- (roadmap row 73, phase 4): when the group's admins remove it, the group
-- says so, by its address, after it is gone here.
ALTER TABLE activitypub_group_announces
    ADD COLUMN `uri` varchar(512) DEFAULT NULL AFTER `group_id`;

-- +goose Down
ALTER TABLE activitypub_group_announces
    DROP COLUMN `uri`;
