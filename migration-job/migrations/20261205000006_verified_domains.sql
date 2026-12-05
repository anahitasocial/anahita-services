-- +goose Up
-- Verified domains (roadmap row 63 of anahita-web): a profile proves it
-- holds a domain, and shows it with a mark.

-- The domain a profile proved, in punycode; verified says there is one.
-- Both are set by the proof alone, never by an edit.
ALTER TABLE nodes
    ADD COLUMN `verified_domain` varchar(253) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL DEFAULT '' AFTER `verified`;

-- A mark kept from the PHP application, with no domain behind it, comes
-- off a profile made here: from now on the mark says a domain is proved.
UPDATE nodes
SET verified = 0
WHERE verified = 1
  AND uri IS NULL;

-- A channel with a feed is verified by the domain its feed was proved on,
-- while that proof holds (gone less than a week).
UPDATE nodes AS node
JOIN channel_feeds AS feed ON feed.node_id = node.id
JOIN verified_domains AS proof ON proof.id = feed.domain_id
SET node.verified = 1,
    node.verified_domain = proof.domain
WHERE proof.verified_at IS NOT NULL
  AND (proof.failing_since IS NULL
       OR proof.failing_since > UTC_TIMESTAMP() - INTERVAL 7 DAY);

-- +goose Down
UPDATE nodes SET verified = 0 WHERE verified_domain <> '';
ALTER TABLE nodes
    DROP COLUMN `verified_domain`;
