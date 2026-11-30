-- +goose Up
-- Whether a profile chose to be discovered (roadmap row 185 of
-- anahita-web): listed on a site's Explore page and on its People page.
-- A person here as their Fediverse setting says, which is on unless they
-- turned it off; a profile from another server as its own server says
-- (`discoverable`, kept from now on, so every one kept before is off until
-- it is read again); a group, an event or a channel is not listed by it.
ALTER TABLE nodes
    ADD COLUMN `discoverable` tinyint(1) NOT NULL DEFAULT 0 AFTER `search_engines`;

UPDATE nodes
SET discoverable = 1
WHERE type = 'node.actor.person-service.person.v1'
  AND NOT EXISTS (
    SELECT 1
    FROM activitypub_accounts accounts
    WHERE accounts.person_id = nodes.id
      AND accounts.discoverable = 0
  );

-- +goose Down
ALTER TABLE nodes
    DROP COLUMN `discoverable`;
