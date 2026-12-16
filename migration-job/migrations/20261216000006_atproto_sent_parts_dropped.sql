-- +goose Up
-- A note too long for one post on Bluesky is no longer sent as a thread
-- of its own: a profile with a Bluesky account connected is held to 300
-- when it writes, and the parts are forgotten (anahita-web roadmap row
-- 224). What was written there stays there; it is no longer deleted or
-- changed from here.
DELETE FROM atproto_sent
WHERE part > 0;
ALTER TABLE atproto_sent
  DROP INDEX `uq_kind_person_local_part`,
  ADD UNIQUE KEY `uq_kind_person_local` (`kind`, `person_id`, `local_id`),
  DROP COLUMN `part`;

-- +goose Down
ALTER TABLE atproto_sent
  ADD COLUMN `part` tinyint unsigned NOT NULL DEFAULT '0' AFTER `local_id`,
  DROP INDEX `uq_kind_person_local`,
  ADD UNIQUE KEY `uq_kind_person_local_part` (`kind`, `person_id`, `local_id`, `part`);
