-- +goose Up
-- Each person's weights for related posts (roadmap row 216 of anahita-web):
-- how much each reason two posts go together counts for, for them, as JSON
-- by the reason's name, where they have set it. Empty for the service's own.
ALTER TABLE recommendation_preferences
    ADD COLUMN `related_weights` varchar(1000) NOT NULL DEFAULT '' AFTER `weights`;

-- +goose Down
ALTER TABLE recommendation_preferences
    DROP COLUMN `related_weights`;
