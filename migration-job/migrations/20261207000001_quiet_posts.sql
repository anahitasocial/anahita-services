-- +goose Up
-- A photo post put up into an album (roadmap row 66): in its profile's
-- Photos tab, its album and search, in no feed, and nobody is told of it,
-- here or on other servers. Every post made before is not.
ALTER TABLE nodes
    ADD COLUMN `quiet` tinyint(1) NOT NULL DEFAULT 0 AFTER `draft`;

-- +goose Down
ALTER TABLE nodes
    DROP COLUMN `quiet`;
