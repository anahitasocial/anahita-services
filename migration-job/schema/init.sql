-- The connection's character set, which is what an expression default such
-- as DEFAULT ('') is recorded in: the same whatever the client's own is.
SET NAMES utf8mb4;

-- With no stopwords, for the full-text index on handles below (ft_alias):
-- its ngram parser cuts a handle into pieces of two letters, and a piece
-- that is a stopword ("is", "an", "at") would be left out of the index, and
-- isabel not found by "isa". Kept with the index when it is made.
SET SESSION innodb_ft_enable_stopword = OFF;

-- --------------------------------------------------------

CREATE TABLE nodes (
  -- Not SERIAL. SERIAL expands to BIGINT UNSIGNED AUTO_INCREMENT UNIQUE, so
  -- every row carried a redundant unique index on `id` alongside the primary
  -- key, and every insert maintained both.
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  -- What the node is called when another server is told of it: random, so
  -- it says nothing of how many there are, and never changed. The database
  -- gives it, so nothing that adds a node can forget to.
  `uuid` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT (LOWER(CONCAT(HEX(RANDOM_BYTES(4)),'-',HEX(RANDOM_BYTES(2)),'-4',SUBSTR(HEX(RANDOM_BYTES(2)),2),'-',HEX(CONV(SUBSTR(HEX(RANDOM_BYTES(1)),1,1),16,10) & 3 | 8),SUBSTR(HEX(RANDOM_BYTES(2)),2),'-',HEX(RANDOM_BYTES(6))))),
  -- What the node is called where it lives, when that is another server:
  -- the address of an ActivityPub object, or an at:// URI. NULL on
  -- everything made here, which is what "made here" means.
  `uri` varchar(512) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  -- The server it came from, in lower case.
  `origin_domain` varchar(255) DEFAULT NULL,
  -- 128 for the same reason as edges: an ASCII identifier from a fixed
  -- grammar, longest 42 characters. It also carries five composite indexes,
  -- so the width is paid for five times over.
  `type` varchar(128) NOT NULL,
  `service` varchar(255) NOT NULL,
  `name` varchar(255) NOT NULL DEFAULT '',
  `alias` varchar(255) NOT NULL DEFAULT '',
  `body` mediumtext NOT NULL DEFAULT (''),
  `starts_at` datetime DEFAULT NULL,
  `ends_at` datetime DEFAULT NULL,
  `owner_type` varchar(255) NOT NULL DEFAULT '',
  `owner_id` bigint(11) unsigned DEFAULT NULL,
  `comment_status` tinyint(1) NOT NULL DEFAULT 0,
  -- Who may reply, as the post's author sets it. NULL when they have not
  -- said. See anahita-libs/constants/reply_access.go.
  `reply_access` varchar(64) NOT NULL DEFAULT '',
  -- Who may quote: on a post, that post; on a person, their posts when
  -- they say nothing. See anahita-libs/constants/quote_policy.go.
  `quote_policy` varchar(16) NOT NULL DEFAULT '',
  `comment_count` int unsigned NOT NULL DEFAULT 0,
  `repost_count` int(11) unsigned NOT NULL DEFAULT 0,
  `quote_count` int(11) unsigned NOT NULL DEFAULT 0,
  -- How many people cite it, each once, never itself (repositories/citations.go).
  `citation_count` int(11) unsigned NOT NULL DEFAULT 0,
  `enabled` tinyint(1) NOT NULL DEFAULT 0,
  -- Set by proving a domain alone (roadmap row 63 of anahita-web): the
  -- domain proved, in punycode, and that there is one.
  `verified` tinyint(1) NOT NULL DEFAULT 0,
  `verified_domain` varchar(253) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL DEFAULT '',
  `pinned` tinyint(1) NOT NULL DEFAULT 0,
  -- When it was pinned to the profile it is on. NULL when it is not.
  `pinned_at` datetime DEFAULT NULL,
  -- mediumtext, not text: CONVERT TO CHARACTER SET utf8mb4 promotes a text
  -- column to preserve its character capacity, so a database migrated by
  -- legacy/upgrade.sql ends up with mediumtext. Declared here so the two
  -- paths produce the same schema.
  `meta` mediumtext NOT NULL DEFAULT (''),
  -- One link on an actor profile. Replaces the channel/contact/phone trio that
  -- used to be read out of `meta`, none of which any Go request ever accepted.
  `website_url` varchar(255) NOT NULL DEFAULT '',
  `view_count` int(11) unsigned NOT NULL DEFAULT 0,
  `parent_id` bigint(11) unsigned DEFAULT NULL,
  `parent_type` varchar(255) NOT NULL DEFAULT '',
  -- The post at the top of the thread a reply belongs to. NULL on anything
  -- that is not a reply. Who may see a reply is decided by this post.
  `root_id` bigint(11) unsigned DEFAULT NULL,
  -- On a note that quotes a post: the post, and when that post's author
  -- took it out of the quote.
  `quote_id` bigint(11) unsigned DEFAULT NULL,
  `quote_detached_at` datetime DEFAULT NULL,
  `geo_latitude` float(10,6) DEFAULT NULL,
  `geo_longitude` float(10,6) DEFAULT NULL,
  `geo_address` varchar(255) NOT NULL DEFAULT '',
  `geo_city` varchar(50) NOT NULL DEFAULT '',
  `geo_state_province` varchar(50) NOT NULL DEFAULT '',
  `geo_country` varchar(30) NOT NULL DEFAULT '',
  `geo_postalcode` varchar(15) NOT NULL DEFAULT '',
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `created_by` bigint(11) unsigned DEFAULT NULL,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `modified_by` bigint(11) unsigned DEFAULT NULL,
  -- The file this node is: a photo post's photo. Never an actor's picture.
  `filename` varchar(255) NOT NULL DEFAULT '',
  -- The picture that stands for an actor. Only actors have one.
  `avatar_filename` varchar(255) NOT NULL DEFAULT '',
  -- Where each picture's subject is, "x,y", each from -1 to 1, as
  -- Mastodon's focalPoint (anahita-libs/focal); '' for the middle (roadmap
  -- row 136 of anahita-web).
  `avatar_focal_point` varchar(16) NOT NULL DEFAULT '',
  `cover_filename` varchar(255) NOT NULL DEFAULT '',
  `cover_focal_point` varchar(16) NOT NULL DEFAULT '',
  `follower_count` int unsigned NOT NULL DEFAULT 0,
  `leader_count` int unsigned NOT NULL DEFAULT 0,
  `allow_follow_request` tinyint unsigned NOT NULL DEFAULT 0,
  -- Whether what an actor reposts is also among its profile's posts.
  `show_reposts_on_profile` tinyint(1) NOT NULL DEFAULT 0,
  -- On a post that holds a file, whether whoever can see it may download
  -- it. On a person or a group, what their new posts start with.
  `allow_download` tinyint(1) NOT NULL DEFAULT 0,
  -- On a photo or video post, that it is in its author's media library
  -- only: read by its address, listed nowhere, announced to nobody.
  `library_only` tinyint(1) NOT NULL DEFAULT 0,
  -- On an article or a topic, that it is still being written: seen by its
  -- author alone, listed nowhere, announced to nobody.
  `draft` tinyint(1) NOT NULL DEFAULT 0,
  -- A post's content warning: its kind (adult, suggestive, graphic,
  -- nudity, other) or empty; the words of an Other warning; and whether a
  -- moderator gave it, which its author may then not take off.
  `warning` varchar(16) NOT NULL DEFAULT '',
  `warning_text` varchar(100) NOT NULL DEFAULT '',
  `warning_by_moderator` tinyint(1) NOT NULL DEFAULT 0,
  `subscriber_count` int unsigned NOT NULL DEFAULT 0,
  `vote_up_count` int unsigned NOT NULL DEFAULT 0,
  `mimetype` varchar(100) NOT NULL DEFAULT '',
  `language` varchar(50) NOT NULL DEFAULT '',
  `access` varchar(255) NOT NULL,
  -- Who may see its followers and whom it follows (roadmap row 151): an
  -- access level, or empty for whoever may see the profile.
  `graph_access` varchar(32) NOT NULL DEFAULT '',
  -- Whether search engines may index the profile and its posts (roadmap row
  -- 174): on for every profile, off for a person who signs up.
  `search_engines` tinyint(1) NOT NULL DEFAULT 1,
  -- Whether the profile chose to be discovered: listed on Explore and the
  -- People page (roadmap row 185 of anahita-web).
  `discoverable` tinyint(1) NOT NULL DEFAULT 0,
  -- A post from another server addressed to everybody only in `cc`,
  -- unlisted: left out of where posts are found for whoever does not
  -- follow its author (roadmap row 229 of anahita-web).
  `unlisted` tinyint(1) NOT NULL DEFAULT 0,
  -- Whether the person shares how their photos were taken: shown here
  -- and sent to other servers (roadmap row 192 of anahita-web). Off until
  -- they turn it on.
  `camera_details` tinyint(1) NOT NULL DEFAULT 0,
  -- The per-node-type optional feature set, as JSON. Named `features` because
  -- that is what the code selects; this file called it
  -- `enabled_optional_features`, which nothing has ever read.
  `features` mediumtext NOT NULL DEFAULT (''),
  -- When an actor was scheduled for deletion. NULL for everything that is not
  -- deleted, which is almost every row.
  --
  -- Deletion sets this and clears `enabled`; it does not remove anything. The
  -- account stops resolving at every login path immediately, and the sweeper
  -- purges the content after the grace period. Until then the person can sign
  -- in and restore, which the previous hard delete made impossible — there was
  -- no soft delete anywhere and no way back from a misclick.
  --
  -- Only actor nodes carry it. Content owned by a deleted actor stays as it is
  -- until the sweeper runs, so a restore brings the profile back whole.
  `deleted_at` datetime DEFAULT NULL,
  -- Set when the sweeper, or a super administrator, has reduced the actor to
  -- a tombstone. The purge queue is "deleted and not yet purged"; without this
  -- every tombstone would be read again on every run.
  `purged_at` datetime DEFAULT NULL,
  -- Permanent. The content stays readable at its URLs; what stops is being
  -- pushed at people who did not ask for it. Separate from `enabled` and
  -- `deleted_at` because each of the three maps to a different answer, and a
  -- single flag cannot give three.
  `archived_at` datetime DEFAULT NULL,
  -- Set when the installation features this actor, NULL otherwise. The
  -- accounts onboarding offers to follow. A timestamp rather than a flag so it
  -- is the order as well: most recently featured first.
  `featured_at` datetime DEFAULT NULL,
  -- Person identity. guest / registered / administrator / super-administrator.
  -- Named for the node rather than for auth: the graph owns the person, and
  -- unlike owner_type and parent_type this holds an authority level, not a node
  -- type string.
  `person_type` varchar(50) NOT NULL DEFAULT '',
  -- Free text, e.g. "she/her", "iel". Never an enum — an enum hard-codes
  -- English grammar and is meaningless in a language with no gendered
  -- third-person pronoun. Never used for logic; empty renders nothing.
  `person_pronouns` varchar(50) NOT NULL DEFAULT '',
  `last_visited_at` datetime DEFAULT NULL,
  -- The actor handle namespace.
  --
  -- alias alone cannot carry a unique index: article revisions share their
  -- article's slug, and a location, a photo-set and its photos share a place
  -- slug. MySQL has no partial indexes, so this is NULL for everything that is
  -- not an actor and a unique index permits any number of NULLs.
  --
  -- All actor types share one namespace because WebFinger resolves
  -- acct:name@domain to exactly one actor and has no type dimension — a person
  -- and a group with the same alias would make both unaddressable once this
  -- instance federates.
  --
  -- An event is an actor and is left out. It is not addressed by a handle:
  -- its address carries its id, and two events may well be called the same
  -- thing. Left in, a second "Birthday" could not be made, and an event
  -- named for a town would take that handle from the group that wants it.
  --
  -- The `actor:` prefix is redundant with one branch. It is there so a second
  -- namespace — hashtags, which are addressed by alias — is one CASE line
  -- rather than another column and another index.
  `unique_alias` varchar(300) GENERATED ALWAYS AS (
      CASE
          WHEN alias IS NULL OR alias = '' THEN NULL
          WHEN type = 'node.actor.actor-service.event.v1' THEN NULL
          WHEN type LIKE 'node.actor.%'    THEN CONCAT('actor:', alias)
          ELSE NULL
      END
  ) STORED,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_unique_alias` (`unique_alias`),
  UNIQUE KEY `uq_uuid` (`uuid`),
  UNIQUE KEY `uq_uri` (`uri`),
  KEY `person_type` (`person_type`),
  -- The sweeper's only query is "actors deleted before X", and it runs against
  -- a column that is NULL for practically every row.
  KEY `deleted_at` (`deleted_at`),
  KEY `purged_at` (`purged_at`),
  KEY `archived_at` (`archived_at`),
  KEY `featured_at` (`featured_at`),
  KEY `created_by` (`created_by`),
  KEY `modified_by` (`modified_by`),
  KEY `type` (`type`),
  KEY `service` (`service`),
  KEY `owner_id` (`owner_id`),
  KEY `owner_pinned_created` (`owner_id`,`pinned`,`pinned_at`,`created_at`),
  KEY `parent_id` (`parent_id`),
  KEY `root_id` (`root_id`),
  KEY `quote_id` (`quote_id`),
  KEY `starts_at` (`starts_at`),
  KEY `ends_at` (`ends_at`),
  KEY `type_enabled` (`type`,`enabled`),
  KEY `type_updated_at` (`type`,`updated_at`),
  KEY `type_created_at` (`type`,`created_at`),
  -- A hashtag by its name, a profile by its handle.
  KEY `type_alias` (`type`,`alias`),
  -- Search finds a handle by any part of it, as LIKE '%...%' would, without
  -- reading every node (roadmap row 73's release, 2026-12-11).
  FULLTEXT KEY `ft_alias` (`alias`) WITH PARSER ngram
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- --------------------------------------------------------

CREATE TABLE edges (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  -- 128, not 255. These are machine-generated ASCII identifiers from a fixed
  -- grammar — `edge.<family>.<name>.v1`, `node.<family>.<service>.<entity>.v1`
  -- — and the longest in the database is 42 characters.
  --
  -- The size is load-bearing, not cosmetic: uc_edge spans all three type
  -- columns, and at varchar(255) under utf8mb4 that key is 3*255*4 + 16 =
  -- 3076 bytes, four over InnoDB's 3072 limit. The table simply will not
  -- create. It fitted only while the schema was utf8 at three bytes a
  -- character.
  `type` varchar(128) NOT NULL,
  `node_a_id` bigint(11) unsigned NOT NULL,
  `node_a_type` varchar(128) NOT NULL,
  `node_b_id` bigint(11) unsigned NOT NULL,
  `node_b_type` varchar(128) NOT NULL,
  `meta` mediumtext NOT NULL DEFAULT (''),
  `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `created_by` bigint(11) unsigned DEFAULT NULL,
  `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `modified_by` bigint(11) unsigned DEFAULT NULL,
  -- Where an edge sits among its siblings, for the ones kept in an order
  -- somebody chose. Written with every edge, so it has to be here.
  `ordering` int unsigned NOT NULL DEFAULT 0,
  `starts_at` datetime DEFAULT NULL,
  `ends_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `type` (`type`),
  KEY `node_a_id` (`node_a_id`),
  KEY `node_b_id` (`node_b_id`),
  KEY `starts_at` (`starts_at`),
  KEY `ends_at` (`ends_at`),
  CONSTRAINT uc_edge UNIQUE(`type`,`node_a_id`,`node_a_type`,`node_b_id`,`node_b_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- --------------------------------------------------------

-- The auth half of a person: credentials, and what they agreed to.
--
-- Named auth_accounts rather than auth_credentials because it holds legal
-- consent as well as secrets, and "credentials" is the wrong label for a record
-- of what somebody agreed to. One table rather than two — it is 1:1 with the
-- node, so splitting would buy a join and nothing else.
--
-- The person half lives on `nodes`. Nothing here is identity: no name, no
-- alias, no person_type. email is here rather than on the node because
-- graphpb.Node is the universal payload returned to sixteen callers, and a
-- login identifier is one missing access check away from public.
CREATE TABLE auth_accounts (
    `node_id`               bigint unsigned NOT NULL,
    `email`                 varchar(255) DEFAULT NULL,
    `password` varchar(255) NOT NULL DEFAULT '',
    `totp_secret` varchar(255) NOT NULL DEFAULT '',
    `totp_enabled`          tinyint(1) NOT NULL DEFAULT 0,
    `totp_recovery_codes` mediumtext NOT NULL DEFAULT (''),
    `totp_last_verified_at` datetime DEFAULT NULL,

    -- When the address was confirmed. NULL means it has not been, and an
    -- unverified account cannot sign in.
    `email_verified_at`     datetime DEFAULT NULL,

    -- When the person went through onboarding — completed or skipped, either
    -- counts. NULL means they have not, and the web app sends a person with
    -- an incomplete profile there after the agreements. Set once: a profile
    -- that later becomes incomplete does not re-open it.
    `onboarded_at`          datetime DEFAULT NULL,

    -- Who invited this person, when an invitation is how they arrived —
    -- directly, or through an application a member vouched for. NULL for a
    -- self-serve signup. Kept here because the invitation token that also
    -- says so is consumed and swept, and onboarding shows the inviter first.
    `invited_by`            bigint unsigned DEFAULT NULL,

    -- Terms of Service acceptance. The version sits alongside the timestamp so
    -- a revision can re-prompt only those on an older one, and the
    -- ip/user_agent/os trio is what makes the record evidential rather than
    -- merely a boolean.
    --
    -- *_accepted_at defaults to NULL, not NOW(). A row that never accepted
    -- anything must not carry a timestamp, or (accepted=0, accepted_at=<a
    -- date>) is ambiguous and the audit trail cannot be read.
    `tos_accepted`            tinyint(1) NOT NULL DEFAULT 0,
    `tos_accepted_at`         datetime     DEFAULT NULL,
    `tos_accepted_version` varchar(20) NOT NULL DEFAULT '',
    `tos_accepted_ip` varchar(45) NOT NULL DEFAULT '',
    `tos_accepted_user_agent` varchar(255) NOT NULL DEFAULT '',
    `tos_accepted_os` varchar(100) NOT NULL DEFAULT '',

    -- Privacy Policy acceptance, same shape.
    `pp_accepted`             tinyint(1) NOT NULL DEFAULT 0,
    `pp_accepted_at`          datetime     DEFAULT NULL,
    `pp_accepted_version` varchar(20) NOT NULL DEFAULT '',
    `pp_accepted_ip` varchar(45) NOT NULL DEFAULT '',
    `pp_accepted_user_agent` varchar(255) NOT NULL DEFAULT '',
    `pp_accepted_os` varchar(100) NOT NULL DEFAULT '',

    -- The site's rules (site.json), agreed to by ticking each one, same
    -- shape (roadmap row 102).
    `rules_accepted`             tinyint(1) NOT NULL DEFAULT 0,
    `rules_accepted_at`          datetime     DEFAULT NULL,
    `rules_accepted_version` varchar(20) NOT NULL DEFAULT '',
    `rules_accepted_ip` varchar(45) NOT NULL DEFAULT '',
    `rules_accepted_user_agent` varchar(255) NOT NULL DEFAULT '',
    `rules_accepted_os` varchar(100) NOT NULL DEFAULT '',

    PRIMARY KEY (`node_id`),
    UNIQUE KEY `email` (`email`),
    -- Revising the terms means finding everyone still on an older version.
    KEY `tos_accepted_version` (`tos_accepted_version`),
    KEY `pp_accepted_version` (`pp_accepted_version`),
    KEY `rules_accepted_version` (`rules_accepted_version`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- --------------------------------------------------------

CREATE TABLE IF NOT EXISTS signup_requests (
    `id`       bigint unsigned NOT NULL AUTO_INCREMENT,
    `username` varchar(32)  NOT NULL,
    `email`    varchar(255) NOT NULL,
    `password` varchar(255) NOT NULL,

    -- What an administrator is deciding on. Required in this mode, because
    -- deciding on an email address alone is not deciding.
    `name` varchar(100) NOT NULL DEFAULT '',
    `body` text NOT NULL DEFAULT (''),
    `website_url` varchar(255) NOT NULL DEFAULT '',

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
    `decision_note` varchar(255) NOT NULL DEFAULT '',

    -- Where the request came from. The same evidential trio the consent
    -- columns carry, and for the same reason: a queue entry that cannot say
    -- where it came from is harder to moderate, and a spam wave is usually
    -- recognisable by its source long before its content.
    `created_ip` varchar(45) NOT NULL DEFAULT '',
    -- The network it came from, /24 or /64, which a flood shares: what the
    -- queue counts and narrows by (roadmap row 190).
    `network` varchar(49) NOT NULL DEFAULT '',
    `created_user_agent` varchar(255) NOT NULL DEFAULT '',
    -- The version of the site's rules it agreed to on the form, recorded on
    -- the account when it is approved (roadmap row 102).
    `rules_accepted_version` varchar(20) NOT NULL DEFAULT '',
    -- Why an open server sent it to approval: 'cap', 'away', 'domain' or
    -- 'address'; '' in approval mode, where everybody asks.
    `queued_because` varchar(20) NOT NULL DEFAULT '',

    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,

    PRIMARY KEY (`id`),
    UNIQUE KEY `email` (`email`),
    KEY `status` (`status`),
    KEY `username` (`username`),
    KEY `created_at` (`created_at`),
    KEY `network_created_at` (`network`, `created_at`)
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
-- --------------------------------------------------------

CREATE TABLE notifications (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `type` varchar(255) NOT NULL,
    `service` varchar(255) NOT NULL,
    `recipient_id` bigint unsigned NOT NULL,
    `subject_id` bigint(11) unsigned DEFAULT NULL,
    `subject_type` varchar(255) NOT NULL DEFAULT '',
    `object_id` bigint(11) unsigned DEFAULT NULL,
    `object_type` varchar(255) NOT NULL DEFAULT '',
    `target_id` bigint(11) unsigned DEFAULT NULL,
    `target_type` varchar(255) NOT NULL DEFAULT '',
    `comment_id` bigint unsigned DEFAULT NULL,
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- When it was read: NULL while it is unread. A read one is kept so many
    -- days after (NOTIFICATIONS_KEEP_DAYS).
    `read_at` datetime DEFAULT NULL,
    PRIMARY KEY (`id`),
    -- One notification for one thing: a repeated event makes no second row.
    -- A missing subject, object, target or reply is read as 0, since MySQL
    -- lets NULLs repeat in a unique key.
    UNIQUE KEY `one_of_each` (`recipient_id`, `type`,
        (IFNULL(`subject_id`, 0)), (IFNULL(`object_id`, 0)),
        (IFNULL(`target_id`, 0)), (IFNULL(`comment_id`, 0))),
    -- The unread count, and the list.
    KEY `recipient_unread` (`recipient_id`, `read_at`),
    KEY `recipient_created` (`recipient_id`, `created_at`),
    -- Read ones past keeping.
    KEY `read_at` (`read_at`),
    KEY `subject_id` (`subject_id`),
    KEY `subject_type` (`subject_type`),
    KEY `object_id` (`object_id`),
    KEY `object_type` (`object_type`),
    KEY `target_id` (`target_id`),
    KEY `target_type` (`target_type`),
    KEY `comment_id` (`comment_id`),
    KEY `created_at` (`created_at`),
    KEY `updated_at` (`updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- --------------------------------------------------------

-- What a person has turned off being told about: one row for each kind of
-- thing turned off (roadmap row 97). A notification of that kind is not made.
CREATE TABLE notifications_off (
    `recipient_id` bigint unsigned NOT NULL,
    `topic` varchar(32) NOT NULL,
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`recipient_id`, `topic`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- --------------------------------------------------------

-- A group's and an event's rules (roadmap row 102, part 5): ticked one by one
-- before following it or answering it, and again when they change. Written by
-- its administrators, at most ten; the version goes up with every change, and
-- what each person agreed to is kept beside it. The site's own rules are in
-- site.json, and agreed to in auth_accounts.rules_accepted_*.
CREATE TABLE profile_rules (
    `profile_id` bigint unsigned NOT NULL,
    `position` tinyint unsigned NOT NULL,
    `title` varchar(100) NOT NULL,
    `body` varchar(300) NOT NULL DEFAULT '',
    PRIMARY KEY (`profile_id`, `position`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- --------------------------------------------------------

CREATE TABLE profile_rule_versions (
    `profile_id` bigint unsigned NOT NULL,
    `version` int unsigned NOT NULL DEFAULT 0,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`profile_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- --------------------------------------------------------

CREATE TABLE profile_rule_agreements (
    `person_id` bigint unsigned NOT NULL,
    `profile_id` bigint unsigned NOT NULL,
    `version` int unsigned NOT NULL,
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`person_id`, `profile_id`),
    KEY `profile_id` (`profile_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
-- --------------------------------------------------------

CREATE TABLE auth_logs (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `created_by` BIGINT UNSIGNED NOT NULL,
    `agent_device` varchar(50) NOT NULL DEFAULT 'bot',
    `agent_os` varchar(255) NOT NULL DEFAULT '',
    `agent_name` varchar(255) NOT NULL DEFAULT '',
    `ip` varchar(255) NOT NULL DEFAULT '',
    `city` varchar(255) NOT NULL DEFAULT '',
    `country` varchar(255) NOT NULL DEFAULT '',
    `oauth_refresh_token_id` bigint(11) unsigned NOT NULL,
    `client_id` varchar(255) NOT NULL,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE INDEX idx_auth_logs_created_by ON auth_logs (created_by);
CREATE INDEX idx_auth_logs_created_at ON auth_logs (created_at);
CREATE INDEX idx_auth_logs_created_by_client_id_created_at ON auth_logs (created_by, client_id, created_at DESC);
CREATE INDEX idx_auth_logs_oauth_refresh_token_id ON auth_logs (oauth_refresh_token_id);

-- Deletion audit, for any node.
--
-- Deletion previously left no record at all: person-service published an event
-- nothing consumed, group-service published nothing, and the only trace was a
-- line in a container's stdout — gone with the next restart.
--
-- Keyed on node_id rather than on an actor, because nothing here is specific to
-- actors: a deleted photo, article or comment wants the same record for the
-- same reason. Actors are simply the first thing to write to it. `node_type`
-- carries the full type string, so one query answers "what happened to this
-- node" and another answers "what has been deleted in this service".
--
-- Deliberately OUTLIVES the node. After the sweeper runs, node_id points at a
-- tombstone rather than a profile — which is the point. An audit trail erased
-- along with its subject is not an audit trail. It holds no personal data
-- beyond the two ids and the alias.
CREATE TABLE node_deletion_logs (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- The node that was deleted.
    `node_id` bigint(11) unsigned NOT NULL,
    -- The alias at the time, kept because a tombstone can be scrubbed by a
    -- later erasure request and this is then the only record of what went.
    `node_alias` varchar(255) NOT NULL DEFAULT '',
    -- Full type string, e.g. node.actor.group-service.group.v1. Doubles as the
    -- service filter, so no separate column is needed for it.
    `node_type` varchar(255) NOT NULL DEFAULT '',
    -- Who asked. Equal to node_id for a self-service account deletion, and for
    -- the sweeper, which acts on a deadline rather than for a person.
    `deleted_by` bigint(11) unsigned NOT NULL,
    -- 'scheduled' when the grace period starts, 'purged' when the sweeper
    -- erases it, 'restored' when it is taken back. Up to three rows for one
    -- node is the normal, complete story. Kept a varchar rather than an ENUM so
    -- adding an action is a code change, not an ALTER on an audit table.
    `action` varchar(20) NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
CREATE INDEX idx_node_deletion_logs_node_id ON node_deletion_logs (node_id);
CREATE INDEX idx_node_deletion_logs_created_at ON node_deletion_logs (created_at);

-- The moderation log (roadmap row 232 of anahita-web): one record of what
-- administrators do, written by each service once a change has succeeded
-- (anahita-libs/moderation), kept for good and read by every
-- administrator. It outlives what it names: `target_name` is the name at
-- the time.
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

-- Posts an administrator deleted (anahita-web roadmap row 158): turned
-- off, with their threads, and kept until the time to appeal ends, when the
-- sweeper deletes them. An accepted appeal turns them on again.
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
    `detail` text NOT NULL DEFAULT (''),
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

-- Add indices

-- Composite indices for frequent relationship lookups
CREATE INDEX idx_edges_aid_type_bid ON edges (node_a_id, type, node_b_id);
CREATE INDEX idx_edges_bid_type_aid ON edges (node_b_id, type, node_a_id);

CREATE INDEX idx_nodes_access    ON nodes (access);
CREATE INDEX idx_nodes_created_at ON nodes (created_at);

CREATE INDEX idx_edges_lookup ON edges (node_a_id, node_b_id, type);
CREATE INDEX idx_nodes_feed   ON nodes (owner_id, type, created_at);
CREATE INDEX origin_domain    ON nodes (origin_domain);

-- Fast lookups by type + direction
CREATE INDEX idx_edges_type_nodea_nodeb  ON edges (type, node_a_id, node_b_id);
CREATE INDEX idx_edges_type_nodeb_nodea  ON edges (type, node_b_id, node_a_id);

-- The edges of one type made since a time: what trending reads.
CREATE INDEX idx_edges_type_created_at  ON edges (type, created_at);

-- --------------------------------------------------------
-- OAuth tables
-- --------------------------------------------------------

CREATE TABLE oauth_authorizations (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `code_hash` varchar(255) NOT NULL,
    `client_id` varchar(255) NOT NULL,
    `user_id` bigint(11) unsigned NOT NULL,
    `redirect_uri` text NOT NULL,
    `scopes` text NOT NULL DEFAULT (''),
    `code_challenge` varchar(128) NOT NULL DEFAULT '',
    `code_challenge_method` varchar(10) NOT NULL DEFAULT '',
    `nonce` varchar(255) NOT NULL DEFAULT '',
    `expires_at` datetime NOT NULL,
    -- Defaulted, not supplied by the insert. Under MySQL strict mode a
    -- NOT NULL column with no default and no value is error 1364, not a
    -- silent zero — every one of these rows is written without naming
    -- created_at.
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
    -- screen, and a third-party client must never be treated as ours
    -- regardless of how consent is configured.
    `first_party` tinyint(1) NOT NULL DEFAULT 0,
    `active` tinyint(1) NOT NULL DEFAULT 1,
    -- Defaulted because seeded first-party clients have no creating
    -- person — SeedDefaultClients runs at startup, before any request.
    `created_by` bigint(11) unsigned NOT NULL DEFAULT 0,
    -- created_at/updated_at rather than create_time/update_time: the
    -- repository selects created_at, and every other oauth_* table here
    -- already uses the _at suffix. Both defaulted — neither Add nor
    -- Edit supplies them, and under MySQL strict mode a NOT NULL column
    -- with no default is error 1364 rather than a silent zero.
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
    `scopes` text NOT NULL DEFAULT (''),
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
    `private_key` text NOT NULL DEFAULT (''),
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
--
-- created_by / updated_by are node ids (nodes.id), the same soft
-- reference auth_logs.created_by uses. No foreign key, matching the
-- rest of this schema.
CREATE TABLE tokens (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- Where the token is SENT. For an emailchange token that is the
    -- person's current address, not the one they are moving to: the
    -- current inbox is what has to approve the move, so a stolen session
    -- alone cannot repoint the account.
    `recipient_email` varchar(255) NOT NULL,
    -- The requested address, on emailchange tokens only; NULL on every
    -- other type. Separate from recipient_email precisely so the two
    -- cannot be confused — swapping them turns the confirmation flow
    -- from a control into a way to hand the account away.
    `new_email` varchar(255) NOT NULL DEFAULT '',
    -- 'passwordreset' or 'invite' (constants.TokenType*). A varchar
    -- rather than an ENUM so adding a token type is a code change, not
    -- an ALTER TABLE on a table that gets written on every reset.
    `type` varchar(50) NOT NULL,
    -- The token itself: 64 random bytes, hex-encoded. Indexed because
    -- ReadByBody is the lookup every reset/invite link performs.
    `body` varchar(255) NOT NULL,
    -- One-time codes only (constants.TokenTypeLoginOTP and its siblings); unused
    -- by every other type. code_hash is an HMAC of the six digits, never the
    -- digits: a plain hash of a six-digit value can be reversed by trying all
    -- million. code_attempts counts wrong submissions, in the database so that
    -- guesses arriving together cannot share one. channel is how the code was
    -- sent: 'email', and later 'sms'.
    `code_hash` varchar(64) NOT NULL DEFAULT '',
    `code_attempts` int(11) NOT NULL DEFAULT 0,
    `channel` varchar(16) NOT NULL DEFAULT '',
    -- Defaulted: Token.NewToken sets StartTime in Go but tokens.Add
    -- does not include it in the insert column list.
    `started_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    -- Lifetime in seconds from started_at. Expiry is computed in Go
    -- (Token.SetStatus) rather than stored, so changing the default
    -- does not require rewriting existing rows.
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
-- has enrolled — laptop Touch ID, phone, hardware key.
--
-- user_id is a node id (nodes.id), a soft reference like the rest of
-- this schema. Nothing cleans these rows up automatically, so person
-- deletion must call DeleteByPersonID explicitly: a recycled node id
-- would otherwise inherit a stranger's passkey.
CREATE TABLE webauthn_credentials (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    `user_id` bigint(11) unsigned NOT NULL,
    -- Raw authenticator-generated identifier, stored as bytes rather
    -- than base64url so the login lookup does not depend on encoding
    -- choices matching across library versions. VARBINARY(255) is the
    -- longest a credential ID can be per the WebAuthn spec, and unlike
    -- BLOB it can carry a UNIQUE index directly.
    `credential_id` varbinary(255) NOT NULL,
    -- COSE-encoded public key. The private key never leaves the device.
    `public_key` blob NOT NULL,
    `attestation_type` varchar(255) NOT NULL DEFAULT '',
    -- Authenticator model identifier. Not used for any security
    -- decision — it drives the name/icon shown in the passkey list.
    `aaguid` varbinary(16) DEFAULT NULL,
    -- Monotonic counter for clone detection. Synced platform
    -- authenticators (iCloud Keychain, Google Password Manager) always
    -- report 0, which is expected and not a fault.
    `sign_count` bigint(20) unsigned NOT NULL DEFAULT 0,
    `clone_warning` tinyint(1) NOT NULL DEFAULT 0,
    -- Transport hints ("internal", "hybrid", "usb", "nfc", "ble").
    -- JSON because MySQL has no array type; the Postgres original used
    -- TEXT[]. Read and written through entities.StringSlice.
    `transports` JSON NOT NULL,
    -- BE / BS flags: whether this passkey can sync to a cloud keychain,
    -- and whether it currently is. Together they tell the person
    -- whether the passkey survives losing the device.
    `backup_eligible` tinyint(1) NOT NULL DEFAULT 0,
    `backup_state` tinyint(1) NOT NULL DEFAULT 0,
    -- Person-supplied label. Required: three unlabelled passkeys is not
    -- a list anyone can safely revoke from.
    `nickname` varchar(255) NOT NULL,
    `last_used_at` datetime DEFAULT NULL,
    `created_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    `updated_at` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (`id`),
    -- A credential ID identifies exactly one enrolment, globally. This
    -- is the login lookup.
    UNIQUE KEY `idx_webauthn_credentials_credential_id` (`credential_id`),
    KEY `idx_webauthn_credentials_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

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
    `decision_action` varchar(16) NOT NULL DEFAULT '',
    `decision_note` text NOT NULL DEFAULT (''),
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
    -- reported. 0 for a report from another server, which is then named.
    `reporter_id` bigint unsigned NOT NULL,
    `reporter_server` varchar(255) NOT NULL DEFAULT '',
    -- A key from the installation's reasons file. Not checked against it
    -- here: a reason removed from the file must not orphan the reports that
    -- used it.
    `reason_key` varchar(64) NOT NULL,
    `details` varchar(1000) NOT NULL DEFAULT '',
    -- With reason_key "rule": the rule broken, its title as the reporter
    -- read it, and whose rule it is, 0 for the site's or the group or event
    -- the reported thing belongs to.
    `rule_title` varchar(100) NOT NULL DEFAULT '',
    `rule_profile_id` bigint unsigned NOT NULL DEFAULT 0,
    -- Sent on, at the reporter's choice: to the reported thing's own server,
    -- or to Bluesky (roadmap row 177).
    `forwarded_to` varchar(255) NOT NULL DEFAULT '',
    `forwarded_at` datetime DEFAULT NULL,
    `created_at` datetime NOT NULL,
    `updated_at` datetime NOT NULL,
    `created_ip` varchar(45) NOT NULL DEFAULT '',
    -- The messages reported, and the five before them, as JSON sealed
    -- under the server's key (anahita-web row 123); NULL for anything else.
    `messages` mediumtext NULL,
    PRIMARY KEY (`id`),
    -- One report per person, or per server, per case. Reporting again
    -- changes the reason and the details of the one they have.
    UNIQUE KEY `idx_abuse_reports_case_reporter` (`case_id`, `reporter_id`, `reporter_server`),
    KEY `idx_abuse_reports_reporter` (`reporter_id`, `created_at`),
    KEY `idx_abuse_reports_rule_profile` (`rule_profile_id`, `case_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Appeals (anahita-web roadmap row 158): somebody a decision in the
-- moderation log was about asks for it to be looked at again, once, and an
-- administrator accepts or rejects. Owned by moderation-service, kept for
-- good as cases are.
CREATE TABLE IF NOT EXISTS appeals (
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

-- A group's admins removing what somebody else wrote in it (anahita-web
-- roadmap row 158, item 9), here or as a group of another server: what its
-- author is told of, removed_by_group. Not the server's decision, so not in
-- moderation_log. Written by graph-grpc-service; a row goes once no
-- notification tells of it (notification-service, NOTIFICATIONS_KEEP_DAYS).
CREATE TABLE IF NOT EXISTS group_removals (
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

-- What somebody has chosen about being suggested profiles to follow, and
-- about being suggested to others. One row a person, and only once they have
-- changed something: no row is every choice at its default, which is yes.
--
-- Owned by recommendation-service. No foreign keys, like the rest of this
-- schema.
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
    `body` text NOT NULL DEFAULT (''),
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
    `last_error` varchar(500) NOT NULL DEFAULT '',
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
    -- 'pending' until it is accepted, then 'accepted'. For an answer to an
    -- event of another server, 'going' or 'maybe'.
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

-- Each message's ActivityPub id, both ways (roadmap row 123, phase 2): the
-- address here a message sent from here is known by, or the id a message
-- from elsewhere came with. Deleted with the message.
CREATE TABLE IF NOT EXISTS activitypub_messages (
    `message_id` bigint unsigned NOT NULL,
    `chat_id` bigint unsigned NOT NULL,
    `uri` varchar(512) NOT NULL,
    `sent_to` json DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`message_id`),
    UNIQUE KEY `idx_activitypub_messages_uri` (`uri`),
    KEY `idx_activitypub_messages_chat` (`chat_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The conversation a chat is known by on other servers: the one it began
-- with there, or the chat's own address here.
CREATE TABLE IF NOT EXISTS activitypub_chats (
    `chat_id` bigint unsigned NOT NULL,
    `context` varchar(512) NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`chat_id`),
    KEY `idx_activitypub_chats_context` (`context`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The ActivityPub id of each person's reaction to a message, both ways:
-- the Like sent from here, with who it went to, or the Like or EmojiReact
-- that came from elsewhere (roadmap row 123). Deleted with the message.
CREATE TABLE IF NOT EXISTS activitypub_message_reactions (
    `message_id` bigint unsigned NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    `uri` varchar(512) NOT NULL,
    `sent_to` json DEFAULT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`message_id`, `person_id`),
    UNIQUE KEY `idx_activitypub_message_reactions_uri` (`uri`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Whether another ActivityPub server keeps messages encrypted, as its
-- NodeInfo says (roadmap row 123, phase 2), read again each week.
CREATE TABLE IF NOT EXISTS activitypub_servers (
    `domain` varchar(255) NOT NULL,
    `encrypted_at_rest` tinyint(1) NOT NULL DEFAULT 0,
    `next_check_at` datetime NOT NULL,
    PRIMARY KEY (`domain`)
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

-- The servers a person blocked for themselves (roadmap row 152): nothing
-- from them, or from a server under them, is shown to that person, and no
-- follow crosses between them.
CREATE TABLE IF NOT EXISTS person_domain_blocks (
    `person_id` bigint unsigned NOT NULL,
    -- The server's domain, lowercase, without a scheme or a port.
    `domain` varchar(255) NOT NULL,
    `created_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`, `domain`)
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

CREATE TABLE IF NOT EXISTS atproto_sent (
    `id` bigint unsigned NOT NULL AUTO_INCREMENT,
    -- 'post' (a reply), 'like' or 'repost'; 'follow' or 'block'; 'event',
    -- an event's calendar record, or 'rsvp', an answer to one.
    `kind` varchar(16) NOT NULL,
    `person_id` bigint unsigned NOT NULL,
    -- What it is here: the reply's node, the node that was liked, or the
    -- repost's node.
    `local_id` bigint unsigned NOT NULL,
    -- The account it was written as, and the name it was written under.
    `did` varchar(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `rkey` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    `created_at` datetime NOT NULL,
    -- When a post written from here was changed there: once, in its first
    -- five minutes, as Bluesky allows (roadmap row 219).
    `edited_at` datetime NULL,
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
    `last_error` varchar(500) NOT NULL DEFAULT '',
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
    `method` varchar(8) NOT NULL DEFAULT '',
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
    `etag` varchar(255) NOT NULL DEFAULT '',
    `last_modified` varchar(64) NOT NULL DEFAULT '',
    -- The WebSub hub the feed names, and until when it sends to us. NULL
    -- while there is none.
    `hub_url` varchar(2000) NOT NULL DEFAULT '',
    hub_until datetime DEFAULT NULL,
    -- When the feed is next read, when it last was, and how often in a row
    -- it could not be: a feed that fails is asked less often.
    next_read_at datetime NOT NULL,
    read_at datetime DEFAULT NULL,
    failures int unsigned NOT NULL DEFAULT 0,
    `last_error` varchar(500) NOT NULL DEFAULT '',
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

-- The recorded timelines (anahita-web roadmap rows 206 and 220): each made
-- with terms, a start and, if its maker says, an end, and gathered again,
-- every hour or every day, while it records. Record runs it for its days,
-- Stop stops it; the row stays until the timeline goes.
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

-- Direct messages (anahita-web roadmap row 123, phase 1): chats, their
-- followers, their messages, and who may message whom. Owned by
-- message-service.
-- Chats: a group in waiting, of two people or a few, on one network
-- (plans/done/direct-messages.md, Part 3). Kept here, apart from the graph,
-- until one becomes a group.
CREATE TABLE IF NOT EXISTS chats (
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
CREATE TABLE IF NOT EXISTS chat_followers (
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
CREATE TABLE IF NOT EXISTS messages (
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
CREATE TABLE IF NOT EXISTS message_removals (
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
CREATE TABLE IF NOT EXISTS message_reactions (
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
CREATE TABLE IF NOT EXISTS message_photos (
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
CREATE TABLE IF NOT EXISTS message_voice_notes (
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
CREATE TABLE IF NOT EXISTS message_settings (
    `person_id` bigint unsigned NOT NULL,
    -- 'following', 'following_followers', 'anyone' or 'nobody'.
    `allow` varchar(24) NOT NULL,
    -- Whether their messages go in the downloads of the others in their
    -- conversations: not unless they say so.
    `in_downloads` tinyint(1) NOT NULL DEFAULT 0,
    `updated_at` datetime NOT NULL,
    PRIMARY KEY (`person_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
