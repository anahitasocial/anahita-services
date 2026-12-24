# A moderation log (item 232)

Raised by the user on 2026-12-20, since FediDB shows Anahita's moderation
audit log as "partly" and Mastodon's and Pixelfed's as "yes": one list of
what administrators do, kept for good and read in the app. Planned on
2026-12-24, and done the same day: [Moderation log](../../moderation-log.md).
Roadmap row 232 of anahita-web; appeals (row 158) are built on it.

## Status

| Item | What | Status |
| --- | --- | --- |
| 1 | The table, the writer, and what is known already | ✅ |
| 2 | Accounts, profiles and posts recorded | ✅ |
| 3 | Sign-ups, invites, OAuth and reports recorded | ✅ |
| 4 | Servers recorded | ✅ |
| 5 | Read: `GET /moderation-log` | ✅ |
| 6 | Web: the Log tab under Administration | ✅ |
| 7 | Docs | ✅ |

## What there is

All services share one database (`anahita`), each opening it with
`anahita-libs/data/db.go`. Administrators are both account types,
`administrator` and `super-administrator` (`Viewer.IsAdmin`).

| Record | Holds | Missing |
| --- | --- | --- |
| `node_deletion_logs` | A profile scheduled for deletion, restored, archived, turned off and on, its account type changed, removed as spam, purged: the node, its alias, who, the action. Written by graph-grpc-service and auth-service | Posts; anything not a profile; a list endpoint |
| `site_actions` | Everything public made for members only (`made-public-registered`), by whom, with counts | A list endpoint |
| `abuse_cases` | A case's decision, `decided_by`, `decided_at` | Reopening wipes the decision: the earlier one is lost |
| `signup_requests` | `decided_by`, `decided_at` | |
| `created_by` columns | Sign-up rules, invites, refused and allowed servers, refused accounts | Removals and changes leave nothing; `oauth_clients.created_by` is never written |

Nothing is recorded of: a post deleted or given a content warning by an
administrator; a profile featured; a group's or an event's rules set, or
one of its admins removed, by an administrator of the server; OAuth
clients and signing keys; a hashtag or a location deleted; an entry of
somebody's sign-in history deleted. The server's own rules are not edited
in the app: they are the operator's file (`site.json`).

No service lists any of these records; reading them takes SQL.

## How it works

### 1. The table, the writer, and what is known already

1. `moderation_log`, kept for good (the user, 2026-12-24):

   | Column | Holds |
   | --- | --- |
   | `id` | |
   | `actor_id` | The administrator who did it; 0 for the server itself |
   | `action` | A short fixed word, `post-deleted`, `server-limited`: a varchar, so a new one is a code change, not an ALTER |
   | `target_type` | What it was done to: a node's type, or `server`, `refused-account`, `account-rule`, `invite`, `oauth-client`, `signing-key`, `case`, `signup-request`, `sign-in-entry`, `site` |
   | `target_id` | Its id, when it has one |
   | `target_name` | Its name at the time: a handle, a domain, a post's opening words. The thing may be gone later |
   | `subject_id` | The person it was about: a post's author, the profile itself. For appeals (row 158), which list a person's decisions |
   | `details` | JSON: a reason, a severity, a case's decision, counts |
   | `created_at` | |

   Indexes: `created_at`, (`actor_id`, `created_at`), (`action`,
   `created_at`), `subject_id`.

2. `anahita-libs/moderation`: `Log(db, Entry)`, called by each service
   once the change has succeeded, with the database it has. A failure to
   write is logged, and does not undo the change.

3. A migration copies in what is known: `node_deletion_logs` rows done by
   an administrator to a profile they neither made nor administer,
   `site_actions`, decided `abuse_cases` and decided `signup_requests`. `node_deletion_logs` and
   `site_actions` stay as they are, for what reads them.

### 2. Accounts, profiles and posts recorded

What an administrator does to what is not their own:

| Where | Actions |
| --- | --- |
| A person, a group, an event or a channel (actor-service, graph-grpc-service) | `profile-deleted`, `profile-restored`, `profile-archived`, `profile-disabled`, `profile-enabled`, `purge-requested`, `profile-purged`, `removed-as-spam`, `account-type-changed`, `profile-featured`, `profile-unfeatured`, `rules-set`, `admin-removed` |
| A post (text-, photo-, video- and curation-service, through anahita-libs' handlers) | `post-deleted`, `warning-set`, `warning-removed` |
| A hashtag, a location | `hashtag-deleted`, `location-deleted` |

A profile's own deletion, archiving or restoring, and a group's admin
acting in their own group, are not moderation and are not recorded.

Built in graph-grpc-service, which has the database and every request's
viewer (`graph/moderated`): an entry when the viewer is an administrator,
and the profile is not theirs, not made by them, and not one they are an
admin of, nor the post on one. Hashtags and locations are nobody's.
`NodeDeleteRequest` carries the viewer for them. `profile-purged` is
written by the sweeper when the purge is done, only after a
`purge-requested` or `removed-as-spam` entry. `account-type-changed` has
`from` and `to` in `details`; `rules-set` how many rules; `admin-removed`
the admin's id and handle; the warnings their kind.

### 3. Sign-ups, invites, OAuth and reports recorded

| Where | Actions |
| --- | --- |
| auth-service | `signup-approved`, `signup-declined`, `domain-rule-set`, `domain-rule-removed`, `address-rule-added`, `address-rule-removed`, `invite-sent`, `invite-withdrawn`, `oauth-client-added`, `oauth-client-edited`, `oauth-client-deleted`, `oauth-secret-rotated`, `signing-key-changed`, `sign-in-entry-deleted`, `made-public-registered` |
| abuse-report-service | `case-decided`, with the decision in `details`; `case-reopened`, with the decision it undid, which reopening no longer loses |

Each service writes through its repositories (`ModerationLog`). Only an
administrator's invitations are recorded, and never the address they
went to: the log is kept for good, and the address is somebody's who has
no profile here. A sign-in entry is named by its device, not where it
was. An account type is recorded once, by graph-grpc-service, which
makes the change.

### 4. Servers recorded

activitypub-service: `server-refused`, `server-limited`,
`server-unrefused`, `servers-imported` (one entry, with how many),
`server-allowed`, `server-unallowed`, `allow-only-changed`,
`account-refused`, `account-unrefused`.

A server is named by its domain (`target_type` `server`); an account by
its handle (`refused-account`), with its network and address in
`details`. A limit or a refusal keeps its reason.

### 5. Read: `GET /moderation-log`

In auth-service, beside the other routes of Administration. For every
administrator, the whole log, each other's actions included (the user,
2026-12-24): newest first, `start` and `limit`, and two filters:

1. `actor_id`: who did it. `GET /moderation-log/actors` lists the
   administrators who appear in it.
2. `kind`: a group of actions, Profiles, Posts, Reports, Sign-ups,
   Servers or Server, so that the select is short ("account" is for
   signing in).
3. `subject_id`: what was done about one person, for a person's page in
   Administration later and for appeals (row 158).

Each entry: `action`, `kind`, `actor` (handle, name, photo, as now),
`target` (type, id, name, and `node` while it is there), `subject`
while it is there, `details`, `created_at`. An unknown `kind` is
answered `kind_unknown`. nginx sends `/moderation-log` to auth-service.

### 6. Web: the Log tab under Administration

`/admin/log`, the last tab, for every administrator (the user,
2026-12-24). One flat list with infinite scroll; each line says who did
what to what, and when, in one sentence: "Amos limited social.example".
Two selects above it: who, and the kind. What it was done to leads to
it while it is there; one gone is its name alone. Every action's
sentence in the five bases.

## Documentation

| Page | What changes |
| --- | --- |
| `docs/moderation-log.md` | New: what is recorded, the API, kept for good |
| `docs/abuse-reports.md` | Reopening keeps the decision it undid, in the log |
| `docs/permissions.md` | Who reads the log |
| `docs/features.md` | Moderation audit log: yes |
| `docs/api.md`, `docs/api/` | The two routes |
| `CHANGELOG.md` | Upgrading (the migration) and Added |
| anahita-web `docs/` | The Log tab |

## Settled

Settled with the user on 2026-12-24:

1. **Every administrator reads the whole log,** super administrators'
   actions included.
2. **Kept for good,** as `node_deletion_logs` is.
3. **The page is a tab under Administration** (`/admin/log`), not in
   Settings, which configures the server and is for super administrators.
