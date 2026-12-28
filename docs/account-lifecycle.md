# Account lifecycle

[Documentation](README.md) › Account lifecycle

On the fediverse and Bluesky: what is deleted here is taken back from where it went.

What can happen to a person's account or a group: disabling, archiving,
deleting and purging. It covers who may do each, what each removes, and how a
super administrator clears out accounts nobody uses.

Its routes are in the API reference: [actor-service](api/index.html#actor-service) for a profile, and the accounts list in [auth-service](api/index.html#getAccounts).

## Contents

1. [The four states](#the-four-states)
2. [Deleting and the 30 days](#deleting-and-the-30-days)
3. [What a purge removes](#what-a-purge-removes)
4. [What a purge leaves](#what-a-purge-leaves)
5. [Purging now](#purging-now)
6. [Removing as spam](#removing-as-spam)
7. [The accounts list](#the-accounts-list)
8. [The sweeper](#the-sweeper)
9. [Groups left without an administrator](#groups-left-without-an-administrator)
10. [Where the code is](#where-the-code-is)

## The four states

| | What it does | Undone by | Who may |
| --- | --- | --- | --- |
| **Disable** | The account cannot be used or seen. Nothing is removed | Enabling it again | Administrators |
| **Archive** | The account stops being live: it cannot sign in or post, and it is no longer suggested to anybody. Everything it posted stays readable at the same addresses | Nothing. It is permanent, but for an accepted appeal of an administrator's archiving ([Appeals](appeals.md)) | The person themselves, a group's administrators, or a super administrator |
| **Delete** | The account disappears at once and is purged 30 days later | Restoring it within the 30 days | The person themselves, a group's administrators, or an administrator |
| **Purge** | Everything the account owned or wrote is removed for good | Nothing | Super administrators, or the 30 days running out |

Deleting, archiving and purging ask the person doing it to prove who they are
again first, with their password or a passkey.

Nobody can disable, archive, delete or purge the only super administrator. The
answer is 409, and says to make somebody else a super administrator first (see
[Account types](permissions.md#account-types)).

## Deleting and the 30 days

Thirty days unless the installation says otherwise, in `ACCOUNT_GRACE_DAYS`
([Account cleanup](configuration.md#account-cleanup)); the web app says the
server's number.

A deleted account is hidden immediately and its sessions are ended. Nothing it
owns is touched, so restoring it brings it back whole.

Hidden, except from those with an edge to it (2026-10-18): its
followers and its administrators still find it in their lists of who they
follow and what they look after, and on its profile, labelled **Scheduled for
deletion** with the days left, so an administrator can get back to it and
restore it. Super administrators see every one: in those lists too, and all
together, soonest first, on the **Scheduled for deletion** tab of the web
app's administration (`GET /accounts?state=deleted` for each kind: `person`,
`group`, `event`, `channel`). Anybody else no longer finds it. Once purged it is gone from every
list. A disabled account leaves every list until it is enabled again; an
archived one stays.

- A **person** restores their account by signing in within 30 days. They are
  emailed when the deletion is scheduled, with the date it becomes final.
  Deleted by the server's administrators, it is not theirs to restore: the
  email says so, and why, and signing in offers an appeal in place of the
  restore ([Appealing at sign-in](signing-in.md#appealing-at-sign-in)).
- A **group** cannot sign in, so one of its administrators restores it from
  the group's settings. The group's administrators are emailed when it is
  deleted and when it is restored: each whose own account is enabled, but
  not the one who did it. Deleted by the server's administrators, the email
  says so, and why, and it is not its admins' to restore: restoring answers
  403 `deleted_by_administrators`, and they appeal instead. An
  administrator restores it, or an accepted appeal does. An event and a
  channel are the same.

After 30 days the [sweeper](#the-sweeper) purges it, unless an appeal of an
administrator's deletion is still open: then it waits for the answer.

## What a purge removes

Everything the account **owns**, everything it **wrote**, and everything
underneath either:

1. its posts, wherever they are: on its own profile, in a group, or on somebody
   else's profile;
2. its replies to other people's posts, and whatever was said under those
   replies;
3. **other people's replies to its posts**, which go with the posts;
4. every like, follow, subscription, block and administrator role it had;
5. every notification sent to it, or sent to others about it or its posts;
6. its uploaded avatar, cover and photos, from object storage;
7. its sign-in details, sessions, passkeys and sign-in history;
8. the invitations it sent that nobody used, and the signup request it began
   as, where signing up needed approval;
9. the abuse reports it filed;
10. every message it wrote, for everybody, its place in each chat, and
    its settings for messages; a chat with nobody left in it goes too ([Messages](messages.md#downloads-and-purging)).

The numbers other people see are counted again afterwards: the follower and
following counts of everybody it was connected to, and the like, reply and
subscriber counts on posts and replies that stay.

The confirmation shown before a deletion counts this same set, so the figures
there are what will go.

## What a purge leaves

1. **A tombstone.** The account's row stays, with the handle and nothing else.
   It is what keeps the handle from being registered again by somebody who
   would then inherit the old account's mentions and followers.
2. **What the account started but does not own**: groups, hashtags and locations
   it created. Other people are in the group and other posts carry the tag.
3. **The audit trail**: who deleted or purged what, and when
   (`node_deletion_logs`), and the purge request, if a super administrator
   asked for it (`purge_requests`). What an administrator did is in the
   [moderation log](moderation-log.md) too, which a purge leaves.
4. **Abuse cases about it**, closed as `actioned`, `deleted`, with the
   copy of any messages reported in them.

## Purging now

A super administrator can remove accounts without the 30 days. This is for
clearing out accounts nobody uses, not for moderation: for that, disable the
account or decide its [abuse report](abuse-reports.md).

| Endpoint | What it does |
| --- | --- |
| `POST /people/purge-batch` | Removes up to 500 people |
| `POST /groups/purge-batch` | Removes up to 500 groups |
| `DELETE /people/:id/purge`, `DELETE /groups/:id/purge` | Removes one |
| `GET /people/purge-batch/:batch_id`, `GET /groups/purge-batch/:batch_id` | How far a request has got |

The body of a batch request names the accounts and repeats their number:

~~~json
{ "ids": [41, 42, 57], "confirm": "PURGE 3" }
~~~

| Answer | Meaning |
| --- | --- |
| 202 | Queued. The body has the `batch_id` to ask about, and how many were `queued` and `skipped` |
| 200 | Nothing to do: every account named was already purged or queued |
| 400 `confirmation_mismatch` | `confirm` does not name the number of ids |
| 403 `step_up_required` | Prove who you are first |
| 409 `purge_refused` | One or more of the accounts cannot be purged. Nothing was touched. `refused` gives the reason for each |

The reasons an account stops a request:

| Reason | Meaning |
| --- | --- |
| `not_found` | No such account |
| `wrong_type` | Not a person, on the people route; not a group, on the groups route |
| `administrator` | An administrator or super administrator. A batch never removes one: change their account type first ([Account types](permissions.md#account-types)), or remove them by name with the single route |
| `yourself` | The account asking |
| `last_super_administrator` | The only super administrator |

A request does not wait for the work. The accounts are hidden before it
answers, and the purge follows in the background, usually within seconds. The
progress endpoint gives `total`, `queued`, `done` and `failed`, and each
account's state. A purge that fails is tried three times and then marked
`failed` with the reason; asking again for that account tries again.

Nobody is emailed about a purge. What the purged accounts alone had tagged
their posts with, hashtags and locations, goes with the next run of the
[sweeper](#the-sweeper).

## Removing as spam

A moderator's decision, not a cleanup (roadmap row 102): an account found to
be spam is removed at once, as a purge removes it, without the 30 days a
deleted account waits, since by the time those run out it may be too late.

| Endpoint | What it does |
| --- | --- |
| `POST /people/:id/spam` | Removes a person as spam |
| `POST /groups/:id/spam` | Removes a group as spam |

1. **Administrators and super administrators** may, with no proof of
   identity: the web app asks once more, saying it cannot be undone, and
   spam is removed often and in a hurry.
2. **Never an administrator's or a super administrator's account,** nor the
   viewer's own: refused with 409 `purge_refused`, `administrator` or
   `yourself`, as a batch purge refuses them.
3. **Only a new account,** made in the last 30 days (`SPAM_REMOVAL_MAX_DAYS`):
   spam is new, and one here longer is disabled or deleted instead, with the
   30 days to bring it back (2026-10-19). An older one is refused
   with `too_old`, and the web app offers the action only while it may.
4. **Recorded** in `node_deletion_logs` as `removed-as-spam` with who decided,
   when it is asked for; the purge then writes its own rows (`purged`,
   `hard-deleted`). It is in the [moderation log](moderation-log.md) as
   well.
5. The answer, and how far it has got, are as for a purge (202 with a
   `batch_id`).
6. In the web app: **Remove as spam** in the profile's menu, and on a report's
   case, which is then closed as `removed_as_spam`
   ([Abuse reports](abuse-reports.md#what-administrators-do)).

## The accounts list

`GET /accounts` lists the server's people or groups for cleanup, least recently
active first. Super administrators only.

| Parameter | Value |
| --- | --- |
| `kind` | `person` (the default) or `group` |
| `q` | Part of a name or handle |
| `tier` | `empty`, `dormant` or `active` |
| `state` | `active`, `disabled`, `archived` or `deleted` |
| `last_active_before` | A date, `YYYY-MM-DD` |
| `created_before` | A date, `YYYY-MM-DD` |
| `content_max` | At most this many posts and replies. `0` for none |
| `email_verified=false` | People who never verified their address |
| `onboarded=false` | People who never finished the welcome steps |
| `has_admin=false` | Groups nobody administers |
| `sort`, `dir` | `last_active_at`, `created_at` or `name`; `asc` or `desc` |
| `limit`, `offset` | `limit` is 50 by default and at most 500 |

Each account comes with when it was created and last active, how much it has
written, how many follow it, its state and its tier. Purged accounts are not
listed.

**Last active** is the latest of: the last visit, the last sign-in, the last
thing written, and the day the account was created. For a group it is the last
post in it.

**Tiers:**

| Tier | Meaning |
| --- | --- |
| `empty` | Nothing written, follows nobody and has no followers. For a group: nothing posted in it and at most one follower |
| `dormant` | Not empty, and last active more than two years ago |
| `active` | Everything else |

The two years can be changed with `ACCOUNT_DORMANT_DAYS`; see
[Configuration](configuration.md#account-cleanup). A tier only sorts accounts
for somebody to look at. Nothing is removed because of one.

## The sweeper

The `account-sweeper` job does the purging that is nobody's request: every
account whose 30 days have run out, but for one whose appeal is open. It
also finishes any requested purge that
was interrupted, removes the hashtags and locations no post carries any
more, which is most of what a purge leaves behind
([When one is no longer used](hashtags.md#when-one-is-no-longer-used)), and
deletes the posts an administrator deleted whose time to appeal is over
([A post held](moderation-log.md#a-post-held)). It deletes the old posts of
people who asked for that ([Deleting old posts](#deleting-old-posts)).

- On Kubernetes it is a CronJob, every ten minutes, and never two at once.
- With docker-compose it is not started by `make up`. Run it with
  `docker compose run --rm account-sweeper`.
- `sweeper -tags-only` removes the unused hashtags and locations and nothing
  else, and says how many: after a large purge, to see it done at once.

A purge works through an account in batches of 500 posts, and keeps a list of
what is left (`purge_work`). If the job is stopped part-way, the next run
carries on from that list. An account of any size finishes.

Uploaded files are removed only where `FILE_SERVICE_ADDR` is set, for both the
sweeper and graph-grpc-service. Without it the database is cleared and the
files stay in storage.

### Deleting old posts

A person may choose to have their old posts deleted, under Settings › Your
data (roadmap row 132, [the plan](plans/done/old-posts.md)). It is off for
everybody until they turn it on, and no setting of an operator turns it on.

| Choice | What it means |
| --- | --- |
| `after_days` | Posts older than 30, 90, 180, 365 or 730 days go; 0 is off |
| `pinned` kept | Their pinned posts stay |
| `saved` kept | Posts they saved themselves stay |
| `articles` kept | Their articles stay |
| `interactions` kept | Posts with at least `min_interactions` likes and reposts together stay, 10 at first |

1. **What goes:** their notes, photos, videos, sounds and topics on their
   own profile, and articles unless kept; their replies in other people's
   threads. Never collections or timelines, and never what they posted in
   a group or an event, or replied there.
2. **A thread of their own** goes whole, once every note of theirs in it
   is past the age and none of them is kept, as their Delete of its first
   note takes it, with the replies under it.
3. **Not before a day has passed.** Turned on, or changed to take other
   posts, it starts a day later (`starts_at`). `GET
   /people/:id/old-posts` says how many posts go by this time tomorrow
   (`would_delete`), for the choice saved or one asked about.
4. **As their own Delete.** Each post goes the way a person's Delete takes
   it (graph-grpc-service `deletion`), and its events tell the
   activitypub and atproto services to take it back on the fediverse and
   Bluesky. The nightly file sweep removes its stored files.
5. **A little at a time.** Each run takes up to 100 people, the one
   longest waiting first, and at most 200 posts of each and 1,000 in all,
   oldest first. Without a message queue to tell other servers, it
   deletes nothing.

The choices are kept in `old_posts`, one row for each person who has
chosen, and go when their account is purged.

### The file sweep

A purge removes an account's files as it goes, but not always all of them:
the store may not answer, or `FILE_SERVICE_ADDR` may be unset; an avatar
replaced leaves its old sizes; a video given up leaves its upload. Once a
night, the `file-sweeper` CronJob runs `sweeper -files-only`, under the same
lock, and removes what no row names any more.

| Folder | Kept while |
| --- | --- |
| `identity-image-service/avatars/` and `…/covers/` | a node keeps that file as its `avatar_filename` or `cover_filename`, under its own id or its owner's (an article's cover is under its author's) |
| `photo-service/photo/` | `photo_files` or `photo_uploads` has its name |
| `video-service/uploads/` | `video_uploads` has its upload |
| `video-service/videos/` | a video post names it, or its upload is still in `video_uploads` |

1. **Only when sure.** A file goes only when its key is in one of these
   shapes and its row is certainly not there. A key in no shape it knows,
   and a page whose query failed, are kept. `import-export-service/` is left alone,
   as its copies run out by their own rule; so is `link-preview-service/`,
   whose pictures a preview kept in Valkey for a week may name.
2. **A day old at least,** by the store's own date, so that nothing being
   uploaded, resized or encoded is touched.
3. **Through file-grpc-service,** which lists `assets/v1/` and nothing else
   (`Browse`), so the sweeper holds no keys to the bucket.
4. **A dry run until `FILE_SWEEP=on`.** Until then it logs, by folder, how
   many it would remove, and removes nothing. Read that log first:
   `kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita logs job/<the last file-sweeper job>`.
5. **At most 5,000 a night** (`FilesPerNight`); the rest go on the nights
   after. The log has counts by folder, never names.

By hand: `sweeper -files-only -dry-run` counts and removes nothing, whatever
`FILE_SWEEP` says. With docker-compose:
`docker compose run --rm account-sweeper /app/sweeper-binary -files-only`.

auth-service and moderation-service learn of a purge through an event. If
that event is lost, the sign-in details or the filed reports of that account
stay until somebody removes them by hand; nothing retries.

## Groups left without an administrator

Purging a person who was a group's only administrator leaves the group in
place with nobody running it. Find these with
`GET /accounts?kind=group&has_admin=false`.

An administrator can then appoint one of its followers with
`POST /groups/:id/admins/`, giving that person's id as `admin_id`.

## Where the code is

| What | Where |
| --- | --- |
| Disabling, archiving, deleting and restoring | `actor-service/cmd/api/handlers/person.go` (`EditEnabled`, `Archive`, `Delete`), `group.go` (`Archive`, `Restore`); in the graph, `graph-grpc-service/data/repositories/nodes_archive.go` (`ArchiveActor`, `UnarchiveActor`, `SetEnabled`) and `nodes_soft_delete.go` (`SoftDeleteActor`, `RestoreActor`) |
| Proving who you are again | `actor-service/cmd/api/handlers/step_up.go` (`requireStepUp`) |
| The only super administrator | `graph-grpc-service/data/repositories/nodes_super_admin.go` (`GuardLastSuperAdmin`) |
| What a deleted person is emailed, and their sign-in details removed on a purge | `auth-service/cmd/api/handlers/account_deleted.go` (`handlePurged`), `auth-service/cmd/api/notifiers/account_delete.go` |
| What a purge removes and leaves | `graph-grpc-service/purge/purge.go` (`Account`), `graph-grpc-service/data/repositories/nodes_purge_steps.go`, `nodes_purge.go` (`TombstoneActor`), `nodes_deletion_counts.go` (`ReadDeletionCounts`), tables `purge_work` and `node_deletion_logs`. Checked by `purge_integration_test.go` |
| Purging now | `actor-service/cmd/api/handlers/person_purge.go`, `group_purge.go`; `graph-grpc-service/data/repositories/purge_requests.go` (`PurgeRequestMaxAttempts`), table `purge_requests` |
| The filed reports of a purged person | `moderation-service/cmd/api/handlers/events.go` |
| The accounts list | `auth-service/cmd/api/handlers/accounts.go`, `auth-service/data/repositories/accounts.go`; `auth-service/config/bootstrap.go` (`GetAccountDormantDays`), setting `ACCOUNT_DORMANT_DAYS` |
| The sweeper | `graph-grpc-service/sweeper/sweeper.go` (`Run`; the days are `anahita-libs/constants` `AccountGraceDays()`), `graph-grpc-service/sweeper/tags.go` and `data/repositories/tags_sweep.go` (unused hashtags and locations), `graph-grpc-service/sweeper/files.go` (`RunFiles`, the file sweep) and `k8s/base/jobs/file-sweeper-cronjob.yml`, `graph-grpc-service/cmd/sweeper/main.go`, `k8s/base/jobs/sweeper-cronjob.yml`, `account-sweeper` in `docker-compose.yml`; settings `FILE_SERVICE_ADDR` and `ACCOUNT_GRACE_DAYS` |
