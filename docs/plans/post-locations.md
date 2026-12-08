# A post's locations, wherever it is (roadmap row 204)

*Asked for by the user on 2026-12-08, after the first collection published
on banu.io: "add the locations of all the items in a collection to the
collection's location map", and then "let's do it properly instead of this
specific case". Planned the same day. See anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md).*

## Contents

1. [Why](#why)
2. [Decided by the user](#decided-by-the-user)
3. [What exists today](#what-exists-today)
4. [Design](#design)
5. [Documentation](#documentation)
6. [Estimate](#estimate)
7. [How it would be checked](#how-it-would-be-checked)
8. [Depends on](#depends-on)
9. [Status](#status)

## Why

A post's locations are read one post at a time: its own page asks
location-service for them (`/locations/?source_id=…`). Nothing else
knows them. A collection's map could show only the collection's own
locations, not its posts', without asking for each of up to 100 posts in
turn; a feed or a profile could not show a post's location at all.

A location belongs with the post, as its author, its pictures and its
counts do: read once for a whole list, in one query, and carried in the
post wherever it goes. Every page then has them, and none has to ask.

## Decided by the user

On 2026-12-08:

1. **Done properly, not for collections alone:** every post, in every
   list, carries its locations.
2. **A row of its own,** with this plan, released after v1.13.2.

## What exists today

1. **The tie:** an edge `edge.tag.location.v1` from the location
   (`node_a_id`) to the post (`node_b_id`), up to five a post
   (`MaxLocationsOfAPost`), made as the post is (`tagLocations`,
   graph-grpc-service `handlers/medium_locations.go`) or from its menu
   (location-service `handlers/inbound.go`). The index
   `idx_edges_type_nodeb_nodea` (type, node_b_id, node_a_id) reads it from
   the post's side.
2. **The post becomes JSON in two shared places:** `NodeToGrpc`
   (anahita-libs `data/services/graph_node_helper.go`) and the medium
   mapper (anahita-libs `responses/medium.go`). A field added there
   reaches every service's lists.
3. **What is worked out per list is not shared.** The viewer's marks
   (liked, reposted, saved) are set by hand in each graph-grpc handler that
   returns posts: `medium.go`, `feed_actor.go`, `feed_leaders.go`,
   `feed_custom.go`, `medium_thread.go`, `saved.go`, and `markViewerState`
   (`viewer_marks.go`) for search and lists tied to a hashtag or a
   location. Search and those lists had no marks until v1.13.1 for that
   reason.
4. **The web reads them one post at a time:** `useLocations` (anahita-web
   `containers/locations/useLocations.js`) for the Locations card on a
   post's and a profile's page, and for its map.

## Design

1. **One step that finishes a list of posts.** `decoratePosts(env,
   viewer, nodes)` in graph-grpc-service, in place of the copies above:
   the viewer's marks, as today, and the locations. One query for each,
   for the whole list, never one a post. Every handler that returns posts
   calls it, reposts' and quotes' originals (`Parent`) included; a test
   names those handlers, so that a new list cannot leave it out. A
   failure leaves that part off and is logged; it does not fail the list,
   as with the marks today.
2. **The locations, read once for the list:**

   ```sql
   SELECT edge.node_b_id, location.id, location.name, location.alias,
          location.geo_latitude, location.geo_longitude
   FROM edges AS edge
   JOIN nodes AS location ON location.id = edge.node_a_id
   WHERE edge.type = 'edge.tag.location.v1'
     AND edge.node_b_id IN (…)
     AND location.deleted_at IS NULL
   ORDER BY edge.node_b_id, edge.id
   ```

   As a named constant, one clause a line, in a repository
   (`Repos.Edges`, or a small repository of its own). The first chosen first, as the post goes
   out with them. A location is public, so nothing is checked beyond
   whether the viewer may see the post, which the list has done already.
3. **On the node:** `repeated NodeLocation locations` in `node.proto`,
   a message of its own: `id`, `name`, `alias`, `latitude`,
   `longitude`. Set on posts only; a profile's locations stay on its
   page's card (`useLocations`).
4. **In every post's JSON:** `locations: [{ id, name, alias, latitude,
   longitude }]`, empty or left out when there are none, in the shared
   medium mapper. The services that serve posts change nothing else;
   the handlers' answers checked in their tests, as the API reference is
   made from them (row 38).
5. **The web reads them, and does not ask:**
   1. **A collection's map** shows the collection's own locations, then
      its posts', each location once (`collections/Layout.jsx`, from the
      posts `CollectionItems` has read). Its card is shown when only its
      posts have locations. × stays on the collection's own: a post's
      location is taken off on the post.
   2. **A post's own page** takes them from the post; `useLocations`
      stays for after one is added or taken off.
   3. **A post's card** shows its first location under its author's name,
      a link to the location's page, as Instagram shows it; the others are
      on the post's page. To be looked at at both sizes before it is kept.
6. **Left out:** pins of two kinds on a collection's map, and "from this
   post" beside each location; a location's own page lists its posts
   already. A profile's or a feed's map, which needs nothing more from
   the services once this is built, when somebody asks for one.

## Documentation

1. anahita-services: `docs/api/` (every post's `locations`),
   `docs/hashtags.md` (where a post's locations are read),
   `docs/architecture.md` (the step that finishes a list of posts),
   `docs/collections.md` (the map), `CHANGELOG.md`.
2. anahita-web: `docs/architecture.md` (the collection's page, a post's
   card, `useLocations`), `CHANGELOG.md`.
3. The plans table in anahita-services' `docs/README.md`, and this plan's
   Status.

## Estimate

About 1½ sessions: one for the services (the step, the query, the
field, every list moved to it, the tests), half for the web app.

## How it would be checked

1. Graph-grpc tests: one query for a list of many posts; the locations
   in the order chosen; a deleted location left out; a repost's original
   given its own; a failure leaving the list whole.
2. A test naming every handler that returns posts, each calling
   `decoratePosts`.
3. Against the development stack: a feed, search, a hashtag's list, a
   location's list, saved posts, a thread and a collection's posts each
   carrying `locations`, the queries counted in MySQL's general log.
4. Headless Chrome at 1280×900 and 390×844: the collection's map with its
   posts' locations, a post's card with its location, a post's page.

## Depends on

Row 66 (collections), for the collection's map; row 82 (locations on
posts), done.

## Status

| Item | | Notes |
| --- | --- | --- |
| Done properly, for every post in every list | ✅ | The user, 2026-12-08 |
| 1. `decoratePosts` in graph-grpc, every list moved to it, the test naming them | ⬜ | |
| 2. The locations read once a list, `NodeLocation` on the node, `locations` in the JSON | ⬜ | |
| 3. The collection's map with its posts' locations | ⬜ | |
| 4. A post's page from the post | ⬜ | |
| 5. A post's card with its first location | ⬜ | To be looked at before it is kept |
| 6. The docs and the changelogs | ⬜ | |
