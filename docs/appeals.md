# Appeals

[Documentation](README.md) › Appeals

Stays on this server: an appeal is never sent. Somebody on another server
appeals to their own.

Somebody a decision of this server's administrators was about may ask,
once, for it to be looked at again, and an administrator says yes, which
undoes it, or no. Either way they are told. This page covers what can be
appealed, how the person is told, how they appeal, how an appeal is
answered, groups and other servers, and what the web app does.

The routes are in the API reference:
[abuse-report-service](api/index.html#abuse-report-service). The plan was
[Appealing a moderation decision](plans/done/appeals.md) (roadmap row
158).

## Contents

1. [What can be appealed](#what-can-be-appealed)
2. [Being told](#being-told)
3. [Appealing](#appealing)
4. [Answering](#answering)
5. [Groups and other servers](#groups-and-other-servers)
6. [What the web app does](#what-the-web-app-does)
7. [Where the code is](#where-the-code-is)

## What can be appealed

A decision is an entry in the [moderation log](moderation-log.md): what an
administrator did to what is not theirs, with the reason and the rule they
gave ([Why](moderation-log.md#why)). Five can be appealed
(`moderation.Appealable`):

| Decision | What it was |
| --- | --- |
| `post-deleted` | A post or a reply deleted: held until the time to appeal ends, then swept ([A post held](moderation-log.md#a-post-held)) |
| `warning-set` | A content warning given to a post ([Content warnings](content-warnings.md#a-warning-the-administrators-gave)) |
| `profile-disabled` | A person, a group, an event or a channel turned off |
| `profile-deleted` | One deleted: kept 30 days, past them while its appeal is open ([Account lifecycle](account-lifecycle.md#the-sweeper)) |
| `profile-archived` | One archived, which only an accepted appeal undoes |

Not appealed here:

- Removal as spam: nothing is left to bring back.
- What a group's admins, or an event's hosts, do in it
  ([Groups and other servers](#groups-and-other-servers)).
- What a profile does to itself, which is not a decision.

An appeal is made within `APPEAL_DAYS` of the decision, 20 unless said
([Configuration](configuration.md#appeals)); one for each decision, of up to
1,000 characters.

## Being told

The person a decision is about is told, with the reason and the rule, never
with who decided ([Who is told](moderation-log.md#who-is-told)):

- Under the bell, by a `moderated` notification
  ([Notifications](notifications.md)); a group's, an event's or a channel's
  decisions are told to its admins.
- By email, to a person whose account was turned off or deleted, who can
  no longer read the bell: why, and that they may appeal by signing in.
- Nobody on another server is told.

## Appealing

| Endpoint | Does |
| --- | --- |
| `GET /abuse-reports/decisions` | The decisions about the viewer, newest first, 20 at a time (`limit`, `start`): their own, and those about the groups, events and channels they administer; with `profile_id`, one of these alone (403 when the viewer is not one of its admins). Each with the reason and the rule, `appeal_ends_at`, `can_appeal`, and its `appeal`. Never who decided |
| `POST /abuse-reports/appeals` | `{ "log_id", "text" }`: up to 1,000 characters, within `APPEAL_DAYS` of the decision ([Configuration](configuration.md#appeals)). 400 `appeal_closed` once the time is over; 404 for a decision that is not about the viewer, or cannot be appealed; 409 `appealed_already` |
| `GET /abuse-reports/appeals?status=open` | For administrators: the appeals of a status, `open`, `accepted` or `rejected`, newest first, each with its decision, who made it, and who appealed |
| `GET /abuse-reports/appeals/:id` | One appeal, the same |
| `POST /abuse-reports/appeals/:id/accept` | `{ "note" }`: the decision is undone, then the appeal recorded accepted. 409 `answered_already`; 409 `gone` when what it was about is no longer there to bring back, and the appeal stays open |
| `POST /abuse-reports/appeals/:id/reject` | `{ "note" }`: the decision stands. 409 `answered_already` |

1. **Who may appeal:** the person a decision is about. A decision about a
   group, an event or a channel is its admins', any of them, and is not in
   the list of the person who made it.
2. **Not the one who decided:** an administrator does not answer an appeal
   of their own decision while there is another administrator (403
   `own_decision`), nor their own appeal, made as a group's admin (403
   `own_appeal`); each appeal says whether the viewer may, `can_answer`.
3. **Logged** as `appeal-accepted` or `appeal-rejected`, with the decision
   and the note.
4. **Told** under the bell, `appeal_answered`, with the note
   ([Notifications](notifications.md)); by email to somebody whose account
   is turned off or deleted, who cannot read the bell: that it stays so, or
   that it is back.
5. **A post held** while its appeal is open stays held past its time, until
   the appeal is answered ([A post held](moderation-log.md#a-post-held)),
   and so does a deleted account, past its 30 days
   ([The sweeper](account-lifecycle.md#the-sweeper)).
6. **At sign-in,** for somebody whose account is turned off, deleted or
   archived, who cannot sign in to appeal: auth-service hands the appeal to
   abuse-report-service on its internal port, `POST /internal/appeals`
   (`servicecalls.AppealsPath`), which keeps the same rules and answers 200
   with the appeal's id, 404, 409 appealed already, or 410 too late
   ([Appealing at sign-in](signing-in.md#appealing-at-sign-in)).
7. **Kept for good,** in `appeals`, as cases are.

## Answering

An administrator answers in Administration › Reports, Show: Appeals, with a
note the person is told.

**Accepting undoes the decision,** through the service that owns what it
was about, and only then records the appeal accepted: one route does both,
so that an appeal is never accepted and left undone. Each undoing leaves
what is undone already as it is, so an accept tried again does no harm.

| Decision | Undone |
| --- | --- |
| `post-deleted` | Shown again, with its thread, and the counts with it (`MediumRelease`). On this server only: other servers were sent the Delete |
| `warning-set` | The warning taken off, and other servers sent the edit |
| `profile-disabled` | Turned on |
| `profile-deleted` | Restored, as within the 30 days |
| `profile-archived` | Archiving undone (`ActorUnarchive`), which nothing else does |

The undoing is logged as it always is, `warning-removed`, `profile-enabled`
or `profile-restored`, by the administrator who accepted, before
`appeal-accepted`.

## Groups and other servers

Appeals cover only what this server's administrators decide. A group's
admins, here or on another server, decide inside their group; that is not
appealed here, but its author is told.

| Case | What happens |
| --- | --- |
| The administrators turn off, delete or archive a group, an event or a channel here | Its admins are told, and any of them may appeal. Deleted, it is restored by an administrator or an accepted appeal, not by its admins (403 `deleted_by_administrators`) |
| The administrators delete a post in a group here, written on another server | Held here, the `Delete` sent at once. Its author is not told and appeals to their own server |
| A group's admins here, or an event's hosts, remove what somebody else wrote in it | Gone at once; not logged and not appealed. Its author, if here, is told: `removed_by_group`, naming the group |
| A group on another server removes a post made here | Gone here too, at once; not logged and not appealed. Its author is told by `removed_by_group`, with the reason its moderator gave, the `Delete`'s `summary` ([Federation](federation.md)) |

A group here sends its admins' removal of a post from elsewhere with the
`summary` "Removed by the group's admins", which Lemmy gives its author as
the reason.

## What the web app does

1. **Settings › Decisions,** a person's, and a group's, an event's or a
   channel's for its admins, there only when there is a decision: each
   with its reason and date, the appeal and its answer under it, and
   Appeal while it can be, which opens a dialog of one field.
2. **The bell** says what was decided, or how an appeal was answered, with
   the reason or the note under it, and View, which opens the Decisions
   tab.
3. **The sign-in page,** for an account turned off, deleted or archived,
   shows the decision and its reason, and one box to appeal.
4. **The Danger zone** of a profile the administrators deleted offers
   Appeal in place of Restore.
5. **Administration › Reports,** Show: Appeals, lists them by status, with
   Reject and Accept; open appeals count in the menu's number.

The web app's own docs say how (anahita-web `docs/architecture.md`).

## Where the code is

| What | Where |
| --- | --- |
| What can be appealed, the reason's limits | `anahita-libs/moderation/` (`appeals.go`, `actions.go`, `log.go`) |
| `APPEAL_DAYS` | `anahita-libs/constants/appeal_days.go` |
| The decisions, appealing, answering, undoing | `abuse-report-service/cmd/api/handlers/appeals.go`, `data/repositories/appeals.go` |
| Appeals handed over at sign-in | `abuse-report-service/cmd/api/handlers/internal.go`; auth-service `cmd/api/handlers/oauth_appeal.go` |
| The emails | `auth-service/cmd/api/notifiers/moderation.go` |
| A post held, and swept | `graph-grpc-service/cmd/server/handlers/medium_hold.go`, `sweeper/held.go` |
| Not restored by its own admins | `graph-grpc-service/cmd/server/handlers/actor.go` (`Restore`) |
| A group's removal told | `graph-grpc-service/cmd/server/handlers/medium_group_removal.go`; `notification-service/cmd/api/handlers/event_group_post_removed.go` |
| The notifications | `notification-service/cmd/api/handlers/event_moderation_decided.go` |
