# Moderation log

[Documentation](README.md) › Moderation log

Stays on this server: the log is never sent.

The moderation log records what administrators do to what is not theirs:
a profile turned off, a post deleted, a report decided, a server limited.
Every administrator reads the whole of it, each other's actions included,
and it is kept for good. This page covers what is recorded, what each entry
holds, who reads it, and what the web app does.

The routes are in the API reference: [auth-service](api/index.html#auth-service).
The plan was [A moderation log](plans/done/moderation-log.md) (roadmap row
232).

## Contents

1. [What is recorded](#what-is-recorded)
2. [What is not](#what-is-not)
3. [An entry](#an-entry)
4. [Reading it](#reading-it)
5. [What the web app does](#what-the-web-app-does)
6. [Before it was built](#before-it-was-built)
7. [Where the code is](#where-the-code-is)

## What is recorded

Each action is a short fixed word, in one of six kinds. The kind is what the
log is narrowed by.

| Kind | Actions |
| --- | --- |
| `profiles` | `profile-deleted`, `profile-restored`, `profile-archived`, `profile-disabled`, `profile-enabled`, `purge-requested`, `profile-purged`, `removed-as-spam`, `account-type-changed`, `profile-featured`, `profile-unfeatured`, `rules-set`, `admin-removed`, `sign-in-entry-deleted` |
| `posts` | `post-deleted`, `warning-set`, `warning-removed`, `hashtag-deleted`, `location-deleted` |
| `reports` | `case-decided`, `case-reopened`, `appeal-accepted`, `appeal-rejected` |
| `signups` | `signup-approved`, `signup-declined`, `domain-rule-set`, `domain-rule-removed`, `address-rule-added`, `address-rule-removed`, `invite-sent`, `invite-withdrawn` |
| `servers` | `server-refused`, `server-limited`, `server-unrefused`, `servers-imported`, `server-allowed`, `server-unallowed`, `allow-only-changed`, `account-refused`, `account-unrefused` |
| `server` | `oauth-client-added`, `oauth-client-edited`, `oauth-client-deleted`, `oauth-secret-rotated`, `signing-key-changed`, `made-public-registered` |

Each service writes its own entries once the change has succeeded, with
`anahita-libs/moderation`:

| Service | Writes |
| --- | --- |
| graph-grpc-service | Profiles, posts, hashtags and locations, where the change is made. A purge done on request is written by the sweeper when it is done |
| auth-service | Sign-ups, sign-up rules, invitations, OAuth clients, signing keys, sign-ins ended, everything public made for members only |
| moderation-service | Report cases decided and reopened |
| activitypub-service | Servers and accounts from other servers |

A failure to write an entry is logged, and does not undo the change: the
change happened.

## What is not

1. **A profile's own actions.** A person deleting their own post, archiving
   their own group or restoring themselves is not moderation.
2. **A group's or an event's admins in their own profile.** An entry is
   written only when the one who acted is an administrator or super
   administrator of the server, and the profile is not theirs, not made by
   them and not one they are an admin of, nor the post on one. Hashtags and
   locations belong to nobody: deleting one is always recorded.
   When they remove what somebody else wrote, its author is told
   (`removed_by_group`, [Notifications](notifications.md)), naming the
   group; it is not appealed here. So is a group on another server's
   removal of a post made here, with its moderator's reason.
3. **Invitations sent by members.** Only an administrator's are recorded.
4. **The server's own rules,** which are the operator's file, `site.json`,
   not edited in the app.
5. **Private details kept for good.** An invitation's address is not kept,
   nor where a sign-in was: a sign-in is named by its device.

## An entry

| Field | Holds |
| --- | --- |
| `id` | |
| `actor_id` | The administrator who did it; 0 for the server itself |
| `action` | What was done, from the table above |
| `target_type` | What it was done to: a node's type, or `server`, `refused-account`, `account-rule`, `invite`, `oauth-client`, `signing-key`, `case`, `signup-request`, `sign-in-entry`, `site` |
| `target_id` | Its id, when it has one |
| `target_name` | Its name at the time, up to 120 characters: a handle, a domain, a post's title or opening words. What it names may be gone later |
| `subject_id` | The person it was about: the profile itself for a person, who made it for a group or a post, the owner of what was reported. For appeals (roadmap row 158) |
| `details` | JSON, or empty: a reason, a note, a case's decision, an account type `from` and `to`, counts. `reason` and `rule` are why the administrator said they did it ([Why](#why)) |
| `created_at` | When |

The table is `moderation_log`. Entries are kept for good, as
`node_deletion_logs` is, and nothing removes them. A purge leaves them, with
the name the profile had.

Reopening a report's case clears its decision from the case. The
`case-reopened` entry keeps the decision it undid: its status, its action,
its note and who decided it.

### Why

Deleting a post, giving a content warning, and turning off, deleting or
archiving a profile take why, in the request's body, when an administrator
does it to what is not theirs (roadmap row 158): `reason`, a few words up
to 1,000 characters, and `rule`, the rule it breaks, its title up to 100.
Both may be left out; one too long is answered 400, `reason_invalid`.
What is said is kept in the entry's `details`, and is what the person it
was about reads. Anybody else's is dropped.

### Who is told

The five decisions that can be appealed (`moderation.Appealable`):
`post-deleted`, `warning-set`, `profile-disabled`, `profile-deleted` and
`profile-archived`. Once one is logged, graph-grpc-service publishes
`moderation.decided.v1`: its object is the entry, its target what it was
done to, its subject the person it was about.

1. **Under the bell,** notification-service tells them by a `moderated`
   notification, with the reason and the rule, and not who decided
   ([Notifications](notifications.md)). A group's, an event's or a
   channel's decisions go to its admins. Nobody on another server is told.
2. **By email,** auth-service tells a person whose account was turned off,
   who can no longer read the bell: why, and that they may appeal by
   signing in. A person whose account was deleted, and a group's admins
   when it was deleted, get the deletion email with why in it, and the
   line on appealing in place of the one on restoring
   ([Account lifecycle](account-lifecycle.md#deleting-and-the-30-days)).
   The event of the deletion or the turning off carries the entry's id,
   `moderation_id`, that the email reads the reason from.

They appeal from the list of decisions about them
([Appeals](appeals.md)), and an administrator's answer is
logged and told them the same two ways. An account turned off or deleted
appeals on the sign-in page instead
([Appealing at sign-in](signing-in.md#appealing-at-sign-in)). In the web
app the list is Settings › Decisions, a person's, and a group's, an
event's or a channel's for its admins. Administrators answer them in
Administration › Reports, Show: Appeals.

### A post held

A post or a reply an administrator deletes, when it is not theirs nor in a
profile they are an admin of, is not deleted at once (roadmap row 158). It
is turned off, with everything under it, and kept in `held_posts` until the
time to appeal ends: `APPEAL_DAYS`, 20 unless said
([Configuration](configuration.md#appeals)).

1. **For everybody, it has gone.** A post turned off is in no list: feeds,
   a profile's posts, a hashtag's or a location's, search, bookmarks,
   threads, quotes and reposts; counts leave it out, and reading it is
   answered 404. Administrators can still read it, for its appeal.
2. **Other servers are told at once.** Each of its notes is said to be gone
   (`node.medium.*.*.deleted.v1`), so the fediverse and Bluesky are sent the
   Delete, as for any delete. An answered reply is held with the replies
   under it, which are hidden as long, and only it is said to be gone.
3. **Its files stay.** `MediumDelete` answers `held`, and photo-service,
   video-service and curation-service then keep the pictures, the video and
   the recordings; the file sweep leaves them, since their rows are there.
4. **The sweeper deletes it** once the time is over, and its appeal, if it
   has one, is answered, as the delete would have: a post with its thread, and an answered reply emptied, the replies
   under it shown again. Its files go with the next file sweep.
5. **An accepted appeal turns it on again,** with what it held, here only:
   on other servers it stays deleted
   ([Appeals](appeals.md)).

A post deleted by its author, or in a group by the group's admins, goes at
once, as before.

## Reading it

For administrators and super administrators, with the `actors:read` scope.
moderation-service answers; every service writes the log itself, through
`moderation.Log`.

| Endpoint | Does |
| --- | --- |
| `GET /moderation-log` | The log, newest first, 20 at a time (`start`, `limit`, at most 100). Narrowed by `actor_id`, who did it; `kind`, one of the six kinds; `subject_id`, who it was about. An unknown kind is answered 400, `kind_unknown` |
| `GET /moderation-log/actors` | The administrators who appear in it, the most recent first |

Each entry carries `action`, `kind`, `actor_id` and `actor` (the profile,
while it can be read), `target` (`type`, `id`, `name`, and `node` while it is
there), `subject_id` and `subject` (while the profile is there), `details`
and `created_at`. A `target.node` or a `subject` left out means it is gone:
it is named, and leads nowhere.

## What the web app does

**Administration › Log** (`/admin/log`), the last tab, for every
administrator. One flat list, read as it is scrolled, with two selects
above it: who did it, and the kind. Each entry is one sentence, "Amos
limited ceres.example", with when and what else was kept under it. What it
was done to is a link while it is there; a report's case opens in
Reports.

## Before it was built

The migration that adds the table (`20261224000001_moderation_log`) copies
in what was known already:

1. From `node_deletion_logs`, what an administrator did to a profile they
   neither made nor administered: deleted, restored, archived, turned off
   and on, removed as spam, purged, an account type changed.
2. From `site_actions`, everything public made for members only.
3. Every decided report case, with its decision.
4. Every decided sign-up request.

Posts deleted, warnings, featuring, servers, rules and invitations before
this was built were not recorded anywhere, and are not in the log.

## Where the code is

| What | Where |
| --- | --- |
| The writer, the actions and their kinds | `anahita-libs/moderation` |
| Who counts as moderating, for profiles and posts | `graph-grpc-service/moderated` |
| The decisions that can be appealed, and the event | `anahita-libs/moderation/appeals.go`; `moderatedBy` in `graph-grpc-service/cmd/server/handlers/actor.go` |
| A post held, and swept | `graph-grpc-service/cmd/server/handlers/medium_hold.go`, `graph-grpc-service/data/repositories/held_posts.go`, `graph-grpc-service/sweeper/held.go`; the table in `migration-job/migrations/20261224000002_held_posts.sql`; `APPEAL_DAYS` in `anahita-libs/constants/appeal_days.go` |
| Telling them | `notification-service/cmd/api/handlers/event_moderation_decided.go`, `notification-service/data/repositories/decisions.go`; the emails in `auth-service/cmd/api/notifiers/moderation.go` and `auth-service/messages/moderation.go` |
| The read routes | `moderation-service/cmd/api/handlers/moderation_log.go`, `moderation-service/data/repositories/moderation_log.go` |
| A person's standing, at sign-in | `auth-service/data/repositories/moderation_log.go` |
| The table | `migration-job/migrations/20261224000001_moderation_log.sql` |
