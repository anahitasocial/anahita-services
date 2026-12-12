# Events on other servers (roadmap row 200)

anahita-web roadmap row 200, split from row 73 by the user on 2026-12-06,
planned beside [federated-groups.md](federated-groups.md): "Devise your
cleanest architecture that fits within the existing Anahita graph
architecture and existing groups and events implementations." What the
active projects send is the baseline, and Anahita may do more (the user,
2026-12-06).

An event here is sent to the fediverse and to Bluesky by its host, and
people there answer going or maybe. People here answer events from the
fediverse the same way.

## Status

| # | What | Status |
| --- | --- | --- |
| 1 | An event here on the fediverse, sent by its host | ✅ |
| 2 | Going and maybe from the fediverse | ✅ |
| 3 | Events from the fediverse, and answering them from here | ✅ |
| 4 | An event here on Bluesky, and answers from here written there | ✅ |
| 5 | Going and maybe from Bluesky | ✅ |
| 6 | The web app, tried against Friendica and Mastodon, and the docs | ✅ |
| 7 | Tried from banu.io after the release, Bluesky with it | ➡️ |

Phase 1 built 2026-12-12: `event.actor.saved.v1` from graph-grpc-service
when an event's details are saved or it is called off; the `Event` at
`/ap/events/<uuid>` and its `Create`, `Update` and `Delete` from the host;
what was last sent kept short as `told_print`, so one change heard twice
is sent once. Tried against other servers in phase 6.

Phase 2 built 2026-12-12: `Accept`, `TentativeAccept`, `Reject` and the
`Undo` of an answer, to the event's address, through graph-grpc-service's
answer, after `CanRsvp`; the answer kept in `activitypub_follows` for an
`Undo` by its address alone. The graph now records an answer under the
answerer's own kind of profile, and tells only people here of a change or a
reminder. An event with rules takes no answer from elsewhere.

Phase 3 built 2026-12-12: `node.actor.activitypub-service.event.v1` among
the graph's profiles from elsewhere, with its times and no handle, listed
with the events here; read and answered at an event's address in
actor-service and nothing more; kept from a followed organiser's `Create`
and `Update`, gone with its `Delete`; answers from here sent on
`event.actor.rsvp.v1`, kept in `activitypub_follows` with going or maybe as
the state. Where it is held is not kept: its page there says. One with no
end is taken to end an hour after it starts.

Phase 4 built 2026-12-12: atproto-service hears `event.actor.saved.v1`,
`event.actor.rsvp.v1` and the event's profile on the bus, and writes the
host's `community.lexicon.calendar.event` record and its post, and each
answerer's `community.lexicon.calendar.rsvp`, kept in `atproto_sent` as
`event` and `rsvp`. The record is written again under the same name when the
event changes. No location is written: the lexicon's are for places, and
the public venue tagged on an event is left for later. No sweep looks for
what the bus lost.

Phase 5 built 2026-12-12: a second Jetstream connection in atproto-service,
for `community.lexicon.calendar.rsvp` from every account, made once
`atproto_sent` holds an event, with its own lock and `atproto_cursor` row
(id 2). An RSVP naming an event's record written from here is answered
through graph-grpc-service's answer for the profile kept for its author,
after `CanRsvp` and blocks, going when full being maybe; `#notgoing`, or
the record deleted, takes it back. Which event each record answered is
kept in `atproto_answers`. An event with rules takes none, as from the
fediverse.

Phase 6 done 2026-12-12: the web app shows an event from elsewhere as an
event, with its organiser as its host, no tabs, and its server under About
leading to its page there, which says where it is held; web-shell asks
search engines not to index its page here. Tried in the lab with Friendica
2026.05, both ways: an event from here in its follower's calendar, answered
going and maybe; one of Friendica's kept, moved there (people here told),
and answered from here. Found and fixed: an organiser removed here (refused)
left their events behind, with no host. graph-grpc's `DeleteRemoteActor` now
takes them first, and activitypub-service's `DeleteAllWith` the answers to
them. Friendica's `event_delete` sends nothing, which is Friendica's own
(federation-lab.md). Mastodon was read, not run: it shows an `Event` as a
post with its name and a link. Bluesky (phases 4 and 5) is tried from
banu.io after the release, at the user's word (2026-12-12), as groups were
(row 73), and so is the fediverse beyond the lab.

Released in v1.16.0 (services) and v1.8.0 (web) on 2026-12-12, and on
banu.io the same day. Row 200 is done at the user's word: trying it from
banu.io, Bluesky with it, is maintenance from then on.

## Contents

1. [What there is](#what-there-is)
2. [What the others do](#what-the-others-do)
3. [Settled](#settled)
4. [The graph](#the-graph)
5. [Phases](#phases)
6. [Not in this plan](#not-in-this-plan)
7. [Documentation](#documentation)

## What there is

1. **An event is a profile here** ([Events](../../events.md)): followed, and
   going is following it, with the answer, going or maybe, on the follow.
   Places are given under a lock on the event, and an invitation accepted
   when every place is taken is maybe.
2. **Its host** is the group or the channel that hosts it
   (`edge.actor.host.v1`), or else the person who made it. A person and a
   channel can be on the fediverse and connect a Bluesky account; a group
   can once [federated-groups.md](federated-groups.md) is built.
3. **Where it is held is not public.** The address and where to join online
   are shown only to whoever is going and whoever looks after it
   (`CanSeeOnlineURL`). A public venue can be tagged on it as a location.
4. **It stays here.** activitypub-service and atproto-service send no
   event, and read none.

## What the others do

Read in the projects' own code on 2026-12-06. Mobilizon is archived, and
the WordPress event bridge's extra fields (FEP-8a8e) are followed by none
of the projects below.

| | Friendica | Mastodon | Lemmy | Pixelfed, NodeBB |
| --- | --- | --- | --- | --- |
| Sends an `Event` | yes: `name`, `content`, `startTime`, `endTime`, `location` | no | no | no |
| Reads an `Event` | as an event | as a post: its name and a link (`CONVERTED_TYPES`) | as a post in a community (`PageType::Event`) | no |
| Going, maybe, not going | `Accept`, `TentativeAccept`, `Reject` of the event, sent to its organiser | | | |

On the AT Protocol the shared lexicons are Lexicon Community's:

| Record | Fields |
| --- | --- |
| `community.lexicon.calendar.event`, in the host's repository | `name`, `description`, `createdAt`, `startsAt`, `endsAt`, `mode` (`#inperson`, `#virtual`, `#hybrid`), `status` (`#scheduled`, `#cancelled`, …), `locations`, `uris` |
| `community.lexicon.calendar.rsvp`, in the answerer's | `subject` (the event's record), `status` (`#going`, `#interested`, `#notgoing`) |

Bluesky's app shows neither: an event is seen there only through a post
that links to it. Smoke Signal, the app the lexicons came from, closed in
July 2026 by one account of it; atmo.rsvp still uses them.

## Settled

Proposed here, for the user to read.

1. **An event goes out with its host,** with no switch of its own: when it
   is open to everybody and its host is on the fediverse, or has a Bluesky
   account connected. An event hosted by a group goes to Bluesky only once
   groups do.
2. **On the fediverse it is an `Event`,** at `/ap/events/<uuid>`, its host
   as `attributedTo`, sent by the host's `Create` to the host's followers'
   servers. A group's is repeated by the group, with `audience`, as its
   posts are.
3. **What it says** is Friendica's, and a little more:

   | Field | From the event |
   | --- | --- |
   | `name` | Its name |
   | `content` | A first line saying when, then its description, as HTML: Mastodon shows only the name and a link |
   | `startTime`, `endTime` | When, in UTC |
   | `timezone` | The zone it was made in, so a calendar elsewhere can say it as the host does (more than Friendica) |
   | `eventStatus` | `EventScheduled`, or `EventCancelled` once called off (more than Friendica) |
   | `location` | A public venue tagged on it, as a post's location goes. Never the address, and never where to join online |
   | `url`, `image` | Its page here, its cover photo |
   | `tag` | Its hashtags |

4. **Changed, it is sent again** as an `Update`; called off, as an `Update`
   with `EventCancelled` and its first line saying so, since Friendica
   reads no status; deleted, as a `Delete`. Archived, nothing is sent.
5. **Answers from the fediverse are follows,** as answers here are:
   `Accept` of the event is going, `TentativeAccept` maybe, `Reject` or an
   `Undo` takes the answer back. Each is made through the same rules as an
   answer here, by actor-service (`CanRsvp`, the places under the lock),
   for the profile kept for whoever answered. Going when every place is
   taken is maybe, as for an invitation accepted then. The hosts are told
   as of any answer.
6. **Who is going is never sent,** only how many, as for followers. Nobody
   elsewhere is sent the address or where to join online: they read on the
   event's first line what the host chose to say there.
7. **What is posted on an event stays here,** for whoever answered, as now.
8. **An event from the fediverse** is kept when somebody here follows its
   organiser and the organiser sends it, as a profile from elsewhere of a
   type of its own, `node.actor.activitypub-service.event.v1`, hosted by
   the organiser (`edge.actor.host.v1`). It is listed where events are,
   gated as any is. Answering it is following it, as here, and is sent as
   `Accept`, `TentativeAccept` or the `Undo` of either to the organiser,
   for somebody on the fediverse. Reminders, and telling of a change or of
   calling off, come with it, since it is an event like any.
9. **On Bluesky, written by its host's connected account:** a
   `community.lexicon.calendar.event` record, and a post linking to the
   event's page, which is what Bluesky's app shows. `mode` says in person,
   online or both, and nothing of where; `status` is `#scheduled` or
   `#cancelled`; `uris` holds its page; `locations` a public venue alone.
   Changed, the record is written again; the post, which Bluesky does not
   let be edited, stays. Deleted, both are.
10. **An answer here goes to Bluesky** as a
    `community.lexicon.calendar.rsvp` record in the answerer's own
    repository, when they have connected one and the event has a record
    there: going is `#going`, maybe `#interested`. Taken back, the record
    is deleted.
11. **Answers from Bluesky** are read by a second Jetstream stream,
    `community.lexicon.calendar.rsvp` alone, from every account, since the
    people who answer are not ones somebody here follows. One is kept only
    when its `subject` is an event's record written from here: `#going` is
    going, `#interested` maybe, `#notgoing` or a deleted record takes the
    answer back, through the same rules as in item 5.

## The graph

One change: an event from elsewhere, `node.actor.activitypub-service.event.v1`,
among the profiles from elsewhere (`IsRemoteActorType`), with what makes an
event an event (when it is, its zone, whether it is called off) kept as
for an event here. `edge.actor.host.v1` is from a group today, and may then
be from a profile from elsewhere.

Answers are what they are now: `edge.actor.follow.v1` with going or maybe
on it, from a profile here or elsewhere. Which record or activity each
answer from elsewhere came as is kept by the service that read it, as
follows are (`activitypub_follows`), for undoing it.

## Phases

1. **An event here on the fediverse.** `/ap/events/<uuid>`; the `Create`,
   `Update` and `Delete` from its host, on the bus events actor-service
   sends now (made, changed, called off, deleted). activitypub-service.
2. **Answers from the fediverse.** `Accept`, `TentativeAccept`, `Reject`
   and `Undo` of an event here, through actor-service's answer.
3. **Events from the fediverse.** The node type; a `Create` of an `Event`
   from a followed organiser kept, its changes followed; answering it sent
   to the organiser.
4. **An event here on Bluesky.** The event record and the post, from the
   host's connected account; answers here written as RSVP records.
   atproto-service.
5. **Answers from Bluesky.** The second Jetstream stream; answers matched to
   events here.
6. **The web app, tried, written down.** Answers from elsewhere shown among
   who is going by their handle; an event from elsewhere shown as an event,
   its address and the way to join being whatever its organiser wrote;
   tried in the federation lab against Friendica and Mastodon, and against
   Bluesky with a test account that is nobody's own; then
   [federation.md](../../federation.md) and [events.md](../../events.md).

Phases 1 and 2 need nothing of the groups plan; an event hosted by a group
goes out once the group can (its phase 3).

## Not in this plan

1. **Events from Bluesky,** read from other apps' calendar records: no
   Bluesky app shows them, and few are written since Smoke Signal closed.
2. **FEP-8a8e's further fields** (`attendees`, `maximumAttendeeCapacity`,
   `joinMode`, `ical`), which none of the active projects read.
3. **Reminders sent elsewhere** as an `Announce`, as the WordPress bridge
   does: people here are reminded already, and elsewhere their own server
   decides.

## Documentation

1. [federation.md](../../federation.md): events going out and coming in, and
   answers both ways, on the fediverse and on Bluesky.
2. [events.md](../../events.md): "it is not on the fediverse or Bluesky" made
   true no longer; [the-graph.md](../../the-graph.md): the new type, and the
   host edge from elsewhere.
3. anahita-web: the roadmap, `docs/README.md` and the CHANGELOGs.
