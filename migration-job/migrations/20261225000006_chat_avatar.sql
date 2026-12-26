-- +goose Up
-- A chat's photo (anahita-web roadmap row 123): the name it is stored
-- under, its sizes beside it, seen by its followers alone through
-- addresses that last a short while (docs/messages.md).
ALTER TABLE chats
    ADD COLUMN `avatar_filename` varchar(64) NOT NULL DEFAULT '' AFTER `name`;

-- +goose Down
ALTER TABLE chats
    DROP COLUMN `avatar_filename`;
