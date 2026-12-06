-- +goose Up
-- HTTP Message Signatures (roadmap row 196 of anahita-web): a profile keeps
-- one key in use of each kind, its RSA key and an ML-DSA-44 key beside it,
-- published as a Multikey. The index keeps its name.
ALTER TABLE actor_keys
    DROP INDEX `uq_active_node_id`,
    ADD UNIQUE KEY `uq_active_node_id` (`active_node_id`, `algorithm`);

-- +goose Down
DELETE FROM actor_keys
WHERE algorithm <> 'rsa-2048';

ALTER TABLE actor_keys
    DROP INDEX `uq_active_node_id`,
    ADD UNIQUE KEY `uq_active_node_id` (`active_node_id`);
