-- +goose Up
-- Email domains administrators refuse sign-ups from, or send to approval
-- (roadmap row 190 of anahita-web). A domain covers every name under it.
CREATE TABLE IF NOT EXISTS signup_email_domains (
    `domain` varchar(255) NOT NULL,
    -- 'refuse' or 'approval'.
    `action` varchar(16) NOT NULL DEFAULT 'refuse',
    -- Why, for the administrators who come after. Never shown to anybody else.
    `note` varchar(500) NOT NULL DEFAULT '',
    `created_by` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`domain`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Addresses and ranges administrators refuse sign-ups from, or send to
-- approval, until an end date or for good.
CREATE TABLE IF NOT EXISTS signup_address_rules (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- An address or a range, as CIDR: 203.0.113.0/24, 2001:db8::/32.
    `cidr` varchar(49) NOT NULL,
    -- 'refuse' or 'approval'.
    `action` varchar(16) NOT NULL DEFAULT 'refuse',
    `note` varchar(500) NOT NULL DEFAULT '',
    -- When it stops; NULL for good.
    `expires_at` datetime DEFAULT NULL,
    `created_by` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `cidr` (`cidr`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS signup_address_rules;
DROP TABLE IF EXISTS signup_email_domains;
