-- The connection's character set, which is what an expression default such
-- as DEFAULT ('') is recorded in: the same whatever the client's own is.
SET NAMES utf8mb4;

-- Step 1: Rename tables by removing the prefix
-- DATABASE(), not a hardcoded 'anahita': entrypoint.sh connects to
-- $MYSQL_DATABASE, which is configurable, so anyone whose database is called
-- anything else got a NULL prefix here and a RENAME of `_nodes` that cannot
-- resolve.
--
-- The prefix is taken from the nodes table specifically rather than from an
-- arbitrary row, which is also what entrypoint.sh looks for. Splitting on the
-- first underscore of whichever table came back first gets the wrong answer for
-- any prefix that itself contains one.
SET @prefix = (
    SELECT SUBSTRING_INDEX(TABLE_NAME, '_nodes', 1)
    FROM INFORMATION_SCHEMA.TABLES
    WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME LIKE '%\_nodes'
    LIMIT 1
);

SET @rename_edges = CONCAT('RENAME TABLE ', @prefix, '_edges TO edges;');
SET @rename_nodes = CONCAT('RENAME TABLE ', @prefix, '_nodes TO nodes;');
SET @rename_people_people = CONCAT('RENAME TABLE ', @prefix, '_people_people TO people_people;');
SET @rename_todos_todos = CONCAT('RENAME TABLE ', @prefix, '_todos_todos TO todos_todos;');

PREPARE stmt FROM @rename_edges;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

PREPARE stmt FROM @rename_nodes;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

PREPARE stmt FROM @rename_people_people;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

PREPARE stmt FROM @rename_todos_todos;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- Step 2: Drop all tables except edges, nodes, people_people, and todos_todos
SET SESSION group_concat_max_len = 1000000;

SET @drop_tables = (
    SELECT GROUP_CONCAT(TABLE_NAME SEPARATOR ',')
    FROM INFORMATION_SCHEMA.TABLES
    WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME NOT IN ('edges', 'nodes', 'people_people')
);

-- Debugging output to check the generated drop statements
SELECT @drop_tables AS drop_statements;

-- Execute the drop statements if there are tables to drop
SET @drop_query = CONCAT('DROP TABLE ', @drop_tables);
PREPARE stmt FROM @drop_query;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- Step 3: DELETE rows from nodes table WHERE component isn't in ('com_people', 'com_topics', 'com_groups', 'com_notes', 'com_photos', 'com_articles', 'com_topics', 'com_stories', 'com_hashtags', 'com_locations')
DELETE FROM nodes WHERE component NOT IN ('com_people', 'com_topics', 'com_groups', 'com_notes', 'com_photos', 'com_articles', 'com_topics', 'com_stories', 'com_hashtags', 'com_locations');

-- Step 4: update node and edge types

-- Update node types

-- Actors
UPDATE nodes SET type = 'node.actor.person-service.person.v1' WHERE type LIKE '%com:people.domain.entity.person%';
UPDATE nodes SET type = 'node.actor.group-service.group.v1' WHERE type LIKE '%com:groups.domain.entity.group%';

-- Mediums (Content)
UPDATE nodes SET type = 'node.medium.text-service.note.v1' WHERE type LIKE '%com:notes.domain.entity.note%';
UPDATE nodes SET type = 'node.medium.photo-service.photo.v1' WHERE type LIKE '%com:photos.domain.entity.photo%';
UPDATE nodes SET type = 'node.medium.photo-service.photo-set.v1' WHERE type LIKE '%com:photos.domain.entity.set%';
UPDATE nodes SET type = 'node.medium.text-service.article.v1' WHERE type LIKE '%com:articles.domain.entity.article%';
UPDATE nodes SET type = 'node.base.text-service.article-revision.v1' WHERE type LIKE '%com:articles.domain.entity.revision%';
UPDATE nodes SET type = 'node.medium.text-service.topic.v1' WHERE type LIKE '%com:topics.domain.entity.topic%';

-- Comments
UPDATE nodes SET type = 'node.base.comment-service.comment.v1' WHERE type LIKE '%com:comments.domain.entity.comment%';
UPDATE nodes SET type = 'node.base.comment-service.comment.v1' WHERE type LIKE '%com:topics.domain.entity.comment%';
UPDATE nodes SET type = 'node.base.comment-service.comment.v1' WHERE type LIKE '%com:photos.domain.entity.comment%';
UPDATE nodes SET type = 'node.base.comment-service.comment.v1' WHERE type LIKE '%com:people.domain.entity.comment%';
UPDATE nodes SET type = 'node.base.comment-service.comment.v1' WHERE type LIKE '%com:notes.domain.entity.comment%';
UPDATE nodes SET type = 'node.base.comment-service.comment.v1' WHERE type LIKE '%com:groups.domain.entity.comment%';
UPDATE nodes SET type = 'node.base.comment-service.comment.v1' WHERE type LIKE '%com:articles.domain.entity.comment%';

-- Tags
UPDATE nodes SET type = 'node.tag.hashtag-service.hashtag.v1' WHERE type LIKE '%com:hashtags.domain.entity.hashtag%';
UPDATE nodes SET type = 'node.tag.location-service.location.v1' WHERE type LIKE '%com:locations.domain.entity.location%';

-- Notifications (Using `component` for service context)
UPDATE nodes SET type = 'node.base.notification-service.notification.v1' WHERE type LIKE '%com:notifications.domain.entity.notification%';

-- Stories (Using `component` for service context)
UPDATE nodes SET type = 'node.story.story-service.story.v1' WHERE type LIKE '%com:stories.domain.entity.story%';

-- Actor relationships
UPDATE edges SET type = 'edge.actor.admin.v1' WHERE type LIKE '%com:actors.domain.entity.administrator%';
UPDATE edges SET type = 'edge.actor.block.v1' WHERE type LIKE '%com:actors.domain.entity.block%';
UPDATE edges SET type = 'edge.actor.follow.v1' WHERE type LIKE '%com:actors.domain.entity.follow%';
UPDATE edges SET type = 'edge.actor.follow-request.v1' WHERE type LIKE '%com:actors.domain.entity.request%';

-- Base relationships
UPDATE edges SET type = 'edge.base.subscription.v1' WHERE type LIKE '%com:base.domain.entity.subscription%';
UPDATE edges SET type = 'edge.base.voteup.v1' WHERE type LIKE '%com:base.domain.entity.voteup%';

-- Notification settings
UPDATE edges SET type = 'edge.notification.setting.v1' WHERE type LIKE '%com:notifications.domain.entity.setting%';

-- Tag relationships
UPDATE edges SET type = 'edge.tag.hashtag.v1' WHERE type LIKE '%com:hashtags.domain.entity.tag%';
UPDATE edges SET type = 'edge.tag.location.v1' WHERE type LIKE '%com:locations.domain.entity.tag%';
UPDATE edges SET type = 'edge.tag.mention.v1' WHERE type LIKE '%com:people.domain.entity.mention%';

-- Photo relationships
UPDATE edges SET type = 'edge.photo.photo-set.v1' WHERE type LIKE '%com:photos.domain.entity.edge%';

-- node_a_type
UPDATE edges SET node_a_type = 'node.actor.person-service.person.v1' WHERE node_a_type LIKE '%com:people.domain.entity.person%';
UPDATE edges SET node_a_type = 'node.medium.photo-service.photo.v1' WHERE node_a_type LIKE '%com:photos.domain.entity.photo%';
UPDATE edges SET node_a_type = 'node.tag.hashtag-service.hashtag.v1' WHERE node_a_type LIKE '%com:hashtags.domain.entity.tag%';
UPDATE edges SET node_a_type = 'node.tag.location-service.location.v1' WHERE node_a_type LIKE '%com:locations.domain.entity.tag%';
-- The two above match the EDGE's entity name ("tag"), which is not what the
-- NODE at the other end is called. A hashtag edge is `...entity.tag` while the
-- hashtag node it points at is `...entity.hashtag`, so neither pattern ever
-- matched a single row and every tag edge kept its legacy node_a_type — 8,314
-- hashtag edges and 587 location edges on the reference database.
--
-- That is not cosmetic: node_a_type is a query filter (edges.go, edges_read.go,
-- edges_delete.go) and part of uc_edge, so a caller passing the modern type
-- matched nothing, untagging silently did nothing, and re-tagging inserted a
-- second edge rather than colliding with the first.
UPDATE edges SET node_a_type = 'node.tag.hashtag-service.hashtag.v1' WHERE node_a_type LIKE '%com:hashtags.domain.entity.hashtag%';
UPDATE edges SET node_a_type = 'node.tag.location-service.location.v1' WHERE node_a_type LIKE '%com:locations.domain.entity.location%';

-- node_b_type
UPDATE edges SET node_b_type = 'node.actor.group-service.group.v1' WHERE node_b_type LIKE '%com:groups.domain.entity.group%';
UPDATE edges SET node_b_type = 'node.actor.person-service.person.v1' WHERE node_b_type LIKE '%com:people.domain.entity.person%';

-- Medium (Content) Nodes
UPDATE edges SET node_b_type = 'node.medium.photo-service.photo-set.v1' WHERE node_b_type LIKE '%com:photos.domain.entity.set%';
UPDATE edges SET node_b_type = 'node.medium.photo-service.photo.v1' WHERE node_b_type LIKE '%com:photos.domain.entity.photo%';
UPDATE edges SET node_b_type = 'node.medium.text-service.note.v1' WHERE node_b_type LIKE '%com:notes.domain.entity.note%';
UPDATE edges SET node_b_type = 'node.medium.text-service.article.v1' WHERE node_b_type LIKE '%com:articles.domain.entity.article%';
UPDATE edges SET node_b_type = 'node.medium.text-service.topic.v1' WHERE node_b_type LIKE '%com:topics.domain.entity.topic%';

-- Comment Nodes
--
-- `node.base.comment-service.comment.v1`, matching constants.NodeBaseCommentEntityType
-- and the `type` these rows carry in the nodes table. This wrote
-- `node.comment.comment-service.comment.v1` — a string that appears nowhere in
-- the nodes table, nowhere in anahita-libs/constants, and nowhere else in the
-- workspace.
--
-- Every component that could be commented on needs a line here. Only four had
-- one, so topics, notes, pages, articles and todos kept their legacy value: on
-- the reference database 3,294 of 3,295 comment edges disagreed with the type
-- of the node they point at, the one correct row having been written by the Go
-- stack rather than by this file.
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type LIKE '%com:stories.domain.entity.comment%';
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type LIKE '%com:groups.domain.entity.comment%';
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type LIKE '%com:people.domain.entity.comment%';
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type LIKE '%com:photos.domain.entity.comment%';
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type LIKE '%com:topics.domain.entity.comment%';
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type LIKE '%com:notes.domain.entity.comment%';
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type LIKE '%com:pages.domain.entity.comment%';
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type LIKE '%com:articles.domain.entity.comment%';
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type LIKE '%com:todos.domain.entity.comment%';
-- Anything already carrying the wrong rewrite from a previous run of this file.
UPDATE edges SET node_b_type = 'node.base.comment-service.comment.v1' WHERE node_b_type = 'node.comment.comment-service.comment.v1';

-- Nodes the component filter above should have removed but did not.
--
-- Step 3 deletes by `component NOT IN (...)`, and these rows carry a type
-- string in place of a component, so the filter never saw them. 123 survived on
-- the reference database and were counted by every query that does not filter
-- on type.
DELETE FROM nodes WHERE type LIKE 'ComComponents%';

-- Edges whose endpoints no longer exist.
--
-- Step 3 deletes the nodes of every component that did not survive the port —
-- todos being the large one — but never the edges pointing at them. 3,427 such
-- edges remained on the reference database, roughly a tenth of the table, each
-- one a relationship to a node that cannot be read.
--
-- After the type rewrites above, so that anything salvageable has already been
-- salvaged and only genuine orphans are removed.
DELETE e FROM edges e LEFT JOIN nodes n ON n.id = e.node_a_id WHERE n.id IS NULL;
DELETE e FROM edges e LEFT JOIN nodes n ON n.id = e.node_b_id WHERE n.id IS NULL;

-- Migrate component field
-- Update `component` field to match service names
UPDATE nodes SET component = 'person-service' WHERE component = 'com_people';
UPDATE nodes SET component = 'group-service' WHERE component = 'com_groups';
UPDATE nodes SET component = 'event-service' WHERE component = 'com_events';
UPDATE nodes SET component = 'project-service' WHERE component = 'com_projects';
UPDATE nodes SET component = 'text-service' WHERE component = 'com_topics';
UPDATE nodes SET component = 'photo-service' WHERE component = 'com_photos';
UPDATE nodes SET component = 'text-service' WHERE component = 'com_notes';
UPDATE nodes SET component = 'todo-service' WHERE component = 'com_todos';
UPDATE nodes SET component = 'text-service' WHERE component = 'com_articles';
UPDATE nodes SET component = 'hashtag-service' WHERE component = 'com_hashtags';
UPDATE nodes SET component = 'location-service' WHERE component = 'com_locations';
UPDATE nodes SET component = 'comment-service' WHERE component IN ('com_topics', 'com_photos', 'com_notes', 'com_articles', 'com_stories');
UPDATE nodes SET component = 'notification-service' WHERE component = 'com_notifications';
UPDATE nodes SET component = 'assignment-service' WHERE component = 'com_components';

-- Rename `component` to `service`
ALTER TABLE nodes CHANGE component service VARCHAR(255);

-- Modify `access` column to be VARCHAR(255) NOT NULL
UPDATE nodes SET access = LEFT(access, 255);
UPDATE nodes SET access = '' WHERE access IS NULL;
ALTER TABLE nodes MODIFY COLUMN access VARCHAR(255) NOT NULL;

-- Cleanup nodes.filename data from com_socialengine/ prefix
UPDATE nodes
SET filename = REPLACE(filename, 'com_socialengine/', '')
WHERE filename LIKE 'com_socialengine/%';

-- Add a few additional fields to nodes table
ALTER TABLE nodes ADD COLUMN `features` TEXT AFTER `access`;

-- Drop a few fields from nodes table
ALTER TABLE nodes DROP COLUMN `permissions`;

-- The notifications table, empty: see below

CREATE TABLE IF NOT EXISTS signup_requests (
    `id`       bigint unsigned NOT NULL AUTO_INCREMENT,
    `username` varchar(32)  NOT NULL,
    `email`    varchar(255) NOT NULL,
    `password` varchar(255) NOT NULL,

    -- What an administrator is deciding on. Required in this mode, because
    -- deciding on an email address alone is not deciding.
    `name`        varchar(100) DEFAULT NULL,
    `body`        text         DEFAULT NULL,
    `website_url` varchar(255) DEFAULT NULL,

    -- unverified -> pending -> approved | rejected
    --
    -- A request reaches the queue only once its address is confirmed, so
    -- administrators are not moderating junk that nobody can even receive mail
    -- at. `unverified` is where it waits until then.
    `status` varchar(20) NOT NULL DEFAULT 'unverified',
    `email_verified_at` datetime DEFAULT NULL,

    -- Who vouched, when a member's invitation put them here rather than a
    -- cold request. An administrator's invitation never reaches this
    -- table — it is already a decision.
    `invited_by` bigint unsigned DEFAULT NULL,

    `decided_by`    bigint unsigned DEFAULT NULL,
    `decided_at`    datetime        DEFAULT NULL,
    `decision_note` varchar(255)    DEFAULT NULL,

    -- Where the request came from. The same evidential trio the consent
    -- columns carry, and for the same reason: a queue entry that cannot say
    -- where it came from is harder to moderate, and a spam wave is usually
    -- recognisable by its source long before its content.
    `created_ip`         varchar(45)  DEFAULT NULL,
    `created_user_agent` varchar(255) DEFAULT NULL,

    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,

    PRIMARY KEY (`id`),
    UNIQUE KEY `email` (`email`),
    KEY `status` (`status`),
    KEY `username` (`username`),
    KEY `created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Email domains administrators refuse sign-ups from, or send to approval
-- (roadmap row 190 of anahita-web). A domain covers every name under it.
CREATE TABLE IF NOT EXISTS signup_email_domains (
    `domain` varchar(255) NOT NULL,
    -- 'refuse' or 'approval'.
    `action` varchar(16) NOT NULL DEFAULT 'refuse',
    -- Why, for the administrators who come after. Never shown to anybody else.
    `note` varchar(500) NOT NULL DEFAULT '',
    `created_by` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`domain`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Addresses and ranges administrators refuse sign-ups from, or send to
-- approval, until an end date or for good.
CREATE TABLE IF NOT EXISTS signup_address_rules (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- An address or a range, as CIDR: 203.0.113.0/24, 2001:db8::/32.
    `cidr` varchar(49) NOT NULL,
    -- 'refuse' or 'approval'.
    `action` varchar(16) NOT NULL DEFAULT 'refuse',
    `note` varchar(500) NOT NULL DEFAULT '',
    -- When it stops; NULL for good.
    `expires_at` datetime DEFAULT NULL,
    `created_by` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `cidr` (`cidr`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- --------------------------------------------------------

CREATE TABLE notifications (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `type` varchar(255) NOT NULL,
    `service` varchar(255) NOT NULL,
    `recipient_id` bigint(11) unsigned DEFAULT NULL,
    `subject_id` bigint(11) unsigned DEFAULT NULL,
    `subject_type` varchar(255) DEFAULT NULL,
    `object_id` bigint(11) unsigned DEFAULT NULL,
    `object_type` varchar(255) DEFAULT NULL,
    `target_id` bigint(11) unsigned DEFAULT NULL,
    `target_type` varchar(255) DEFAULT NULL,
    `comment_id` int(11) unsigned DEFAULT NULL,
    `created_on` datetime DEFAULT NULL,
    `modified_on` datetime DEFAULT NULL,
    -- mediumtext, not text. An existing database reaches utf8mb4 through
    -- CONVERT TO CHARACTER SET, which promotes text to preserve its character
    -- capacity; a fresh one is created as utf8mb4 outright and would keep
    -- text. Declaring the wider type is what makes the two paths agree.
    `meta` mediumtext DEFAULT NULL,
    `is_read` tinyint(1) NOT NULL DEFAULT 0,
    PRIMARY KEY (`id`),
    KEY `recipient_id` (`recipient_id`),
    KEY `subject_id` (`subject_id`),
    KEY `subject_type` (`subject_type`),
    KEY `object_id` (`object_id`),
    KEY `object_type` (`object_type`),
    KEY `target_id` (`target_id`),
    KEY `target_type` (`target_type`),
    KEY `comment_id` (`comment_id`),
    KEY `created_on` (`created_on`),
    KEY `modified_on` (`modified_on`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The PHP site's notifications are not carried over: none is worth keeping
-- (the user, 2026-10-19). The table starts empty, and the nodes that held
-- them go.
DELETE FROM nodes WHERE type = 'node.base.notification-service.notification.v1';

-- Legacy private notes: notes left on somebody else's profile for the two of
-- them only, stored with a list of person ids in `access` ("21010,1"). The
-- services have no private messaging, and will not: it is more
-- responsibility than the project wants, and has no workable equivalent on
-- ActivityPub or the AT Protocol. Nobody can reach these rows, the two people
-- included, and they are conversations people believed were private, so they
-- go, with their comments, edges and notifications.
--
-- Here, after the notifications table has been filled, so the notifications
-- about them can be removed with them. Nothing cascades, so notifications and
-- edges go before the nodes. Two temporary tables, because MySQL cannot read
-- one twice in a statement.
CREATE TEMPORARY TABLE anahita_private_notes (id BIGINT UNSIGNED NOT NULL PRIMARY KEY);
CREATE TEMPORARY TABLE anahita_private_nodes (id BIGINT UNSIGNED NOT NULL PRIMARY KEY);

INSERT INTO anahita_private_notes (id)
SELECT id FROM nodes
 WHERE type = 'node.medium.text-service.note.v1'
   AND access REGEXP '^[0-9]+(,[0-9]+)*$';

INSERT INTO anahita_private_nodes (id)
SELECT id FROM anahita_private_notes;

INSERT IGNORE INTO anahita_private_nodes (id)
SELECT n.id FROM nodes n
  JOIN anahita_private_notes p ON p.id = n.parent_id;

DELETE n FROM notifications n JOIN anahita_private_nodes p ON p.id = n.object_id;
DELETE n FROM notifications n JOIN anahita_private_nodes p ON p.id = n.comment_id;
DELETE n FROM notifications n JOIN anahita_private_nodes p ON p.id = n.target_id;

DELETE e FROM edges e JOIN anahita_private_nodes p ON p.id = e.node_a_id;
DELETE e FROM edges e JOIN anahita_private_nodes p ON p.id = e.node_b_id;

DELETE n FROM nodes n JOIN anahita_private_nodes p ON p.id = n.id;

DROP TEMPORARY TABLE anahita_private_notes;
DROP TEMPORARY TABLE anahita_private_nodes;

-- Legacy photo sets (albums). Nothing in the services reads them and the web
-- app has no page for them; albums are not coming back, a photo post holding
-- up to four images. The photos stay: a photo belongs to its owner, never to
-- a set, and a set's filename is its cover photo's, not a file of its own.
CREATE TEMPORARY TABLE anahita_photo_sets (id BIGINT UNSIGNED NOT NULL PRIMARY KEY);
CREATE TEMPORARY TABLE anahita_photo_set_nodes (id BIGINT UNSIGNED NOT NULL PRIMARY KEY);

INSERT INTO anahita_photo_sets (id)
SELECT id FROM nodes
 WHERE type = 'node.medium.photo-service.photo-set.v1';

INSERT INTO anahita_photo_set_nodes (id)
SELECT id FROM anahita_photo_sets;

INSERT IGNORE INTO anahita_photo_set_nodes (id)
SELECT n.id FROM nodes n
  JOIN anahita_photo_sets s ON s.id = n.parent_id
 WHERE n.type = 'node.base.comment-service.comment.v1';

DELETE n FROM notifications n JOIN anahita_photo_set_nodes p ON p.id = n.object_id;
DELETE n FROM notifications n JOIN anahita_photo_set_nodes p ON p.id = n.comment_id;
DELETE n FROM notifications n JOIN anahita_photo_set_nodes p ON p.id = n.target_id;

DELETE e FROM edges e JOIN anahita_photo_set_nodes p ON p.id = e.node_a_id;
DELETE e FROM edges e JOIN anahita_photo_set_nodes p ON p.id = e.node_b_id;
DELETE FROM edges WHERE type = 'edge.photo.photo-set.v1';

DELETE n FROM nodes n JOIN anahita_photo_set_nodes p ON p.id = n.id;

DROP TEMPORARY TABLE anahita_photo_sets;
DROP TEMPORARY TABLE anahita_photo_set_nodes;
ALTER TABLE nodes DROP COLUMN notification_ids;
ALTER TABLE nodes DROP COLUMN new_notification_ids;

-- Add indices

-- Composite indices for frequent relationship lookups
CREATE INDEX idx_edges_aid_type_bid ON edges (node_a_id, type, node_b_id);
CREATE INDEX idx_edges_bid_type_aid ON edges (node_b_id, type, node_a_id);

CREATE INDEX idx_nodes_access    ON nodes (access);
CREATE INDEX idx_nodes_created_on ON nodes (created_on);

CREATE INDEX idx_edges_lookup ON edges (node_a_id, node_b_id, type);
CREATE INDEX idx_nodes_feed   ON nodes (owner_id, type, created_on);

-- Fast lookups by type + direction
CREATE INDEX idx_edges_type_nodea_nodeb  ON edges (type, node_a_id, node_b_id);
CREATE INDEX idx_edges_type_nodeb_nodea  ON edges (type, node_b_id, node_a_id);

-- Droping all CSV fields
ALTER TABLE nodes DROP COLUMN leader_ids;
ALTER TABLE nodes DROP COLUMN follower_ids;
ALTER TABLE nodes DROP COLUMN mutual_ids;
ALTER TABLE nodes DROP COLUMN blocker_ids;
ALTER TABLE nodes DROP COLUMN follow_requester_ids;
ALTER TABLE nodes DROP COLUMN subscriber_ids;
ALTER TABLE nodes DROP COLUMN administrating_ids;
ALTER TABLE nodes DROP COLUMN voter_up_ids;
ALTER TABLE nodes DROP COLUMN voter_down_ids;
ALTER TABLE nodes DROP COLUMN shared_owner_count;
ALTER TABLE nodes DROP COLUMN shared_owner_ids;
ALTER TABLE nodes DROP COLUMN administrator_ids;
ALTER TABLE nodes DROP COLUMN blocked_ids;

-- Removing stories
DELETE FROM nodes WHERE type = 'node.story.story-service.story.v1';
ALTER TABLE nodes DROP COLUMN story_subject_id;
ALTER TABLE nodes DROP COLUMN story_object_id;
ALTER TABLE nodes DROP COLUMN story_object_type;
ALTER TABLE nodes DROP COLUMN story_target_id;
ALTER TABLE nodes DROP COLUMN story_comment_id;

-- Columns the services never used, carried over from the PHP schema: a
-- profile status line, a default flag and an ordering never read, an integer
-- time zone that cannot follow daylight saving, the last comment's id, author
-- and date, file sizes nothing wrote, a mutual count never calculated, and a
-- downvote count, there being no downvote.
-- The indexes go first: dropping a column takes it out of a composite index but
-- leaves the index behind on what remains.
ALTER TABLE nodes DROP INDEX `type_status_update_time`;
ALTER TABLE nodes DROP INDEX `type_default`;
ALTER TABLE nodes DROP INDEX `last_comment_by`;
ALTER TABLE nodes DROP COLUMN `status`;
ALTER TABLE nodes DROP COLUMN `status_update_time`;
ALTER TABLE nodes DROP COLUMN `is_default`;
ALTER TABLE nodes DROP COLUMN `ordering`;
ALTER TABLE nodes DROP COLUMN `timezone`;
ALTER TABLE nodes DROP COLUMN `last_comment_id`;
ALTER TABLE nodes DROP COLUMN `last_comment_by`;
ALTER TABLE nodes DROP COLUMN `last_comment_on`;
ALTER TABLE nodes DROP COLUMN `filesize`;
ALTER TABLE nodes DROP COLUMN `cover_filesize`;
ALTER TABLE nodes DROP COLUMN `cover_mimetype`;
ALTER TABLE nodes DROP COLUMN `mutual_count`;
ALTER TABLE nodes DROP COLUMN `vote_down_count`;

-- `hits` becomes `view_count`, named like the other counters and NOT NULL.
UPDATE nodes SET hits = 0 WHERE hits IS NULL;
ALTER TABLE nodes CHANGE `hits` `view_count` int(11) unsigned NOT NULL DEFAULT 0;

-- Add new counters
ALTER TABLE nodes ADD COLUMN `repost_count` INT(11) UNSIGNED NOT NULL DEFAULT 0 AFTER `comment_count`;
ALTER TABLE nodes ADD COLUMN `quote_count` INT(11) UNSIGNED NOT NULL DEFAULT 0 AFTER `repost_count`;

-- Add new TOTP fields to people_people table
-- Account deletion. entrypoint.sh runs THIS file for a legacy database and
-- then exits, so it never sees schema/init.sql or the goose migrations —
-- anything added there has to be added here too or a migrated install starts
-- with a schema the code cannot read. Every actor read selects
-- nodes.deleted_at, so its absence breaks far more than deletion.
ALTER TABLE nodes ADD COLUMN `deleted_at` datetime DEFAULT NULL;
ALTER TABLE nodes ADD INDEX `deleted_at` (`deleted_at`);

-- nodes.purged_at, set when an actor has been reduced to a tombstone, so the
-- sweeper's queue is "deleted and not yet purged".
ALTER TABLE nodes ADD COLUMN `purged_at` datetime DEFAULT NULL;

-- nodes.avatar_filename, the picture that stands for an actor. The PHP
-- application kept it in `filename`, which on a post names the file the post
-- is.
ALTER TABLE nodes ADD COLUMN `avatar_filename` varchar(255) DEFAULT NULL AFTER `filename`;

-- nodes.root_id, the post at the top of the thread a reply belongs to.
ALTER TABLE nodes ADD COLUMN `root_id` bigint(11) unsigned DEFAULT NULL AFTER `parent_type`;
ALTER TABLE nodes ADD INDEX `root_id` (`root_id`);

-- nodes.pinned_at.
ALTER TABLE nodes ADD COLUMN `pinned_at` datetime DEFAULT NULL AFTER `pinned`;
ALTER TABLE nodes ADD INDEX `owner_pinned` (`owner_id`, `pinned`);
-- The dates still have the PHP application's names here: they become
-- created_at and updated_at near the end of this file.
UPDATE nodes SET pinned_at = COALESCE(modified_on, created_on) WHERE pinned = 1 AND pinned_at IS NULL;

-- Quote posts.
ALTER TABLE nodes ADD COLUMN `quote_id` bigint(11) unsigned DEFAULT NULL AFTER `root_id`;
ALTER TABLE nodes ADD COLUMN `quote_detached_at` datetime DEFAULT NULL AFTER `quote_id`;
ALTER TABLE nodes ADD INDEX `quote_id` (`quote_id`);

-- nodes.avatar_focal_point and nodes.cover_focal_point, where each
-- picture's subject is (20261206000001_focal_points). The middle for every
-- picture from the PHP site.
ALTER TABLE nodes ADD COLUMN `avatar_focal_point` varchar(16) NOT NULL DEFAULT '' AFTER `avatar_filename`;
ALTER TABLE nodes ADD COLUMN `cover_focal_point` varchar(16) NOT NULL DEFAULT '' AFTER `cover_filename`;

-- nodes.reply_access, who may reply to a post.
ALTER TABLE nodes ADD COLUMN `reply_access` varchar(64) DEFAULT NULL AFTER `comment_status`;
ALTER TABLE nodes ADD COLUMN `quote_policy` varchar(16) DEFAULT NULL AFTER `reply_access`;

-- nodes.show_reposts_on_profile.
ALTER TABLE nodes ADD COLUMN `show_reposts_on_profile` tinyint(1) NOT NULL DEFAULT 0 AFTER `allow_follow_request`;

-- nodes.allow_download.
ALTER TABLE nodes ADD COLUMN `allow_download` tinyint(1) NOT NULL DEFAULT 0 AFTER `show_reposts_on_profile`;

-- nodes.library_only.
ALTER TABLE nodes ADD COLUMN `library_only` tinyint(1) NOT NULL DEFAULT 0 AFTER `allow_download`;

-- nodes.draft.
ALTER TABLE nodes ADD COLUMN `draft` tinyint(1) NOT NULL DEFAULT 0 AFTER `library_only`;

-- nodes.warning, warning_text and warning_by_moderator: a post's content
-- warning (20261122000017_content_warnings).
ALTER TABLE nodes
    ADD COLUMN `warning` varchar(16) NOT NULL DEFAULT '' AFTER `draft`,
    ADD COLUMN `warning_text` varchar(100) NOT NULL DEFAULT '' AFTER `warning`,
    ADD COLUMN `warning_by_moderator` tinyint(1) NOT NULL DEFAULT 0 AFTER `warning_text`;

-- nodes.graph_access: who may see a profile's followers and whom it follows
-- (20261122000019_graph_access). Empty for all, as the profile's own access.
ALTER TABLE nodes ADD COLUMN `graph_access` varchar(32) NOT NULL DEFAULT '' AFTER `access`;

-- nodes.search_engines: whether search engines may index a profile and its
-- posts (20261122000026_search_engines). Everybody from the PHP site was
-- already here, so they keep being found.
ALTER TABLE nodes ADD COLUMN `search_engines` tinyint(1) NOT NULL DEFAULT 1 AFTER `graph_access`;

-- nodes.discoverable: whether a profile chose to be discovered
-- (20261129000001_discoverable). Everybody from the PHP site is a person
-- here, listed unless they say otherwise.
ALTER TABLE nodes ADD COLUMN `discoverable` tinyint(1) NOT NULL DEFAULT 0 AFTER `search_engines`;
UPDATE nodes SET discoverable = 1 WHERE type = 'node.actor.person-service.person.v1';

-- nodes.camera_details: whether a person shares how their photos were
-- taken (20261205000001_camera_details). Off, as for everybody.
ALTER TABLE nodes ADD COLUMN `camera_details` tinyint(1) NOT NULL DEFAULT 0 AFTER `discoverable`;

-- nodes.unlisted: a post from another server addressed to everybody only
-- in `cc` (20261223000002_unlisted). Nothing from the PHP site came so.
ALTER TABLE nodes ADD COLUMN `unlisted` tinyint(1) NOT NULL DEFAULT 0 AFTER `discoverable`;

-- nodes.citation_count.
-- Nothing on the PHP site cited anything, so every count starts at 0.
ALTER TABLE nodes ADD COLUMN `citation_count` int(11) unsigned NOT NULL DEFAULT 0 AFTER `quote_count`;

-- nodes.excerpt, dropped with what is in it.
ALTER TABLE nodes DROP COLUMN `excerpt`;

-- nodes.uuid: what other servers are told a node is called, random and never
-- changed. In three steps: a default that differs on every row cannot be
-- given to the rows already there by adding the column with it (error 1674),
-- so the column is added empty, filled, then made required with its default.
ALTER TABLE nodes ADD COLUMN `uuid` char(36) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER `id`;
UPDATE nodes
SET `uuid` = (LOWER(CONCAT(HEX(RANDOM_BYTES(4)),'-',HEX(RANDOM_BYTES(2)),'-4',SUBSTR(HEX(RANDOM_BYTES(2)),2),'-',HEX(CONV(SUBSTR(HEX(RANDOM_BYTES(1)),1,1),16,10) & 3 | 8),SUBSTR(HEX(RANDOM_BYTES(2)),2),'-',HEX(RANDOM_BYTES(6)))))
WHERE `uuid` IS NULL;
ALTER TABLE nodes MODIFY COLUMN `uuid` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT (LOWER(CONCAT(HEX(RANDOM_BYTES(4)),'-',HEX(RANDOM_BYTES(2)),'-4',SUBSTR(HEX(RANDOM_BYTES(2)),2),'-',HEX(CONV(SUBSTR(HEX(RANDOM_BYTES(1)),1,1),16,10) & 3 | 8),SUBSTR(HEX(RANDOM_BYTES(2)),2),'-',HEX(RANDOM_BYTES(6)))));
ALTER TABLE nodes ADD UNIQUE KEY `uq_uuid` (`uuid`);

-- nodes.uri and nodes.origin_domain.
ALTER TABLE nodes
    ADD COLUMN `uri` varchar(512) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL AFTER `uuid`,
    ADD COLUMN `origin_domain` varchar(255) DEFAULT NULL AFTER `uri`,
    ADD UNIQUE KEY `uq_uri` (`uri`),
    ADD KEY `origin_domain` (`origin_domain`);

-- Comments become replies: notes that answer the post they were under, owned
-- by whoever wrote them, with the post as the top of their thread. Their ids
-- do not change, so what pointed at a comment points at the reply. Comments
-- from before 2016-01-30, switched off by the PHP application's own upgrade,
-- are switched back on under a post that is still published; comments whose
-- post is gone are deleted. They come after the conversion of types above,
-- which is what gives a comment the type these look for.
-- Comments under a post that is gone.
--
-- The edges at either end, as two statements. As one, joining on "this end
-- or that end", MySQL can use neither index and compares every edge with
-- every comment: five minutes on a database with 29,000 edges, against none
-- for the pair.
DELETE edge
FROM edges edge
JOIN nodes comment
  ON comment.id = edge.node_a_id
LEFT JOIN nodes post
  ON post.id = comment.parent_id
WHERE comment.type = 'node.base.comment-service.comment.v1'
  AND post.id IS NULL;

DELETE edge
FROM edges edge
JOIN nodes comment
  ON comment.id = edge.node_b_id
LEFT JOIN nodes post
  ON post.id = comment.parent_id
WHERE comment.type = 'node.base.comment-service.comment.v1'
  AND post.id IS NULL;

DELETE notification
FROM notifications notification
JOIN nodes comment
  ON comment.id = notification.comment_id
LEFT JOIN nodes post
  ON post.id = comment.parent_id
WHERE comment.type = 'node.base.comment-service.comment.v1'
  AND post.id IS NULL;

DELETE comment
FROM nodes comment
LEFT JOIN nodes post
  ON post.id = comment.parent_id
WHERE comment.type = 'node.base.comment-service.comment.v1'
  AND post.id IS NULL;

-- Switched-off comments under a post that is still published.
UPDATE nodes comment
JOIN nodes post
  ON post.id = comment.parent_id
SET comment.enabled = 1
WHERE comment.type = 'node.base.comment-service.comment.v1'
  AND comment.enabled = 0
  AND post.enabled = 1;

-- What points at a comment now points at a note.
UPDATE edges
SET node_a_type = 'node.medium.text-service.note.v1'
WHERE node_a_type = 'node.base.comment-service.comment.v1';

UPDATE edges
SET node_b_type = 'node.medium.text-service.note.v1'
WHERE node_b_type = 'node.base.comment-service.comment.v1';

-- The comments themselves.
UPDATE nodes comment
JOIN nodes post
  ON post.id = comment.parent_id
SET comment.type = 'node.medium.text-service.note.v1',
    comment.service = 'text-service',
    comment.owner_id = comment.created_by,
    comment.owner_type = IF(comment.created_by IS NULL, NULL, 'node.actor.person-service.person.v1'),
    comment.root_id = comment.parent_id,
    comment.parent_type = post.type,
    comment.access = '',
    comment.comment_status = 1,
    comment.comment_count = 0
WHERE comment.type = 'node.base.comment-service.comment.v1';

-- Every post, reply, photo and video is switched on. Nothing in the services
-- switches a post off; what the PHP site had switched off is real writing,
-- which would otherwise be in no list and on no page (the user, 2026-10-16).
-- A removed post stays removed. Before the count below, so that the replies
-- switched on here are counted.
UPDATE nodes
SET enabled = 1
WHERE type LIKE 'node.medium.%'
  AND enabled = 0
  AND deleted_at IS NULL;

-- Every line break of what was written stored as \n, as the graph writes it
-- from now on.
UPDATE nodes
SET body = REPLACE(REPLACE(body, CONCAT(CHAR(13), CHAR(10)), CHAR(10)), CHAR(13), CHAR(10))
WHERE body LIKE CONCAT('%', CHAR(13), '%');

-- Every post's count, from the replies there now are under it. The same
-- count the graph keeps from here on: replies that are switched on, not
-- removed, and not hidden from the thread.
--
-- Every post that has any reply is counted, including one whose replies are
-- all switched off, which ends at zero. Counting only the posts with a reply
-- to count would leave those showing the number they had before.
UPDATE nodes post
JOIN (
  SELECT
    reply.root_id,
    SUM(
      reply.enabled = 1
      AND reply.deleted_at IS NULL
      AND NOT EXISTS (
        SELECT 1
        FROM edges hidden
        WHERE hidden.type = 'edge.medium.hidden-reply.v1'
          AND hidden.node_a_id = reply.root_id
          AND hidden.node_b_id = reply.id
      )
    ) AS replies
  FROM nodes reply
  WHERE reply.root_id IS NOT NULL
  GROUP BY reply.root_id
) said
  ON said.root_id = post.id
SET post.comment_count = said.replies;

-- And a post with nothing under it counts nothing. Some carried a number
-- from comments deleted long ago.
UPDATE nodes post
LEFT JOIN nodes reply
  ON reply.root_id = post.id
SET post.comment_count = 0
WHERE post.type LIKE 'node.medium.%'
  AND post.root_id IS NULL
  AND post.comment_count > 0
  AND reply.id IS NULL;

-- An actor's avatar moves to the column that is now its own. `filename` is
-- cleared on actors, so it means one thing on every row that has it.
--
-- Running it again changes nothing: afterwards no actor has a filename to
-- move.
UPDATE nodes
SET avatar_filename = filename,
    filename = NULL
WHERE type LIKE 'node.actor.%'
  AND filename IS NOT NULL
  AND filename <> ''
  AND (avatar_filename IS NULL OR avatar_filename = '');

ALTER TABLE nodes ADD INDEX `purged_at` (`purged_at`);

-- nodes.archived_at, the third lifecycle state. Permanent, and unlike deletion
-- it destroys nothing — the content keeps its URLs and stops being pushed at
-- people. Its own column rather than a fourth meaning for `enabled`.
ALTER TABLE nodes ADD COLUMN `archived_at` datetime DEFAULT NULL;
ALTER TABLE nodes ADD INDEX `archived_at` (`archived_at`);

-- nodes.featured_at, the actors the installation features — what onboarding
-- offers a new member to follow. Nothing was featured before, so it starts
-- empty everywhere.
ALTER TABLE nodes ADD COLUMN `featured_at` datetime DEFAULT NULL;
ALTER TABLE nodes ADD INDEX `featured_at` (`featured_at`);

-- One link on an actor profile. A migrated install has the legacy channel,
-- contact and phone values inside `meta`; they are deliberately NOT carried
-- across — nothing in the Go stack ever read that map, so they have been
-- invisible since the port and are not worth reviving.
ALTER TABLE nodes ADD COLUMN `website_url` varchar(255) DEFAULT NULL;

CREATE TABLE node_deletion_logs (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `node_id` bigint(11) unsigned NOT NULL,
    `node_alias` varchar(255) DEFAULT NULL,
    `node_type` varchar(255) DEFAULT NULL,
    `deleted_by` bigint(11) unsigned NOT NULL,
    `action` varchar(20) NOT NULL,
    `created_on` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_node_deletion_logs_node_id` (`node_id`),
    KEY `idx_node_deletion_logs_created_on` (`created_on`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What is left to do for a purge in progress.
--
-- A purge removes an account's content in batches, each in its own short
-- transaction, so a large account cannot run out of time and an interrupted
-- purge carries on from what remains. Rows are removed as the work is done: an
-- actor with none left is finished.
--
-- Owned by graph-grpc-service.
CREATE TABLE IF NOT EXISTS purge_work (
    -- The actor being purged.
    `actor_id` bigint unsigned NOT NULL,
    -- 'delete' for a node to remove, or the counter to count again on a node
    -- that stays: 'count_follows', 'count_votes', 'count_subscribers',
    -- 'count_comments', 'count_reposts'.
    `task` varchar(24) NOT NULL,
    -- The node the task applies to.
    `node_id` bigint unsigned NOT NULL,
    PRIMARY KEY (`actor_id`, `task`, `node_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The queue of accounts a super administrator has asked to be removed now.
--
-- Asking does not purge. It hides the account at once and adds a row here; the
-- purge itself is done by whoever holds the sweeper's lock, one account at a
-- time, so a request for five hundred accounts returns immediately and cannot
-- time out. The rows are also the progress of the request, and afterwards the
-- record of who asked for what.
--
-- Owned by graph-grpc-service.
CREATE TABLE IF NOT EXISTS purge_requests (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The request that asked for it. One request names many actors, and its
    -- progress is the state of these rows.
    `batch_id` char(36) NOT NULL,
    `actor_id` bigint unsigned NOT NULL,
    -- Kept here so the progress view can still name an account after the
    -- purge has taken its name.
    `actor_alias` varchar(255) NOT NULL DEFAULT '',
    `actor_type` varchar(255) NOT NULL DEFAULT '',
    -- 'queued', 'done' or 'failed'.
    `status` varchar(16) NOT NULL DEFAULT 'queued',
    -- How many times the purge has been tried. It is given up as 'failed'
    -- after a few, with the last error kept.
    `attempts` int unsigned NOT NULL DEFAULT 0,
    `error` varchar(255) NOT NULL DEFAULT '',
    -- The super administrator who asked.
    `requested_by` bigint unsigned NOT NULL,
    `requested_at` datetime NOT NULL,
    `finished_at` datetime DEFAULT NULL,
    PRIMARY KEY (`id`),
    -- An actor is purged once. A failed request is replaced by asking again.
    UNIQUE KEY `idx_purge_requests_actor` (`actor_id`),
    KEY `idx_purge_requests_batch` (`batch_id`),
    KEY `idx_purge_requests_status` (`status`, `requested_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- A record of the things a super administrator does to the whole
-- installation at once, which no single profile's history would show.
--
-- The first is converting everything public to registered. It changes
-- thousands of rows in one step and cannot be undone, so who did it and what
-- it came to is written down here, once per action.
--
-- Owned by graph-grpc-service.
CREATE TABLE IF NOT EXISTS site_actions (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- What was done, as a short fixed word: 'made-public-registered'.
    `action` varchar(64) NOT NULL,
    -- The super administrator who did it.
    `performed_by` bigint unsigned NOT NULL,
    -- What it came to, as JSON: how many rows of each kind it changed.
    `detail` text,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_site_actions_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The images of a photo post, in order. A post holds up to four.
--
-- One post with several images, not an album of posts: one caption, one set
-- of likes and replies, one audience. It is also how the fediverse sends
-- them, as one post with attachments.
--
-- nodes.filename and nodes.mimetype stay, as a copy of the first image, so
-- everything that shows one image for a photo (feeds, search, notifications)
-- goes on working without knowing about this table.
--
-- photo_uploads holds images that have been uploaded and are not in a post
-- yet. Each image is uploaded in a request of its own, which keeps every
-- request small, and the post is then made from them. An upload nobody uses
-- within a day is removed, with its stored images, by the sweeper.
--
-- Both owned by graph-grpc-service. No foreign keys, like the rest of this
-- schema.
CREATE TABLE IF NOT EXISTS photo_files (
    -- The photo post.
    `node_id` bigint unsigned NOT NULL,
    -- Where it comes in the post, from 0. The first is the cover.
    `position` tinyint unsigned NOT NULL,
    -- The stored name, as nodes.filename holds it for a single image. Each
    -- size is stored under this name with the size added.
    `filename` varchar(255) NOT NULL,
    `mimetype` varchar(100) NOT NULL DEFAULT '',
    -- Of the largest copy kept, turned the right way up. 0 for an image
    -- stored before this table existed.
    `width` int unsigned NOT NULL DEFAULT 0,
    `height` int unsigned NOT NULL DEFAULT 0,
    -- What the image shows, for people who cannot see it.
    `alt_text` text NOT NULL DEFAULT (''),
    -- Where its subject is, as nodes.avatar_focal_point; '' for the middle.
    `focal_point` varchar(16) NOT NULL DEFAULT '',
    -- How it was taken, as JSON (anahita-libs/camera): read from every
    -- photo uploaded, or sent by the server a post came from; shown and
    -- sent only while its author shares them (nodes.camera_details). NULL
    -- when it says nothing.
    `camera` text DEFAULT NULL,
    PRIMARY KEY (`node_id`, `position`),
    UNIQUE KEY `uq_photo_files_filename` (`filename`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS photo_uploads (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The profile it was uploaded for. Part of where the image is stored.
    `owner_id` bigint unsigned NOT NULL,
    -- Who uploaded it. Nobody else can put it in a post.
    `created_by` bigint unsigned NOT NULL,
    `filename` varchar(255) NOT NULL,
    `mimetype` varchar(100) NOT NULL DEFAULT '',
    `width` int unsigned NOT NULL DEFAULT 0,
    `height` int unsigned NOT NULL DEFAULT 0,
    -- How it was taken, as photo_files.camera, until it is in a post.
    `camera` text DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_photo_uploads_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Events: an actor people say they are going to.
--
-- An event is a node like a group: followed, posted on, administered. What
-- only an event has is kept here, one row an event: its time zone, how many
-- may go, where to join online, and whether it was called off. Saying you are
-- going is following it, with the answer in the follow edge's meta.
--
-- Owned by graph-grpc-service. No foreign keys, like the rest of this schema.
-- A legacy installation has no events, so the table starts empty.
CREATE TABLE IF NOT EXISTS events (
    -- The event, which is an actor: node.actor.actor-service.event.v1. Its
    -- name, description, access and when it starts and ends are on the node.
    `node_id` bigint unsigned NOT NULL,
    -- The zone the times were given in, as IANA names it (America/Toronto),
    -- so they read correctly on either side of a clock change.
    `timezone_name` varchar(64) NOT NULL DEFAULT '',
    -- How many may be going. 0 for no limit.
    `capacity` int unsigned NOT NULL DEFAULT 0,
    -- Where to join when it is online. Sent only to whoever is going, and to
    -- whoever looks after the event.
    `online_url` varchar(512) NOT NULL DEFAULT '',
    -- Whether everybody who follows the group hosting it may see that it is
    -- on and answer it, without being invited one by one. Only means
    -- something on an event that has a host and is not open to everybody
    -- already.
    `open_to_host_followers` tinyint(1) NOT NULL DEFAULT 0,
    -- Set when it is called off. It is kept, so people can see that it was.
    `cancelled_at` datetime DEFAULT NULL,
    -- Set when whoever is going has been reminded, so it is done once.
    `reminded_at` datetime DEFAULT NULL,
    PRIMARY KEY (`node_id`),
    KEY `idx_events_reminded_at` (`reminded_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Every photo there already is has one image, the one nodes.filename names.
-- INSERT IGNORE, so running this twice adds nothing.
INSERT IGNORE INTO photo_files (node_id, position, filename, mimetype)
SELECT
  id,
  0,
  filename,
  COALESCE(mimetype, '')
FROM nodes
WHERE type = 'node.medium.photo-service.photo.v1'
  AND filename IS NOT NULL
  AND filename <> '';

ALTER TABLE people_people ADD COLUMN `totp_secret` VARCHAR(255) DEFAULT '';
ALTER TABLE people_people ADD COLUMN `totp_enabled` TINYINT(1) NOT NULL DEFAULT 0;
ALTER TABLE people_people ADD COLUMN `totp_recovery_codes` TEXT DEFAULT NULL;
ALTER TABLE people_people ADD COLUMN `totp_last_verified_at` DATETIME DEFAULT NULL;

-- Create auth_logs table
CREATE TABLE auth_logs (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `created_on` datetime DEFAULT NULL,
    `created_by` BIGINT UNSIGNED NOT NULL,
    `agent_device` varchar(50) DEFAULT 'bot',
    `agent_os` varchar(255) DEFAULT NULL,
    `agent_name` varchar(255) DEFAULT NULL,
    `ip` varchar(255) DEFAULT NULL,
    `city` varchar(255) DEFAULT NULL,
    `country` varchar(255) DEFAULT NULL,
    `oauth_refresh_token_id` bigint(11) unsigned NOT NULL,
    `client_id` varchar(255) NOT NULL,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE INDEX idx_auth_logs_created_by ON auth_logs (created_by);
CREATE INDEX idx_auth_logs_created_on ON auth_logs (created_on);
CREATE INDEX idx_auth_logs_created_by_client_id_created_on ON auth_logs (created_by, client_id, created_on DESC);
CREATE INDEX idx_auth_logs_oauth_refresh_token_id ON auth_logs (oauth_refresh_token_id);

-- --------------------------------------------------------
-- OAuth tables
-- --------------------------------------------------------

CREATE TABLE oauth_authorizations (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `code_hash` varchar(255) NOT NULL,
    `client_id` varchar(255) NOT NULL,
    `user_id` bigint(11) unsigned NOT NULL,
    `redirect_uri` text NOT NULL,
    `scopes` text DEFAULT NULL,
    `code_challenge` varchar(128) DEFAULT NULL,
    `code_challenge_method` varchar(10) DEFAULT NULL,
    `nonce` varchar(255) DEFAULT NULL,
    `expires_at` datetime NOT NULL,
    -- Defaulted, not supplied by the insert: under MySQL strict mode a
    -- NOT NULL column with no default and no value is error 1364.
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_code_hash` (`code_hash`),
    KEY `idx_client_id` (`client_id`),
    KEY `idx_user_id` (`user_id`),
    KEY `idx_expires_at` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- --------------------------------------------------------

CREATE TABLE oauth_clients (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `client_id` varchar(255) NOT NULL,
    `secret_hash` varchar(255) NOT NULL,
    `name` varchar(128) NOT NULL,
    `redirect_uris` JSON NOT NULL,
    `grant_types` JSON NOT NULL,
    `scopes` JSON NOT NULL,
    `token_expiry` int(11) NOT NULL DEFAULT 900,
    `confidential` tinyint(1) NOT NULL DEFAULT 1,
    `skip_consent` tinyint(1) NOT NULL DEFAULT 0,
    -- First-party clients are the apps we ship ourselves. Separate from
    -- skip_consent: a first-party client may still need a consent
    -- screen, and a third-party client is never ours regardless of how
    -- consent is configured.
    `first_party` tinyint(1) NOT NULL DEFAULT 0,
    `active` tinyint(1) NOT NULL DEFAULT 1,
    -- Defaulted because seeded first-party clients have no creating
    -- person — SeedDefaultClients runs at startup, before any request.
    `created_by` bigint(11) unsigned NOT NULL DEFAULT 0,
    -- created_at/updated_at rather than create_time/update_time: the
    -- repository selects created_at, and every other oauth_* table
    -- already uses the _at suffix. Both defaulted — neither Add nor
    -- Edit supplies them.
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_client_id` (`client_id`),
    KEY `idx_active` (`active`),
    KEY `idx_created_by` (`created_by`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- --------------------------------------------------------

CREATE TABLE oauth_refresh_tokens (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `token_hash` varchar(255) NOT NULL,
    `user_id` bigint(11) unsigned NOT NULL,
    `client_id` varchar(255) NOT NULL,
    `scopes` text DEFAULT NULL,
    `revoked` tinyint(1) NOT NULL DEFAULT 0,
    -- Records WHEN the token was revoked, which reuse detection needs in
    -- order to tell a rotation race from a replay: revoked moments ago is
    -- a client refreshing concurrently with itself, revoked long ago is an
    -- attacker replaying a stolen token, and the two want opposite
    -- responses. See ReuseGracePeriod in auth-service.
    --
    -- Nullable on purpose: a revoked row carrying no timestamp reads as
    -- "revoked long ago", which for a rotated token trips the containment
    -- cascade, the safe direction to be wrong in.
    `revoked_at` datetime DEFAULT NULL,
    -- Revoked by being exchanged for a new pair, the one revocation
    -- whose token, presented again, is a replay. See Rotated in
    -- auth-service.
    `rotated` tinyint(1) NOT NULL DEFAULT 0,
    `expires_at` datetime NOT NULL,
    -- Defaulted: the insert does not name it. See oauth_authorizations.
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    -- No index on revoked_at: reuse detection finds the row by token_hash,
    -- which is already UNIQUE, and reads revoked/revoked_at off it.
    UNIQUE KEY `idx_token_hash` (`token_hash`),
    KEY `idx_user_id` (`user_id`),
    KEY `idx_client_id` (`client_id`),
    KEY `idx_revoked_expires` (`revoked`, `expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- --------------------------------------------------------

CREATE TABLE oauth_signing_keys (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `key_id` varchar(255) NOT NULL,
    `algorithm` varchar(10) NOT NULL DEFAULT 'RS256',
    `public_key` text NOT NULL,
    `private_key` text DEFAULT NULL,
    `active` tinyint(1) NOT NULL DEFAULT 1,
    `expires_at` datetime NOT NULL,
    -- Defaulted: neither Add nor the KMS seeder names it. See
    -- oauth_authorizations.
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `backend` varchar(255) NOT NULL DEFAULT 'local',
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_key_id` (`key_id`),
    KEY `idx_active` (`active`),
    KEY `idx_active_expires` (`active`, `expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- --------------------------------------------------------

-- Single-use tokens emailed to a person: password resets and invites.
-- created_by / updated_by are node ids, the same soft reference
-- auth_logs.created_by uses.

CREATE TABLE tokens (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `recipient_email` varchar(255) NOT NULL,
    -- The requested address, on emailchange tokens only; NULL on every
    -- other type. Separate from recipient_email precisely so the two
    -- cannot be confused — swapping them turns the confirmation flow
    -- from a control into a way to hand the account away.
    --
    -- Declared HERE rather than added by a later ALTER: this file creates the
    -- table fresh, and the ALTER that used to carry this column ran 170 lines
    -- before the CREATE, so every legacy upgrade failed with
    -- "Table 'tokens' doesn't exist".
    `new_email` varchar(255) DEFAULT NULL,
    -- 'passwordreset' or 'invite' (constants.TokenType*). A varchar
    -- rather than an ENUM so adding a token type is a code change.
    `type` varchar(50) NOT NULL,
    -- 64 random bytes, hex-encoded. Indexed because ReadByBody is the
    -- lookup every reset/invite link performs.
    `body` varchar(255) NOT NULL,
    -- One-time codes only (constants.TokenTypeLoginOTP and its siblings); unused
    -- by every other type. code_hash is an HMAC of the six digits, never the
    -- digits: a plain hash of a six-digit value can be reversed by trying all
    -- million. code_attempts counts wrong submissions, in the database so that
    -- guesses arriving together cannot share one. channel is how the code was
    -- sent: 'email', and later 'sms'.
    `code_hash` varchar(64) DEFAULT NULL,
    `code_attempts` int(11) NOT NULL DEFAULT 0,
    `channel` varchar(16) DEFAULT NULL,
    -- Defaulted: Token.NewToken sets StartTime in Go but tokens.Add
    -- does not include it in the insert column list.
    `start_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Lifetime in seconds from start_time. Expiry is computed in Go
    -- (Token.SetStatus) rather than stored.
    `expired_after` int(11) NOT NULL DEFAULT 0,
    `is_used` tinyint(1) NOT NULL DEFAULT 0,
    `created_at` datetime NOT NULL,
    `created_by` bigint(11) unsigned NOT NULL,
    `updated_at` datetime NOT NULL,
    `updated_by` bigint(11) unsigned NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_tokens_body` (`body`),
    KEY `idx_tokens_type` (`type`),
    KEY `idx_tokens_recipient_email` (`recipient_email`),
    KEY `idx_tokens_created_by` (`created_by`),
    KEY `idx_tokens_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- --------------------------------------------------------

-- WebAuthn (passkey) credentials. One row per authenticator a person
-- has enrolled. user_id is a node id, a soft reference like the rest of
-- this schema, so person deletion must call DeleteByPersonID
-- explicitly: a recycled node id would otherwise inherit a stranger's
-- passkey.

CREATE TABLE webauthn_credentials (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `user_id` bigint(11) unsigned NOT NULL,
    -- Raw authenticator-generated identifier, stored as bytes rather
    -- than base64url so the login lookup does not depend on encoding
    -- choices matching across library versions. VARBINARY(255) is the
    -- spec maximum and, unlike BLOB, can carry a UNIQUE index directly.
    `credential_id` varbinary(255) NOT NULL,
    -- COSE-encoded public key. The private key never leaves the device.
    `public_key` blob NOT NULL,
    `attestation_type` varchar(255) NOT NULL DEFAULT '',
    -- Authenticator model identifier. Drives the name/icon shown in the
    -- passkey list, not any security decision.
    `aaguid` varbinary(16) DEFAULT NULL,
    -- Monotonic counter for clone detection. Synced platform
    -- authenticators always report 0, which is expected.
    `sign_count` bigint(20) unsigned NOT NULL DEFAULT 0,
    `clone_warning` tinyint(1) NOT NULL DEFAULT 0,
    -- Transport hints ("internal", "hybrid", "usb", "nfc", "ble"). JSON
    -- because MySQL has no array type; read and written through
    -- entities.StringSlice.
    `transports` JSON NOT NULL,
    -- BE / BS flags: whether this passkey can sync to a cloud keychain,
    -- and whether it currently is.
    `backup_eligible` tinyint(1) NOT NULL DEFAULT 0,
    `backup_state` tinyint(1) NOT NULL DEFAULT 0,
    -- Person-supplied label. Required: three unlabelled passkeys is not
    -- a list anyone can safely revoke from.
    `nickname` varchar(255) NOT NULL,
    `last_used_at` datetime DEFAULT NULL,
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_webauthn_credentials_credential_id` (`credential_id`),
    KEY `idx_webauthn_credentials_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- --------------------------------------------------------

-- Bring the three tables carried over from the PHP schema into line with
-- schema/init.sql. The tables created above already have the right shape;
-- nodes, edges and people_people arrive from the legacy database and have to
-- be altered into it.

-- Zero dates before anything that rebuilds a table, which is both the MODIFY
-- below and the CONVERT after it.
--
-- A rebuild is a write, and under the strict sql_mode every supported MySQL
-- runs by default '0000-00-00 00:00:00' is rejected on the way back in: the
-- ALTER dies with "Incorrect datetime value" and leaves the upgrade half
-- finished, every table created but none of them converted. The PHP schema is
-- full of these — MySQL accepted them then.
--
-- NULL, not a fabricated timestamp. The columns are nullable and "unknown" is
-- what these mean; inventing an epoch date would date real relationships to
-- 1970.
UPDATE edges SET created_on  = NULL WHERE CAST(created_on  AS CHAR) LIKE '0000%';
UPDATE edges SET modified_on = NULL WHERE CAST(modified_on AS CHAR) LIKE '0000%';
UPDATE edges SET start_date  = NULL WHERE CAST(start_date  AS CHAR) LIKE '0000%';
UPDATE edges SET end_date    = NULL WHERE CAST(end_date    AS CHAR) LIKE '0000%';

UPDATE nodes SET created_on         = NULL WHERE CAST(created_on         AS CHAR) LIKE '0000%';
UPDATE nodes SET modified_on        = NULL WHERE CAST(modified_on        AS CHAR) LIKE '0000%';
UPDATE nodes SET start_date         = NULL WHERE CAST(start_date         AS CHAR) LIKE '0000%';
UPDATE nodes SET end_date           = NULL WHERE CAST(end_date           AS CHAR) LIKE '0000%';
UPDATE nodes SET deleted_at         = NULL WHERE CAST(deleted_at         AS CHAR) LIKE '0000%';
UPDATE nodes SET archived_at        = NULL WHERE CAST(archived_at        AS CHAR) LIKE '0000%';

UPDATE people_people SET last_visit_date       = NULL WHERE CAST(last_visit_date       AS CHAR) LIKE '0000%';
UPDATE people_people SET totp_last_verified_at = NULL WHERE CAST(totp_last_verified_at AS CHAR) LIKE '0000%';

-- The type columns next, and this order is not optional either.
--
-- These hold machine-generated ASCII identifiers from a fixed grammar, longest
-- 42 characters, so varchar(255) was never needed. It is also unusable: the
-- charset conversion below widens every character from three bytes to four,
-- and uc_edge spans all three of the edges type columns — 3*255*4 + 16 = 3076
-- bytes, four over InnoDB's 3072 limit. Converting first fails with "Specified
-- key was too long" and leaves the database half migrated.
ALTER TABLE nodes MODIFY `type` varchar(128) NOT NULL;
ALTER TABLE edges MODIFY `type` varchar(128) NOT NULL;
ALTER TABLE edges MODIFY `node_a_type` varchar(128) NOT NULL;
ALTER TABLE edges MODIFY `node_b_type` varchar(128) NOT NULL;

-- Now the charset. utf8 in MySQL is utf8mb3, which cannot store an emoji or a
-- supplementary-plane character at all; a name containing one is truncated at
-- the first byte it cannot represent rather than rejected.
ALTER TABLE nodes         CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE edges         CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE people_people CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;

-- The conversion takes every text column to utf8mb4, the two added above as
-- ASCII among them: a node's uuid and uri are identifiers, compared byte for
-- byte, and are put back as a fresh schema has them.
ALTER TABLE nodes MODIFY COLUMN `uuid` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT (LOWER(CONCAT(HEX(RANDOM_BYTES(4)),'-',HEX(RANDOM_BYTES(2)),'-4',SUBSTR(HEX(RANDOM_BYTES(2)),2),'-',HEX(CONV(SUBSTR(HEX(RANDOM_BYTES(1)),1,1),16,10) & 3 | 8),SUBSTR(HEX(RANDOM_BYTES(2)),2),'-',HEX(RANDOM_BYTES(6)))));
ALTER TABLE nodes MODIFY COLUMN `uri` varchar(512) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL;

-- The index on nodes.service is still called `component`: step 5 renamed the
-- column and MySQL carried the index across under its old name, so a legacy
-- database and a fresh install disagreed on what it is called.
SET @rename_component_index = IF(
    EXISTS(SELECT 1 FROM information_schema.STATISTICS
           WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'nodes'
             AND INDEX_NAME = 'component'),
    'ALTER TABLE nodes RENAME INDEX `component` TO `service`',
    'SELECT 1');
PREPARE stmt FROM @rename_component_index;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- people_people.people_person_id carries a redundant UNIQUE index alongside
-- the primary key, the signature of a SERIAL column. Every insert maintained
-- both. init.sql no longer produces one.
SET @drop_pp_serial_index = IF(
    EXISTS(SELECT 1 FROM information_schema.STATISTICS
           WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'people_people'
             AND INDEX_NAME = 'people_person_id'),
    'ALTER TABLE people_people DROP INDEX `people_person_id`',
    'SELECT 1');
PREPARE stmt FROM @drop_pp_serial_index;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- --------------------------------------------------------

-- Person identity onto `nodes`, and credentials into `auth_accounts`, then
-- `people_people` is dropped.
--
-- The drop belongs here rather than being left to goose: entrypoint.sh runs
-- this file INSTEAD of the migrations and then stamps them all as applied, so
-- whatever this file does not do never happens. It has to arrive at the same
-- schema schema/init.sql produces, which no longer has the table.

ALTER TABLE nodes ADD COLUMN `person_type` varchar(50) DEFAULT NULL;
ALTER TABLE nodes ADD COLUMN `person_pronouns` varchar(50) DEFAULT NULL;
ALTER TABLE nodes ADD COLUMN `last_visit_date` datetime DEFAULT NULL;
ALTER TABLE nodes ADD INDEX `person_type` (`person_type`);

-- name, alias, timezone and language are deliberately not copied: they are
-- already correct on nodes. given_name and family_name are not carried at all —
-- they are truncated at the first non-ASCII byte, while nodes.name is intact.
UPDATE nodes n JOIN people_people p ON p.node_id = n.id
SET n.person_type     = p.usertype,
    n.last_visit_date = p.last_visit_date;

-- The actor handle namespace. See schema/init.sql for why this is a generated
-- column rather than a unique index on alias.
ALTER TABLE nodes
    ADD COLUMN `unique_alias` varchar(300)
        GENERATED ALWAYS AS (
            CASE
                WHEN alias IS NULL OR alias = '' THEN NULL
                WHEN type = 'node.actor.actor-service.event.v1' THEN NULL
                WHEN type LIKE 'node.actor.%'    THEN CONCAT('actor:', alias)
                ELSE NULL
            END
        ) STORED;
ALTER TABLE nodes ADD UNIQUE KEY `uq_unique_alias` (`unique_alias`);

CREATE TABLE auth_accounts (
    `node_id`               bigint unsigned NOT NULL,
    `email`                 varchar(255) DEFAULT NULL,
    `password`              varchar(255) DEFAULT NULL,
    `totp_secret`           varchar(255) DEFAULT '',
    `totp_enabled`          tinyint(1) NOT NULL DEFAULT 0,
    `totp_recovery_codes`   mediumtext DEFAULT NULL,
    `totp_last_verified_at` datetime DEFAULT NULL,

    -- When the address was confirmed. NULL means it has not been, and an
    -- unverified account cannot sign in.
    `email_verified_at`     datetime DEFAULT NULL,

    -- NULL for everybody: nobody has been through onboarding yet, and a
    -- member with an empty profile should be walked through it.
    `onboarded_at`          datetime DEFAULT NULL,

    -- NULL for everybody: the invitation tokens that could say otherwise
    -- are not carried over.
    `invited_by`            bigint unsigned DEFAULT NULL,
    `tos_accepted`            tinyint(1) NOT NULL DEFAULT 0,
    `tos_accepted_at`         datetime     DEFAULT NULL,
    `tos_accepted_version`    varchar(20)  DEFAULT NULL,
    `tos_accepted_ip`         varchar(45)  DEFAULT NULL,
    `tos_accepted_user_agent` varchar(255) DEFAULT NULL,
    `tos_accepted_os`         varchar(100) DEFAULT NULL,
    `pp_accepted`             tinyint(1) NOT NULL DEFAULT 0,
    `pp_accepted_at`          datetime     DEFAULT NULL,
    `pp_accepted_version`     varchar(20)  DEFAULT NULL,
    `pp_accepted_ip`          varchar(45)  DEFAULT NULL,
    `pp_accepted_user_agent`  varchar(255) DEFAULT NULL,
    `pp_accepted_os`          varchar(100) DEFAULT NULL,
    -- The site's rules (roadmap row 102): nobody has agreed to them yet.
    `rules_accepted`             tinyint(1) NOT NULL DEFAULT 0,
    `rules_accepted_at`          datetime     DEFAULT NULL,
    `rules_accepted_version`     varchar(20)  NOT NULL DEFAULT '',
    `rules_accepted_ip`          varchar(45)  NOT NULL DEFAULT '',
    `rules_accepted_user_agent`  varchar(255) NOT NULL DEFAULT '',
    `rules_accepted_os`          varchar(100) NOT NULL DEFAULT '',
    PRIMARY KEY (`node_id`),
    UNIQUE KEY `email` (`email`),
    KEY `tos_accepted_version` (`tos_accepted_version`),
    KEY `pp_accepted_version` (`pp_accepted_version`),
    KEY `rules_accepted_version` (`rules_accepted_version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Consent columns keep their defaults: nobody has accepted anything yet, and
-- inventing an acceptance would be a lie in a legal record.
--
-- An address is taken as confirmed, as of the day its person joined: the PHP
-- application activated each account through a link sent to it (the user,
-- 2026-10-27). Left unconfirmed, nobody carried over could sign in with a
-- password until they had asked for a code.
INSERT INTO auth_accounts
    (node_id, email, password, totp_secret, totp_enabled,
     totp_recovery_codes, totp_last_verified_at, email_verified_at)
SELECT person.node_id, person.email, person.password, person.totp_secret, person.totp_enabled,
       person.totp_recovery_codes, person.totp_last_verified_at,
       IF(person.email IS NULL OR person.email = '', NULL,
          COALESCE((SELECT node.created_on FROM nodes AS node WHERE node.id = person.node_id), NOW()))
FROM people_people AS person;

-- Everything worth keeping is now on `nodes` and in `auth_accounts`.
--
-- Not carried over, and gone once this runs: given_name and family_name
-- (truncated at the first non-ASCII byte, while nodes.name is intact),
-- username (identical to nodes.alias on every row), time_zone and language
-- (identical to nodes.timezone and nodes.language), network_presence and
-- activation_code (dead), and gender — replaced by nodes.person_pronouns,
-- which is free text; "male"/"female" is not a pronoun and converting it
-- would be guessing on somebody's behalf.
--
-- This file only ever runs against a copy of a legacy database, and the
-- original is still wherever it was dumped from, so there is nothing here to
-- lose that is not already held somewhere else.
DROP TABLE people_people;

-- --------------------------------------------------------

-- Abuse reports: what people have reported, and what was decided about it.
--
-- Two tables. A CASE is one reported node and its decision; a REPORT is one
-- person's complaint inside a case. A post that twenty people report is one
-- case for an administrator to handle, not twenty.
--
-- Owned by moderation-service. No foreign keys, like the rest of this
-- schema: a case must outlive the node it is about, which is the point of
-- keeping the target's type and owner on the row.

CREATE TABLE IF NOT EXISTS abuse_cases (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- What was reported: any node. A person, a group, a post, a comment, a
    -- hashtag or a place.
    `target_id` bigint unsigned NOT NULL,
    -- Its type when it was first reported, kept so the case still says what
    -- it was about after the node is gone.
    `target_type` varchar(255) NOT NULL,
    -- Who was responsible for it then: the author of a post or comment, the
    -- actor itself for a person or group. NULL for a hashtag or a place.
    `target_owner_id` bigint unsigned DEFAULT NULL,
    -- 'open', 'actioned' or 'dismissed'.
    `status` varchar(16) NOT NULL DEFAULT 'open',
    -- The target, while the case is open, and NULL once it is closed. Unique,
    -- which is what makes "one open case per node" a rule of the database
    -- rather than of whichever request got there first: two people reporting
    -- the same post at the same moment cannot open two cases. A closed case
    -- stores NULL, and any number of NULLs may share a unique index, so a
    -- node can be reported again later and its history is kept.
    `open_target_id` bigint unsigned GENERATED ALWAYS AS (IF(`status` = 'open', `target_id`, NULL)) STORED,
    -- How many people have reported it in this case.
    `report_count` int unsigned NOT NULL DEFAULT 0,
    `first_reported_at` datetime NOT NULL,
    `last_reported_at` datetime NOT NULL,
    -- The decision, once somebody has made one.
    `decided_by` bigint unsigned DEFAULT NULL,
    `decided_at` datetime DEFAULT NULL,
    -- What was done about it: 'none', 'deleted', 'disabled', 'archived',
    -- 'blocked' or 'other'.
    `decision_action` varchar(16) DEFAULT NULL,
    `decision_note` text,
    -- When the target was deleted or purged, if it was.
    `target_gone_at` datetime DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_abuse_cases_open_target` (`open_target_id`),
    KEY `idx_abuse_cases_target` (`target_id`),
    KEY `idx_abuse_cases_status_reported` (`status`, `last_reported_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS abuse_reports (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `case_id` bigint unsigned NOT NULL,
    -- Who reported it. Shown to administrators only, never to whoever was
    -- reported.
    `reporter_id` bigint unsigned NOT NULL,
    -- A key from the installation's reasons file. Not checked against it
    -- here: a reason removed from the file must not orphan the reports that
    -- used it.
    `reason_key` varchar(64) NOT NULL,
    `details` varchar(1000) NOT NULL DEFAULT '',
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    `created_ip` varchar(45) NOT NULL DEFAULT '',
    PRIMARY KEY (`id`),
    -- One report per person per case. Reporting again changes the reason and
    -- the details of the one they have.
    UNIQUE KEY `idx_abuse_reports_case_reporter` (`case_id`, `reporter_id`),
    KEY `idx_abuse_reports_reporter` (`reporter_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What somebody has chosen about being suggested profiles to follow, and
-- about being suggested to others. One row a person, and only once they have
-- changed something: no row is every choice at its default, which is yes.
--
-- Owned by recommendation-service. No foreign keys, like the rest of this
-- schema.
-- Each person's own weights for search's Most relevant.
CREATE TABLE IF NOT EXISTS search_preferences (
    `person_id` bigint unsigned NOT NULL,
    -- How much each sign of use counts in their Most relevant, as JSON by
    -- name: a step that multiplies the installation's own weight (graph
    -- ranking.Adjustable, ranking.Steps). Only what they have set.
    `weights` varchar(1000) NOT NULL DEFAULT '',
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What each reader chooses for each kind of content warning (roadmap row
-- 122, phase 2): to see it at once, behind its warning, or not at all.
CREATE TABLE IF NOT EXISTS content_preferences (
    `person_id` bigint unsigned NOT NULL,
    -- As JSON by kind, "show" or "hide": only what is not Warn, which every
    -- kind starts at (anahita-libs entities.WarningChoices).
    `choices` varchar(255) NOT NULL DEFAULT '',
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Each person's choice to delete their old posts (roadmap row 132): off
-- until they turn it on. A row only for somebody who has chosen.
CREATE TABLE IF NOT EXISTS old_posts (
    `person_id` bigint unsigned NOT NULL,
    -- Posts older than this many days go; 0 for off.
    `after_days` int unsigned NOT NULL DEFAULT 0,
    -- What is kept, whatever its age: pinned posts, posts they saved
    -- themselves, articles, and posts with at least min_interactions likes
    -- and reposts together (0 for none kept by that).
    `keep_pinned` tinyint(1) NOT NULL DEFAULT 1,
    `keep_saved` tinyint(1) NOT NULL DEFAULT 1,
    `keep_articles` tinyint(1) NOT NULL DEFAULT 1,
    `min_interactions` int unsigned NOT NULL DEFAULT 10,
    -- Nothing is deleted before this: a day after it was turned on or
    -- last changed.
    `starts_at` datetime DEFAULT NULL,
    -- When the sweeper last worked on it, so that each takes their turn.
    `swept_at` datetime DEFAULT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`),
    KEY `idx_old_posts_due` (`after_days`, `starts_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Each person's word filters (roadmap row 211): words and phrases that
-- fold, blur or hide the posts they read. Theirs alone, never sent.
CREATE TABLE IF NOT EXISTS word_filters (
    `person_id` bigint unsigned NOT NULL,
    -- As JSON, a list of filters (anahita-libs entities.WordFilter), each
    -- with its name, words, places, action, end and posts: twenty at most.
    `filters` text NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS recommendation_preferences (
    `person_id` bigint unsigned NOT NULL,
    -- Whether to be suggested people, groups, events and channels.
    `suggest_people` tinyint(1) NOT NULL DEFAULT 1,
    `suggest_groups` tinyint(1) NOT NULL DEFAULT 1,
    `suggest_events` tinyint(1) NOT NULL DEFAULT 1,
    `suggest_channels` tinyint(1) NOT NULL DEFAULT 1,
    -- Whether what they liked and wrote may be used to choose for them.
    `use_activity` tinyint(1) NOT NULL DEFAULT 1,
    -- Whether they may be suggested to other people.
    `discoverable` tinyint(1) NOT NULL DEFAULT 1,
    -- How much each reason counts for when choosing for them, as JSON by the
    -- reason's name, where they have set it. Empty for the service's own.
    `weights` varchar(1000) NOT NULL DEFAULT '',
    -- The same for related posts (roadmap row 216 of anahita-web): how much
    -- each reason two posts go together counts for, for them.
    `related_weights` varchar(1000) NOT NULL DEFAULT '',
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`),
    KEY `idx_recommendation_preferences_discoverable` (`discoverable`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- A suggestion somebody said they were not interested in: that profile is
-- not suggested to them again. Theirs alone to see, and to take back.
CREATE TABLE IF NOT EXISTS recommendation_dismissals (
    `person_id` bigint unsigned NOT NULL,
    `actor_id` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`, `actor_id`),
    KEY `idx_recommendation_dismissals_actor` (`actor_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- A video on its way to being a post: sent by a browser straight to
-- storage, then made into the files that are shown. The row is the upload,
-- the work waiting to be done on it, and afterwards the record of how it
-- went; the post itself is a node, made only once there is something to
-- show.
--
-- Owned by video-service and its worker. No foreign keys, like the rest of
-- this schema.
CREATE TABLE IF NOT EXISTS video_uploads (
    -- Public, and unguessable: it is in the addresses the uploader asks.
    `id` char(36) NOT NULL,
    -- Who is posting it, and the profile it is posted on.
    `person_id` bigint unsigned NOT NULL,
    `owner_id` bigint unsigned NOT NULL,
    -- What the worker makes of it: video, or audio (roadmap row 137).
    `kind` varchar(8) NOT NULL DEFAULT 'video',
    -- The post as it will be made: said when the upload began, and settled
    -- then, so that nothing has to be asked again when the video is ready.
    `name` varchar(255) NOT NULL DEFAULT '',
    `body` text,
    `access` varchar(32) NOT NULL DEFAULT '',
    `language` varchar(50) NOT NULL DEFAULT '',
    `reply_access` varchar(64) NOT NULL DEFAULT '',
    `quote_policy` varchar(16) NOT NULL DEFAULT '',
    -- Whether the post may be downloaded, as chosen when the upload began.
    `allow_download` tinyint(1) NOT NULL DEFAULT 0,
    -- Its content warning, as chosen when the upload began.
    `warning` varchar(16) NOT NULL DEFAULT '',
    `warning_text` varchar(100) NOT NULL DEFAULT '',
    -- Whether its post is to be in the media library only.
    `library_only` tinyint(1) NOT NULL DEFAULT 0,
    -- What the video answers, when it is a reply. NULL for a post.
    `parent_id` bigint unsigned NULL DEFAULT NULL,
    -- In a thread written in one go (roadmap row 143): the upload whose
    -- post this one answers the thread after, NULL for none, and the notes
    -- after this one, up to the next upload, as JSON, '' for none.
    `after_upload_id` char(36) NULL DEFAULT NULL,
    `thread_after` mediumtext NOT NULL DEFAULT (''),
    -- In an audio album (anahita-web roadmap row 205): the album's first
    -- upload, its own id for the first, NULL for a sound alone; its place,
    -- from 0; on the first, how many it was begun with; the recording's
    -- name as given, and its file's name; and, made and waiting for the
    -- rest of its album, what was made, as JSON.
    `album_id` char(36) NULL DEFAULT NULL,
    `album_position` tinyint unsigned NOT NULL DEFAULT 0,
    `album_size` tinyint unsigned NOT NULL DEFAULT 0,
    `recording_name` varchar(255) NOT NULL DEFAULT '',
    `file_name` varchar(255) NOT NULL DEFAULT '',
    `made` mediumtext NOT NULL DEFAULT (''),
    -- Caption files added to a video while it was sent (anahita-web
    -- roadmap row 231), as JSON, '' for none: each one's language and
    -- where it waits in storage for the worker.
    `captions` mediumtext NOT NULL DEFAULT (''),
    -- 'uploading' while the browser sends it, 'processing' once it is all
    -- there and waiting for or with a worker, 'made' for a recording made
    -- and waiting for the rest of its album, then 'ready', 'failed', or
    -- 'cancelled' for one given up on.
    `status` varchar(16) NOT NULL DEFAULT 'uploading',
    -- Where the file sent is in storage, and the store's own name for the
    -- upload while it is in parts.
    `source_key` varchar(255) NOT NULL,
    `storage_upload_id` varchar(255) NOT NULL DEFAULT '',
    -- What the uploader said it was, and what arrived.
    `declared_bytes` bigint unsigned NOT NULL DEFAULT 0,
    `size_bytes` bigint unsigned NOT NULL DEFAULT 0,
    -- The post, once there is one.
    `node_id` bigint unsigned DEFAULT NULL,
    -- Why it failed, in a word the uploader is shown the meaning of.
    `error` varchar(64) NOT NULL DEFAULT '',
    -- How much of it the worker has made, 0 to 100, kept as it goes
    -- (anahita-web roadmap row 226).
    `progress` tinyint unsigned NOT NULL DEFAULT 0,
    -- How many times a worker has taken it, and when one last did. A worker
    -- that dies leaves it taken; it is taken again after a while.
    `attempts` int NOT NULL DEFAULT 0,
    `claimed_at` datetime DEFAULT NULL,
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_video_uploads_status` (`status`, `updated_at`),
    KEY `idx_video_uploads_person` (`person_id`, `created_at`),
    KEY `idx_video_uploads_after` (`after_upload_id`),
    KEY `idx_video_uploads_album` (`album_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- A video or a sound from another network, copied here the first time
-- somebody plays it (anahita-web roadmap rows 120 and 137). video-service's.
CREATE TABLE IF NOT EXISTS media_elsewhere (
    -- The post from another network whose video or sound this is.
    `node_id` bigint unsigned NOT NULL,
    -- What the post said of it when it was asked for: video or audio, and
    -- the https address of the file on its own server.
    `kind` varchar(8) NOT NULL,
    `source` varchar(2000) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- waiting, working, ready; failed, with its reason (too_large,
    -- too_long, not_a_video, gone, refused, failed), or removed once the
    -- copy is older than REMOTE_VIDEO_DAYS.
    `status` varchar(16) NOT NULL DEFAULT 'waiting',
    `reason` varchar(32) NOT NULL DEFAULT '',
    `attempts` int NOT NULL DEFAULT 0,
    `claimed_at` datetime DEFAULT NULL,
    -- When somebody last pressed play: the copy is removed so long after.
    `played_at` datetime NOT NULL,
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`node_id`),
    KEY `idx_media_elsewhere_status` (`status`, `updated_at`),
    KEY `idx_media_elsewhere_played` (`status`, `played_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- A person's copy of their own data: one archive of what they wrote and
-- who they follow, made when they ask and kept a week for them to fetch.
-- The row is the request, the work to be done on it, and the record of it.
--
-- Owned by import-export-service and its worker. No foreign keys, like the rest of
-- this schema.
CREATE TABLE IF NOT EXISTS data_exports (
    -- Public, and unguessable: it is in the addresses its owner asks.
    `id` char(36) NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    -- 'pending' until a worker takes it, 'building' while one has it, then
    -- 'ready', 'failed', 'cancelled' for one given up, or 'expired' once
    -- its archive has been deleted.
    `status` varchar(16) NOT NULL DEFAULT 'pending',
    -- The person, while the export is being made, and NULL afterwards.
    -- Unique, which is what makes "one at a time for each person" a rule of
    -- the database and not of whichever request got there first. Any number
    -- of finished exports store NULL and share the index.
    `active_person_id` bigint unsigned GENERATED ALWAYS AS (IF(`status` IN ('pending', 'building'), `person_id`, NULL)) STORED,
    -- Where the archive is in storage, and how big it is.
    `package_key` varchar(255) NOT NULL DEFAULT '',
    `size_bytes` bigint unsigned NOT NULL DEFAULT 0,
    -- Why it failed, in a word.
    `error` varchar(64) NOT NULL DEFAULT '',
    -- How many times a worker has taken it, and when one last did.
    `attempts` int NOT NULL DEFAULT 0,
    `claimed_at` datetime DEFAULT NULL,
    -- Where it was asked for from, kept as the record of the request.
    `ip` varchar(64) NOT NULL DEFAULT '',
    `user_agent` varchar(255) NOT NULL DEFAULT '',
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    `ready_at` datetime DEFAULT NULL,
    -- When the archive is deleted.
    `expires_at` datetime DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_data_exports_active_person` (`active_person_id`),
    KEY `idx_data_exports_person` (`person_id`, `created_at`),
    KEY `idx_data_exports_status` (`status`, `updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- A person's lists brought in from a file (anahita-web roadmap row 124):
-- who they follow, block and mute, and what they saved, from another
-- Anahita's download or from a single CSV, Mastodon's or Misskey's. Owned
-- by import-export-service and its worker. No foreign keys, like the rest
-- of the schema.
CREATE TABLE IF NOT EXISTS data_imports (
    -- Public, and unguessable: it is in the addresses its owner asks.
    `id` char(36) NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    -- 'ready' once the file is read and what is in it is shown, until the
    -- person starts it; 'running' while the worker goes through it; then
    -- 'done', or 'cancelled' for one given up.
    `status` varchar(16) NOT NULL DEFAULT 'ready',
    -- The person, while the import is waiting or running, and NULL
    -- afterwards: one at a time for each person, a rule of the database.
    `active_person_id` bigint unsigned GENERATED ALWAYS AS (IF(`status` IN ('ready', 'running'), `person_id`, NULL)) STORED,
    -- What the file was: 'anahita' (a download), 'mastodon' (a CSV of
    -- Mastodon's or Misskey's), and its name as uploaded.
    `source` varchar(16) NOT NULL DEFAULT '',
    `file_name` varchar(255) NOT NULL DEFAULT '',
    -- When the worker last went through a line of it: whoever takes it after
    -- a restart goes on from there.
    `claimed_at` datetime DEFAULT NULL,
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    `started_at` datetime DEFAULT NULL,
    `finished_at` datetime DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_data_imports_active_person` (`active_person_id`),
    KEY `idx_data_imports_person` (`person_id`, `created_at`),
    KEY `idx_data_imports_status` (`status`, `claimed_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Each line of an import's file: one person to follow, block or mute, or
-- one post to save, and what came of it.
CREATE TABLE IF NOT EXISTS data_import_lines (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `import_id` char(36) NOT NULL,
    -- 'follow', 'block', 'mute' or 'save'.
    `kind` varchar(16) NOT NULL,
    -- Who or what: a person's handle, a post's ActivityPub id or at://
    -- address, and, from a download, the name and page it had there.
    `address` varchar(512) NOT NULL DEFAULT '',
    `uri` varchar(512) NOT NULL DEFAULT '',
    `name` varchar(255) NOT NULL DEFAULT '',
    `url` varchar(512) NOT NULL DEFAULT '',
    -- For a mute: whether it hides their notifications, and when it ends.
    `hide_notifications` tinyint(1) NOT NULL DEFAULT 1,
    `ends_at` datetime DEFAULT NULL,
    -- 'pending'; 'working' while the worker has it; then 'done', 'already'
    -- (there was nothing to do), 'skipped' (a kind the person did not
    -- choose) or 'failed', with why in a word.
    `status` varchar(16) NOT NULL DEFAULT 'pending',
    `reason` varchar(64) NOT NULL DEFAULT '',
    -- When the worker took it or finished it. One left 'working' for long,
    -- by a worker that stopped, is taken again.
    `touched_at` datetime DEFAULT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_data_import_lines_import` (`import_id`, `status`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- ActivityPub: who has chosen to be on the fediverse, and the key each signs
-- with.
CREATE TABLE IF NOT EXISTS activitypub_accounts (
    `person_id` bigint unsigned NOT NULL,
    `enabled` tinyint(1) NOT NULL DEFAULT 0,
    -- When they last turned it on.
    `enabled_at` datetime DEFAULT NULL,
    -- Whether other servers may list them, and find them in search.
    `discoverable` tinyint(1) NOT NULL DEFAULT 1,
    `indexable` tinyint(1) NOT NULL DEFAULT 1,
    -- The old accounts this one also is, as addresses: a JSON list, or NULL
    -- for none. What another server checks before a move to here.
    `also_known_as` text DEFAULT NULL,
    -- The account this one moved to, and when; NULL until it moves.
    `moved_to` varchar(512) DEFAULT NULL,
    `moved_at` datetime DEFAULT NULL,
    -- Their own updated_at when their followers' servers were last sent
    -- their description.
    `told_updated_at` datetime DEFAULT NULL,
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS actor_keys (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `node_id` bigint unsigned NOT NULL,
    `algorithm` varchar(16) NOT NULL,
    -- PEM.
    `public_key` text NOT NULL,
    `private_key_encrypted` text NOT NULL,
    `created_at` datetime NOT NULL,
    `revoked_at` datetime DEFAULT NULL,
    `active_node_id` bigint unsigned GENERATED ALWAYS AS (IF(`revoked_at` IS NULL, `node_id`, NULL)) STORED,
    PRIMARY KEY (`id`),
    -- One key in use of each kind: RSA, and ML-DSA-44 beside it.
    UNIQUE KEY `uq_active_node_id` (`active_node_id`, `algorithm`),
    KEY `node_id` (`node_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What is known of the people on other servers.
CREATE TABLE IF NOT EXISTS activitypub_actors (
    `node_id` bigint unsigned NOT NULL,
    -- Their address: the same as the node's uri.
    `uri` varchar(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `inbox` varchar(512) NOT NULL,
    -- Where what is for anybody on their server is sent once. '' for none.
    `shared_inbox` varchar(512) NOT NULL DEFAULT '',
    -- The name of the key they sign with, and its public half, as PEM.
    `key_id` varchar(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `public_key` text NOT NULL,
    -- Where their avatar is on their own server. '' for none.
    `icon_url` varchar(512) NOT NULL DEFAULT '',
    -- Where their cover is on their own server. '' for none.
    `header_url` varchar(512) NOT NULL DEFAULT '',
    -- Whether a follow of theirs waits to be approved.
    `locked` tinyint(1) NOT NULL DEFAULT 0,
    -- When they were last read from their server.
    `fetched_at` datetime NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`node_id`),
    UNIQUE KEY `uq_uri` (`uri`),
    KEY `key_id` (`key_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What is waiting to be sent to other servers, and who follows whom
-- across them.
CREATE TABLE IF NOT EXISTS activitypub_deliveries (
    id bigint unsigned NOT NULL AUTO_INCREMENT,
    -- Said by whoever adds a row, to add it once however often they try:
    -- the activity and the inbox it is for. NULL for no such promise.
    dedupe_key varchar(191) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
    -- Who here it is sent for.
    actor_id bigint unsigned NOT NULL,
    -- Where it goes.
    target varchar(512) NOT NULL,
    payload mediumblob NOT NULL,
    -- pending or failed. What was sent is removed. What a worker has taken
    -- is pending still, with next_attempt_at put off: see Claim.
    status varchar(16) NOT NULL DEFAULT 'pending',
    attempts int unsigned NOT NULL DEFAULT 0,
    next_attempt_at datetime NOT NULL,
    -- When a worker last took it.
    claimed_at datetime DEFAULT NULL,
    last_error varchar(500) DEFAULT NULL,
    created_at datetime NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_dedupe_key (dedupe_key),
    KEY status_next_attempt_at (status, next_attempt_at),
    KEY actor_id (actor_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS activitypub_follows (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The person here, and the person elsewhere.
    `local_id` bigint unsigned NOT NULL,
    `remote_id` bigint unsigned NOT NULL,
    -- 'in': the person elsewhere follows the one here. 'out': the other way.
    `direction` varchar(3) NOT NULL,
    -- What the follow is called between servers: the address of the Follow
    -- that asked for it.
    `activity_id` varchar(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- 'pending' until it is accepted, then 'accepted'.
    `state` varchar(16) NOT NULL DEFAULT 'pending',
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uq_pair` (`local_id`, `remote_id`, `direction`),
    KEY `remote_id` (`remote_id`),
    KEY `activity_id` (`activity_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Which posts made here other servers have been told of.
CREATE TABLE IF NOT EXISTS activitypub_objects (
    `node_id` bigint unsigned NOT NULL,
    -- The post's UUID: what its address between servers is made of.
    `uuid` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- Whose it is: the person here who wrote it.
    `actor_id` bigint unsigned NOT NULL,
    -- 'note' or 'repost'.
    `kind` varchar(16) NOT NULL DEFAULT 'note',
    -- For a reply: the inbox of whoever it answers, when they are on
    -- another server.
    `reply_inbox` varchar(512) NOT NULL DEFAULT '',
    -- For a repost: the address of what it reposted, for undoing it.
    `reposted` varchar(512) NOT NULL DEFAULT '',
    -- The post's own updated_at when other servers were last sent it.
    `told_updated_at` datetime DEFAULT NULL,
    -- For an event: what it last said, short (roadmap row 200).
    `told_print` varchar(32) NOT NULL DEFAULT '',
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`node_id`),
    KEY `actor_id` (`actor_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Which group here repeated a post made in it to other servers (roadmap row
-- 73, phase 3): the group repeats the post's Update and Delete too, after
-- the post itself is gone.
CREATE TABLE IF NOT EXISTS activitypub_group_announces (
    -- The post here, in the group.
    `node_id` bigint unsigned NOT NULL,
    -- The group here that announced it.
    `group_id` bigint unsigned NOT NULL,
    -- Its address, when it came from another server: what the group's
    -- admins remove, after it is gone here (roadmap row 73, phase 4).
    `uri` varchar(512) DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`node_id`),
    KEY `group_id` (`group_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Quotes between servers (roadmap row 156, FEP-044f). A quote here of a
-- post on another server asks that post's author to let it, and keeps
-- what they answered: the address of their stamp.
CREATE TABLE IF NOT EXISTS activitypub_quote_requests (
    -- The note here that quotes.
    `node_id` bigint unsigned NOT NULL,
    -- The QuoteRequest's own address, which their answer names.
    `request_id` varchar(512) NOT NULL,
    -- The post quoted, and its author, by their addresses there.
    `quoted_uri` varchar(512) NOT NULL,
    `quoted_author_uri` varchar(512) NOT NULL,
    -- 'pending', 'accepted' or 'rejected'.
    `state` varchar(16) NOT NULL DEFAULT 'pending',
    -- The stamp an Accept gave: where it is kept, on their server.
    `stamp_uri` varchar(512) NOT NULL DEFAULT '',
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`node_id`),
    KEY `request_id` (`request_id`(191))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The stamps this installation gave a post on another server that quotes
-- one here: kept so that each is served at its own address, and goes when
-- the quoted post goes.
CREATE TABLE IF NOT EXISTS activitypub_quote_stamps (
    `uuid` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- The post here quoted, and the person here who let it be.
    `quoted_node_id` bigint unsigned NOT NULL,
    `author_id` bigint unsigned NOT NULL,
    -- The quote, and who wrote it, by their addresses there.
    `quote_uri` varchar(512) NOT NULL,
    `quote_author_uri` varchar(512) NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`uuid`),
    UNIQUE KEY `quote` (`quoted_node_id`, `quote_uri`(191))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The servers this installation will have nothing to do with, and those it
-- limits (roadmap row 210 of anahita-web).
CREATE TABLE IF NOT EXISTS federation_domain_blocks (
    `domain` varchar(255) NOT NULL,
    -- 'refuse': not listened to, sent nothing. 'limit': its posts reach
    -- only those who follow its profiles, a follow from it waits.
    `severity` varchar(16) NOT NULL DEFAULT 'refuse',
    -- Why, for the administrators who come after. Never shown to anybody
    -- else, and never sent to the server refused.
    `reason` varchar(500) NOT NULL DEFAULT '',
    `created_by` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`domain`),
    -- The limited, few among thousands refused, found at once.
    KEY `severity` (`severity`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The servers federated with when only chosen servers are (roadmap row 209
-- of anahita-web). `bsky.app` is Bluesky, as a whole.
CREATE TABLE IF NOT EXISTS federation_domain_allows (
    `domain` varchar(255) NOT NULL,
    `created_by` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`domain`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What super administrators set for federation as a whole. One now:
-- `allow_only`, `on` while only the allowed servers are federated with.
CREATE TABLE IF NOT EXISTS federation_settings (
    `name` varchar(64) NOT NULL,
    `value` varchar(255) NOT NULL DEFAULT '',
    `changed_by` bigint unsigned NOT NULL,
    `changed_at` datetime NOT NULL,
    PRIMARY KEY (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The accounts on other networks this installation will have nothing to do
-- with, one by one (docs/plans/done/refused-accounts.md): kept by what does not
-- change, with how they were shown when refused, since what is here of
-- them is removed.
CREATE TABLE IF NOT EXISTS federation_account_blocks (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- 'activitypub' or 'atproto'.
    `network` varchar(16) NOT NULL,
    -- The actor's address on the fediverse, or the DID on Bluesky.
    `identifier` varchar(512) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- How they were shown when refused, for the list.
    `handle` varchar(255) NOT NULL DEFAULT '',
    `name` varchar(255) NOT NULL DEFAULT '',
    -- Why, for the administrators who come after. Never shown to anybody
    -- else, and never sent to the account refused.
    `reason` varchar(500) NOT NULL DEFAULT '',
    `created_by` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uq_network_identifier` (`network`, `identifier`),
    KEY `created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What is kept for reading Bluesky: the people on it who are kept here, and
-- how far the listener has got.
CREATE TABLE IF NOT EXISTS atproto_actors (
    `node_id` bigint unsigned NOT NULL,
    -- Their lasting name: what does not change when their handle does.
    `did` varchar(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- The handle they went by when last read.
    `handle` varchar(255) NOT NULL,
    -- Where their avatar and their banner were when last read. '' for none.
    `avatar_url` varchar(512) NOT NULL DEFAULT '',
    `banner_url` varchar(512) NOT NULL DEFAULT '',
    -- When what they posted before they were followed was read. NULL when
    -- it has not been.
    `backfilled_at` datetime DEFAULT NULL,
    -- When they were last read from Bluesky.
    `fetched_at` datetime NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`node_id`),
    UNIQUE KEY `uq_did` (`did`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS atproto_cursor (
    -- Which listener: 1 for posts and the rest from the accounts followed
    -- from here, 2 for answers to events here from every account.
    `id` tinyint unsigned NOT NULL,
    -- The time of the last thing dealt with, in microseconds.
    `time_us` bigint unsigned NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Which event each answer heard from Bluesky was to (roadmap row 200): an
-- RSVP record taken away names nothing but itself.
CREATE TABLE IF NOT EXISTS atproto_answers (
    -- Who answered: the node of somebody on Bluesky.
    `actor_id` bigint unsigned NOT NULL,
    -- The name of the answer among their records.
    `rkey` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- The event here it answers.
    `event_id` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`actor_id`, `rkey`),
    KEY `event_actor` (`event_id`, `actor_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Which post each repost heard from Bluesky was of.
CREATE TABLE IF NOT EXISTS atproto_reposts (
    -- Who reposted: the node of somebody on Bluesky.
    `actor_id` bigint unsigned NOT NULL,
    -- The name of the repost among their records.
    `rkey` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- What it was a repost of: the node of the post.
    `parent_id` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`actor_id`, `rkey`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Writing to Bluesky as accounts people here connected.
CREATE TABLE IF NOT EXISTS atproto_accounts (
    -- Who here connected it.
    `person_id` bigint unsigned NOT NULL,
    -- The account's lasting name, the handle it went by when connected,
    -- and the server that holds it.
    `did` varchar(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `handle` varchar(255) NOT NULL,
    `pds` varchar(255) NOT NULL,
    -- The token that gets the next short one, encrypted. The password it
    -- was got with is not kept.
    `refresh_token` text NOT NULL,
    -- When the account's server last refused the token. NULL while it
    -- works.
    `broken_at` datetime DEFAULT NULL,
    -- Whether the app password allows the account's direct messages
    -- (20261226000005_atproto_accounts_messages).
    `messages` tinyint(1) NOT NULL DEFAULT 0,
    -- The time of the last thing somebody on Bluesky did to what was
    -- written from here that was dealt with.
    `notified_at` datetime(3) DEFAULT NULL,
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`),
    UNIQUE KEY `uq_did` (`did`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS atproto_sent (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- 'post' (a reply), 'like' or 'repost'.
    `kind` varchar(16) NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    -- What it is here: the reply's node, the node that was liked, or the
    -- repost's node.
    `local_id` bigint unsigned NOT NULL,
    -- The account it was written as, and the name it was written under.
    `did` varchar(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `rkey` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uq_kind_person_local` (`kind`, `person_id`, `local_id`),
    KEY `kind_local` (`kind`, `local_id`),
    KEY `did_rkey` (`did`, `rkey`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS atproto_writes (
    id bigint unsigned NOT NULL AUTO_INCREMENT,
    -- Said by whoever adds a row, to add it once however often they try:
    -- what is written and under what name. NULL for no such promise.
    dedupe_key varchar(191) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
    -- Who here it is sent for.
    actor_id bigint unsigned NOT NULL,
    -- Where it goes: always Bluesky.
    target varchar(512) NOT NULL,
    payload mediumblob NOT NULL,
    -- pending or failed. What was sent is removed. What a worker has taken
    -- is pending still, with next_attempt_at put off: see Claim.
    status varchar(16) NOT NULL DEFAULT 'pending',
    attempts int unsigned NOT NULL DEFAULT 0,
    next_attempt_at datetime NOT NULL,
    -- When a worker last took it.
    claimed_at datetime DEFAULT NULL,
    last_error varchar(500) DEFAULT NULL,
    created_at datetime NOT NULL,
    PRIMARY KEY (id),
    UNIQUE KEY uq_dedupe_key (dedupe_key),
    KEY status_next_attempt_at (status, next_attempt_at),
    KEY actor_id (actor_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Domains somebody has proved are theirs.
CREATE TABLE IF NOT EXISTS verified_domains (
    id bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The domain proved (example.com), and the host its file is fetched
    -- from (www.example.com): the site's own address, without a leading
    -- "www." for the domain.
    domain varchar(253) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL,
    host varchar(253) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL,
    -- What is put in the TXT record at _anahita.<domain>, or in
    -- /.well-known/anahita-verification.txt on the host.
    token varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- Who is proving it.
    person_id bigint unsigned NOT NULL,
    -- The profile it is proved for: a channel, and later a person or a
    -- group. NULL until that profile is made.
    profile_id bigint unsigned DEFAULT NULL,
    -- dns or file: where the token was last found.
    method varchar(8) DEFAULT NULL,
    -- When it was first proved; NULL until it is.
    verified_at datetime DEFAULT NULL,
    -- When it was last looked at, and since when the token has been in
    -- neither place. NULL while the proof holds.
    checked_at datetime DEFAULT NULL,
    failing_since datetime DEFAULT NULL,
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL,
    PRIMARY KEY (id),
    KEY domain (domain),
    KEY person_id (person_id),
    KEY profile_id (profile_id),
    KEY checked_at (checked_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Channels: channels' feeds as profiles.
CREATE TABLE IF NOT EXISTS channel_feeds (
    -- The channel's node: node.actor.actor-service.channel.v1.
    node_id bigint unsigned NOT NULL,
    -- Where its feed is read, one channel to a feed, and the site it is of.
    feed_url varchar(2000) NOT NULL,
    feed_hash char(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    site_url varchar(2000) NOT NULL,
    -- The domain proved for it.
    domain_id bigint unsigned NOT NULL,
    -- active, or paused: its proof gone for a week, or its administrators
    -- stopped it. A paused channel's feed is not read.
    state varchar(16) NOT NULL DEFAULT 'active',
    -- What the feed's server said the last time, sent back so that an
    -- unchanged feed is not sent again.
    etag varchar(255) DEFAULT NULL,
    last_modified varchar(64) DEFAULT NULL,
    -- The WebSub hub the feed names, and until when it sends to us. NULL
    -- while there is none.
    hub_url varchar(2000) DEFAULT NULL,
    hub_until datetime DEFAULT NULL,
    -- When the feed is next read, when it last was, and how often in a row
    -- it could not be: a feed that fails is asked less often.
    next_read_at datetime NOT NULL,
    read_at datetime DEFAULT NULL,
    failures int unsigned NOT NULL DEFAULT 0,
    last_error varchar(500) DEFAULT NULL,
    -- When a worker took it to read: see Claim.
    claimed_at datetime DEFAULT NULL,
    -- How many posts it made this hour, and when that hour began.
    hour_posts int unsigned NOT NULL DEFAULT 0,
    hour_began_at datetime DEFAULT NULL,
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL,
    PRIMARY KEY (node_id),
    UNIQUE KEY uq_feed_hash (feed_hash),
    KEY state_next_read_at (state, next_read_at),
    KEY domain_id (domain_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE IF NOT EXISTS channel_feed_items (
    channel_id bigint unsigned NOT NULL,
    -- The item's id, or its address when it has none, hashed.
    item_key char(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- The article it became. NULL for an item marked seen and not posted:
    -- what the feed held when the channel was made, or what waits for the
    -- next hour.
    node_id bigint unsigned DEFAULT NULL,
    -- A hash of its title and its excerpt, so that a changed item changes
    -- its post.
    content_hash char(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- seen (never to be posted), waiting (to be posted, held back by the
    -- hourly cap) or posted.
    state varchar(16) NOT NULL,
    created_at datetime NOT NULL,
    updated_at datetime NOT NULL,
    PRIMARY KEY (channel_id, item_key),
    KEY node_id (node_id),
    KEY channel_state (channel_id, state)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- --------------------------------------------------------

-- One name for timestamps: a date with a time ends in `_at`.
--
-- Last, on purpose. Everything above was written against the names the PHP
-- application used and still reads them, so the renaming is done once the
-- rest of the upgrade has finished. Not guarded: this file runs once, top to
-- bottom, against a database it has just built.
ALTER TABLE nodes RENAME COLUMN `created_on` TO `created_at`;
ALTER TABLE nodes RENAME COLUMN `modified_on` TO `updated_at`;
ALTER TABLE nodes RENAME COLUMN `last_visit_date` TO `last_visited_at`;
ALTER TABLE nodes RENAME COLUMN `start_date` TO `starts_at`;
ALTER TABLE nodes RENAME COLUMN `end_date` TO `ends_at`;
ALTER TABLE edges RENAME COLUMN `created_on` TO `created_at`;
ALTER TABLE edges RENAME COLUMN `modified_on` TO `updated_at`;
ALTER TABLE edges RENAME COLUMN `start_date` TO `starts_at`;
ALTER TABLE edges RENAME COLUMN `end_date` TO `ends_at`;
ALTER TABLE notifications RENAME COLUMN `created_on` TO `created_at`;
ALTER TABLE notifications RENAME COLUMN `modified_on` TO `updated_at`;
ALTER TABLE auth_logs RENAME COLUMN `created_on` TO `created_at`;
ALTER TABLE node_deletion_logs RENAME COLUMN `created_on` TO `created_at`;
ALTER TABLE tokens RENAME COLUMN `start_time` TO `started_at`;

ALTER TABLE nodes RENAME INDEX `start_date` TO `starts_at`;
ALTER TABLE nodes RENAME INDEX `end_date` TO `ends_at`;
ALTER TABLE nodes RENAME INDEX `type_modifed_on` TO `type_updated_at`;
ALTER TABLE nodes RENAME INDEX `type_created_on` TO `type_created_at`;
ALTER TABLE nodes RENAME INDEX `idx_nodes_created_on` TO `idx_nodes_created_at`;
ALTER TABLE edges RENAME INDEX `start_date` TO `starts_at`;
ALTER TABLE edges RENAME INDEX `end_date` TO `ends_at`;
ALTER TABLE notifications RENAME INDEX `created_on` TO `created_at`;
ALTER TABLE notifications RENAME INDEX `modified_on` TO `updated_at`;
ALTER TABLE auth_logs RENAME INDEX `idx_auth_logs_created_on` TO `idx_auth_logs_created_at`;
ALTER TABLE auth_logs RENAME INDEX `idx_auth_logs_created_by_client_id_created_on` TO `idx_auth_logs_created_by_client_id_created_at`;
ALTER TABLE node_deletion_logs RENAME INDEX `idx_node_deletion_logs_created_on` TO `idx_node_deletion_logs_created_at`;

-- Every node has a service by now, the PHP application's rows without one
-- repaired above, and a fresh schema says it must.
ALTER TABLE nodes MODIFY `service` varchar(255) NOT NULL;

-- --------------------------------------------------------

-- NULL only where it means something. A reference to another row is NULL
-- when there is none, never 0; a place is NULL when there is none, and 0,0
-- was written for none; a date is NULL when what it dates has not happened
-- or does not apply (an event's start and end, on an event only). Every
-- other column says what it holds: '' for no text, 0 for no count, false
-- for a switch not set. The PHP application left nearly everything
-- nullable, and the code read most of it through COALESCE.

-- nodes: the repairs first, while the columns still take what they hold.
UPDATE nodes SET parent_id = NULL WHERE parent_id = 0;
UPDATE nodes SET root_id = NULL WHERE root_id = 0;
UPDATE nodes SET quote_id = NULL WHERE quote_id = 0;
UPDATE nodes SET owner_id = NULL WHERE owner_id = 0;
UPDATE nodes SET created_by = NULL WHERE created_by = 0;
UPDATE nodes SET modified_by = NULL WHERE modified_by = 0;
UPDATE nodes SET geo_latitude = NULL, geo_longitude = NULL
WHERE (geo_latitude = 0 AND geo_longitude = 0) OR geo_latitude IS NULL OR geo_longitude IS NULL;
UPDATE nodes SET starts_at = NULL, ends_at = NULL WHERE type <> 'node.actor.actor-service.event.v1';
UPDATE nodes SET updated_at = created_at WHERE updated_at IS NULL;

-- What is NULL now takes what the column will say instead.
UPDATE nodes SET
    `name` = COALESCE(`name`, ''),
    `alias` = COALESCE(`alias`, ''),
    `body` = COALESCE(`body`, ''),
    `meta` = COALESCE(`meta`, ''),
    `features` = COALESCE(`features`, ''),
    `owner_type` = COALESCE(`owner_type`, ''),
    `parent_type` = COALESCE(`parent_type`, ''),
    `comment_status` = COALESCE(`comment_status`, 0),
    `comment_count` = COALESCE(`comment_count`, 0),
    `follower_count` = COALESCE(`follower_count`, 0),
    `leader_count` = COALESCE(`leader_count`, 0),
    `subscriber_count` = COALESCE(`subscriber_count`, 0),
    `vote_up_count` = COALESCE(`vote_up_count`, 0),
    `allow_follow_request` = COALESCE(`allow_follow_request`, 0),
    `reply_access` = COALESCE(`reply_access`, ''),
    `quote_policy` = COALESCE(`quote_policy`, ''),
    `website_url` = COALESCE(`website_url`, ''),
    `person_type` = COALESCE(`person_type`, ''),
    `person_pronouns` = COALESCE(`person_pronouns`, ''),
    `geo_address` = COALESCE(`geo_address`, ''),
    `geo_city` = COALESCE(`geo_city`, ''),
    `geo_state_province` = COALESCE(`geo_state_province`, ''),
    `geo_country` = COALESCE(`geo_country`, ''),
    `geo_postalcode` = COALESCE(`geo_postalcode`, ''),
    `filename` = COALESCE(`filename`, ''),
    `avatar_filename` = COALESCE(`avatar_filename`, ''),
    `cover_filename` = COALESCE(`cover_filename`, ''),
    `mimetype` = COALESCE(`mimetype`, ''),
    `language` = COALESCE(`language`, '');

ALTER TABLE nodes
    MODIFY `name` varchar(255) NOT NULL DEFAULT '',
    MODIFY `alias` varchar(255) NOT NULL DEFAULT '',
    MODIFY `body` mediumtext NOT NULL DEFAULT (''),
    MODIFY `meta` mediumtext NOT NULL DEFAULT (''),
    MODIFY `features` mediumtext NOT NULL DEFAULT (''),
    MODIFY `owner_type` varchar(255) NOT NULL DEFAULT '',
    MODIFY `parent_type` varchar(255) NOT NULL DEFAULT '',
    MODIFY `comment_status` tinyint(1) NOT NULL DEFAULT 0,
    MODIFY `comment_count` int unsigned NOT NULL DEFAULT 0,
    MODIFY `follower_count` int unsigned NOT NULL DEFAULT 0,
    MODIFY `leader_count` int unsigned NOT NULL DEFAULT 0,
    MODIFY `subscriber_count` int unsigned NOT NULL DEFAULT 0,
    MODIFY `vote_up_count` int unsigned NOT NULL DEFAULT 0,
    MODIFY `allow_follow_request` tinyint unsigned NOT NULL DEFAULT 0,
    MODIFY `reply_access` varchar(64) NOT NULL DEFAULT '',
    MODIFY `quote_policy` varchar(16) NOT NULL DEFAULT '',
    MODIFY `website_url` varchar(255) NOT NULL DEFAULT '',
    MODIFY `person_type` varchar(50) NOT NULL DEFAULT '',
    MODIFY `person_pronouns` varchar(50) NOT NULL DEFAULT '',
    MODIFY `geo_address` varchar(255) NOT NULL DEFAULT '',
    MODIFY `geo_city` varchar(50) NOT NULL DEFAULT '',
    MODIFY `geo_state_province` varchar(50) NOT NULL DEFAULT '',
    MODIFY `geo_country` varchar(30) NOT NULL DEFAULT '',
    MODIFY `geo_postalcode` varchar(15) NOT NULL DEFAULT '',
    MODIFY `filename` varchar(255) NOT NULL DEFAULT '',
    MODIFY `avatar_filename` varchar(255) NOT NULL DEFAULT '',
    MODIFY `cover_filename` varchar(255) NOT NULL DEFAULT '',
    MODIFY `mimetype` varchar(100) NOT NULL DEFAULT '',
    MODIFY `language` varchar(50) NOT NULL DEFAULT '',
    MODIFY `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    MODIFY `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP;

-- edges
UPDATE edges SET created_by = NULL WHERE created_by = 0;
UPDATE edges SET modified_by = NULL WHERE modified_by = 0;
UPDATE edges SET created_at = COALESCE(updated_at, created_at) WHERE created_at IS NULL;
UPDATE edges AS edge
JOIN nodes AS a ON a.id = edge.node_a_id
JOIN nodes AS b ON b.id = edge.node_b_id
SET edge.created_at = GREATEST(a.created_at, b.created_at)
WHERE edge.created_at IS NULL;
UPDATE edges SET created_at = NOW() WHERE created_at IS NULL;
UPDATE edges SET updated_at = created_at WHERE updated_at IS NULL;

-- What is NULL now takes what the column will say instead.
UPDATE edges SET
    `meta` = COALESCE(`meta`, ''),
    `ordering` = COALESCE(`ordering`, 0);

ALTER TABLE edges
    MODIFY `meta` mediumtext NOT NULL DEFAULT (''),
    MODIFY `ordering` int unsigned NOT NULL DEFAULT 0,
    MODIFY `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    MODIFY `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP;

-- notifications
UPDATE notifications SET updated_at = created_at WHERE updated_at IS NULL;
UPDATE notifications SET subject_id = NULL WHERE subject_id = 0;
UPDATE notifications SET object_id = NULL WHERE object_id = 0;
UPDATE notifications SET target_id = NULL WHERE target_id = 0;
UPDATE notifications SET comment_id = NULL WHERE comment_id = 0;

-- What is NULL now takes what the column will say instead.
UPDATE notifications SET
    `subject_type` = COALESCE(`subject_type`, ''),
    `object_type` = COALESCE(`object_type`, ''),
    `target_type` = COALESCE(`target_type`, ''),
    `meta` = COALESCE(`meta`, '');

ALTER TABLE notifications
    MODIFY `recipient_id` bigint unsigned NOT NULL,
    MODIFY `subject_type` varchar(255) NOT NULL DEFAULT '',
    MODIFY `object_type` varchar(255) NOT NULL DEFAULT '',
    MODIFY `target_type` varchar(255) NOT NULL DEFAULT '',
    MODIFY `meta` mediumtext NOT NULL DEFAULT (''),
    MODIFY `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    MODIFY `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP;

-- auth_logs and node_deletion_logs: what a sign-in or a deletion was is
-- always written, the empty string where nothing was known.
-- What is NULL now takes what the column will say instead.
UPDATE auth_logs SET
    `agent_device` = COALESCE(`agent_device`, 'bot'),
    `agent_name` = COALESCE(`agent_name`, ''),
    `agent_os` = COALESCE(`agent_os`, ''),
    `ip` = COALESCE(`ip`, ''),
    `city` = COALESCE(`city`, ''),
    `country` = COALESCE(`country`, '');

ALTER TABLE auth_logs
    MODIFY `agent_device` varchar(50) NOT NULL DEFAULT 'bot',
    MODIFY `agent_name` varchar(255) NOT NULL DEFAULT '',
    MODIFY `agent_os` varchar(255) NOT NULL DEFAULT '',
    MODIFY `ip` varchar(255) NOT NULL DEFAULT '',
    MODIFY `city` varchar(255) NOT NULL DEFAULT '',
    MODIFY `country` varchar(255) NOT NULL DEFAULT '',
    MODIFY `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP;

-- What is NULL now takes what the column will say instead.
UPDATE node_deletion_logs SET
    `node_alias` = COALESCE(`node_alias`, ''),
    `node_type` = COALESCE(`node_type`, '');

ALTER TABLE node_deletion_logs
    MODIFY `node_alias` varchar(255) NOT NULL DEFAULT '',
    MODIFY `node_type` varchar(255) NOT NULL DEFAULT '';

-- Text that is NULL only to say it is empty says so with ''. NULL stays
-- on email (unique: no two accounts share one) and on the queues'
-- dedupe_key (unique, and NULL for a delivery that may be repeated).

UPDATE abuse_cases SET
    `decision_action` = COALESCE(`decision_action`, ''),
    `decision_note` = COALESCE(`decision_note`, '');
ALTER TABLE abuse_cases
    MODIFY `decision_action` varchar(16) NOT NULL DEFAULT '',
    MODIFY `decision_note` text NOT NULL DEFAULT ('');

UPDATE activitypub_deliveries SET
    `last_error` = COALESCE(`last_error`, '');
ALTER TABLE activitypub_deliveries
    MODIFY `last_error` varchar(500) NOT NULL DEFAULT '';

UPDATE atproto_writes SET
    `last_error` = COALESCE(`last_error`, '');
ALTER TABLE atproto_writes
    MODIFY `last_error` varchar(500) NOT NULL DEFAULT '';

UPDATE auth_accounts SET
    `password` = COALESCE(`password`, ''),
    `totp_secret` = COALESCE(`totp_secret`, ''),
    `totp_recovery_codes` = COALESCE(`totp_recovery_codes`, ''),
    `tos_accepted_version` = COALESCE(`tos_accepted_version`, ''),
    `tos_accepted_ip` = COALESCE(`tos_accepted_ip`, ''),
    `tos_accepted_user_agent` = COALESCE(`tos_accepted_user_agent`, ''),
    `tos_accepted_os` = COALESCE(`tos_accepted_os`, ''),
    `pp_accepted_version` = COALESCE(`pp_accepted_version`, ''),
    `pp_accepted_ip` = COALESCE(`pp_accepted_ip`, ''),
    `pp_accepted_user_agent` = COALESCE(`pp_accepted_user_agent`, ''),
    `pp_accepted_os` = COALESCE(`pp_accepted_os`, '');
ALTER TABLE auth_accounts
    MODIFY `password` varchar(255) NOT NULL DEFAULT '',
    MODIFY `totp_secret` varchar(255) NOT NULL DEFAULT '',
    MODIFY `totp_recovery_codes` mediumtext NOT NULL DEFAULT (''),
    MODIFY `tos_accepted_version` varchar(20) NOT NULL DEFAULT '',
    MODIFY `tos_accepted_ip` varchar(45) NOT NULL DEFAULT '',
    MODIFY `tos_accepted_user_agent` varchar(255) NOT NULL DEFAULT '',
    MODIFY `tos_accepted_os` varchar(100) NOT NULL DEFAULT '',
    MODIFY `pp_accepted_version` varchar(20) NOT NULL DEFAULT '',
    MODIFY `pp_accepted_ip` varchar(45) NOT NULL DEFAULT '',
    MODIFY `pp_accepted_user_agent` varchar(255) NOT NULL DEFAULT '',
    MODIFY `pp_accepted_os` varchar(100) NOT NULL DEFAULT '';

UPDATE oauth_authorizations SET
    `scopes` = COALESCE(`scopes`, ''),
    `code_challenge` = COALESCE(`code_challenge`, ''),
    `code_challenge_method` = COALESCE(`code_challenge_method`, ''),
    `nonce` = COALESCE(`nonce`, '');
ALTER TABLE oauth_authorizations
    MODIFY `scopes` text NOT NULL DEFAULT (''),
    MODIFY `code_challenge` varchar(128) NOT NULL DEFAULT '',
    MODIFY `code_challenge_method` varchar(10) NOT NULL DEFAULT '',
    MODIFY `nonce` varchar(255) NOT NULL DEFAULT '';

UPDATE oauth_refresh_tokens SET
    `scopes` = COALESCE(`scopes`, '');
ALTER TABLE oauth_refresh_tokens
    MODIFY `scopes` text NOT NULL DEFAULT ('');

UPDATE oauth_signing_keys SET
    `private_key` = COALESCE(`private_key`, '');
ALTER TABLE oauth_signing_keys
    MODIFY `private_key` text NOT NULL DEFAULT ('');

UPDATE signup_requests SET
    `name` = COALESCE(`name`, ''),
    `body` = COALESCE(`body`, ''),
    `website_url` = COALESCE(`website_url`, ''),
    `decision_note` = COALESCE(`decision_note`, ''),
    `created_ip` = COALESCE(`created_ip`, ''),
    `created_user_agent` = COALESCE(`created_user_agent`, '');
ALTER TABLE signup_requests
    MODIFY `name` varchar(100) NOT NULL DEFAULT '',
    MODIFY `body` text NOT NULL DEFAULT (''),
    MODIFY `website_url` varchar(255) NOT NULL DEFAULT '',
    MODIFY `decision_note` varchar(255) NOT NULL DEFAULT '',
    MODIFY `created_ip` varchar(45) NOT NULL DEFAULT '',
    MODIFY `created_user_agent` varchar(255) NOT NULL DEFAULT '';

UPDATE site_actions SET
    `detail` = COALESCE(`detail`, '');
ALTER TABLE site_actions
    MODIFY `detail` text NOT NULL DEFAULT ('');

UPDATE tokens SET
    `new_email` = COALESCE(`new_email`, ''),
    `code_hash` = COALESCE(`code_hash`, ''),
    `channel` = COALESCE(`channel`, '');
ALTER TABLE tokens
    MODIFY `new_email` varchar(255) NOT NULL DEFAULT '',
    MODIFY `code_hash` varchar(64) NOT NULL DEFAULT '',
    MODIFY `channel` varchar(16) NOT NULL DEFAULT '';

UPDATE verified_domains SET
    `method` = COALESCE(`method`, '');
ALTER TABLE verified_domains
    MODIFY `method` varchar(8) NOT NULL DEFAULT '';

UPDATE video_uploads SET
    `body` = COALESCE(`body`, '');
ALTER TABLE video_uploads
    MODIFY `body` text NOT NULL DEFAULT ('');

UPDATE channel_feeds SET
    `etag` = COALESCE(`etag`, ''),
    `last_modified` = COALESCE(`last_modified`, ''),
    `hub_url` = COALESCE(`hub_url`, ''),
    `last_error` = COALESCE(`last_error`, '');
ALTER TABLE channel_feeds
    MODIFY `etag` varchar(255) NOT NULL DEFAULT '',
    MODIFY `last_modified` varchar(64) NOT NULL DEFAULT '',
    MODIFY `hub_url` varchar(2000) NOT NULL DEFAULT '',
    MODIFY `last_error` varchar(500) NOT NULL DEFAULT '';

-- --------------------------------------------------------
-- Changes made after the migrations were folded in (roadmap row 27), each
-- also a migration in migrations/.

-- 20261019120000_notifications_one_of_each: one notification for one thing
-- (roadmap row 96). The table is empty here: the PHP site's notifications
-- are not carried over.
ALTER TABLE notifications
    MODIFY `comment_id` bigint unsigned DEFAULT NULL,
    DROP COLUMN `meta`,
    DROP INDEX `recipient_id`,
    ADD KEY `recipient_unread` (`recipient_id`, `is_read`),
    ADD KEY `recipient_created` (`recipient_id`, `created_at`),
    ADD UNIQUE KEY `one_of_each` (`recipient_id`, `type`,
        (IFNULL(`subject_id`, 0)), (IFNULL(`object_id`, 0)),
        (IFNULL(`target_id`, 0)), (IFNULL(`comment_id`, 0)));

-- 20261019180000_notifications_read_at: when a notification was read, in
-- place of whether (roadmap row 97). The table is empty here.
ALTER TABLE notifications
    ADD COLUMN `read_at` datetime DEFAULT NULL AFTER `updated_at`,
    DROP INDEX `recipient_unread`,
    DROP COLUMN `is_read`,
    ADD KEY `recipient_unread` (`recipient_id`, `read_at`),
    ADD KEY `read_at` (`read_at`);

-- 20261122000002_notifications_off: what a person has turned off being told
-- about (roadmap row 97).
CREATE TABLE notifications_off (
    `recipient_id` bigint unsigned NOT NULL,
    `topic` varchar(32) NOT NULL,
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`recipient_id`, `topic`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261122000004_profile_rules: a group's and an event's rules, and who
-- agreed to which version (roadmap row 102, part 5).
CREATE TABLE profile_rules (
    `profile_id` bigint unsigned NOT NULL,
    `position` tinyint unsigned NOT NULL,
    `title` varchar(100) NOT NULL,
    `body` varchar(300) NOT NULL DEFAULT '',
    PRIMARY KEY (`profile_id`, `position`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE profile_rule_versions (
    `profile_id` bigint unsigned NOT NULL,
    `version` int unsigned NOT NULL DEFAULT 0,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`profile_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE profile_rule_agreements (
    `person_id` bigint unsigned NOT NULL,
    `profile_id` bigint unsigned NOT NULL,
    `version` int unsigned NOT NULL,
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`person_id`, `profile_id`),
    KEY `profile_id` (`profile_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261122000005_signup_requests_rules: the version of the site's rules a
-- sign-up request agreed to (roadmap row 102, part 2b).
ALTER TABLE signup_requests
    ADD COLUMN `rules_accepted_version` varchar(20) NOT NULL DEFAULT '' AFTER `created_user_agent`;

-- 20261122000006_abuse_reports_rule: the rule a report says was broken, and
-- whose rule it is (roadmap row 102, part 6).
ALTER TABLE abuse_reports
    ADD COLUMN `rule_title` varchar(100) NOT NULL DEFAULT '' AFTER `details`,
    ADD COLUMN `rule_profile_id` bigint unsigned NOT NULL DEFAULT 0 AFTER `rule_title`,
    ADD KEY `idx_abuse_reports_rule_profile` (`rule_profile_id`, `case_id`);

-- 20261122000007_tags_are_public: every location and hashtag is for
-- everybody.
UPDATE nodes
   SET access = 'public'
 WHERE type IN ('node.tag.location-service.location.v1', 'node.tag.hashtag-service.hashtag.v1')
   AND (access IS NULL OR access = '');

-- person_domain_blocks (20261122000020_person_domain_blocks): the servers a person blocked for themselves (roadmap row 152): nothing
-- from them, or from a server under them, is shown to that person, and no
-- follow crosses between them.
CREATE TABLE IF NOT EXISTS person_domain_blocks (
    `person_id` bigint unsigned NOT NULL,
    -- The server's domain, lowercase, without a scheme or a port.
    `domain` varchar(255) NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`, `domain`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261205000004_signup_floods: sign-ups when many come at once (roadmap
-- row 190 of anahita-web, phase 2).

-- The network a request came from, /24 or /64, which a flood shares: what
-- the queue counts and narrows by. Why an open server sent it to approval:
-- 'cap', 'away', 'domain' or 'address'; '' in approval mode.
ALTER TABLE signup_requests
    ADD COLUMN `network` varchar(49) NOT NULL DEFAULT '' AFTER `created_ip`,
    ADD COLUMN `queued_because` varchar(20) NOT NULL DEFAULT '' AFTER `rules_accepted_version`,
    ADD KEY `network_created_at` (`network`, `created_at`);

-- The requests already there, from IPv4: their /24.
UPDATE signup_requests
SET network = CONCAT(SUBSTRING_INDEX(created_ip, '.', 3), '.0/24')
WHERE created_ip LIKE '%.%.%.%' AND created_ip NOT LIKE '%:%';

-- How many accounts the open form made each day (UTC), for SIGNUP_DAILY_MAX.
CREATE TABLE IF NOT EXISTS signup_days (
    `counted_on` date NOT NULL,
    `accounts` int unsigned NOT NULL DEFAULT 0,
    PRIMARY KEY (`counted_on`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- When the administrators were last told of each thing, so that each
-- email goes once however many copies of auth-service run: 'queue' (the
-- queue has people in it) and 'cap' (the day's accounts were made).
CREATE TABLE IF NOT EXISTS signup_notices (
    `kind` varchar(20) NOT NULL,
    `sent_at` datetime NOT NULL,
    PRIMARY KEY (`kind`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261205000005_report_forwarding: reports sent to other servers, and
-- from them (roadmap row 177 of anahita-web).

-- A report from another server has no person behind it: reporter_id is 0
-- and reporter_server is the server's name. One report a server a case, as
-- one a person: the unique key takes both. A report sent on, to the
-- reported thing's own server or to Bluesky, says where and when.
ALTER TABLE abuse_reports
    ADD COLUMN `reporter_server` varchar(255) NOT NULL DEFAULT '' AFTER `reporter_id`,
    ADD COLUMN `forwarded_to` varchar(255) NOT NULL DEFAULT '' AFTER `rule_profile_id`,
    ADD COLUMN `forwarded_at` datetime DEFAULT NULL AFTER `forwarded_to`,
    DROP KEY `idx_abuse_reports_case_reporter`,
    ADD UNIQUE KEY `idx_abuse_reports_case_reporter` (`case_id`, `reporter_id`, `reporter_server`);

-- 20261205000006_verified_domains: verified domains (roadmap row 63 of
-- anahita-web). The domain a profile proved, in punycode; verified says
-- there is one. A mark kept from the PHP application, with no domain
-- behind it, comes off.
ALTER TABLE nodes
    ADD COLUMN `verified_domain` varchar(253) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL DEFAULT '' AFTER `verified`;
UPDATE nodes
SET verified = 0
WHERE verified = 1
  AND uri IS NULL;

-- 20261211000003_search_alias_index: a full-text index on handles, so that
-- search finds one by any part of it without reading every node. With no
-- stopwords, which the index keeps: its ngram parser cuts a handle into
-- pieces of two letters, and one that is a stopword ("is") would be left
-- out.
SET SESSION innodb_ft_enable_stopword = OFF;
ALTER TABLE nodes
    ADD FULLTEXT KEY `ft_alias` (`alias`) WITH PARSER ngram;
SET SESSION innodb_ft_enable_stopword = ON;

-- 20261213000004_edges_type_created_at: the edges of one type made since a
-- time, newest first, which trending reads.
CREATE INDEX idx_edges_type_created_at ON edges (type, created_at);

-- 20261216000001_nodes_owner_pinned_created: a profile's posts in the order
-- its page shows them, pinned first, then the newest, so the page stops at
-- the page; it takes owner_pinned's place.
ALTER TABLE nodes
    DROP INDEX owner_pinned,
    ADD INDEX owner_pinned_created (owner_id, pinned, pinned_at, created_at);

-- 20261216000002_nodes_type_alias: a node found by its alias and its type,
-- a hashtag by its name or a profile by its handle, without reading every
-- node of the type.
ALTER TABLE nodes
    ADD INDEX type_alias (type, alias);

-- 20261216000003_atproto_sent_edited_at: when a post written to Bluesky
-- from here was changed there, once, in its first five minutes.
ALTER TABLE atproto_sent
    ADD COLUMN `edited_at` datetime NULL AFTER `created_at`;

-- 20261216000004_curation_recordings: the recorded timelines, each
-- gathered again while it records.
CREATE TABLE IF NOT EXISTS curation_recordings (
    `timeline_id` bigint unsigned NOT NULL,
    -- Who made it: its posts are gathered as they may see them.
    `maker_id` bigint unsigned NOT NULL,
    -- Its terms, a custom feed's definition (feeds.md).
    `definition` json NOT NULL,
    -- Its window: from its start, until its end or, with none, now.
    `start_at` datetime NOT NULL,
    `end_at` datetime NULL,
    -- How many days each Record runs.
    `days` smallint unsigned NOT NULL,
    -- 'hourly' or 'daily'.
    `every` varchar(8) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    -- The run under way, and its next gathering; NULL while stopped.
    `run_starts_at` datetime NULL,
    `run_ends_at` datetime NULL,
    `next_at` datetime NULL,
    -- The posts gathered into it so far, so that one taken out stays out.
    `gathered` json NOT NULL,
    -- Whether its draft is published when a run ends by itself.
    `publish_when_done` tinyint(1) NOT NULL DEFAULT '0',
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`timeline_id`),
    KEY `next_at` (`next_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261216000005_atproto_sent_parts: the parts after a post, of a note
-- too long for one post on Bluesky, written there as a thread of its own.
ALTER TABLE atproto_sent
    ADD COLUMN `part` tinyint unsigned NOT NULL DEFAULT '0' AFTER `local_id`,
    DROP INDEX `uq_kind_person_local`,
    ADD UNIQUE KEY `uq_kind_person_local_part` (`kind`, `person_id`, `local_id`, `part`);

-- 20261216000006_atproto_sent_parts_dropped: a long note is no longer sent
-- to Bluesky as a thread of its own; its parts are forgotten.
DELETE FROM atproto_sent
WHERE part > 0;
ALTER TABLE atproto_sent
    DROP INDEX `uq_kind_person_local_part`,
    ADD UNIQUE KEY `uq_kind_person_local` (`kind`, `person_id`, `local_id`),
    DROP COLUMN `part`;

-- 20261224000001_moderation_log: the moderation log. The PHP site kept
-- none, so it starts empty.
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

-- 20261224000002_held_posts: posts an administrator deleted, kept until
-- the time to appeal ends. The PHP site had none.
CREATE TABLE held_posts (
    -- A post or a reply turned off, and each node under it.
    `node_id` bigint unsigned NOT NULL,
    -- The post the administrator deleted, which took this one with it:
    -- the same as node_id for that post.
    `hold_id` bigint unsigned NOT NULL,
    -- The decision, in moderation_log.
    `log_id` bigint unsigned DEFAULT NULL,
    -- Until when it can be appealed (APPEAL_DAYS); the sweeper deletes it
    -- after.
    `appeal_ends_at` datetime NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`node_id`),
    KEY `idx_held_posts_hold` (`hold_id`),
    KEY `idx_held_posts_appeal_ends_at` (`appeal_ends_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261224000003_appeals: appeals of moderation decisions. The PHP site
-- had none.
CREATE TABLE appeals (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The decision, in moderation_log. Unique: one appeal for each.
    `log_id` bigint unsigned NOT NULL,
    -- Who appealed: the person it was about, or an admin of the group or
    -- event it was about.
    `person_id` bigint unsigned NOT NULL,
    -- Their words.
    `text` varchar(1000) NOT NULL,
    -- 'open', 'accepted' or 'rejected'.
    `status` varchar(16) NOT NULL DEFAULT 'open',
    -- The answer, once an administrator gives one.
    `decided_by` bigint unsigned DEFAULT NULL,
    `decided_at` datetime DEFAULT NULL,
    `note` text NOT NULL DEFAULT (''),
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_appeals_log` (`log_id`),
    KEY `idx_appeals_status_created_at` (`status`, `created_at`),
    KEY `idx_appeals_person` (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261224000004_group_removals: posts a group's admins removed, for
-- telling their authors. The PHP site had none.
CREATE TABLE group_removals (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The post or the reply removed; gone once it is purged.
    `node_id` bigint unsigned NOT NULL,
    -- The group, or the event, it was removed from.
    `group_id` bigint unsigned NOT NULL,
    -- Who wrote it, who is told.
    `author_id` bigint unsigned NOT NULL,
    -- Who removed it: an admin here, or the group itself, from elsewhere.
    `removed_by` bigint unsigned NOT NULL,
    -- Its opening words, as the moderation log names a post.
    `target_name` varchar(255) NOT NULL DEFAULT '',
    -- Why, as a group of another server said it (its Delete's summary).
    `reason` varchar(1000) NOT NULL DEFAULT '',
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_group_removals_created_at` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261225000001_messages, 20261225000005_chats, 20261225000006_chat_avatar
-- and 20261225000007_chat_group: direct messages. The PHP site had none.
-- Chats: a group in waiting, of two people or a few, on one network
-- (plans/done/direct-messages.md, Part 3). Kept here, apart from the graph,
-- until one becomes a group.
CREATE TABLE chats (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The network it is on, never both (docs/messages.md):
    -- 'activitypub', here and the fediverse, or 'atproto', Bluesky.
    `network` varchar(16) NOT NULL DEFAULT 'activitypub',
    -- 1 for a chat of two, begun with one other person: nobody is added
    -- to it, and writing to that person again opens it.
    `direct` tinyint(1) NOT NULL DEFAULT 0,
    -- Its name, given by an admin; '' for none. Never for a chat of two.
    `name` varchar(100) NOT NULL DEFAULT '',
    -- Its photo's stored name, '' for none: its sizes are stored under
    -- assets/v1/message-service/chats/{id}/, seen by its followers alone.
    `avatar_filename` varchar(64) NOT NULL DEFAULT '',
    -- Its own key, which seals its messages, itself sealed under the
    -- server's key (CRYPT_BACKEND). Deleted with the chat, which leaves
    -- its messages unreadable, but for backups taken before.
    `sealed_key` varchar(512) NOT NULL,
    -- Which server key sealed it (anahita-libs/crypt.Version), so that it
    -- can be sealed again under a new one.
    `key_version` varchar(128) NOT NULL,
    -- Who began it.
    `started_by` bigint unsigned NOT NULL,
    -- Its invite link's code; NULL when there is none. Whoever opens the
    -- link asks to join, and an admin accepts them, so the code alone
    -- opens nothing; kept as it is, so that admins can share it again.
    -- Made again, the old one stops working.
    `invite_code` varchar(32) DEFAULT NULL,
    -- The admin who made it.
    `invite_by` bigint unsigned DEFAULT NULL,
    -- Becoming a group (plans/done/direct-messages.md, Part 3, item 17): the
    -- admin who asked, when, and whether its messages are kept, as a
    -- topic, or deleted. NULL when nobody asked, or it was stopped.
    `group_asked_by` bigint unsigned DEFAULT NULL,
    `group_asked_at` datetime DEFAULT NULL,
    `group_keep` tinyint(1) NOT NULL DEFAULT 0,
    -- Its timer, in seconds: a message sent while it is set goes that
    -- long after it was sent (roadmap row 132 of anahita-web); 0 for off.
    -- Never on Bluesky.
    `vanish_after` int unsigned NOT NULL DEFAULT 0,
    -- Its newest message, for the list of chats and what is unread.
    `last_message_id` bigint unsigned NOT NULL DEFAULT 0,
    `last_message_at` datetime DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_chats_key_version` (`key_version`),
    UNIQUE KEY `idx_chats_invite` (`invite_code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- A chat's followers, and where each stands in it.
CREATE TABLE chat_followers (
    `chat_id` bigint unsigned NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    -- 'admin' or 'follower'.
    `role` varchar(16) NOT NULL DEFAULT 'follower',
    -- 1 for somebody on another server (roadmap row 123, phase 2): a
    -- chat with one in it has each message sent to them, and one with
    -- nobody here left in it is deleted.
    `remote` tinyint(1) NOT NULL DEFAULT 0,
    -- 'accepted', 'request' (waiting for them to accept), 'asking'
    -- (asked to join by its invite link, waiting for an admin),
    -- 'declined', 'left' or 'removed' (by an admin).
    `state` varchar(16) NOT NULL,
    -- 1 when they took their own messages out of what is kept as the chat
    -- becomes a group.
    `kept_out` tinyint(1) NOT NULL DEFAULT 0,
    -- The newest message they have read: theirs alone, never shown to
    -- the others.
    `last_read_id` bigint unsigned NOT NULL DEFAULT 0,
    `joined_at` datetime NOT NULL,
    PRIMARY KEY (`chat_id`, `person_id`),
    KEY `idx_chat_followers_person_state` (`person_id`, `state`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The messages, each sealed with its chat's key and bound to its chat
-- and its author.
CREATE TABLE messages (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `chat_id` bigint unsigned NOT NULL,
    `author_id` bigint unsigned NOT NULL,
    -- What seals the body: 'chat', its chat's key. An encrypted chat's
    -- would be 'mls' (plans/done/direct-messages.md, Part 5), beside it, with
    -- nothing to migrate.
    `seal` varchar(16) NOT NULL DEFAULT 'chat',
    -- Its words and the post it shares, if any, sealed.
    `body` blob NOT NULL,
    `created_at` datetime NOT NULL,
    -- When it goes, by its chat's timer when it was sent or arrived; NULL
    -- for never. Past it, it is shown to nobody, and the sweep deletes it.
    `vanish_at` datetime DEFAULT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_messages_chat` (`chat_id`, `id`),
    KEY `idx_messages_author` (`author_id`),
    KEY `idx_messages_vanish` (`vanish_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Messages somebody removed from their own view of a chat: somebody
-- else's, from an account they did not want to hear from. The others
-- still see them. Deleted with the message, the chat, or the person.
CREATE TABLE message_removals (
    `person_id` bigint unsigned NOT NULL,
    `message_id` bigint unsigned NOT NULL,
    `chat_id` bigint unsigned NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`, `message_id`),
    KEY `idx_message_removals_message` (`message_id`),
    KEY `idx_message_removals_chat` (`chat_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- What each person reacted to a message with: one emoji each, sealed
-- with the chat's key and bound to the chat, the message and the person.
-- Another replaces it. Deleted with the message, the chat, or the person.
CREATE TABLE message_reactions (
    `message_id` bigint unsigned NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    `chat_id` bigint unsigned NOT NULL,
    `body` varbinary(255) NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`message_id`, `person_id`),
    KEY `idx_message_reactions_chat` (`chat_id`),
    KEY `idx_message_reactions_person` (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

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

-- The voice notes in messages (roadmap row 256 of anahita-web): one M4A
-- each, sealed with its chat's key and stored under
-- assets/v1/message-service/voice-notes/{chat id}/, never in the clear.
-- Added to a chat first, it names its message once that is sent; one
-- never sent, or whose message or chat is gone, is swept, file and row.
-- Its length and waveform are here, so that the player is drawn before
-- the sound arrives.
CREATE TABLE message_voice_notes (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `chat_id` bigint unsigned NOT NULL,
    `message_id` bigint unsigned DEFAULT NULL,
    `added_by` bigint unsigned NOT NULL,
    `name` varchar(64) NOT NULL,
    -- Its length in milliseconds.
    `duration_ms` int unsigned NOT NULL,
    -- Its waveform: 48 numbers from 0 to 255, as JSON.
    `peaks` varchar(255) NOT NULL,
    -- The address other servers fetch it at, given when it is sent to
    -- them; empty until then.
    `token` varchar(64) DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `idx_message_voice_notes_token` (`token`),
    KEY `idx_message_voice_notes_chat` (`chat_id`),
    KEY `idx_message_voice_notes_message` (`message_id`),
    KEY `idx_message_voice_notes_created` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Who may message each person; a person with no row has the default,
-- people they follow.
CREATE TABLE message_settings (
    `person_id` bigint unsigned NOT NULL,
    -- 'following', 'following_followers', 'anyone' or 'nobody'.
    `allow` varchar(24) NOT NULL,
    -- Whether their messages go in the downloads of the others in their
    -- conversations: not unless they say so.
    `in_downloads` tinyint(1) NOT NULL DEFAULT 0,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261226000003_messages_fediverse: each message's ActivityPub id, both
-- ways, and the conversation a chat is known by on other servers
-- (roadmap row 123, phase 2).
CREATE TABLE activitypub_messages (
    `message_id` bigint unsigned NOT NULL,
    `chat_id` bigint unsigned NOT NULL,
    `uri` varchar(512) NOT NULL,
    `sent_to` json DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`message_id`),
    UNIQUE KEY `idx_activitypub_messages_uri` (`uri`),
    KEY `idx_activitypub_messages_chat` (`chat_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE activitypub_chats (
    `chat_id` bigint unsigned NOT NULL,
    `context` varchar(512) NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`chat_id`),
    KEY `idx_activitypub_chats_context` (`context`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261226000004_activitypub_servers: whether another server keeps
-- messages encrypted, as its NodeInfo says (roadmap row 123, phase 2).
CREATE TABLE activitypub_servers (
    `domain` varchar(255) NOT NULL,
    `encrypted_at_rest` tinyint(1) NOT NULL DEFAULT 0,
    `next_check_at` datetime NOT NULL,
    PRIMARY KEY (`domain`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The messages a person reports, and the five before them, sealed in the
-- report (anahita-web row 123).
ALTER TABLE abuse_reports
    ADD COLUMN `messages` mediumtext NULL AFTER `created_ip`;

-- 20261226000006_search_alias_index_again: the full-text index on handles
-- made again with no stopwords, for the columns added to nodes above
-- rebuilt it with them, and left out every piece with an "a" or an "i".
SET SESSION innodb_ft_enable_stopword = OFF;
ALTER TABLE nodes
    DROP KEY `ft_alias`;
ALTER TABLE nodes
    ADD FULLTEXT KEY `ft_alias` (`alias`) WITH PARSER ngram;
SET SESSION innodb_ft_enable_stopword = ON;

-- 20261226000007_atproto_chats: chats on Bluesky, and how far each
-- account's have been read.
-- Each chat on Bluesky kept here: its chat in message-service, and
-- Bluesky's name for it (anahita-web roadmap row 123, phase 5).
CREATE TABLE IF NOT EXISTS atproto_chats (
    `chat_id` bigint unsigned NOT NULL,
    `convo_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`chat_id`),
    UNIQUE KEY `uq_atproto_chats_convo` (`convo_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Each message of a Bluesky chat kept here, by Bluesky's name for it:
-- claimed before it is sent to message-service, so that two people here
-- in one chat do not bring it twice, and its message there once it is
-- kept (0 until then, or when it was not taken).
CREATE TABLE IF NOT EXISTS atproto_chat_messages (
    `convo_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `bsky_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `message_id` bigint unsigned NOT NULL DEFAULT 0,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`convo_id`, `bsky_id`),
    KEY `idx_atproto_chat_messages_message` (`message_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- How far each connected account's chats have been read: where its log
-- of what changed in them was left, whether their recent past was
-- brought in, when they are read next, and when the person last had
-- Messages open here, which reads them sooner.
CREATE TABLE IF NOT EXISTS atproto_chat_logs (
    `person_id` bigint unsigned NOT NULL,
    `log_cursor` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
    `imported` tinyint(1) NOT NULL DEFAULT 0,
    `next_at` datetime NOT NULL,
    `looked_at` datetime DEFAULT NULL,
    PRIMARY KEY (`person_id`),
    KEY `idx_atproto_chat_logs_next` (`next_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- 20261226000008_messages_reactions_fediverse: the ActivityPub id of each
-- person's reaction to a message, both ways (roadmap row 123).
CREATE TABLE IF NOT EXISTS activitypub_message_reactions (
    `message_id` bigint unsigned NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    `uri` varchar(512) NOT NULL,
    `sent_to` json DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`message_id`, `person_id`),
    UNIQUE KEY `idx_activitypub_message_reactions_uri` (`uri`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
