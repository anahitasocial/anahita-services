-- +goose Up
-- A repost sent to other servers keeps the address of what it reposted, so
-- that undoing it can say what is undone: the repost itself is gone by
-- then. Pixelfed takes an Undo of a repost only with its object.
ALTER TABLE activitypub_objects
    ADD COLUMN `reposted` varchar(512) NOT NULL DEFAULT '' AFTER `reply_inbox`;

-- +goose Down
ALTER TABLE activitypub_objects
    DROP COLUMN `reposted`;
