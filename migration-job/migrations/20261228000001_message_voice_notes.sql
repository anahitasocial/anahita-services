-- +goose Up
-- The voice notes in messages (roadmap row 256 of anahita-web): one M4A
-- each, sealed with its chat's key and stored under
-- assets/v1/message-service/voice-notes/{chat id}/, never in the clear.
-- Added to a chat first, it names its message once that is sent; one
-- never sent, or whose message or chat is gone, is swept, file and row.
-- Its length and waveform are here, so that the player is drawn before
-- the sound arrives.
CREATE TABLE message_voice_notes (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `chat_id` bigint unsigned NOT NULL,
    `message_id` bigint unsigned DEFAULT NULL,
    `added_by` bigint unsigned NOT NULL,
    `name` varchar(64) NOT NULL,
    -- Its length in milliseconds.
    `duration_ms` int unsigned NOT NULL,
    -- Its waveform: 48 numbers from 0 to 255, as JSON.
    `peaks` varchar(255) NOT NULL,
    -- The address other servers fetch it at, given when it is sent to
    -- them; empty until then.
    `token` varchar(64) DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_message_voice_notes_token` (`token`),
    KEY `idx_message_voice_notes_chat` (`chat_id`),
    KEY `idx_message_voice_notes_message` (`message_id`),
    KEY `idx_message_voice_notes_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE message_voice_notes;
