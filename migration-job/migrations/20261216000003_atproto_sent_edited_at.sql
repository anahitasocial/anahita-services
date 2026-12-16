-- +goose Up
-- When a post written to Bluesky from here was changed there (roadmap row
-- 219): Bluesky lets a post be changed once, in its first five minutes.
ALTER TABLE atproto_sent
  ADD COLUMN `edited_at` datetime NULL AFTER `created_at`;

-- +goose Down
ALTER TABLE atproto_sent
  DROP COLUMN `edited_at`;
