-- +goose Up
-- Sign-ups when many come at once (roadmap row 190 of anahita-web, phase 2).

-- The network a request came from, /24 or /64, which a flood shares: what
-- the queue counts and narrows by. Why an open server sent it to approval:
-- 'cap', 'away', 'domain' or 'address'; '' in approval mode.
ALTER TABLE signup_requests
    ADD COLUMN `network` varchar(49) NOT NULL DEFAULT '' AFTER `created_ip`,
    ADD COLUMN `queued_because` varchar(20) NOT NULL DEFAULT '' AFTER `rules_accepted_version`,
    ADD KEY `network_created_at` (`network`, `created_at`);

-- The requests already there, from IPv4: their /24.
UPDATE signup_requests
SET network = CONCAT(SUBSTRING_INDEX(created_ip, '.', 3), '.0/24')
WHERE created_ip LIKE '%.%.%.%' AND created_ip NOT LIKE '%:%';

-- How many accounts the open form made each day (UTC), for SIGNUP_DAILY_MAX.
CREATE TABLE IF NOT EXISTS signup_days (
    `counted_on` date NOT NULL,
    `accounts` int unsigned NOT NULL DEFAULT 0,
    PRIMARY KEY (`counted_on`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- When the administrators were last told of each thing, so that each
-- email goes once however many copies of auth-service run: 'queue' (the
-- queue has people in it) and 'cap' (the day's accounts were made).
CREATE TABLE IF NOT EXISTS signup_notices (
    `kind` varchar(20) NOT NULL,
    `sent_at` datetime NOT NULL,
    PRIMARY KEY (`kind`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS signup_notices;
DROP TABLE IF EXISTS signup_days;
ALTER TABLE signup_requests
    DROP KEY `network_created_at`,
    DROP COLUMN `queued_because`,
    DROP COLUMN `network`;
