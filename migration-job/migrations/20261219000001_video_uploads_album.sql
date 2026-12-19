-- +goose Up
-- Audio albums (anahita-web roadmap row 205): an audio post of many
-- recordings, each uploaded as a sound is and made by the worker, the post
-- made once they all are. Each upload names its album's first upload (its
-- own id for the first), its place in it, and, on the first, how many it
-- was begun with; the recording's name as given, and its file's name; and,
-- made and waiting for the rest, what was made.
ALTER TABLE video_uploads
  ADD COLUMN `album_id` char(36) NULL DEFAULT NULL AFTER `thread_after`,
  ADD COLUMN `album_position` tinyint unsigned NOT NULL DEFAULT '0' AFTER `album_id`,
  ADD COLUMN `album_size` tinyint unsigned NOT NULL DEFAULT '0' AFTER `album_position`,
  ADD COLUMN `recording_name` varchar(255) NOT NULL DEFAULT '' AFTER `album_size`,
  ADD COLUMN `file_name` varchar(255) NOT NULL DEFAULT '' AFTER `recording_name`,
  ADD COLUMN `made` mediumtext NOT NULL DEFAULT ('') AFTER `file_name`,
  ADD KEY `idx_video_uploads_album` (`album_id`);

-- +goose Down
ALTER TABLE video_uploads
  DROP KEY `idx_video_uploads_album`,
  DROP COLUMN `made`,
  DROP COLUMN `file_name`,
  DROP COLUMN `recording_name`,
  DROP COLUMN `album_size`,
  DROP COLUMN `album_position`,
  DROP COLUMN `album_id`;
