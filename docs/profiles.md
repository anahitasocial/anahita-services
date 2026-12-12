# Profiles

On the fediverse and Bluesky; groups on the fediverse only, and events stay on this server.

A profile is how an **actor** is shown: a person, a group, an event or a
channel. Every actor has an id, a name and a description, and a place in the
social graph: who follows it, who has blocked it, and, for a person, whom
they follow. Most of all, an actor owns things. The posts and updates on it
are its own, and following it is subscribing to them: what it posts comes to
its followers' home pages, and what its followers may post on it is its own
to choose.

The code and the API say **actor**; people using Anahita are only ever told
**profile**. This page is what every kind has alike. What only one kind has
is on its own page:

| Kind | What only it has | Its page | Its API |
| --- | --- | --- | --- |
| A person | An account, an account type, pronouns, tags in photos, who may quote them | [People](people.md) | `/people/` |
| A group | Made by members, rules to agree to, events it hosts | [Groups](groups.md) | `/groups/` |
| An event | A time, a place, going or maybe, a calendar file, being called off | [Events](events.md) | `/events/` |
| A channel | Only its admins post on it, as it; a website's feed it may read | [Channels](channels.md) | `/channels/` |

All four are served by actor-service, and kept in the graph as nodes of the
types in [The graph](the-graph.md).

## Contents

1. [What every profile has](#what-every-profile-has)
2. [Its address](#its-address)
3. [Its admins](#its-admins)
4. [Its domain](#its-domain)
5. [The API](#the-api)
6. [Where the code is](#where-the-code-is)

## What every profile has

Each is described once, on the page named.

| What | Said in |
| --- | --- |
| A name, a handle, a description and one link; a profile photo and a cover photo, each cut around its focal point | [Its address](#its-address); the pictures are identity-image-service's ([Photos](photos.md), [Focal points](photos.md#focal-points)) |
| Who may see it: an access level, and whether those it is not open to may ask to follow it | [Privacy](privacy.md#who-can-see-a-profile-or-a-group) |
| What may be posted on it, and by whom | [Permissions](permissions.md#posting) |
| Followers, follow requests, invitations and blocks | [Permissions](permissions.md#following), [Invitations](permissions.md#invitations) |
| Whether its new photos and videos may be downloaded | [Permissions](permissions.md#downloading-photos-and-videos) |
| Whether search engines may index it and its posts | [Web shell](web-shell.md#search-engines) |
| Being turned off, archived, deleted for thirty days, restored and purged | [Account lifecycle](account-lifecycle.md) |
| Being featured, for onboarding to offer | [Registration](registration.md#onboarding) |
| Being reported, and removed as spam | [Abuse reports](abuse-reports.md), [Account lifecycle](account-lifecycle.md#removing-as-spam) |
| Being suggested to follow | [Recommendations](recommendations.md) |
| A domain it proved it holds, and the mark that says so: people, groups and channels | [Its domain](#its-domain) |

## Its address

Every profile has a handle, unique among every kind: `ana`, `ten-forward`,
`warp-theory-seminar`. Its page in the web app is `/@handle`, whatever its
kind, and `GET /actors/:alias` says which kind a handle is and its id; a
handle with a server in it is somebody of another server or a group of one
(`rocinante@lemmy.example`, read then at `GET /groups/:id`). A
person chooses theirs when they sign up. A group's is made from its name,
and changes when it is renamed. An event's is made from its name when it is
made and stays, since invitations and calendars link to it. A website's is
chosen when it is connected.

Its posts are an RSS feed at its handle and `.rss`, `/@ana.rss`, while it
is public ([Web shell](web-shell.md#rss-feeds)).

## Its admins

A group, an event and a website are looked after by **admins**: people who
change it, choose who may see it and post on it, and add or remove other
admins. Whoever makes one is its first admin and its first follower. In the
web app an event's admins are called its **hosts**. A person looks after
their own profile and has no admins.

A group left without an admin is listed for the server's administrators to
appoint one ([Account lifecycle](account-lifecycle.md#groups-left-without-an-administrator)).

## Its domain

A person, a group or a channel proves it holds a domain, `example.org` or a
name under it, `news.example.org`, and is shown with a mark beside its
name ([roadmap row 63](plans/done/verified-domains.md)). Whoever may edit the
profile proves it: the person, the admins, or the server's administrators.

1. **The proof** is a TXT record at `_anahita.<domain>` holding the token
   the profile is given, `anahita-` and 32 hexadecimal characters, the
   record a channel proves its feed's site with
   ([Channels](channels.md#proving-a-domain)). A profile proves it by the
   record alone, not by the file a channel may use.
2. **One domain a profile, one profile a domain:** a domain another
   profile has proved, and not lapsed, is refused (`domain_taken`).
   Another domain in its place takes a new token, and the mark is off until
   it is found.
3. **The mark:** `verified` and `verified_domain` on the profile wherever
   it is sent, set by the proof alone, never by an edit. The domain is kept
   in punycode and sent in Unicode only when each of its labels is in one
   script, the usual defence against look-alikes.
4. **Looked at again every day** by syndication-worker, as a channel's
   proof is. Gone a week (`failing_since`), it lapses: the mark comes off,
   and the person, or the admins, are told (`domain_lapsed`). Found again,
   by the worker or by Check, it comes back.
5. **A channel with a feed** is verified by the domain its feed was proved
   on, with nothing more to do; its domain changes, or comes off, only with
   the feed (`has_feed`). Taking the feed off leaves the proof.
6. **On the fediverse,** a person or a channel that is on it is sent with
   the domain as a profile link, which Mastodon ticks once the site links
   back with `rel="me"`; the settings give the link to paste
   ([Federation](federation.md#what-other-servers-are-told)).

The routes are syndication-service's, beside a channel's proof, and the
gateway sends them there; `PUT` and `DELETE` need a step-up first, the
person proving who they are again at `/reauth/*`.

| Route, under `/people/`, `/groups/` or `/channels/` | What |
| --- | --- |
| `GET /:id/domain` | The domain, its state (`proving`, `verified`, `failing` or `lapsed`), the record's name and the token |
| `PUT /:id/domain` `{ "domain": "example.org" }` | Starts proving it, or another in its place: a new token |
| `POST /:id/domain/check` | Looks for the record now; found, the profile is verified |
| `DELETE /:id/domain` | Takes it off, and the mark with it |

## The API

Each kind keeps its own address for what every kind has: changing who may
see a group is `PATCH /groups/:id/access`, an event's is
`PATCH /events/:id/access`. The [API reference](api/index.html) lists them
under each kind, after what is that kind's own, as **every profile's**, and
says what each does under Profiles.

| What every profile has | Route, under each kind's address |
| --- | --- |
| Who may see it | `PATCH /:id/access` |
| What may be posted on it | `PATCH /:id/features` |
| Downloading its photos and videos | `PATCH /:id/download-default` |
| Whether search engines may index it | `PATCH /:id/search-engines` |
| Its admins | `GET`, `POST /:id/admins/`, `DELETE /:id/admins/:admin_id` |
| Turned off or on | `PATCH /:id/enabled` |
| Featured | `PATCH /:id/featured` |
| Archived | `POST /:id/archive` |
| Deleted, and what that would take with it | `DELETE /:id`, `GET /:id/deletion-counts` |
| Restored | `POST /:id/restore` |
| Purged | `DELETE /:id/purge` |
| Its domain (people, groups and channels; syndication-service's) | `GET`, `PUT`, `DELETE /:id/domain`, `POST /:id/domain/check` |

Not every kind has every one: a person has no admins and restores their
account by signing in; a website has nothing posted on it but its own feed,
so no features and no access to choose; only people and groups can be
removed as spam. Each kind's page in the reference has exactly its own.

What each is sent as: a person as `actor.PersonNode`, a group as
`actor.GroupNode`, an event as `actor.EventNode` and a channel as
`actor.ChannelNode`, each what every profile is sent (`ActorNode`) without
what only another kind has. `GET /actors/:alias` answers with
`actor.HandleResponse`.

## Where the code is

| What | Where |
| --- | --- |
| The routes, and which are every profile's | `actor-service/cmd/api/routes.go` (`Section`), `routes_shared.go` (`Shared`), and a file for each kind beside them |
| Groups, events and channels | `actor-service/cmd/api/handlers/group*.go`, `event*.go`, `channel*.go` |
| People | `actor-service/cmd/api/handlers/person*.go` |
| The shapes sent | `anahita-libs/responses/actor.go`, `actor-service/responses/` |
| Who may do what | `anahita-libs/permissions/actor.go` |
| Its domain: the routes, the proof, and the mark | `syndication-service/cmd/api/handlers/domain.go`, `anahita-libs/domains`, graph-grpc-service's `SetVerifiedDomain` |
