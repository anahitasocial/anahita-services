-- +goose Up
-- Caption files added to a video while it is sent (anahita-web roadmap
-- row 231): each one's language and where it waits in storage, as JSON,
-- until the worker keeps them with the video.
ALTER TABLE video_uploads
  ADD COLUMN `captions` mediumtext NOT NULL DEFAULT ('') AFTER `made`;

-- +goose Down
ALTER TABLE video_uploads
  DROP COLUMN `captions`;
