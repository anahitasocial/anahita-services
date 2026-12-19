-- +goose Up
-- Limited servers and only chosen servers (anahita-web roadmap rows 209
-- and 210; docs/plans/chosen-and-limited-servers.md). A server on the list
-- is refused or limited; a limited one's posts reach only those who follow
-- its profiles, and a follow from it waits for approval.
ALTER TABLE federation_domain_blocks
  ADD COLUMN `severity` varchar(16) NOT NULL DEFAULT 'refuse' AFTER `domain`,
  ADD KEY `severity` (`severity`);

-- The servers federated with when only chosen servers are. `bsky.app` is
-- Bluesky, as a whole.
CREATE TABLE IF NOT EXISTS federation_domain_allows (
    `domain` varchar(255) NOT NULL,
    `created_by` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`domain`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What super administrators set for federation as a whole. One now:
-- `allow_only`, `on` while only the allowed servers are federated with.
CREATE TABLE IF NOT EXISTS federation_settings (
    `name` varchar(64) NOT NULL,
    `value` varchar(255) NOT NULL DEFAULT '',
    `changed_by` bigint unsigned NOT NULL,
    `changed_at` datetime NOT NULL,
    PRIMARY KEY (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS federation_settings;
DROP TABLE IF EXISTS federation_domain_allows;
ALTER TABLE federation_domain_blocks
  DROP KEY `severity`,
  DROP COLUMN `severity`;
