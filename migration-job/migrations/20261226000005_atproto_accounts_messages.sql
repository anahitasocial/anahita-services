-- +goose Up
-- Messages with Bluesky (anahita-web roadmap row 123, phase 5). Whether
-- the app password a Bluesky account was connected with allows its direct
-- messages: Bluesky asks when one is made. Without it, the account is
-- written to as before, and its chats are not reached.
ALTER TABLE atproto_accounts
    ADD COLUMN `messages` tinyint(1) NOT NULL DEFAULT 0 AFTER `broken_at`;

-- +goose Down
ALTER TABLE atproto_accounts DROP COLUMN `messages`;
