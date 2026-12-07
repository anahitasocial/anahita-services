-- +goose Up
-- Focal points (roadmap row 136 of anahita-web): where a picture's subject
-- is, so that every crop keeps it in view. "x,y", each from -1 to 1, as
-- Mastodon's focalPoint (anahita-libs/focal); '' for the middle.
ALTER TABLE nodes
    ADD COLUMN `avatar_focal_point` varchar(16) NOT NULL DEFAULT '' AFTER `avatar_filename`,
    ADD COLUMN `cover_focal_point` varchar(16) NOT NULL DEFAULT '' AFTER `cover_filename`;

ALTER TABLE photo_files
    ADD COLUMN `focal_point` varchar(16) NOT NULL DEFAULT '' AFTER `alt_text`;

-- +goose Down
ALTER TABLE photo_files
    DROP COLUMN `focal_point`;

ALTER TABLE nodes
    DROP COLUMN `cover_focal_point`,
    DROP COLUMN `avatar_focal_point`;
