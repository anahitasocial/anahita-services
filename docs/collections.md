# Collections

Posts gathered and put in order by somebody: a reading list, the best of
a year, the posts of a project. A collection is a post of its own, with a
title, a description and a cover, and holds up to 100 posts of any kind.
An album is a kind of its own, of photo posts alone. anthology-service
serves both; the plan is [collections.md](plans/collections.md), roadmap
row 66, where playlists and timelines follow as kinds of their own.

## Contents

1. [What a collection is](#what-a-collection-is)
2. [Albums](#albums)
3. [What is in it](#what-is-in-it)
4. [Who sees what](#who-sees-what)
5. [Pinned collections](#pinned-collections)
6. [On other servers](#on-other-servers)
7. [Routes](#routes)
8. [Where the code is](#where-the-code-is)
9. [What is not built](#what-is-not-built)

## What a collection is

A media node of the type `node.medium.anthology-service.collection.v1`,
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
`{ "service": "anthology-service", "enabled": false }`
([What a server offers](instance-features.md)).

## Albums

An album is photo posts gathered and put in order, read as their
pictures: a media node of its own type,
`node.medium.anthology-service.album.v1`, a kind of collection chosen when
it is made and never changed (the plan's decision 23). Everything on this
page is true of it as of a collection, at `/albums/` in place of
`/collections/`, served by the same handlers, each given its kind
(`constants.Kind` in `anthology-service/constants`):

1. **It holds photo posts alone.** Anything else is refused with
   `item_not_allowed`, and so is a collection of any kind: no collection
   holds an album, nor an album a collection.
2. **It is offered as `album`,** apart from `collection`: who may make one
   is its own feature permission, and a server may offer one kind and not
   the other (`node_types` of anthology-service in `instance.json`).
3. **Its pins are its own:** a profile pins up to six albums, apart from
   its collections.
4. **A new one tells** whoever is subscribed to its profile (`album_add`),
   as a new collection does.
5. **It stays on this server** for now: it goes to the fediverse and
   Bluesky as a post that links back, which is not built yet.
6. **Photos put up into it, many at once, are quiet:** each a photo post
   made with `quiet: true` on `POST /photos/<owner id>/`, then put in the
   album. A quiet post is in its profile's Photos tab, its album and
   search, but in no feed, and nobody is told of it, here or on other
   servers ([Quiet posts](architecture.md#quiet-posts)). Somebody named in
   one is still told, as a mention.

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
3. **What it may hold:** any post but a reply or a collection of any
   kind, each once, up to 100 (`MaxItems`); an album, photo posts alone.
4. **Taking one out** takes its edge away, and its citation with it.
   Deleting the collection takes all its edges away and leaves the posts
   alone; deleting a post takes it out of every collection.

Whoever may change the collection puts posts in, takes them out and orders
them: its author, or on a group, an event or a channel its admins or
hosts. On a group, whoever the group lets post collections there puts
posts in too, its followers where its setting says so, the same setting
of who may post, kept in its features (`add_permissions`, the user,
2026-12-07); they put posts in and do no more. Not on a person's
profile, whose setting is for posting there, nor an event's. They may put in any post they can see, of anybody, as anybody may
cite a post in an article. Its author may always take their own post
out. One person puts in at most 200 posts an hour, every attempt counted
in Valkey (`ItemsPerHour`, `anthology-service/constants`): two whole
collections in one sitting; past it, `429`.

Its author is told (`collection_item_add`, in the reposts kind of
[Notifications](notifications.md)), when they may see the collection and
did not put it in themselves: the news leads to the collection, from
where they can take it out. Taken out, by anybody, the news goes too.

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
   under its title. An album read on its own carries `photo_count` too:
   how many pictures those posts hold between them, a post of four
   photos counting four, as the web app shows them, one to a tile.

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

## On other servers

A public collection on its author's own profile goes where their posts
go, as a post does ([Federation](federation.md)):

- **To the fediverse** as an `OrderedCollection`, the addresses of the
  posts in it that a visitor could see, with an `Add` or a `Remove` for
  each post put in or taken out
  ([Posts going out](federation.md#posts-going-out)).
- **To Bluesky** as a post of its title and description, with a card that
  leads to its page here, its cover the card's picture
  ([Bluesky](federation.md#bluesky)).

A person's download of their data has each of their collections with
its posts, in order ([Data export](data-export.md)).

## Routes

All through the gateway's `/collections/`, and an album's the same at
`/albums/`. Reads need no token; every
change needs one with `media:write`. The API reference has each, from
the code ([anthology-service](api/index.html)).

| Route | Who | What |
| --- | --- | --- |
| `GET /collections/:owner_id/` | anybody | A profile's collections, without their posts |
| `POST /collections/:owner_id/` `{title, content, access, language, reply_access, quote_policy}` | whoever may post there | Make one, empty |
| `GET /collections/:id` | anybody it is shown to | One collection, with `item_count`, how many of its posts the viewer may see; an album has `photo_count` too, how many pictures they hold |
| `PATCH /collections/:id` `{title, content, language}` | whoever may change it | Its title and description |
| `DELETE /collections/:id` | whoever may delete it | Delete it; its posts stay |
| `GET /collections/:id/items` | anybody it is shown to | Its posts in order, as the viewer may see them |
| `GET /collections/:owner_id/pins` | anybody | A profile's pinned collections, in its order, as the viewer may see them |
| `PUT /collections/:owner_id/pins` `{ids}` | whoever runs the profile | Pin these of its collections, in this order; an empty list unpins them all; `too_many_pins`, `pin_not_allowed` |
| `GET /collections/for/:post_id?owner_id=` | signed in | Which of a profile's collections hold the post, of the ones the viewer may see; the viewer's own unless `owner_id` names another: what Add to collection ticks |
| `PUT /collections/:id/items/:post_id` | whoever may change it, and on a group whoever may post collections there | Put a post at the end; `item_not_allowed`, `collection_full`; `429` past 200 an hour |
| `DELETE /collections/:id/items/:post_id` | whoever may change it, and the post's author | Take a post out |
| `PATCH /collections/:id/items` `{order}` | whoever may change it | A new order; `order_mismatch` |
| `PATCH /collections/:id/{access,comment-status,reply-access,quote-policy,warning}`, `PUT` and `DELETE /collections/:id/pin` | as for any post | Its settings and its pin |

## Where the code is

| What | Where |
| --- | --- |
| The routes and handlers | `anthology-service/cmd/api/routes.go`, `handlers/collection.go`, `handlers/items.go`, `handlers/pins.go` |
| The author told | `notification-service/cmd/api/handlers/event_edge_item.go` |
| Other servers told | `activitypub-service/cmd/api/handlers/collections.go`, `ap/collection.go`; its tests, `collections_test.go` and `data/repositories/objects_integration_test.go`. Bluesky: `atproto-service/cmd/api/handlers/out.go` (`localPosted`) and `out_write.go`, tested in `out_test.go` |
| The tests | `anthology-service/cmd/api/handlers/items_test.go` (putting in, a group's followers too, taking out, ordering, which hold a post, the rate limit) and `pins_test.go`; `graph-grpc-service/data/repositories/collection_items_integration_test.go` (the order, and who sees which, against MySQL: `ACCESS_TEST_DSN`, [Getting started](getting-started.md)) |
| Its type and kind | `anahita-libs/constants/entity_types.go`, `anahita-libs/posts/kinds.go` |
| Items in order | `BrowseNeighbours` with the `arranged` ordering (`graph-grpc-service/data/repositories/graph.go`) |
| Citations counted | `graph-grpc-service/data/repositories/citations.go` |

## What is not built

Not yet, in the order of [the plan](plans/collections.md#status):

- Albums going to the fediverse and Bluesky, as a post that links back.
- Playlists and timelines.
