-- +goose Up
-- What another ActivityPub server says of itself in its NodeInfo, as far
-- as it is needed here (anahita-web roadmap row 123, phase 2): whether it
-- keeps messages encrypted, as Anahita does (`metadata.messages.
-- encryptedAtRest`), for the web app to draw its people's messages as this
-- server's. Read again a week after it was read, an hour after it could
-- not be.
CREATE TABLE activitypub_servers (
    `domain` varchar(255) NOT NULL,
    `encrypted_at_rest` tinyint(1) NOT NULL DEFAULT 0,
    `next_check_at` datetime NOT NULL,
    PRIMARY KEY (`domain`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE activitypub_servers;
