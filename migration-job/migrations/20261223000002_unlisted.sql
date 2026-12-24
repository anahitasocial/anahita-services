-- +goose Up
-- A post from another server its author addressed to everybody only in
-- `cc`, which the fediverse calls unlisted (anahita-web roadmap row 229):
-- left out of where posts are found for whoever does not follow its
-- author. Posts kept before are not marked: how they were addressed was
-- not kept.
ALTER TABLE nodes
    ADD COLUMN `unlisted` tinyint(1) NOT NULL DEFAULT 0 AFTER `discoverable`;

-- +goose Down
ALTER TABLE nodes
    DROP COLUMN `unlisted`;
