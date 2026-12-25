-- Direct messages (anahita-web roadmap row 123): the scopes that read and
-- send them, messages:read and messages:write, given to the apps we ship.
-- A client made before is seeded no more (docs/oauth.md, Seeding clients),
-- so it is given them here. Each person has them from their next sign-in:
-- a refreshed token keeps the scopes it had.

-- +goose Up
UPDATE oauth_clients
   SET scopes = JSON_ARRAY_APPEND(scopes, '$', 'messages:read')
 WHERE client_id IN ('anahita-web', 'anahita-mobile')
   AND NOT JSON_CONTAINS(scopes, '"messages:read"');

UPDATE oauth_clients
   SET scopes = JSON_ARRAY_APPEND(scopes, '$', 'messages:write')
 WHERE client_id IN ('anahita-web', 'anahita-mobile')
   AND NOT JSON_CONTAINS(scopes, '"messages:write"');

-- +goose Down
UPDATE oauth_clients
   SET scopes = JSON_REMOVE(scopes, JSON_UNQUOTE(JSON_SEARCH(scopes, 'one', 'messages:write')))
 WHERE client_id IN ('anahita-web', 'anahita-mobile')
   AND JSON_CONTAINS(scopes, '"messages:write"');

UPDATE oauth_clients
   SET scopes = JSON_REMOVE(scopes, JSON_UNQUOTE(JSON_SEARCH(scopes, 'one', 'messages:read')))
 WHERE client_id IN ('anahita-web', 'anahita-mobile')
   AND JSON_CONTAINS(scopes, '"messages:read"');
