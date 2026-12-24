# Appealing a moderation decision (item 158)

Asked about by the user on 2026-11-17, and put after the moderation log on
2026-12-20. Planned on 2026-12-24, with its four decisions settled by the
user the same day, and built the same day. Roadmap row 158 of anahita-web, built on the
[moderation log](../../moderation-log.md) (row 232), whose entries are the
decisions.

Somebody a decision was taken against is told of it, with the reason. They
see it on a page of decisions about them, and may ask once, within a time
the server sets, with a few words, for it to be looked at again. An
administrator accepts, which undoes it, or rejects, and the person is told
either way.

## Status

| Item | What | Status |
| --- | --- | --- |
| 1 | A reason with each decision that can be appealed | ✅ |
| 2 | Telling the person: the bell, and email for a disabled account | ✅ |
| 3 | A post an administrator deletes is hidden, then swept | ✅ |
| 4 | Appeals: the table, the routes, `APPEAL_DAYS` | ✅ |
| 5 | Undoing on accept | ✅ |
| 6 | Signing in to a disabled account, or one an administrator deleted | ✅ |
| 7 | Web: Decisions in a person's and a group's settings | ✅ |
| 8 | Web: appeals in Administration › Reports | ✅ |
| 8b | A group the administrators deleted is appealed, not restored by its admins | ✅ |
| 9 | Groups on the fediverse: a removal told to its author | ✅ |
| 10 | Docs | ✅ |

## What there is

1. **The decisions are logged.** `moderation_log` keeps each one, with
   `subject_id`, the person it was about, put there for this row.
2. **Only a warning is told.** A content warning an administrator gives
   sends `medium_warned` to the post's author. Nothing else is told.
3. **No reason, outside a report.** A case's decision has a note. A post
   deleted or a profile disabled from its own menu carries no reason.
4. **A post an administrator deletes is gone at once,** with its whole
   thread, other people's replies too (`DeleteSubtree`). Posts already
   have `enabled`, and reading one checks it (`access_medium.go`).
5. **A disabled account is not told.** Signing in to one is answered
   "Invalid email or password." (`oauth_login.go`). An archived account
   and one scheduled for deletion are told plainly once the password is
   right, and the deleted one is offered back.
6. **A profile an administrator deletes is restored by its owner** signing
   in within the 30 days: nothing records that it was not theirs.
7. **A post's author cannot report their own post** (`own_content`). There
   is no way to disagree with a decision.
8. **Only auth-service sends email** (`mail_senders_test.go`). Everything
   else is told under the bell.

## The four decisions (the user, 2026-12-24)

1. **A disabled account appeals at sign-in.** Once the password is right,
   the sign-in page says the account is disabled, gives the reason, and
   offers one box to appeal, as the restore form does for a deleted one.
   The email that tells of it gives the reason and says to sign in to
   appeal. No sign-in link is emailed: it would be a key in an inbox, and
   it fails where mail is off.
2. **A post an administrator deletes is hidden** (`enabled` off, with its
   thread) until the time to appeal is over, then deleted by the sweeper.
   Other servers are sent the Delete at once, so the harm stops everywhere.
   An accepted appeal brings it back on this server only; its author is
   told it is not back on other servers.
3. **What cannot be appealed:** removing as spam, which leaves nobody to
   appeal. A group an administrator archived can be: an accepted appeal
   brings it back. A profile an administrator deleted is no longer restored
   by signing in; its owner gets the appeal box instead.
4. **`APPEAL_DAYS`, 20 by default.** One appeal for each decision, up to
   1,000 characters, as a report's details.

## How it works

### 1. A reason with each decision that can be appealed

These five actions can be appealed:

| Action | Undone by |
| --- | --- |
| `post-deleted` | The post shown again |
| `warning-set` | The warning taken off |
| `profile-disabled` | The account enabled |
| `profile-deleted` | The profile restored |
| `profile-archived` | The group or event brought back |

Each, when an administrator does it to what is not theirs, asks for a
reason: one of the server's rules, or a few words, or both. From a case,
the case's reason and the rule reported are offered first. The reason goes
in the entry's `details` (`rule`, `reason`), and is what the person reads.
The routes that do these take an optional `reason` and `rule`; the web app
asks for one.

Other actions are logged as now and cannot be appealed: removing as spam,
a purge, an account type, featuring, servers, sign-ups.

### 2. Telling the person

1. **Under the bell:** one notification kind, `moderated`, for the five
   actions, naming the action and the reason, never the administrator. No
   choice turns it off, as `medium_warned`, which it replaces. Its link is
   the decision on the Decisions page.
2. **By email, a disabled account,** which cannot read the bell: auth-service
   hears the event and sends "Your account is disabled", with the
   reason and a line on appealing by signing in. A profile an administrator
   deleted already gets the deletion email; it gains the reason and the same
   line.
3. **A group's or an event's,** to its admins, each under their bell. The
   deletion email to them gains the reason.
4. **People on other servers** are not told: they appeal to their own.

### 3. A post an administrator deletes is hidden, then swept

1. When the one deleting is moderating (`graph-grpc-service/moderated`), the
   post and its thread are not deleted: `enabled` goes off and a row goes in
   `held_posts` for each (`node_id`, `hold_id`, the post deleted, `log_id`,
   `appeal_ends_at`).
2. Everything that reads posts must leave out a post turned off: feeds,
   replies, counts, search, collections, timelines, bookmarks, quotes. Each
   is checked and tested; `access_medium.go` does already.
3. The deletion event goes out at once, so other servers and Bluesky are
   sent the Delete, and search drops it, as for any delete.
4. The sweeper deletes what is past `appeal_ends_at`, as a delete does now
   (`DeleteSubtree`); an answered reply is emptied, its replies shown again.
   Leaving out a hold whose appeal is open comes with the appeals table
   (item 4).
5. A post deleted by its author, or in a group by the group's admins, goes
   at once, as now.

### 4. Appeals

In abuse-report-service, beside cases, in a table of their own:

| Column | Holds |
| --- | --- |
| `id` | |
| `log_id` | The decision, unique: one appeal each |
| `person_id` | Who appealed |
| `text` | Their words, up to 1,000 characters |
| `status` | `open`, `accepted` or `rejected` |
| `decided_by`, `decided_at`, `note` | The answer |
| `created_at` | |

| Route | Does |
| --- | --- |
| `GET /abuse-reports/decisions` | The decisions about the viewer, newest first, and for a group's admins the group's: each with its reason, until when it can be appealed, and its appeal. `profile_id` for one group's, event's or channel's alone |
| `POST /abuse-reports/appeals` | `{ "log_id", "text" }`. 400 past `APPEAL_DAYS` (`appeal_closed`); 409 when appealed already (`appealed_already`); 404 when it is not about the viewer, or cannot be appealed |
| `GET /abuse-reports/appeals?status=open` | For administrators, newest first, `start` and `limit` |
| `GET /abuse-reports/appeals/:id` | The appeal, its decision, who decided it, and the person |
| `POST /abuse-reports/appeals/:id/accept` | Undoes it (item 5), then records it |
| `POST /abuse-reports/appeals/:id/reject` | `{ "note" }` |

1. **Who may appeal:** the subject of the decision; for a group or an event,
   any of its admins.
2. **Not the one who decided:** an administrator does not answer an appeal
   of their own decision while another administrator exists.
3. **Logged:** `appeal-accepted` and `appeal-rejected`, kind `reports`.
4. **Told:** `appeal_answered` under the bell, with the note; by email for a
   disabled account.
5. **Counted:** the number on the Administration menu counts open appeals
   with open cases.
6. **Kept for good,** as cases are.

Built on 2026-12-24, all but accepting, which is item 5:

1. **The decisions are abuse-report-service's,** `GET /abuse-reports/decisions`,
   not `GET /me/decisions` in auth-service as first planned. The appeals
   live there, beside them, and the gateway routes `/abuse-reports` already:
   a new `/me` would have been a new path in nginx, Kubernetes and every
   recipe, and auth-service reading the appeals table of another service.
2. **No `not_appealable`:** a decision that cannot be appealed, removal as
   spam, is answered 404, as one that is not the viewer's.
3. **A decision about a group, an event or a channel** is in its admins'
   list, found with `SocialgraphGRPC.Browse`, and not in the list of the
   person who made it, though the log names them as its subject.
4. **Counted:** `GET /abuse-reports/cases/summary` adds `appeals`; the web
   app adds it to the number in item 8.
5. **Told:** `moderation.appeal.answered.v1`, heard by notification-service
   (`appeal_answered`, its object the decision, as for `moderated`, with
   the answer and the note) and by auth-service, which emails the answer to
   an account turned off or deleted. A `moderated` notification shows the
   answer too, once there is one.
6. **The sweeper** leaves a hold whose appeal is open (`heldPostsDue`).
7. **`APPEAL_DAYS` reaches the services:** item 3 read it, but docker-compose
   and Kubernetes did not pass it on, so the default always held. It is
   passed to graph-grpc-service and abuse-report-service now.

### 5. Undoing on accept

Accepting undoes the decision through the service that owns it, then marks
the appeal. As with a case, the app does not undo by hand: one route does
both, so an appeal is never accepted and left undone.

| Decision | Undone |
| --- | --- |
| `post-deleted` | `enabled` back on, its `held_posts` row gone. It stays deleted on other servers; the notification says so |
| `warning-set` | The warning off, sent to other servers as an edit |
| `profile-disabled` | Enabled |
| `profile-deleted` | Restored |
| `profile-archived` | Archiving undone, for a group or an event an administrator archived: a new graph call, as archiving cannot be undone today |

A post whose time ran out while its appeal was open is kept until the
appeal is answered.

Built on 2026-12-24:

1. **Two new graph calls,** `MediumRelease` and `ActorUnarchive`, each for
   abuse-report-service alone; the rest are the calls there were
   (`SetEnabled`, `Restore`, a post's `Edit`).
2. **`gone`:** when what a decision was about cannot be brought back, a
   post swept or a profile purged, accept answers 409 `gone` and the
   appeal stays open, to be rejected.
3. **Nobody answers their own appeal** (403 `own_appeal`): an
   administrator may appeal as a group's admin.
4. **Told by email** that the account is back, when a turned-off or deleted
   account's appeal is accepted.
5. **Fixed from item 4:** auth-service listened for the answer in a second
   `Listen`, which never ran, as the first does not return; one listener
   now takes both.

### 6. Signing in to a disabled account, or one an administrator deleted

In `oauth_login.go`, after the password (and the passkey and the code, each
the same), and only then:

1. **Disabled:** a page of its own with the reason and the appeal box, or
   the appeal and its answer once there is one. Nothing else: no session is
   made.
2. **Deleted by an administrator** (its `node_deletion_logs` row names one):
   the same page, not the restore form. Deleted by the person themselves:
   the restore form, as now.
3. The appeal is sent on the internal port to abuse-report-service.

Built on 2026-12-24 ([Appealing at sign-in](../../signing-in.md#appealing-at-sign-in)):

1. **One check for the three ways in,** `barredBy`, in the order deleted,
   archived, disabled. The moderation log decides, not
   `node_deletion_logs`: its entry is the decision appealed, and it is
   already the one the emails read.
2. **Archived too:** a profile an administrator archived gets the same page.
   An account archived otherwise is told so, as before.
3. **`POST /internal/appeals`** on abuse-report-service's internal port,
   with the same rules as the signed-in route; 410 when the time is over.
4. **The sweeper waits** for an open appeal of an administrator's deletion,
   past the 30 days, as it does for a held post.
5. **A code** now goes to an account an administrator disabled, and to one
   being deleted, which none went to before, as deleting turns off
   `enabled`.
6. **Fixed on the way:** a passkey signed an archived account in, as the
   passkey checked only `enabled`; and a code never reached the restore
   form, as it checked `enabled` first.
7. **The password reset pages** say an appeal waits at sign-in, not a
   restore, for an account an administrator deleted.
8. **A textarea on the sign-in pages** is outlined as an input is, so that
   its label no longer sits over what is typed (the sign-up form's too).

### 7. Web: Decisions

1. **Settings › Decisions,** a person's, shown only when there is one: one
   flat list, each a sentence ("Your post was deleted"), the reason, when,
   and a status chip (Appealed, Accepted, Rejected). Appeal opens a dialog
   with one field and a line saying until when.
2. **A group's or an event's settings** get the same tab for its admins.
3. The notification kinds `moderated` and `appeal_answered`.
4. The reason field in the five actions' dialogs: a select of the server's
   rules and a line of words (item 1).

Built on 2026-12-24 (anahita-web `docs/architecture.md`, under
Administration):

1. **The tab is asked for first:** settings ask for one decision
   (`limit=1`) and show Decisions only when there is one; an address that
   names the tab, as the bell's View does, keeps it while that is asked.
2. **A channel's settings** have it too, before Danger zone, as a group's
   and an event's do after Reports.
3. **A profile is named by its name** while it is there: the log keeps its
   handle, which read badly ("mokbara-at-dawn was archived").
4. **An answer names its post:** `appealRejectedPostDeleted`,
   `appealRejectedWarningSet` and `appealAcceptedWarningSet`, so that two
   answers do not read the same.
5. **View** in a decision's notification and an answer's leads to the tab.
6. **The moderation log** says what an appeal was about ("Of a post
   deleted"), and a person's Delete says an account an
   administrator deleted is appealed, not restored, when there was a reason.

### 8. Web: appeals in Administration › Reports

1. A select above the list: Reports or Appeals. An appeal is a sentence,
   the person's words under it, and Reject, Accept in its action row.
2. The list scrolls on instead of "Show more" (AGENTS.md rule 9), for
   reports too.

Built on 2026-12-24 (anahita-web `docs/architecture.md`, under Reporting):

1. **Show** is the first of the selects, Reports or Appeals, kept in the
   address (`?list=appeals`); Status follows it, open, accepted or
   rejected, and Reason is for reports alone.
2. **An appeal says what was decided** in a few words ("The deletion of
   the post …"), then who appealed and who decided, the reason, the
   person's words, and the answer with its note once there is one.
3. **Reject and Accept** sit under an open appeal the viewer may answer,
   each opening a dialog with a note, up to 2,000 letters. Accepting a
   deleted post says it comes back on this server only. `gone` keeps the
   dialog open with the reason; an administrator's own decision says
   another answers it.
4. **The menu's number** counts open appeals with open reports
   (`summary.appeals`), and is read again after an answer.

### 8b. Not restored by its own admins

Found on 2026-12-24 while building item 8: a group's, an event's or a
channel's admins could restore it after the server's administrators deleted
it, which decision 3 rules out for people (item 6). Built the same day:

1. **The graph refuses the restore** (`Restore`, PermissionDenied) when the
   newest profile-deleted or profile-restored entry in the log is a
   deletion made as the profile was deleted (`DeletedByAdministrators`),
   and the viewer is not an administrator. Actor-service answers 403
   `deleted_by_administrators`.
2. **An administrator restores it,** and so does an accepted appeal, which
   restores as one. A deletion by its own admins since, after a restore
   that was not logged, is theirs to undo again: the entry must be of this
   deletion.
3. **The web app's Danger zone** asks for the newest decision, and in place
   of Restore says the administrators deleted it, with Appeal, which opens
   the Decisions tab.

### 9. Groups on the fediverse

Appeals cover only what this server's administrators decide. A group's
admins, here or on another server, decide inside their group; that is not
appealed here. A group here has only admins from here: its
`moderators` collection names nobody else.

| Case | What happens |
| --- | --- |
| The server's administrators disable, delete or archive a group here | Its admins are told and may appeal (items 2, 4) |
| The server's administrators delete a post in a group here, written on another server | Hidden here, the Delete sent at once (item 3). Its author is not told and cannot appeal here: they appeal to their own server |
| A group's admins here delete a post in it | Gone at once, as now; not in the log, and not appealed. Its author, if here, is told: `removed_by_group`, naming the group |
| A group on another server removes a post made here (an `Announce` of a `Delete`, `removedByGroupThere`) | Gone at once, as now, never through the hiding of item 3; not in the log, and not appealed. Its author is told: `removed_by_group`, naming the group and the reason |

Telling the author is what Lemmy does, for its own communities and for
others', with the reason (checked in its code, 2026-12-24). Lemmy carries
the reason in the `Delete`'s `summary`, and a `summary` is what marks a
moderator's removal apart from an author's own delete. So:

1. **In:** `removedByGroupThere` reads the `summary` and passes it on to
   the notification.
2. **Out:** a group here whose admins delete what somebody else wrote sends
   its `Delete` with a `summary`, "Removed by the group's admins", so a
   Lemmy server tells its author too. Tried in the federation lab against
   Lemmy.
3. **Under the bell,** a choice like any other, unlike `moderated`: the
   group decided, not the server.

Built on 2026-12-24 ([Notifications](../../notifications.md), anahita-web
`docs/architecture.md`):

1. **The graph tells it** (medium `Delete`, `removedByGroup`): when no
   administrator's decision was logged, and the one who removed it is the
   group, or an admin of it, or of the group a reply's thread is in, not
   its author, who is a person here. A row in `group_removals` (migration
   20261224000004) keeps the post's opening words and the reason, since
   notifications have no place for them; the event is
   `moderation.group.removed.v1`.
2. **A group elsewhere** removes as the group: activitypub-service passes
   the `summary` as text, tags out and at most 1,000 letters, in the
   viewer's moderation reason.
3. **`removed_by_group`** is told under a ninth choice, `removals`, "Posts
   removed from groups and events", on to begin with (the user,
   2026-12-24). The list adds `removal`; a removal nobody is told of goes
   a day on, with the keeping of read notifications.
4. **The web app** says "Rocinante removed your post “…”", the reason under
   it as a decision's is.
5. **In the lab against Lemmy:** its moderator's removal of a post made
   here, with a reason, removed it here and told its author with the
   reason; an admin here removing a Lemmy post put "Removed by the group's
   admins" in Lemmy's log. Lemmy takes it only from an admin who is on the
   fediverse, as row 73 found; from the group it refuses it.

### 10. Docs

A page of its own, `appeals.md`. Then `moderation-log.md`,
`abuse-reports.md` (Who sees what), `account-lifecycle.md` (signing in,
restoring), `content-warnings.md`, `notifications.md`, `signing-in.md`,
`configuration.md` (`APPEAL_DAYS`), `features.md` (yes), the API
reference, web `architecture.md`, and both changelogs.

Done on 2026-12-24: [Appeals](../../appeals.md) is the page, the section
moved there from `abuse-reports.md`, which keeps a pointer, every link to it
changed. The other pages were written as each item was built, and read
again against the code; `content-warnings.md` lost its "appealing is
planned", and `features.md` says yes. The plan moved to `plans/done/`, and
roadmap row 158 is ✅.
