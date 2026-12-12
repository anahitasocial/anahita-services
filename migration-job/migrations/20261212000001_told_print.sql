-- +goose Up
-- What an event sent to other servers last said, short (roadmap row 200):
-- its details change apart from its own dates, and are heard of more than
-- once for one change, so a change is known by what would be sent.
ALTER TABLE activitypub_objects
    ADD COLUMN `told_print` varchar(32) NOT NULL DEFAULT '' AFTER `told_updated_at`;

-- +goose Down
ALTER TABLE activitypub_objects
    DROP COLUMN `told_print`;
