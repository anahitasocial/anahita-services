-- +goose Up
-- The parts after a post, of a note too long for one post on Bluesky,
-- written there as a thread of its own (anahita-web roadmap row 224):
-- each remembered with its number; 0 is the post itself.
ALTER TABLE atproto_sent
  ADD COLUMN `part` tinyint unsigned NOT NULL DEFAULT '0' AFTER `local_id`,
  DROP INDEX `uq_kind_person_local`,
  ADD UNIQUE KEY `uq_kind_person_local_part` (`kind`, `person_id`, `local_id`, `part`);

-- +goose Down
DELETE FROM atproto_sent
WHERE part > 0;
ALTER TABLE atproto_sent
  DROP INDEX `uq_kind_person_local_part`,
  ADD UNIQUE KEY `uq_kind_person_local` (`kind`, `person_id`, `local_id`),
  DROP COLUMN `part`;
