# Narrowing a collection by its posts' tags (roadmap row 204)

*Asked for by the user on 2026-12-08, after the first collection published
on banu.io: at first the posts' locations on the collection's map, then,
the same evening, a widget of its own that narrows the collection by the
tags its posts carry. Planned the same day. See anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md).*

## Contents

1. [Why](#why)
2. [Words](#words)
3. [Decided by the user](#decided-by-the-user)
4. [What exists today](#what-exists-today)
5. [Design](#design)
6. [Documentation](#documentation)
7. [Estimate](#estimate)
8. [How it would be checked](#how-it-would-be-checked)
9. [Depends on](#depends-on)
10. [Status](#status)

## Why

A collection gathers up to 100 posts. Someone exploring one wants more of
it: its photos taken in one place, under one hashtag, of one person. The
page holds every post already, so it can narrow them at once, without
asking the server again. What it lacks is each post's tags: a post's
locations are read one post at a time, on its own page, and its hashtags
and mentions are only words in its text.

## Words

1. **Filtering** is asking the server again, with parameters, for a
   different set: a custom feed's terms, search's options.
2. **Narrowing** is in the page, with no request: of what is shown already,
   only the posts that carry the chosen tags stay; the rest are hidden.
3. **Tags** are a post's hashtags, locations and mentions.

## Decided by the user

On 2026-12-08:

1. **A post's tags are read only when asked for,** not on every page: they
   make a list's queries heavier, and most pages do not need them.
2. **Narrowing, not filtering,** on a collection's page.
3. **A widget of its own,** apart from the collection's own Locations and
   Cited by, which stay as they are.
4. **Three parts in it:** locations, hashtags and mentions; a part with
   nothing in it is not drawn.
5. **More than one tag may be chosen.**
6. **A map of its own,** in the widget, for the posts' locations.

## What exists today

1. **Hashtags and locations are edges:** `edge.tag.hashtag.v1` and
   `edge.tag.location.v1`, from the tag (`node_a_id`) to the post
   (`node_b_id`), read from the post's side by the index
   `idx_edges_type_nodeb_nodea`. A post has up to five locations
   (`MaxLocationsOfAPost`).
2. **Mentions are words in the post,** read by
   `entities.ParseMentions` (anahita-libs `data/entities/node_mention.go`):
   `@name`, `@name@server` and Bluesky handles. Only some are in the
   graph: actor-service ties a post made here to the profiles here it
   names (`edge.tag.mention.v1`), and no others.
3. **A post becomes JSON in two shared places:** `NodeToGrpc` (anahita-libs
   `data/services/graph_node_helper.go`) and the medium mapper (anahita-libs
   `responses/medium.go`).
4. **What is worked out per list is not shared.** The viewer's marks
   (liked, reposted, saved) are set by hand in each graph-grpc handler that
   returns posts: `medium.go`, `feed_actor.go`, `feed_leaders.go`,
   `feed_custom.go`, `medium_thread.go`, `saved.go`, and `markViewerState`
   (`viewer_marks.go`) for search and lists tied to a hashtag or a
   location.
5. **A collection's posts** are read in one request,
   `GET /collections/:id/items?limit=100` (curation-service), by
   `CollectionItems` in anahita-web.

## Design

### The services: tags when asked for

1. **One step that finishes a list of posts.** `decoratePosts(env, viewer,
   nodes, include)` in graph-grpc-service, in place of the copies above:
   the viewer's marks, always, as today; and the tags, only when `include`
   asks for them. Every handler that returns posts calls it, reposts' and
   quotes' originals (`Parent`) included; a test names those handlers, so
   that a new list cannot leave it out. A failure leaves that part off and
   is logged; it does not fail the list.
2. **Asked for by the request.** `include=tags` on a list's address; in
   graph-grpc, a field on the list's request. Without it, a list costs what
   it costs today. A collection's posts ask for it; feeds, search and
   profiles do not, until a page needs them.
3. **Read once for the list,** never once a post:
   1. **Hashtags and locations,** one query each over the edges of all the
      posts in the list, joined to the tag's node, deleted ones left out,
      each post's in the order they were tied. As named constants, one
      clause a line.
   2. **Mentions,** parsed from each post's text, then the names looked up
      in one query: a profile here or one kept from elsewhere, by its
      handle. A name that is nobody is left out.
4. **On the node and in the JSON,** in the shared mappers:

   | Field | Each item |
   | --- | --- |
   | `hashtags` | `id`, `name` (without the #) |
   | `locations` | `id`, `name`, `alias`, `latitude`, `longitude` |
   | `mentions` | `id`, `name`, `handle` |

   Present only when asked for; an empty list when the post has none.
5. **What it shows nobody who could not see it:** the tags of a post are
   read only for posts the list already let the viewer see; hashtags and
   locations are public; a mention names a profile the post names in its
   own words.

### The web app: the Narrow widget

1. **Where:** above a collection's posts, wherever they are: the top of the
   left column side by side, above the three columns in Masonry, between
   the collection's details and its posts on a mobile. It acts on the
   posts, so it is with them. Its own card, apart from the collection's
   Locations and Cited by.
2. **Three parts,** each only when its posts have something:
   1. **Locations:** a map, wider than tall by the golden ratio as every
      map is, with a pin for each place, and the places as chips under it.
      The map only when there are two places or more.
   2. **Hashtags:** chips.
   3. **Mentions:** chips, each the profile's name.

   Each part's chips most-carried first, without counts; the first dozen or
   so, then More, which shows the rest in place. No part, no widget.
3. **Choosing:** a tap on a chip or a pin chooses it, filled; another tap
   lets it go. Several may be chosen, in any parts, and each narrows
   further: a post stays only if it carries every one. Clear appears once
   anything is chosen. One quiet line says how many stay ("12 of 40
   posts"), or that no post carries all of them.
4. **The map follows:** narrowed by a hashtag or a person, it shows only
   the pins of the posts that stay.
5. **The way to a tag's own page:** each chip's menu, a long press on a
   mobile, has View, to the hashtag's, location's or profile's page. A tap
   narrows; it never leaves the collection.
6. **The light box** steps through the posts that stay, in their order.
7. **Nothing is kept:** leaving the page lets the choice go.
8. **Words** in every base, `en-CA`, `fr-FR`, `de-DE`, `es-419`, `pt-BR`.

### Left out

1. A choice of any or all: all, always.
2. Narrowing anywhere but a collection's page; the step makes it possible
   on a profile or a feed when somebody asks for it.
3. Counts beside the chips.

## Documentation

1. anahita-services: `docs/api/` (`include=tags` and the three fields),
   `docs/hashtags.md` (where a post's tags are read),
   `docs/architecture.md` (the step that finishes a list of posts),
   `docs/collections.md` (narrowing), `CHANGELOG.md`.
2. anahita-web: `docs/architecture.md` (the collection's page and the
   widget), `CHANGELOG.md`.
3. The plans table in anahita-services' `docs/README.md`, and this plan's
   Status.

## Estimate

About 2½ sessions: one and a half for the services (the step, every list
moved to it, the three readings, the field, the tests), one for the web
app.

## How it would be checked

1. Graph-grpc tests: the tags read only when asked; one query a kind for a
   list of many posts; their order; a deleted tag left out; a name that is
   nobody left out; a repost's original given its own; a failure leaving
   the list whole.
2. A test naming every handler that returns posts, each calling
   `decoratePosts`.
3. Against the development stack: a collection's posts with their tags, a
   feed without them, the queries counted in MySQL's general log.
4. Web tests: the parts drawn only when they have something; several
   chosen narrowing together; the line of how many; the light box over
   what stays.
5. Headless Chrome at 1280×900 and 390×844, side by side and Masonry.

## Depends on

Row 66 (collections); row 82 (locations on posts), done.

## Status

| Item | | Notes |
| --- | --- | --- |
| Tags when asked for, narrowing in a widget of its own, three parts, several tags, its own map | ✅ | The user, 2026-12-08 |
| 1. `decoratePosts` in graph-grpc, every list moved to it, the test naming them | ✅ | 2026-12-08: thirteen handlers; `decorate_posts_test.go` names them, and why each other one sending nodes is no list of posts |
| 2. `include=tags`: hashtags, locations and mentions read once a list, on the node and in the JSON | ✅ | 2026-12-08: `PostTags` on the node (field 111), `include_tags` on `MediumBatchReadRequest`; tested against MySQL; on dev, one query for a collection's nine posts' hashtags and locations |
| 3. A collection's posts ask for their tags | ✅ | 2026-12-08: `GET /collections/:id/items?include=tags` |
| 4. The Narrow widget: its three parts, the map, choosing several, the line, View | ✅ | 2026-12-08: anahita-web `collections/Narrow.jsx` and `narrowing.js`; a dialog opened by Narrow on the collection's card, in both views, so the posts keep the page, the tags chosen above them (the user, 2026-12-08); View in a chip's menu, by a long press on a touch screen or the context menu elsewhere |
| 5. The docs and the changelogs | ✅ | 2026-12-08 |
