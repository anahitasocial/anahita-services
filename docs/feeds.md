# Custom feeds

Stays on this server.

A custom feed is a feed somebody builds: where its posts come from, what they are about, and what to leave out. They name it, decide who else may see it, and keep it among the tabs of their home page. Posts in every feed are newest first.

Its routes are in the API reference: [feed-service](api/index.html#feed-service).

## Contents

1. [The home page](#the-home-page)
2. [A feed is a node](#a-feed-is-a-node)
3. [The definition](#the-definition)
4. [Limits](#limits)
5. [Who sees a feed, and what they see in it](#who-sees-a-feed-and-what-they-see-in-it)
6. [Reading a feed](#reading-a-feed)
7. [Keeping feeds on the home page](#keeping-feeds-on-the-home-page)
8. [In search](#in-search)
9. [Discover](#discover)
10. [Explore](#explore)
11. [Endpoints](#endpoints)
12. [Where the code is](#where-the-code-is)
13. [What is not built](#what-is-not-built)

## The home page

The first tab of somebody's home page, **Following**, is always the feed of the people, groups and events they follow, newest first (`GET /feeds/leaders/`): their own posts (not their own reposts, which are for others and are on their profile under Reposts), and the posts of the profiles they follow and what those profiles reposted (`include_reposts`). It is reached through follows alone: a post somebody they follow only liked is not in it. It is not a custom feed and cannot be removed or reordered. Custom feeds are the tabs after it.

Every feed orders its posts by date, newest first. (Search is the one place with another order, "Most relevant": see [Search](search.md).) A feed ordered by weights of its owner's choosing is planned as one more kind of custom feed, and would be named by whoever made it like any other. See the plan, `docs/plans/done/feed-generators.md`.

## A feed is a node

1. Type `node.feed.feed-service.generator.v1`, owned by the person who made it (`owner_id`), with its name in `name`, what it is for in `body`, and its audience in `access`.
2. The node's `meta` is JSON holding what it shows, the `definition`, and its `icon`: one of eighteen pictures, by name (`feeds.Icons`), with `feed` for one given none. Meta that is a definition alone, as the first feeds were kept, is read as that.
3. Keeping a feed on the home page is an edge from the person to the feed, `edge.feed.pin.v1`, with its place among the tabs in the edge's `ordering`.
4. There is no table of its own and no migration. Deleting a feed deletes its node and, with it, every edge that kept it on somebody's home page. Removing an account removes its feeds as it removes everything else it owns.

## The definition

```json
{
  "sources": {
    "following": true,
    "actors": [123, 456]
  },
  "filters": {
    "actor_types": ["group"],
    "media_types": ["note", "photo"],
    "hashtags_any": ["permaculture", "seeds"],
    "keywords_any": ["compost"],
    "locations_any": [42],
    "language": "en",
    "near": { "latitude": 49.283, "longitude": -123.121, "radius_km": 10 },
    "origin": "elsewhere",
    "min_reactions": 2,
    "discoverable_only": true,
    "authors": [123]
  },
  "exclude": {
    "hashtags": ["ad"],
    "keywords": ["giveaway"],
    "actors": [789],
    "following": true
  },
  "include_replies": false,
  "order": "newest",
  "match": "any"
}
```

The same definition is what a recorded timeline gathers by, in its window,
read by the same code under the same rules ([Recorded
timelines](collections.md#recorded-timelines)).

**Sources** are added together.

| Key | Posts from |
| --- | --- |
| `following` | Whoever the feed's owner follows: people, groups and events. The owner's, whoever is reading |
| `actors` | Profiles chosen by hand, of any kind |
| neither | The whole server, posts from other servers kept here included, which is allowed only with a hashtag, a keyword, a location, an area or `authors` among the filters, or with `origin` `here`: everything written on this server, its own timeline (roadmap row 175); or with `discoverable_only`, what people who chose to be discovered wrote, as Explore's Posts are |

The web app offers this as one choice of three: **Everyone** (neither), **Profiles I follow** (`following`), or **Chosen profiles** (`actors`, with "And profiles I follow" for both). A new feed starts from the profiles its owner follows, so that it shows something; given a hashtag, a keyword, a location or an area before the owner chose, it switches to Everyone, since "a #dweb feed" almost always means everybody's.

**Filters** narrow the sources. A post must match every kind of filter given; within a list, matching one entry is enough. With `match` set to `any`, some of them match instead of narrowing ([Any or all](#any-or-all)).

| Key | Keeps |
| --- | --- |
| `actor_types` | Posts on these kinds of profile: `person`, `group`, `event`. `person` includes people on the fediverse and on Bluesky. Empty for any |
| `media_types` | These kinds of post: `note`, `article`, `topic`, `photo`, `video`, `audio`, `collection`. Empty for every kind |
| `hashtags_any` | Posts carrying any of these hashtags |
| `keywords_any` | Posts with any of these words in the title or the text, in any case |
| `locations_any` | Posts tagged with any of these locations, by id |
| `language` | Posts their author marked as written in this language |
| `near` | Posts within `radius_km` (1 to 500) of a point, `latitude` and `longitude`: tied to a location there, or carrying a point of their own there. Narrows as a location does. With `"live": true` the point is wherever whoever reads the feed is: none is kept, and each page is read with `near_latitude` and `near_longitude` (see below). Otherwise the point is kept with the feed, as the web app took it from the browser when it was made, to three decimals |
| `origin` | Where a post was written: `here`, on this installation, or `elsewhere`, on another server. Left out for anywhere |
| `min_reactions` | Posts with at least this many likes, replies and reposts from people other than their author, 0 to 1000; a reply in one's own thread is no answer. A threshold, not an order: a post passes or not, and stands where its date puts it. Left out, or 0, for any |
| `authors` | Posts written by any of these profiles, by id, wherever they were posted: "every coffee I had" is `#coffee` and its author. Narrows whatever `match` says, and is enough to look at the whole site through. Empty for anybody |
| `discoverable_only` | Posts whose author chose to be discovered (Settings › Fediverse, `discoverable`), wherever they posted them. Left out for anybody |

### Any or all

**`match`** says how what a post matches lets it in (roadmap row 149, the
user, 2026-11-15: "any posts with these keywords or any posts from these
profiles or these hashtags"). It is one choice for the whole feed:

| Group | Keys | With `all`, or nothing | With `any` |
| --- | --- | --- | --- |
| What a post matches | `sources.following`, `sources.actors`, `hashtags_any`, `keywords_any`, `locations_any`, `near` | The sources add up, and each other kind narrows them | A post matching one of them is in: posts from Naomi, or anything tagged #ceres |
| What it must be | `authors`, `media_types`, `actor_types`, `language`, `origin`, `min_reactions`, `discoverable_only`, `include_replies` | Narrow | Narrow |
| Exclude | `exclude.*` | Left out | Left out |

A definition without `match` is `all`, as every feed saved before this was,
and `all` is kept as nothing, so that a definition reads the same to a
service that has not heard of it; another value is refused
(`unknown_match`). The web app offers the choice once two kinds of thing
to match are filled in, as "Show posts that match: Any of these, All of
these", and a new feed starts at Any, as does a feed of one kind when a
second is added to it (roadmap row 173). The feed's sentence says "or" between
them: "Posts from Naomi, or tagged #ceres". A feed of `any` still needs
something to match: with no source, a hashtag, a keyword, a location or an
area, unless it is a feed of what was written here, which has nothing to
match and shows all of it. Something it asks for that cannot be read (whoever its owner follows,
with no owner; an area around wherever its reader is, with no point sent)
matches nothing: with `all` the feed is empty, with `any` the rest still
match.

**Exclude** leaves posts out whatever else is true of them: by hashtag, by keyword, and by profile. An excluded profile's posts are left out wherever they were posted, and so is everything posted on it. With `following`, the feed's owner's own posts are left out, and those by or on a profile they follow or asked to follow: what they have not found yet. A feed with no owner, Explore's for a visitor, leaves nothing out by it.

**`include_replies`** is off unless asked for: a reply is read in its thread. **`order`** is `newest`, the one value there is. The key is kept so that another order is a value added and not a change of shape.

A key the code does not know is refused, at any depth. A definition is tidied when it is read: lists lose their repeats and blanks, a hashtag loses its `#` and is lower-cased, and a keyword is trimmed, with each run of spaces inside it made one.

### A feed of what is near its reader

A feed whose area is live (`"near": {"live": true, "radius_km": 10}`) is
read around wherever its reader is, which they send with each page:
`GET /feeds/:id/items?near_latitude=49.283&near_longitude=-123.121`. The
point is rounded to three decimals, about a hundred metres, used for that
page, and kept nowhere; whoever reads a shared feed of this kind sees what is
near them. Read without a point it is answered `422` with
`location_needed`. A point saved with a live area is dropped. The web app
asks the browser for the point each time, a reading up to five minutes old
will do, and says why when the browser will not tell it.

## Limits

| What | Most |
| --- | --- |
| Profiles in `sources.actors`, and in `exclude.actors` | 100 each |
| Hashtags, in the filter and left out | 40 each |
| Keywords, in the filter and left out | 40 each, of 2 to 50 characters |
| Locations | 40 |
| An area's radius | 1 to 500 km |
| Feeds one person owns | 10 |
| Feeds on one person's home page | 10 |
| Posts in a page | 20 by default, 40 at most |

A definition that breaks a rule is answered `422` with the reason as a word: `too_broad`, `too_many_actors`, `too_many_hashtags`, `too_many_keywords`, `too_many_locations`, `keyword_length`, `invalid_hashtag`, `unknown_media_type`, `unknown_actor_type`, `invalid_actor`, `invalid_location`, `invalid_language`, `invalid_near`, `unknown_origin`, `invalid_min_reactions`, `unknown_order`, `unknown_field`, `malformed`.

## Who sees a feed, and what they see in it

These are two questions, and they have different answers.

**Who may see the feed itself** is its `access`: `myself` (the default), `followers` (people who follow its owner), `registered` or `public`. It is judged as a post's is, by its own access and its owner's, and a block either way hides it. A feed somebody may not see is answered as if it were not there. An installation that takes no new public content (`MIN_CONTENT_ACCESS`) takes no new public feed.

**What a reader sees in it** is what the definition selects, put through the same gate as every other feed, for the reader. Not for the feed's owner. So:

1. A public feed built on a group only its followers can read shows that group's posts to its followers and to nobody else.
2. "Whoever I follow" in a feed is whoever its owner follows, and a reader is shown, of those people's posts, the ones they could have seen on those people's profiles.
3. A post by somebody who has blocked the reader, or whom the reader has blocked, is not in it, nor what the reader muted ([Permissions](permissions.md#mutes)).
4. An unlisted post from another server is in it only for a reader who follows its author or the profile it is on ([Federation](federation.md#posts-coming-in)).
5. What is deleted, disabled or archived is not in it.

A feed never widens what anybody may see. This is the rule the tests in `feed_custom_integration_test.go` are there to keep.

Whoever may see a feed may read it, copy it and keep it on their home page. Only its owner, or an administrator, may change or delete it.

## Reading a feed

`GET /feeds/<id>/items` returns a page: `data`, and `pagination` with `limit`, `has_more` and `next_cursor`. The next page is asked for with `?cursor=<next_cursor>`.

A page starts after the last post of the page before, not at a count from the top. The cursor is the date and id of the last post of the page before, and the next page is whatever is older. A post written while somebody is reading neither repeats a post nor pushes one out of sight. A feed has no total: counting it would be reading all of it.

A query that cannot finish in the time a query is given is answered `422` with `too_broad`.

## Keeping feeds on the home page

`PUT /feeds/<id>/pin` adds a feed after the ones already there, and `DELETE` takes it off. `PUT /feeds/pins` with `{ "ids": [...] }` replaces the whole list in that order, which is how the tabs are reordered: in the web app, by Arrange your home, in the Feeds tab of one's own profile. `GET /feeds/pinned` returns them in order.

A feed is put on its maker's home page when it is made, or copied, after the ones there. A person owns as many feeds as the home page holds, so there is room unless they keep other people's feeds there. With the home page full the feed is made all the same, and waits in the Feeds tab of their profile.

Keeping somebody else's feed on your home page is how a feed is followed. There is no separate following of feeds. A feed that is deleted, or that its owner stops sharing, drops out of the list.

Following a hashtag is the same thing: the web app makes a feed of that one hashtag, seen by its owner alone, and puts it on their home page.

## In search

Search finds shared feeds like anything else: `GET /search/` with `scope=all` has them among the profiles and posts that match, and `scope=feeds` has them alone. A feed matches by its name and by what it is for. One kept to its owner is never found, by its owner either. Each is gated for the viewer as a post is, by its own audience and its owner's.

A feed among search results is a node like the others, with a `feed` block: its `icon` and its `definition`.

## Discover

A feed open to anybody, of a person open to anybody, has an RSS feed too,
at its address and `.rss`, `/feeds/12-arts-design.rss`: what it shows a
visitor ([Web shell](web-shell.md#rss-feeds)). One of what is near its
reader has none.

The web app's search finds shared feeds by their words. This endpoint lists them without any: the **Feeds** tab of a person's profile, and the **Feeds** tab of the Recommendations page.

`GET /feeds/discover` lists the feeds people have shared, newest first: public ones, ones for anyone signed in, and ones for the followers of somebody the viewer follows. Each is gated for the viewer by its own audience and its owner's, as a post is. A feed kept to its owner is in nobody's list, its owner's included; the viewer's own shared feeds are in theirs, as everybody else sees them.

With `oid`, it is one person's feeds, their profile's Feeds tab (anahita-web roadmap row 207), for anybody, never ranked: the ones of theirs the viewer may see, and all of them, the ones kept to themselves too, for the person themselves.

With `whose`, for somebody signed in, it is one of the lists the web app's Feeds page had, before a person's feeds were a tab of their profile (anahita-web roadmap row 125), kept for other clients, never ranked:

| `whose` | Lists |
| --- | --- |
| `everyone` | What is above, and the viewer's own feeds kept to themselves among them |
| `following` | The feeds of the people the viewer follows, as they may see them |
| `mine` | The viewer's own, all of them |

Not signed in, `whose` is refused (401); `whose` and `oid` together are refused (400). The feeds on the viewer's home page, in their order, are `GET /feeds/pinned`.

The list is of feeds, not of posts: opening or adding one shows its reader only what they could see anyway.

## Explore

The web app's Explore page has a Posts tab (anahita-web roadmap row 185),
for people deciding whether to join: `GET /feeds/explore/items`, a feed
built in, not a node, whose definition is fixed (`feeds.Explore`):

```json
{
  "filters": { "min_reactions": 1, "discoverable_only": true },
  "exclude": { "following": true }
}
```

1. What was written on this server and on the others it knows, in one
   list, as every feed holds them (the user, 2026-11-30), by people who
   chose to be discovered: here by their own setting, elsewhere by what
   their server says, and on Bluesky unless they asked to be hidden from
   visitors. No replies and, as in every custom feed, no reposts.
2. At least `EXPLORE_POSTS_MIN_REACTIONS` reactions from others that this
   server knows of, `1` unless set ([Configuration](configuration.md#explore)):
   for a post from elsewhere, likes, replies and reposts by people here,
   and replies that reached here. A threshold, never a ranking, so the tab
   is newest first, as every feed is.
3. Read as the reader's own feed: somebody signed in is not shown their
   own posts, nor those by or on profiles they follow. A visitor follows
   nobody, and is shown what is public.
4. What the reader may see, as in every feed, and paged as one is.

Anybody can make a feed like it for themselves with the same keys.
`discoverable_only` lets a feed look at the whole of what this server
knows, from here and elsewhere, with nothing else to match.

## Endpoints

All on feed-service. Writing needs the `media:write` scope.

| Endpoint | Who | What |
| --- | --- | --- |
| `POST /feeds/` `{ name, body, access, icon, definition }` | signed in | Makes a feed, and puts it on the home page. `access` is `myself` unless given |
| `GET /feeds/mine` | signed in | The feeds the viewer made |
| `GET /feeds/pinned` | signed in | The feeds on the viewer's home page, in order |
| `GET /feeds/discover?q=&start=&limit=&whose=` | anybody; `whose` signed in | The feeds people have shared that the viewer may see, newest first. `q` is part of a name. `whose` is `everyone`, `following` or `mine` ([Discover](#discover)). Paged by `pagination.next_start` |
| `PUT /feeds/pins` `{ ids }` | signed in | Replaces the feeds on the home page |
| `POST /feeds/preview` `{ definition }` | signed in | The first page of a feed not saved yet, as the viewer's own |
| `GET /feeds/<id>` | whoever may see it | The feed, with `references`: the profiles and locations it names that the viewer may see |
| `PATCH /feeds/<id>` | its owner | Changes it |
| `DELETE /feeds/<id>` | its owner | Deletes it |
| `GET /feeds/<id>/items?cursor=&limit=` | whoever may see it | A page of its posts |
| `GET /feeds/explore/items?cursor=&limit=` | anybody | A page of Explore's Posts tab ([Explore](#explore)) |
| `POST /feeds/<id>/copy` `{ name }` | whoever may see it | A feed of the viewer's own showing the same thing, seen by them alone. Called `name`, or "Copy of" the other's name |
| `PUT`, `DELETE /feeds/<id>/pin` | whoever may see it | Keeps it on the home page, or takes it off |

A feed is sent with its `icon`, `is_pinned`, `authorized` (`edit`, `delete`, `pin`, `copy`) and `slug`: its name as its address reads it, `arts-design` for "Arts & Design", or nothing for a name with no Latin letters in it (`feeds.Slug`, roadmap row 176). The web app reads a feed at `/feeds/12-arts-design`, and only the id counts.

## Where the code is

| What | Where |
| --- | --- |
| The definition, its rules and limits, and the cursor | `anahita-libs/feeds` (`Parse`, `Check`). feed-service checks a definition with it when a feed is saved, and graph-grpc-service reads it again with the same code before building a query, so nothing reaches the database that was not read into its fields |
| The query | `graph-grpc-service/data/repositories/feed_custom.go`. Every value is a parameter. It ends with `SetFeedAccessQuery`, `SetLifecycleQuery` and `SetArchiveQuery`, for the reader |
| That a feed never widens what anybody may see | `graph-grpc-service/data/repositories/feed_custom_integration_test.go` |
| A feed's own visibility | `graph-grpc-service/data/repositories/nodes_visible.go` (`FilterVisible`) |
| The feeds of the people one follows | `graph-grpc-service/data/repositories/nodes.go` (`ownedByFollowedQuery`), asked for as `OwnedByFollowed` in a node list |
| The endpoints | `feed-service/cmd/api/handlers/`: `custom_feed.go` (a feed: add, read, edit, copy, delete), `custom_feed_items.go` (what it shows, a preview, and Explore's Posts tab), `custom_feed_lists.go` (Mine and Discover), `custom_feed_pins.go` (the home page). `custom_feed_test.go` runs them over a graph held in memory: who may see, change, copy and delete a feed, the limits, and the home page |

## What is not built

1. **An order other than newest first.** See [The home page](#the-home-page).
2. **Reposts in a custom feed.** A custom feed holds posts, and replies when asked for. The feed of people you follow holds reposts as it always did.
3. **"Posts by the followers of a group"** as a source, which the plan had as `members_of`. A feed of the groups somebody follows is `following` with `actor_types: ["group"]`.
4. **"With images"** as a filter. `media_types: ["photo"]` is the photo posts.
5. **A cache of a public feed's first page.** Nothing is slow enough to need one yet.
6. **Feeds made for a new account.** The feed of people you follow is the first tab, and the rest are for each person to make.
7. **Emptying a feed's description.** A description can be changed and cannot be set back to nothing: the graph's node edit leaves an empty text as it was.
8. **Feeds across the fediverse.** A custom feed is a feature of the installation and is not sent to other servers. Posts from people followed on other servers appear in one like any others, and a feed can name such people among its profiles.
