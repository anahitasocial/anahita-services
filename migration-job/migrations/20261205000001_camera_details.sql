-- +goose Up
-- Camera details (roadmap row 192 of anahita-web): how each photo was
-- taken, read from every photo uploaded and kept beside it, and whether a
-- person shares them, off until they turn it on. Never where a photo was
-- taken (anahita-libs/camera).
ALTER TABLE nodes
    ADD COLUMN `camera_details` tinyint(1) NOT NULL DEFAULT 0 AFTER `discoverable`;

ALTER TABLE photo_files
    ADD COLUMN `camera` text DEFAULT NULL AFTER `alt_text`;

ALTER TABLE photo_uploads
    ADD COLUMN `camera` text DEFAULT NULL AFTER `height`;

-- +goose Down
ALTER TABLE photo_uploads
    DROP COLUMN `camera`;

ALTER TABLE photo_files
    DROP COLUMN `camera`;

ALTER TABLE nodes
    DROP COLUMN `camera_details`;
