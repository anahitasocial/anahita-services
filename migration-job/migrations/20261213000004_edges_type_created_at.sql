-- +goose Up
-- The edges of one type made since a time: what trending hashtags and
-- locations read, the window's tags alone. Without it, trending read every
-- public post (0.31 s on banu.io, 2026-12-13).
CREATE INDEX idx_edges_type_created_at ON edges (type, created_at);

-- +goose Down
DROP INDEX idx_edges_type_created_at ON edges;
