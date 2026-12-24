-- +goose Up
-- The moderation log (anahita-web roadmap row 232): one record of what
-- administrators do, written by each service once a change has succeeded
-- (anahita-libs/moderation), kept for good and read by every
-- administrator. It outlives what it names: `target_name` is the name at
-- the time, since the thing may be gone.
CREATE TABLE moderation_log (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The administrator who did it; 0 for the server itself.
    `actor_id` bigint unsigned NOT NULL DEFAULT 0,
    -- A short fixed word (anahita-libs/moderation/actions.go): a varchar,
    -- so a new one is a code change, not an ALTER.
    `action` varchar(48) NOT NULL,
    -- What it was done to: a node's type, or server, account-rule, invite,
    -- oauth-client, signing-key, case, signup-request, sign-in-entry, site,
    -- refused-account.
    `target_type` varchar(64) NOT NULL DEFAULT '',
    `target_id` bigint unsigned DEFAULT NULL,
    `target_name` varchar(255) NOT NULL DEFAULT '',
    -- The person it was about, when it was about one: for appeals (row 158).
    `subject_id` bigint unsigned DEFAULT NULL,
    -- What else is worth keeping, as JSON, or empty.
    `details` text NOT NULL DEFAULT (''),
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_moderation_log_created_at` (`created_at`),
    KEY `idx_moderation_log_actor` (`actor_id`, `created_at`),
    KEY `idx_moderation_log_action` (`action`, `created_at`),
    KEY `idx_moderation_log_subject` (`subject_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What is known already, oldest first, so that the ids follow the times:
-- what an administrator did to a profile not their own, and not one they
-- are an admin of (node_deletion_logs); what was done to the whole server
-- (site_actions); the decided report cases and sign-up requests.
INSERT INTO moderation_log
  (actor_id, action, target_type, target_id, target_name, subject_id, details, created_at)
SELECT actor_id, action, target_type, target_id, target_name, subject_id, details, created_at
FROM (
  SELECT
    l.deleted_by AS actor_id,
    CASE l.action
      WHEN 'scheduled' THEN 'profile-deleted'
      WHEN 'restored' THEN 'profile-restored'
      WHEN 'archived' THEN 'profile-archived'
      WHEN 'disabled' THEN 'profile-disabled'
      WHEN 'enabled' THEN 'profile-enabled'
      WHEN 'removed-as-spam' THEN 'removed-as-spam'
      WHEN 'hard-deleted' THEN 'profile-purged'
      ELSE 'account-type-changed'
    END AS action,
    l.node_type AS target_type,
    l.node_id AS target_id,
    l.node_alias AS target_name,
    IF(l.node_type LIKE '%.person.v1', l.node_id, NULL) AS subject_id,
    CASE l.action
      WHEN 'made-registered' THEN '{"to": "registered"}'
      WHEN 'made-admin' THEN '{"to": "administrator"}'
      WHEN 'made-super-admin' THEN '{"to": "super-administrator"}'
      ELSE ''
    END AS details,
    l.created_at
  FROM node_deletion_logs AS l
  JOIN nodes AS admin
    ON admin.id = l.deleted_by
   AND admin.person_type IN ('administrator', 'super-administrator')
  LEFT JOIN nodes AS target ON target.id = l.node_id
  WHERE l.deleted_by <> l.node_id
    AND l.action IN ('scheduled', 'restored', 'archived', 'disabled', 'enabled',
                     'removed-as-spam', 'hard-deleted',
                     'made-registered', 'made-admin', 'made-super-admin')
    AND NOT (target.created_by <=> l.deleted_by)
    AND NOT EXISTS (
      SELECT 1
      FROM edges AS administers
      WHERE administers.type = 'edge.actor.admin.v1'
        AND administers.node_a_id = l.deleted_by
        AND administers.node_b_id = l.node_id
    )

  UNION ALL

  SELECT
    s.performed_by, s.action, 'site', NULL, '', NULL, s.detail, s.created_at
  FROM site_actions AS s

  UNION ALL

  SELECT
    c.decided_by,
    'case-decided',
    'case',
    c.id,
    COALESCE(NULLIF(reported.alias, ''), NULLIF(reported.name, ''), LEFT(reported.body, 120), ''),
    c.target_owner_id,
    JSON_OBJECT('status', c.status, 'decision', c.decision_action, 'note', c.decision_note,
                'reported_type', c.target_type, 'reported_id', c.target_id),
    c.decided_at
  FROM abuse_cases AS c
  LEFT JOIN nodes AS reported ON reported.id = c.target_id
  WHERE c.decided_by IS NOT NULL
    AND c.decided_at IS NOT NULL

  UNION ALL

  SELECT
    r.decided_by,
    IF(r.status = 'approved', 'signup-approved', 'signup-declined'),
    'signup-request',
    r.id,
    r.username,
    NULL,
    IF(r.decision_note = '', '', JSON_OBJECT('note', r.decision_note)),
    r.decided_at
  FROM signup_requests AS r
  WHERE r.decided_by IS NOT NULL
    AND r.decided_at IS NOT NULL
    AND r.status IN ('approved', 'rejected')
) AS known
ORDER BY created_at;

-- +goose Down
DROP TABLE moderation_log;
