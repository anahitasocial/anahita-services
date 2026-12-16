-- +goose Up
-- A profile's posts in the order its page shows them: pinned first, the
-- latest pinned first, then the newest. Its page reads down this index and
-- stops at the page; ordered by `pinned` with only (owner_id, pinned), it
-- read and sorted every post the profile has (1,629 for one on banu.io, up
-- to 0.51 s signed in, 2026-12-15). It begins with owner_pinned's columns,
-- and takes its place.
ALTER TABLE nodes
  DROP INDEX owner_pinned,
  ADD INDEX owner_pinned_created (owner_id, pinned, pinned_at, created_at);

-- +goose Down
ALTER TABLE nodes
  DROP INDEX owner_pinned_created,
  ADD INDEX owner_pinned (owner_id, pinned);
