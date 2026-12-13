# Related posts and similar profiles (roadmap row 215)

*Planned 2026-12-12. See the [roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md) for order and dependencies.*

## Status

| Item | Done |
| --- | --- |
| 1. Related posts, from collections, citations, hashtags and locations | ✅ |
| 2. Similar profiles, from collections, citations, hashtags, admins and locations | ✅ |
| 3. The web app: Related posts beside a post, Similar people, groups, events or channels on a profile | ✅ |
| 4. Liked or followed by the same people, once 1 to 3 have been tried | ⬜ |
| 5. Docs in both repositories | ✅ |

**Done 2026-12-13,** items 1, 2, 3 and 5, as designed, with these changes:

1. **Names** (the user, 2026-12-12): a post's are **Related posts**, of any kind, since posts are found together by what people did with them, not by looking alike; a profile's are **Similar** people, groups, events or channels, of its own kind only, never mixed. The paths are `GET /recommendations/related/posts/:id` and `GET /recommendations/similar/profiles/:id`.
2. **Open, not only public:** what anybody signed in may read counts too, since a server set to members only has nothing more open. A visitor is still sent only what the graph lets them see.
3. **Discoverable is a person's choice alone:** groups, events and channels make none, so they are found while they are open; a post is left out when its writer, or the person it is on, chose not to be discovered.
4. **In the web app,** rows of text alone, in a card, marked by two circles that overlap: Related posts beside a post, under Cited by, its related photos as a grid of nine pictures at most, beside any kind of post, with up to three of other kinds as rows under it, where the plan had six rows; See all for the rest, up to a hundred, by how related they are, in the light box a collection's posts open in, its bar saying what they are related to (the user, 2026-12-13), and not on a collection's page, whose posts are its own; Similar on a profile, after its other cards, three of them on a mobile, above its posts. The same writer gives no reason line: the row says the post's kind and who wrote it.
5. **Kept in each copy of the service,** an hour for a post and a day for a profile, at most 5,000 of each kind of answer.

Item 4 waits until these have been tried.

## Context

Asked for by the user on 2026-12-12: related or similar items from the
graph, for posts and for profiles alike. Two nodes are related when the
same edges lead to both. No model and nothing learned: the recommendation
service already suggests profiles this way, from follows, likes,
citations, hashtags and photos ([Recommendations](../../recommendations.md)),
for one viewer. Related items are the same kind of work about one node,
the same for everybody who may see it.

## Decisions

1. **What people did on purpose first.** Putting posts in a collection,
   citing, tagging: chosen acts, and the strongest signals. Likes and
   follows, which say what one person did, come after, and only counted
   when several did it.
2. **Every relation says why,** as a suggestion does: "Also in Reading
   list", "Cited with this in 3 articles", "Shares #lichens", "Followed by
   many who follow Ana". It never names who liked or followed.
3. **Public only, and chosen to be found.** A post is related only when
   it is public; a profile only when it chose to be discovered (row 185 of
   anahita-web: `nodes.discoverable`, or Bluesky's own). From here and
   from other servers alike, kept here, as the lists are since row 213.
4. **Old and useful counts as much as new** (principle 4): no penalty for
   age. A post from 2019 that five people collected relates better than
   yesterday's.
5. **Nothing tracked** (principle 3): only edges that are there already
   and public. No views, no history of who looked at what.
6. **The same for everybody,** so it is kept: worked out when first asked
   and cached, an hour for a post and a day for a profile, and left out
   for a viewer only where the viewer may not see a node, or blocked or
   muted it.

## Design

### Signals for posts

| # | Signal | From the graph | Reason shown |
| --- | --- | --- | --- |
| 1 | Collected together | in the same collections or timelines (`edge.medium.citation.v1` from a collection) | "Also in {collection}" |
| 2 | Cited together | cited by the same articles or topics | "Cited with this in {n} articles" |
| 3 | Citing the same | articles or topics citing the same posts | "Cites the same {n} posts" |
| 4 | Shared hashtags, rare ones counting most | `edge.tag.hashtag.v1`, each weighted by how few posts carry it | "Shares #{tag}" |
| 5 | Same location | `edge.tag.location.v1`, photos and events | "Also at {location}" |
| 6 | Same author or group | owner, parent | filler, with no reason line |
| 7 | Liked by the same people (item 4) | likes, counted when at least 3 liked both | "Liked by many who liked this" |

### Signals for profiles

| # | Signal | From the graph | Reason shown |
| --- | --- | --- | --- |
| 1 | Their posts collected together | posts of both in the same collections | "Collected with {name}" |
| 2 | Cited together | posts of both cited by the same articles | "Cited alongside {name}" |
| 3 | Shared hashtags | the hashtags each posts with, rare ones counting most | "Posts about #{tag}" |
| 4 | Admins or hosts in common | groups, channels and events with the same admins | "Same admins" |
| 5 | Same location | where their posts or events are | "Around {location}" |
| 6 | Followed by the same people (item 4) | follows, counted when at least 3 follow both | "Followed by many who follow {name}" |

A profile's related profiles are of its own kind first: people for a
person, groups for a group, events for an event, channels for a channel;
a group may show events like it under them.

### Scoring

As `scoring.Rank` does for suggestions: each signal adds points up to a
most (constants in `recommendation-service/constants`, the service's own
judgement), the reasons kept in order of what counted most. Six results;
none when nothing scores above a floor, rather than weak ones.

### The API

1. `GET /recommendations/related/posts/:id`: up to 6 posts, each with its
   reasons and what they name (`related`), as `GET
   /recommendations/actors` answers.
2. `GET /recommendations/related/profiles/:id`: the same for a profile.
3. For visitors too, where the server lets them read (`SITE_READ_ACCESS`).
4. Without the recommendation service, nothing: the web app leaves the
   section out, as it leaves out suggestions.

### The web app

1. **Under a post:** "Related", after its replies' start on an article,
   topic, photo, video, audio and collection; a row of small cards, each
   with its reason in a line under it; on a mobile, a row that swipes,
   with the carousel's scroll-snap.
2. **On a profile:** "Related" in its side column on a desktop, under the
   About card; at the end of the About tab on a mobile.
3. Nothing when there is nothing: no empty heading.

## Documentation

1. anahita-services `docs/recommendations.md`: a section on related items;
   `docs/api/` generated.
2. anahita-web `docs/architecture.md`: where Related shows.
3. `CHANGELOG.md` in both.
