-- +goose Up
-- How much of an upload the worker has made, from 0 to 100, kept as it
-- goes so that the person waiting sees it move (anahita-web roadmap row
-- 226).
ALTER TABLE video_uploads
  ADD COLUMN `progress` tinyint unsigned NOT NULL DEFAULT '0' AFTER `error`;

-- +goose Down
ALTER TABLE video_uploads
  DROP COLUMN `progress`;
