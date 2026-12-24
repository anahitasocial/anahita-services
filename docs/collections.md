# Collections

On the fediverse and Bluesky; timelines on the fediverse only.

Posts gathered and put in order by somebody: a reading list, the best of
a year, the posts of a project. A collection is a post of its own, with a
title, a description and a cover, and holds up to 100 posts of any kind.
curation-service serves it, and **timelines**, a kind of collection of
their own, whose posts each carry a date and a caption and are read in the
order of their dates ([Timelines](#timelines)); the plan is
[collections.md](plans/done/collections.md), roadmap row 66. A post of several
photos is an album already, and is not a collection ([Photos](photos.md)).

## Contents

1. [What a collection is](#what-a-collection-is)
2. [Drafts](#drafts)
3. [What is in it](#what-is-in-it)
4. [Who sees what](#who-sees-what)
5. [Timelines](#timelines)
6. [Recorded timelines](#recorded-timelines)
7. [Narrowing by tags](#narrowing-by-tags)
8. [Pinned collections](#pinned-collections)
9. [Playing a collection](#playing-a-collection)
10. [On other servers](#on-other-servers)
11. [Routes](#routes)
12. [Where the code is](#where-the-code-is)
13. [What is not built](#what-is-not-built)

## What a collection is

A media node of the type `node.medium.curation-service.collection.v1`,
on any kind of profile: a person, a group, an event or a channel. Its
`name` is its title, up to 100 characters and required; its `body` what
it gathers, as Markdown; its cover an article's, put up with
`POST /covers/:id/`.

Everything a post has, a collection has: who may see it (`access`), likes,
replies and who may reply, reposts, quotes and who may quote, the pin of
its profile, hashtags and mentions in its description, reports, saving,
its language, deleting and purging. It is listed on its profile, comes
into the home and profile feeds as a post, and a custom feed of every
kind has it.

Who may make one on a profile is a feature permission, as for every kind
of post (`graph-grpc-defaults/actor_features/`): a person's followers'
level on a person, a group and an event, its admins on a channel. A
server that does not want them says so in its `instance.json`:
`{ "service": "curation-service", "enabled": false }`
([What a server offers](instance-features.md)).

## Drafts

A collection is curated where posts are found, not in the composer, which
is for making posts: Add to collection on any post makes one, with its
title and its audience, as a **draft** (`draft`), holding that post
(the user, 2026-12-07).

1. **Seen by whoever made it alone,** as an article's draft is, and in no
   list but their drafts (`GET /collections/:owner_id/?drafts=1`). On a
   channel too: it is the admin's who made it until it is published, then
   the channel's ([Channels](channels.md#who-wrote-it)).
2. **Posts go in and out of it** as in any collection; each is a citation
   from the moment it is put in, with who put it in.
3. **Nobody is told and nothing is sent** while it is a draft: the
   authors of its posts could not open it, and other servers are sent
   nothing of it.
4. **Published** (`POST /collections/:id/publish`, by whoever made it,
   once), it is dated now and seen by whoever its audience says. Then its
   profile's subscribers are told of it (`collection_add`), the authors of
   the posts in it are told, one line for each collection
   ([Notifications](notifications.md#several-as-one)), and, when it is
   public, its profile's followers' servers are sent it.

Collections made before drafts count as published.

## What is in it

Each post in a collection is an `edge.medium.citation.v1` from the
collection to the post, the one edge an article's embedded posts are
([The graph](the-graph.md)). So:

1. **Its place is the edge's `ordering`,** from 1. A post put in goes to
   the end; a new order is sent whole, and is refused unless it names
   every post in the collection, each once.
2. **It is cited.** The post lists the collection under Cited by
   (`GET /notes/:id/cited_by`), and its `citation_count` counts whoever
   made the collection once, as for an article.
3. **What it may hold:** any post but a reply or another collection, each
   once, up to 100 (`MaxItems`).
4. **Taking one out** takes its edge away, and its citation with it.
   Deleting the collection takes all its edges away and leaves the posts
   alone; deleting a post takes it out of every collection.

Whoever may change the collection puts posts in, takes them out and orders
them: the profile it is on, or its admins or hosts, and nobody else; nothing
goes in a profile's collections without its consent (the user,
2026-12-08). Its `collection` and `timeline` settings (`add_permissions`)
say whether its followers may ask: `admins`, the default, or `approve`;
the profile names the kinds a viewer may ask for in `authorized.asks`.
Then a follower's `PUT` answers `202`, and the post waits for approval,
in a timeline with the date and caption asked for: an
`edge.medium.item-request.v1` from the collection to the post, by
whoever asked, in no list of its posts, counted as no citation and told
to nobody but whoever may change the collection
(`collection_item_request`, [Notifications](notifications.md)). They see
it in `GET /collections/:id/requests`, every one, and approve it (`POST
.../requests/:post_id/approve`), when it goes in as put in by whoever
asked, or decline it (`DELETE .../requests/:post_id`); whoever asked sees
their own there, and in `waiting` beside what Add to collection ticks,
and may withdraw it. At most 100 wait for one collection
(`requests_full`), and not in a draft. Whoever put a post in may take it
out; its date and caption are the profile's. A post put in by somebody
other than the profile or whoever made the collection carries `added_by`
in the list of posts, and its card says who. They may put in any post they can see, of anybody, as anybody may
cite a post in an article. Its author may always take their own post
out. One person puts in at most 200 posts an hour, every attempt counted
in Valkey (`ItemsPerHour`, `curation-service/constants`): two whole
collections in one sitting; past it, `429`.

**Suggested collections.** Add to collection marks those of a profile's
collections that suit the post (`GET /collections/suggested/:post_id`):
the ones holding posts with its hashtags first, then the ones holding its
author's posts, the viewer's most recently added to first among equals;
at most three, none holding it already, each one the viewer may see.
They are worked out from the profile's collections and the post alone,
when asked, and nothing is kept (the user, 2026-12-07).

Its author is told (`collection_item_add`, in the reposts kind of
[Notifications](notifications.md)), when they may see the collection and
did not put it in themselves: the news leads to the collection, from
where they can take it out. Of a draft, they are told when it is
published, of each of their posts in it then; several of theirs in one
collection are one line of their list. Taken out, by anybody, the news
goes too.

## Who sees what

1. **The collection,** whoever its `access` admits.
2. **Each post in it,** only somebody who could see that post anyway,
   through the gate every list of posts goes through: a public collection
   holding a followers-only post shows it to followers and to nobody
   else. Posts by somebody blocked, either way, are left out.
3. **The total** of `GET /collections/:id/items` is of the posts the viewer
   can see: nothing stored would tell a stranger that hidden ones are
   there. A collection read on its own or in a list carries the same
   number, `item_count`, counted the same way, for the web app to show
   under its title.

## Timelines

A timeline is a collection whose posts each carry a **date**, as precise
as it is known, and, if its curator writes one, a **caption**, as a
gallery's wall card beside a work, and are read in the order of their
dates: the steps of a project, the history of a place (decisions 16, 27,
28 and 58 of [the plan](plans/done/collections.md)). A media node of its own
type, `node.medium.curation-service.timeline.v1`, served by the same
handlers as a collection's at `/timelines/`, with everything a collection
has: drafts, Publish, pins of its own, suggestions, who may put posts in.
Neither kind holds the other, nor one of its own.

1. **A date as precise as it is known,** kept on the post's edge, in its
   `meta`, with the zone it was given in:

   | `precision` | `date` | Shown as |
   | --- | --- | --- |
   | `year` | `1912` | 1912 |
   | `month` | `1912-04` | April 1912 |
   | `day` | `1912-04-15` | 15 April 1912 |
   | `minute` | `1969-07-20T20:17Z` | 20 July 1969, 20:17, in the reader's own time |

   Years from 1 to 9999, as the browser's own date inputs take them.
2. **A post goes in at its own date,** to the minute, and no caption,
   unless a date or a caption is sent with it (`PUT
   /timelines/:id/items/:post_id` `{date, precision, caption}`). Sent again
   for a post in it, by whoever may change the timeline, they change the
   post's date or caption; one left out stays, and an empty caption takes
   it away. A caption is the timeline's, not the post's: a few words or a
   short paragraph, its lines kept and its ends trimmed, different in each
   timeline the post is in, and the post itself never changes. A date not
   of its precision, or a caption over 500 letters, is refused:
   `date_invalid`.
3. **In the order of their dates,** kept in each edge's `ordering`, the
   earliest first; of two that begin together, 1912 and 15 April 1912,
   the less precise first, then as moved by hand: a new order sent
   (`PATCH /timelines/:id/items`) settles only what the dates do not.
4. **Newest first** is the timeline's own setting, its owner's
   (`newest_first`, when made or with `PATCH /timelines/:id`), kept in its
   `meta`: its posts are then listed the last first. Oldest first when it
   is not set.
5. **Each post in its list** carries its `dated`: `{date, precision,
   caption}`.

The code is `anahita-libs/timelines`, its tests beside it, and the
handlers' in `curation-service/cmd/api/handlers/timelines_test.go`.

## Recorded timelines

A timeline can gather its own posts: what a custom feed's terms find in its
window, a conference's or a story's, at once as it is made and then again
while it records (anahita-web roadmap rows 203, 206 and 220; [the
plan](plans/done/generated-timelines.md) and the web app's
[recorded-timelines.md](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/done/recorded-timelines.md)).
It is sent to `POST /timelines/:owner_id/` with the rest, as JSON:

```json
{
  "title": "Ceres Station 2026",
  "access": "public",
  "draft": true,
  "generate": {
    "definition": { "filters": { "hashtags_any": ["ceres"], "media_types": ["photo"] }, "match": "any" },
    "start": "2026-12-14T09:00:00-07:00",
    "days": 3
  }
}
```

1. **The terms are a custom feed's definition,** read and checked by the
   feeds' own code (`feeds.Parse`), under the same rules and limits, and
   refused for the same reasons, `too_broad` among them ([Custom
   feeds](feeds.md#the-definition)): one set of terms for both, so that a
   change to a feed's is a change to a timeline's. An area around wherever
   the reader is has no place in one: `near_live`. Replies are never
   gathered, nor collections.
2. **Its window** is from its `start`, as RFC 3339, now or in the past, to
   its `end`, if it has one, or else to now: a start still to come, or an
   end not after it, is `times_invalid`. A start may be as far back as
   its maker likes, years: the window is read only until it finds more
   than a timeline holds.
3. **As its maker may see them,** read as a feed is, by the graph
   (`FeedCustomService.Browse`, with `gathering`), a page of 40 at a time from the end back
   to the start; then, of those, **the profile's own and what is public**
   (the user, 2026-12-16; `mayGather`): any post on the profile the
   timeline is on, whoever may see it, so a private group's or event's
   timeline holds its own private posts and a person's their own; any
   other only when the post and the profile it is on are both public.
   Never an unlisted post from another server, nor a post by somebody on
   another server who did not choose to be discovered, whoever the maker
   follows, for a timeline is read by others (roadmap row 229 of
   anahita-web; [Federation](federation.md#posts-coming-in)). A
   post put in by hand is its maker's choice, as before. Its readers then
   see each post only where they could see it anyway
   ([Who sees what](#who-sees-what)). `POST /timelines/generate/preview`
   takes the profile as `owner_id`, the viewer's when left out.
4. **At most a timeline's 100 posts:** past that nothing is made, and the
   terms or the times are to be narrowed, not the posts cut
   (`too_many_posts`). `POST /timelines/generate/preview` `{generate}`
   counts what the window holds so far, up to 100, with `too_many` past
   that.
5. **Each at the minute it was posted,** with no caption, put in by its
   maker. The web app makes it newest first (`newest_first`). It is a
   draft, whatever `draft` says, and its posts' authors are told when it is
   published, as for any draft ([Drafts](#drafts)).
6. **Sixty an hour,** made, counted or recorded, for each person: each
   reads a feed through (`429`).

### Recording

A timeline made with `generate` is a recorded one. With `days`, it records
from the moment it is made; without, it is made stopped, its window
gathered once. The web app's **Record** sends `days` and a start of now;
its **Capture** sends a start and an end and no `days`.

1. **While it records,** curation-service reads its whole window again
   every hour, or every day where the server allows only that, as its
   maker may see the posts then, and puts in each one never in it, at the
   minute it was posted. A post that arrived late from another server gets
   in; one its maker took out stays out. Each post's author is told, as
   when a post is put in by hand.
2. **Record** (`POST /timelines/:id/recording`) runs it for its days from
   then, or until its end if that comes first and is still to come, and
   gathers its window at once. With an end already past, it keeps looking
   within the window for posts that arrive late. **Stop** (`DELETE`) stops
   it; nothing is final, and Record again reads the whole window, what was
   posted while it was stopped too.
3. **Record with terms** (`POST /timelines/:id/recording` with
   `generate`) records any timeline its maker may change, a draft or
   published, one made by hand too, or changes what a recorded one
   gathers. With `days` it runs for them from now; without, its window is
   gathered once and it stays stopped. Its terms are read before anything
   is kept, so terms that find more than 100 posts change nothing
   (`too_many_posts`). What is in it stays, and what was taken out stays
   out. `publish_when_done` is a draft's alone. The web app offers it as
   **Record** in a timeline's menu, or **Change what it gathers** on one
   that has a recording.
4. **It stops by itself** when its days are up, when it holds 100 posts,
   when its terms find more than that or are refused, and when its maker
   may no longer change it or is gone. What it gathered stays; it is
   deleted with its timeline.
5. **Published when done,** where it was made with `publish_when_done`:
   when a run ends by itself, its days up or its 100 posts gathered, its
   draft is published as its maker, as Publish does, unless it was
   published meanwhile. Stopped by hand, or stopped for any other reason,
   it stays a draft.
6. **Its maker sees it:** `GET /timelines/:id/recording` gives its terms,
   with the people and places they name, to change them by, its window,
   its days, whether it records, and its run's start and end.
   `GET /timelines/recordings?ids=` says which of up to 50 timelines
   record now, with their runs, once for a page of a list. Nobody else is
   told a timeline is recorded.
7. **Refused:** a way of recording the server does not offer, or one where
   it records nothing (`every_invalid`); more days than the server lets a
   recording run (`recording_too_long`).
8. **One copy at a time** gathers, every minute, the recordings whose time
   has come, taking turns with a MySQL lock as atproto-service's Jetstream
   reader does. A recording is a row of `curation_recordings`: its terms,
   start and end, days, how often, its run, its next time, the posts it
   has gathered, and whether it is published when done.

The code is `curation-service/cmd/api/handlers/generate.go`,
`handlers/recording.go` and `data/repositories/recordings.go`, their tests
in `generate_test.go` and `recording_test.go`. A collection is made empty:
only timelines are recorded.

## Narrowing by tags

`GET /collections/:id/items?include=tags` gives each post its hashtags,
locations and the profiles it names (`hashtags`, `locations`, `mentions`;
[Hashtags and locations](hashtags.md#a-posts-tags-in-a-list)), all read
in one go for the page. Without `include`, the posts come as they always
have. With them, a page holding a collection's posts can **narrow** it:
keep only the posts that carry the tags chosen, without asking the server
again, as against **filtering**, which asks again with parameters. The
web app's collection page does, in its Narrow dialog: several tags chosen
together, a post staying only if it has them all (roadmap row 204,
[the plan](plans/done/collection-narrowing.md)).

## Pinned collections

A profile pins up to six of its own collections to the top of its
Collections tab, in the order it chooses; the web app lists them first,
then the rest. Each pin is an edge from the profile to the collection,
`edge.medium.collection-pin.v1`, its place in `ordering`, as a person
keeps feeds on their home page. Whoever runs the profile sets them, the
whole list at once, which pins, unpins and orders them alike
(`permissions.RunsProfile`: the person, or a group's, an event's or a
channel's admins). They are read as each viewer may see them: one they
may not is left out. Apart from the profile's one pinned post
([Pinned posts](permissions.md#pinned-posts)), which a collection can
also be. Other servers are not told: no specification says how.

## Playing a collection

In the web app, a collection that holds audio or video has Play all, a
play button after the light box's at the foot of its card (roadmap row
245). Its audio and video posts play one
after the other in the light box, in its order, each moving on when it
ends: a video in the light box, a sound in the app's one player at the
bottom of the screen. Photos and text are not in it; opening a post steps
through every post of the collection instead. Up next lists what plays,
numbered, with Shuffle: at the top of the light box's side panel on a
wide screen, open under the video on a mobile until it is folded to one
line. Closing the light box ends it.

It stays on this server, and the services have no part in it: the web app
plays the posts `GET /collections/:id/items` gives it, and nothing is kept
of what was played. A timeline is not played; it has its own viewer.

## On other servers

A public collection on its author's own profile goes where their posts
go, as a post does, and a timeline the same, each of its items with its
date and caption ([Federation](federation.md#posts-going-out)):

- **To the fediverse** as an `OrderedCollection`, the addresses of the
  posts in it that a visitor could see, with an `Add` or a `Remove` for
  each post put in or taken out, and, once, a post that tells timelines
  of it, for the servers that show no `OrderedCollection`: its title,
  description, cover and page here
  ([Posts going out](federation.md#posts-going-out)).
- **To Bluesky** as a post of its title and description, with a card that
  leads to its page here, its cover the card's picture
  ([Bluesky](federation.md#bluesky)).

Its replies go with it. On the fediverse a reply here answers the post
that told timelines of the collection, so Mastodon shows it under that
post, and a reply from there to that post is kept under the collection,
by the collection's rule for who may reply
([Replies](federation.md#replies)). On Bluesky they answer the
collection's post there.

**From other servers** (decision 48): the collections and timelines of
somebody followed from here, on another Anahita server or on Pixelfed,
are kept as they are there, their posts in their order, and kept current
as they change there ([Posts coming
in](federation.md#posts-coming-in)). They are read-only here: listed in
their author's Collections and Timelines tabs, which a profile from
another server shows only when some are kept, and nobody here may put a
post in one, or ask to.

A person's download of their data has each of their collections with
its posts, in order ([Data export](data-export.md)).

## Routes

All through the gateway's `/collections/`, and a timeline's the same at
`/timelines/` (`GET /timelines/:owner_id/`, `PUT
/timelines/:id/items/:post_id` with its date and caption, and so on). Reads
need no token; every change needs one with `media:write`. The API
reference has each, from the code ([curation-service](api/index.html)).

| Route | Who | What |
| --- | --- | --- |
| `GET /collections/:owner_id/` | anybody | A profile's collections, without their posts |
| `GET /collections/:owner_id/?drafts=1` | signed in | The viewer's own draft collections there |
| `POST /collections/:owner_id/` `{title, content, access, language, reply_access, quote_policy, draft}` | the profile and its admins | Make one, empty; with `draft`, a draft |
| `POST /timelines/:owner_id/` `{..., generate}` | the profile and its admins | Make a timeline, a draft, with the posts a custom feed's terms find in its window, recorded for `days`, published when done with `publish_when_done` ([Recorded timelines](#recorded-timelines)); `too_many_posts`, `times_invalid`, `near_live`, `every_invalid`, `recording_too_long`, a feed's own reasons; `429` past 60 an hour |
| `POST /timelines/generate/preview` `{generate}` | signed in | How many posts it would gather, up to 100, and `too_many` past that |
| `GET /timelines/recording` | anybody | How often a recorded timeline gathers (`every`), and how many days each Record runs (`days`) ([Recording](#recording)) |
| `GET /timelines/recordings?ids=` | whoever may change them | Which of up to 50 timelines record now, with their run's start and end, for a list's clocks; the others left out |
| `GET /timelines/:id/recording` | whoever may change it | Its recording: its terms (`definition`) and the people and places they name that the viewer may see (`references`), its window, days, whether it records, its run's start and end, and its next gathering; `404` for a timeline made by hand |
| `POST /timelines/:id/recording` | whoever may change it | Record: run it for its days from now, its window gathered at once; with `generate`, record those terms instead, on any timeline ([Recording](#recording)); `every_invalid` where the server records nothing |
| `DELETE /timelines/:id/recording` | whoever may change it | Stop: nothing more is gathered until Record; what it gathered stays |
| `POST /collections/:id/publish` `{access}` | whoever made it | Publish a draft; `409` when it is published already |
| `GET /collections/:id` | anybody it is shown to | One collection, with `item_count`, how many of its posts the viewer may see |
| `PATCH /collections/:id` `{title, content, language}` | whoever may change it | Its title and description |
| `DELETE /collections/:id` | whoever may delete it | Delete it; its posts stay |
| `GET /collections/:id/items` | anybody it is shown to | Its posts in order, as the viewer may see them; `include=tags` for each one's hashtags, locations and mentions |
| `GET /collections/:owner_id/pins` | anybody | A profile's pinned collections, in its order, as the viewer may see them |
| `PUT /collections/:owner_id/pins` `{ids}` | whoever runs the profile | Pin these of its collections, in this order; an empty list unpins them all; `too_many_pins`, `pin_not_allowed` |
| `GET /collections/for/:post_id?owner_id=` | signed in | Which of a profile's collections hold the post (`data`), and where the viewer asked for it and it waits (`waiting`), of the ones the viewer may see; the viewer's own unless `owner_id` names another: what Add to collection ticks |
| `GET /collections/suggested/:post_id?owner_id=` | signed in | At most three of a profile's collections that suit the post, the best first, none holding it already: what Add to collection marks Suggested ([What is in it](#what-is-in-it)) |
| `PUT /collections/:id/items/:post_id` | whoever may change it; a follower, where the profile lets them ask | Put a post at the end; for a follower, `202`, it waits for approval; `item_not_allowed`, `collection_full`, `requests_full`; `429` past 200 an hour |
| `DELETE /collections/:id/items/:post_id` | whoever may change it, whoever put the post in, and the post's author | Take a post out |
| `GET /collections/:id/requests` | signed in | The posts waiting for approval, the newest first, each with `added_by`: every one to whoever may change it, their own to anybody else |
| `POST /collections/:id/requests/:post_id/approve` | whoever may change it | Put a waiting post in, as put in by whoever asked |
| `DELETE /collections/:id/requests/:post_id` | whoever may change it, or whoever asked | Decline, or withdraw, a waiting post |
| `PATCH /collections/:id/items` `{order}` | whoever may change it | A new order; `order_mismatch` |
| `PATCH /collections/:id/{access,comment-status,reply-access,quote-policy,warning}`, `PUT` and `DELETE /collections/:id/pin` | as for any post | Its settings and its pin |

## Where the code is

| What | Where |
| --- | --- |
| The routes and handlers | `curation-service/cmd/api/routes.go`, `handlers/collection.go`, `handlers/items.go`, `handlers/requests.go` (posts waiting for approval), `handlers/pins.go`, `handlers/publish.go`, `handlers/generate.go` and `handlers/recording.go` (recorded timelines, tested in `generate_test.go` and `recording_test.go`) |
| Suggested collections | `curation-service/cmd/api/handlers/suggestions.go`; the query, `graph-grpc-service/data/repositories/collection_suggestions.go`, asked through `SuggestCollections` on the graph's gRPC service |
| The author told | `notification-service/cmd/api/handlers/event_edge_item.go` (`itemAdded`, and `collectionPublished` when a draft is published), grouped in `group.go`; a post waiting, `event_edge_item_request.go` |
| Kept from other servers | `activitypub-service/cmd/api/handlers/collections_in.go`, `ap/collection_in.go` (what is read of one), tested in `collections_in_test.go`; the graph keeps them (`graph-grpc-service/data/repositories/nodes_remote.go`) |
| Other servers told | `activitypub-service/cmd/api/handlers/collections.go`, `ap/collection.go` (a timeline's items, `NewTimelineItem`); its tests, `collections_test.go` and `data/repositories/objects_integration_test.go`. Bluesky: `atproto-service/cmd/api/handlers/out.go` (`localPosted`) and `out_write.go`, tested in `out_test.go` |
| The tests | `curation-service/cmd/api/handlers/items_test.go` (putting in, a follower's post waiting for approval, taking out, who put a post in, ordering, which hold a post, the rate limit, tags when asked for), `pins_test.go`, `covers_test.go`, `publish_test.go` and `suggestions_test.go`; against MySQL (`ACCESS_TEST_DSN`, [Getting started](getting-started.md)), in `graph-grpc-service/data/repositories/`, `collection_items_integration_test.go` (the order, and who sees which), `collection_drafts_integration_test.go` (a draft listed to its maker alone) and `collection_suggestions_integration_test.go` (what is suggested, in what order, a draft to its maker alone); `activitypub-service/ap/collection_announcement_test.go` (the announcement post) and `cmd/api/handlers/collections_test.go` (a draft sent nowhere, the announcement sent once and deleted with the collection) |
| Who may add | `anahita-libs/permissions/collection_items.go` (`ItemDecision`), `anahita-libs/constants/collection_items.go` |
| Its type and kind | `anahita-libs/constants/entity_types.go`, `anahita-libs/posts/kinds.go` (`IsCollection`, either kind); in curation-service, `constants.Kind` |
| A timeline's dates and order | `anahita-libs/timelines`; newest first is `BrowseNeighbours`'s `arranged` ordering with `desc` |
| Items in order | `BrowseNeighbours` with the `arranged` ordering (`graph-grpc-service/data/repositories/graph.go`) |
| Citations counted | `graph-grpc-service/data/repositories/citations.go` |

## What is not built

- Lessons, a collection followed step by step with quizzes and surveys,
  are roadmap row 68's, built later on the playlist's player.
