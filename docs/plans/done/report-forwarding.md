# Reports sent to other servers (roadmap row 177)

*Asked for by the user on 2026-11-22, from FediDB's list ("Forward reports
to other servers"). Planned and built 2026-12-05. See anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order.*

## Contents

1. [Why](#why)
2. [What there is](#what-there-is)
3. [What the neighbours do](#what-the-neighbours-do)
4. [Decided by the user](#decided-by-the-user)
5. [Proposed](#proposed)
6. [Phases](#phases)
7. [Documentation](#documentation)
8. [Status](#status)

## Why

A post or a profile from another server can be reported here, and this
server's administrators can refuse it here; but only its own server can
take it down. Until now, nobody there heard of it. And a report made on
another server about somebody here went nowhere.

## What there is

[Abuse reports](../../abuse-reports.md): anything can be reported; each
report joins its thing's case, one case for each thing open at a time; an
administrator decides the case, and from the case can refuse an account or
a post from another server. Who reported is shown to the administrators
alone. `abuse_reports.reporter_id` is required: every report is a person's.
The reasons file has `atproto_reason` for each reason, "for when reports
are sent to other servers".

activitypub-service has the server's own actor (`/ap/actor`, an
`Application`), which signs what it asks in nobody's name, and a delivery
queue that tries again (`activitypub_deliveries`). atproto-service keeps
the session of each person's connected Bluesky account. The services call
each other on an internal port (`servicecalls`, row 124).

## What the neighbours do

Read to work with them, not to copy them.

| | Sends | Receives |
| --- | --- | --- |
| Mastodon | A `Flag` from its server's actor, to the reported account's inbox, when the reporter ticks "forward"; also to the servers the reported posts replied to | A `Flag` opens a report from that server's actor, about accounts and posts there; reports from a domain can be refused |
| Vernissage | The same, to the shared inbox; the words are the category, then the comment | The same |
| Pixelfed | Nothing | A `Flag` is kept apart, as a report from that server |
| Bluesky | `com.atproto.moderation.createReport`, from the reporter's own account, through their PDS, to a moderation service (Bluesky's is `did:plc:ar7c4by46qjdydhdevvrndac`) | Not a server's to receive: reports go to moderation services |

A `Flag` is: `actor`, the server's actor; `object`, the profile, then the
posts; `content`, the words. None of the three names who reported.

## Decided by the user

On 2026-12-05:

1. **The reporter chooses,** with a tick in the report dialog, off unless
   ticked; it is sent at once.
2. **The reason and the words are sent,** never the name.
3. **A report from another server opens a case,** or joins the thing's
   open one, as any report does.
4. **Bluesky through the reporter's own account,** as Bluesky works, the
   dialog saying that it names them. Bluesky and the Atmosphere live by
   other rules than the fediverse, and are met in their own way.
5. **Mastodon's sending to the servers the posts replied to is left out:**
   one report goes to one server, the one that can act.

## Proposed

Claude Code's, on 2026-12-05.

### Sending to the fediverse

1. **`POST /abuse-reports` takes `forward: true`,** accepted only for a
   post or a profile from another server on the fediverse; otherwise
   `forward_not_possible`. Reporting again with the tick sends again.
2. **abuse-report-service asks activitypub-service,** on the internal port,
   to send it: the thing's address, its author's, and the words.
3. **activitypub-service sends a `Flag`** from the server's actor to the
   author's shared inbox, or their inbox, through the delivery queue:
   `object` the author, then the post; `content` the reason's English name,
   then the words (for a rule, "Breaks a rule: " and its title).
4. **The report records it:** `forwarded_to` (the server) and
   `forwarded_at`. The case shows "Sent to social.example" under the
   report.

### Sending to Bluesky

1. **The same tick, for a post or a profile from Bluesky,** offered only to
   somebody with a connected Bluesky account; it says "Sent from your
   Bluesky account, @handle. Bluesky's moderators see it is yours."
2. **atproto-service sends `com.atproto.moderation.createReport`** with
   that person's session, through their PDS, to Bluesky's moderation
   service: `reasonType` from the reason's `atproto_reason`
   (`reasonOther` when it has none, and for a rule: this server's rules
   are not Bluesky's),
   `reason` the words, `subject` the account (`repoRef`) or the post
   (`strongRef`, its `cid` read from its PDS).
3. **Recorded as for the fediverse,** `forwarded_to` being `bsky.app`.

### Receiving from the fediverse

1. **activitypub-service takes a `Flag`** signed by its actor, as every
   activity: a refused server is not listened to already. Its `object`'s
   addresses are read for profiles and posts here; any from elsewhere are
   ignored; 20 at most.
2. **For each thing here, abuse-report-service is asked,** on the internal
   port, to add a report from that server: `reporter_id` 0,
   `reporter_server` its domain, the reason `from_server`, "Reported by
   another server", built in as `rule` is; the words, cut at 1,000
   characters. One sent twice is one report, by the unique key below.
   Each post here that it names; the profile only when it names no post
   here, so a report is one case for each thing, not one more for the
   profile every time.
3. **One report for each server in a case,** as for a person: the unique
   key becomes the case, the reporter and the server.
4. **At most 20 an hour from one server;** past that, the `Flag` is taken
   and dropped, and the log says so.
5. **The case shows the server** where a person's name would be.

### The interface

1. **The tick,** under the words in the report dialog, only where it can be
   sent: "Also tell social.example", and beside it the line that says what
   is sent. Its height is kept whether shown or not, so nothing jumps.
2. **The case** shows a report from another server with the server's name,
   and a sent one with "Sent to …".

## Phases

1. **Sending to the fediverse,** with the tick. About half a session.
2. **Receiving from the fediverse.** About half a session.
3. **Sending to Bluesky.** About half a session.

## Documentation

1. `docs/abuse-reports.md`: sending, receiving, who sees what.
2. `docs/federation.md`: `Flag`, in and out; Bluesky's reports.
3. `docs/features.md`: "Forward reports to other servers", yes.
4. anahita-web: the dialog and the case, in `docs/`.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. Sending to the fediverse | ✅ | 2026-12-05. Tried on the development stack against a stand-in server, `holden.test`: the `Flag` queued from the server's actor to its shared inbox |
| 2. Receiving from the fediverse | ✅ | 2026-12-05. abuse-report-service answers on port 8443, with a certificate of its own. Tried on the development stack with a `Flag` signed by a stand-in on `holden.test` |
| 3. Sending to Bluesky | ✅ | 2026-12-05. The dialog waits for whether the reporter's account is connected, so the tick does not arrive late. Spam was given its `atproto_reason`, `reasonSpam`. Tried on the development stack with a stand-in account on a `.test` server, which nothing reaches: never against Bluesky itself |

Planned and done 2026-12-05.
