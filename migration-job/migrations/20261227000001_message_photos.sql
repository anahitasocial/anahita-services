-- +goose Up
-- The photos in messages (roadmap row 250 of anahita-web): each size
-- sealed with its chat's key and stored under
-- assets/v1/message-service/photos/{chat id}/, never in the clear. A photo
-- is added to a chat first, and names its message once that is sent; one
-- never sent, or whose message or chat is gone, is swept, files and row.
-- Its description is in its message's sealed body; its size in pixels is
-- here, so that a message keeps its place before the photo arrives.
CREATE TABLE message_photos (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `chat_id` bigint unsigned NOT NULL,
    `message_id` bigint unsigned DEFAULT NULL,
    `added_by` bigint unsigned NOT NULL,
    `name` varchar(64) NOT NULL,
    `mimetype` varchar(32) NOT NULL,
    `width` int unsigned NOT NULL,
    `height` int unsigned NOT NULL,
    -- The address other servers fetch it at, given when it is sent to
    -- them; empty until then.
    `token` varchar(64) DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_message_photos_token` (`token`),
    KEY `idx_message_photos_chat` (`chat_id`),
    KEY `idx_message_photos_message` (`message_id`),
    KEY `idx_message_photos_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE message_photos;
