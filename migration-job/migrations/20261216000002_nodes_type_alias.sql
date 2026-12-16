-- +goose Up
-- A node found by its alias and its type: a hashtag by its name, a profile
-- by its handle. With only the type indexed, finding one hashtag read every
-- hashtag there is (5,087 on banu.io, 20 ms, 2026-12-16), and more come
-- with every one from another server.
ALTER TABLE nodes
  ADD INDEX type_alias (type, alias);

-- +goose Down
ALTER TABLE nodes
  DROP INDEX type_alias;
