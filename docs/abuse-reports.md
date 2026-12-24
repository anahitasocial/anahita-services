# Abuse reports

[Documentation](README.md) › Abuse reports

On the fediverse and Bluesky, when whoever reports something from another server asks for its own server to be told.

How people report something, how administrators deal with it, how an
installation sets the reasons people can choose from, and how a decision is
appealed. It is all in abuse-report-service, under `/abuse-reports`.

Its routes are in the API reference: [abuse-report-service](api/index.html#abuse-report-service).

## Contents

1. [Reports and cases](#reports-and-cases)
2. [Reporting something](#reporting-something)
3. [Telling its own server](#telling-its-own-server)
4. [Reports from other servers](#reports-from-other-servers)
5. [The reasons list](#the-reasons-list)
6. [Using your own reasons](#using-your-own-reasons)
7. [Breaking a rule](#breaking-a-rule)
8. [What administrators do](#what-administrators-do)
9. [Appeals](#appeals)
10. [When the reported thing is deleted](#when-the-reported-thing-is-deleted)
11. [Who sees what](#who-sees-what)
12. [Where the code is](#where-the-code-is)

## Reports and cases

Anything can be reported: a person, a group, a post, a reply, a hashtag or
a location.

A **report** is one person's complaint. A **case** is one reported thing and
the decision about it. Everybody who reports the same thing while its case is
open joins that case, so a post that twenty people report is one case for an
administrator to handle.

A case is `open` until somebody decides it, and then `actioned` (something was
done) or `dismissed` (nothing needed doing). If the same thing is reported
again after its case was closed, a new case opens, and the earlier one shows
as its history.

Reports are not nodes. They are kept in two tables of their own,
`abuse_cases` and `abuse_reports`, so that nothing which lists, searches,
federates or exports content can ever show one, and so that a case outlives
the thing it was about.

## Reporting something

`POST /abuse-reports` with `{ "target_id": 123, "reason_key": "spam", "details": "…" }`,
and `"forward": true` to send it to the server it is from as well
([Telling its own server](#telling-its-own-server)).

| Answer | Meaning |
| --- | --- |
| 201 | Reported. The body is `{ "forwarded_to": "" }`: the server it was sent to, or empty |
| 200 | You had already reported it. Your report now has the new reason and details. The same body |
| 400 | The reason is not on the list or does not apply to this kind of thing, the reason needs an explanation and none was given, the rule is not one of the rules it is under (`rule_required`, `rule_not_applicable`), it is your own, or `forward` was asked for something that is not from another server on the fediverse (`forward_not_possible`) |
| 403 | You are not signed in, or the app you use may not write for you (`account:write`) |
| 404 | There is no such thing that you can see |
| 429 | More than 20 reports in the last hour |

1. **Signed in only.**
2. **You can only report what you can see.** Something hidden from you answers
   exactly as something that does not exist, so reporting cannot be used to
   find out what is hidden.
3. **Not yourself, and not what you wrote.**
4. **One report per person per case.** Reporting again changes yours.
5. **Details** are optional, up to 1,000 characters, except where the reason
   requires them.

## Telling its own server

A post or a profile from another server can be refused here, but only its
own server can take it down. So whoever reports one may tick "Also tell
social.example" in the report dialog, and the report goes there as well
(roadmap row 177, [the plan](plans/done/report-forwarding.md)). Off unless
ticked.

1. **To the fediverse, and to Bluesky:** a post, a reply or a profile from
   another server, each as its network has reports made. To the fediverse,
   as described here; to Bluesky, below.
2. **Sent as a `Flag`,** as Mastodon and others send and take them: from
   this server's own actor, never from the reporter, to the author's shared
   inbox (or their inbox), through the [delivery queue](federation.md),
   which tries again. Its `object` is the profile, then the post; its
   `content` the reason's English name, then the words written (for a rule,
   "Breaks a rule: " and its title).
3. **The reporter is never named.** Their reason and words are sent; their
   name is not.
4. **Recorded on the report:** `forwarded_to`, the server, and
   `forwarded_at`. Administrators see "Sent to social.example" under it.
   Reporting again with the tick sends again.
5. **The report here is kept whatever happens there.** When it could not be
   sent (the server is refused here, or this server is not federating), the
   answer says so with an empty `forwarded_to`, and the reporter is told.

abuse-report-service asks activitypub-service to send it, on the internal
port (`POST /internal/reports`, `servicecalls`).

**To Bluesky,** where reports are made by people, not servers: offered
only to somebody whose own Bluesky account is connected and working, the
tick reads "Also tell Bluesky", and beside it "Sent from your Bluesky
account, @handle. Bluesky's moderators see it is yours."

1. **Made from the reporter's account,** through its own server, to
   Bluesky's moderation service (`com.atproto.moderation.createReport`,
   with the `atproto-proxy` header naming
   `did:plc:ar7c4by46qjdydhdevvrndac#atproto_labeler`), as Bluesky's own
   app makes it.
2. **What it names:** the account (`repoRef`), or the post as it is now,
   by its address and hash (`strongRef`).
3. **Its reason in Bluesky's words:** the reason's `atproto_reason`
   ([The reasons list](#the-reasons-list)); `reasonOther` for one without
   one, and for one of this server's rules, which are not Bluesky's. The
   words go as they do to the fediverse.
4. **Recorded as `bsky.app`** in `forwarded_to`.

abuse-report-service asks atproto-service to make it, on the internal port,
with the reporter and the reason's `atproto_reason`.

## Reports from other servers

Somebody on another server on the fediverse may report a post or a profile
from here, and choose to tell this server. Their server sends a `Flag`, and
it becomes a report here as anybody's does (roadmap row 177).

1. **It opens the thing's case,** or joins its open one. The server is the
   reporter, shown by its name where a person's would be: "social.example
   · Reported by another server". Its words are the report's, cut at 1,000
   characters; the reason is `from_server`, built in as `rule` is, and one
   of the reasons to filter cases by.
2. **One report from each server in a case.** Another `Flag` from it about
   the same thing takes its place, so one sent twice is one report.
3. **Its posts, or else the profile.** A `Flag` names a profile and often
   some of its posts: each post here it names is reported, the profile only
   when it names no post here. What it names on other servers is left to
   them, and only the first 20 addresses are read.
4. **At most 20 an hour from one server.** Past that a `Flag` is taken and
   dropped, and the log says so.
5. **Only from a server that is listened to.** A refused server's `Flag` is
   refused at the inbox, as everything it sends is, and every `Flag` must be
   signed by the actor it names ([The inbox](federation.md#the-inbox)).
6. **Who reported, there, is not known here.** Servers send the `Flag` from
   their own actor.

activitypub-service hands it to abuse-report-service on the internal port
(`POST /internal/abuse-reports`, `servicecalls`).

## The reasons list

`GET /abuse-reports/reasons?type=<node type>` returns the reasons that can be
given for that kind of thing, in the reader's language (`?lang=fr-FR`, or the
browser's `Accept-Language`).

The service carries a default list, in English and French:

Spam · Harassment or bullying · Racism · Sexism · Other hate · Violence or
threats · Self-harm or suicide · Sexual content shared without consent · Child
safety · Impersonation (people and groups only) · Private information ·
Misleading or false information · Intellectual property or copyright ·
Trademark · Illegal content or activity · Something else (an explanation is
required)

## Using your own reasons

What a community forbids is its own business. To replace the list:

1. Copy `abuse-report-service/data/reasons/reasons.json` and edit it.
2. Make the file available to the service: a volume in docker-compose, a
   ConfigMap on Kubernetes.
3. Set `REASONS_PATH` to where it is mounted.

The file is read again whenever it changes, so an edit takes effect without a
restart.

~~~json
{
  "reasons": [
    {
      "key": "hate_racism",
      "label": { "en-GB": "Racism", "fr-FR": "Racisme" },
      "description": {
        "en-GB": "Attacks or slurs based on race or ethnicity.",
        "fr-FR": "Attaques ou injures fondées sur la race ou l’origine ethnique."
      },
      "applies_to": ["node.actor.", "node.medium."],
      "requires_details": false,
      "atproto_reason": "com.atproto.moderation.defs#reasonRude"
    }
  ]
}
~~~

| Field | Meaning |
| --- | --- |
| `key` | What is stored on each report. Up to 64 characters, and unique. Treat it as permanent: reports that used a key you remove show the key in place of a label |
| `label` | The name, by language. `en-GB` is required |
| `description` | A sentence shown under the name. Optional |
| `applies_to` | The kinds of thing the reason can be given for, as type prefixes: `node.actor.` (people and groups), `node.medium.` (posts and replies), `node.tag.` (hashtags and places). Leave it out for everything |
| `requires_details` | `true` makes the reporter explain |
| `atproto_reason` | The AT Protocol reason this corresponds to, which a report sent to Bluesky is given ([Telling its own server](#telling-its-own-server)). Without one, `reasonOther` |

A file that cannot be used, because it is missing, is not valid JSON, has no
reasons, repeats a key or lacks an `en-GB` label, is not applied in part. The
built-in list is used until it is fixed, and the service's log says what is
wrong with it.

## Breaking a rule

Besides a reason from the list, a report can say which rule was broken: one
of the server's rules (`site.json`, [configuration.md](configuration.md)) or
one of the rules of the group or event it was posted in, or of the group or
event itself. The rules are the reasons here, so they are not in the reasons
file.

`POST /abuse-reports` with `{ "target_id": 123, "reason_key": "rule", "rule": "Be kind", "rule_profile_id": 456 }`.

| Field | Value |
| --- | --- |
| `reason_key` | `rule` |
| `rule` | The rule's title as the reporter read it, up to 100 characters |
| `rule_profile_id` | `0` for the server's rules, or the group's or event's id |

1. **A group's or an event's rule is checked:** it must be one of its rules
   now, and the thing reported must be the group or event, be posted in it,
   or be a reply in a thread posted in it. Otherwise `rule_not_applicable`.
2. **The server's rules are taken as given.** This service does not read
   `site.json`; the administrator reading the report has the rules in front
   of them.
3. **Stored with the report**, in `abuse_reports.rule_title` and
   `rule_profile_id`. The case answers with `rule`, `rule_profile_id` and the
   profile itself as `rule_profile`.
4. **Filtered like any reason:** `GET /abuse-reports/cases?reason=rule`.

### A group's own reports

A group's or an event's administrators see the reports against its rules:
`GET /abuse-reports/profiles/:id/cases` (`?status=open`, the default, and
`limit`, `start`), in the web app the **Reports** tab of its settings.

| Answer | Meaning |
| --- | --- |
| 200 | The cases with a report against its rules, newest first, each with those reports: `rule`, `details` and `created_at` |
| 403 | You administer neither it nor the server |
| 404 | There is no such group or event |

- **Nobody's name.** Who reported is shown to the server's administrators
  only.
- **Never what is about them.** A report on the group or event itself, or on
  something the viewer is answerable for, is left out: whoever is reported
  is not told.
- **They act where it is.** Deleting a post on its page closes its case, as
  for any deleted post. Deciding a case (Dismiss, Close) stays with the
  server's administrators, whose case it is.

## What administrators do

In the web app, under **Administration › Reports**. The endpoints:

| Endpoint | Does |
| --- | --- |
| `GET /abuse-reports/cases?status=open&reason=spam` | Lists cases, the most recently reported first, 20 at a time (`limit`, `start`). `status` is `open`, `actioned` or `dismissed`. `reason` is optional: with it, only the cases in which somebody gave that reason |
| `GET /abuse-reports/cases/summary` | `{ "open": n, "appeals": n }`, the open cases and the open [appeals](#appeals), for the number on the Administration menu |
| `GET /abuse-reports/cases/:id` | The case: what was reported and by whom, each report's reason and details, and the earlier cases the same thing has had |
| `POST /abuse-reports/cases/:id/resolve` | Closes it: `{ "status": "actioned" or "dismissed", "action": "…", "note": "…" }` |
| `POST /abuse-reports/cases/:id/reopen` | Opens a closed case again |

**The service records decisions. It does not carry them out.** Deleting a
post, disabling an account or archiving a group is done through the service
that owns it, under that service's own rules: an administrator who may not
archive a group cannot do it from here either. The app does the action first,
then records the case as `actioned` with what was done: `deleted`, `disabled`,
`archived`, `blocked`, `removed_as_spam`, `refused`, `warned` or `other`. A person or a
group reported can be removed as spam from its case, which is then closed as
`removed_as_spam` ([Removing as spam](account-lifecycle.md#removing-as-spam)).
An account from another network, or a post of one, can be refused from its
case, which is then closed as `refused`
([Profiles that are refused](federation.md#profiles-that-are-refused)); if
the case was closed first by the account being removed, it stays recorded as
`deleted`. A post can be given a content warning from its case, which is
then closed as `warned` ([A warning the administrators
gave](content-warnings.md#a-warning-the-administrators-gave)); the reasons
`needs_warning`, "Should have a content warning", and `needs_ai_label`,
"Made with AI, not marked", are for posts alone.

Two administrators deciding the same case at once get one decision recorded;
the second is told it was already decided (409). A closed case cannot be
reopened while a newer case for the same thing is open (409,
`newer_case_open`): use the newer one. Reopening a case that is open already
is answered 409 with `already_open`.

Each decision, and each reopening, is in the [moderation log](moderation-log.md).
Reopening clears the decision from the case; the log keeps the decision it
undid.

Nobody is emailed about a report. Administrators see the number waiting on
the Administration menu.

## Appeals

Somebody a decision of the administrators was about may ask, once, for it
to be looked at again (roadmap row 158). A decision is an entry in the
[moderation log](moderation-log.md#who-is-told) that can be appealed: a
post deleted or given a content warning, a profile turned off, deleted or
archived. Removal as spam cannot be.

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

## When the reported thing is deleted

There is nothing left to decide about something that no longer exists, so its
open case is closed as `actioned`, `deleted`, with nobody named as having
decided it.

- A **post or reply** is gone the moment it is deleted.
- A **person or group** is not: deleting one starts a 30-day wait during which
  it can be restored. Its case stays open until it is purged.

The service hears of this through an event. Events can be lost, so opening a
case also checks whether the thing still exists.

When a **person who filed reports** is purged, their reports are removed with
everything else they wrote. A case that other people also reported keeps going
with one report fewer. An open case that only they had reported is removed,
because no complaint is left to decide. A case already decided stays, as the
record of the decision.

This too arrives as an event, and nothing checks again if it is lost: the
reports then stay, naming an account that is only a reserved handle.

## Who sees what

| | Sees |
| --- | --- |
| The reporter | That their report was received. Nothing after that |
| The person reported | Nothing of the report, or of who made it. A content warning given from its case tells the post's author ([A warning the administrators gave](content-warnings.md#a-warning-the-administrators-gave)) |
| Their server, when the reporter ticked to tell it | On the fediverse, the reason and the words, from this server, never who made it. On Bluesky, the same from the reporter's own account, which Bluesky's moderators see |
| Another server reporting something here | Nothing of what is decided |
| Administrators and super administrators | Every case, every report, who made it, and where it was sent; every appeal, who made it, and who made the decision |

The network address a report came from is stored with it and is not shown in
the app. It is blanked 90 days after the report was filed; the report itself
stays.

Filing a report needs the `account:write` scope. Reading cases needs
`actors:read` and deciding them `actors:write`, on top of being an
administrator.

## Where the code is

| What | Where |
| --- | --- |
| The service | `abuse-report-service/` |
| Reporting something | `abuse-report-service/cmd/api/handlers/reports.go` (`Add`) |
| Telling its own server | `abuse-report-service/cmd/api/handlers/reports.go` (`forward`), `activitypub-service/cmd/api/handlers/reports_out.go`, `atproto-service/cmd/api/handlers/reports_out.go`, `atproto-service/bsky/session.go` (`CreateReport`), `anahita-libs/servicecalls/servicecalls.go` (`SendReport`) |
| Reports from other servers | `activitypub-service/cmd/api/handlers/reports_in.go` (`flagged`), `abuse-report-service/cmd/api/handlers/internal.go` (`addFromServer`), `anahita-libs/servicecalls/servicecalls.go` (`AddServerReport`) |
| The reasons list, and your own | `abuse-report-service/data/reasons/reasons.go` (`BuiltIn`, `Parse`, `Source`), `abuse-report-service/data/reasons/reasons.json`, setting `REASONS_PATH` |
| What administrators do | `abuse-report-service/cmd/api/handlers/cases.go`, `abuse-report-service/cmd/api/permissions/permissions.go` |
| Cases and reports | `abuse-report-service/data/repositories/cases.go`, tables `abuse_cases` and `abuse_reports` in `migration-job/schema/init.sql` |
| Appeals | `abuse-report-service/cmd/api/handlers/appeals.go`, `abuse-report-service/data/repositories/appeals.go`, table `appeals` in `migration-job/migrations/20261224000003_appeals.sql`; tests in `appeals_test.go` and `appeals_integration_test.go` beside them; made at sign-in, `cmd/api/handlers/internal.go` (`addAppeal`) and `anahita-libs/servicecalls` (`AddAppeal`) |
| When the reported thing is deleted | `abuse-report-service/cmd/api/handlers/events.go` (`Handle`) |
| Blanking network addresses after 90 days | `abuse-report-service/cmd/api/main.go` (`forgetOldAddresses`) |
| Limits: 20 reports an hour, from a person or a server, 1,000 characters | `abuse-report-service/constants/constants.go` |
| Tests of the rules | `abuse-report-service/cmd/api/handlers/handlers_test.go`, `abuse-report-service/data/repositories/cases_integration_test.go` |
| The web app | `src/containers/admin/Reports/`, `src/api/abuseReports.js` (anahita-web) |
