# Collections and timelines: posts gathered, in order

*Roadmap item 34, row 66, raised by the user on 2026-10-06; timelines added
by the user on 2026-11-29. **Not scheduled.** The user settled its shape on
both days; what is still open is listed near the end.*

## Contents

1. [What it is](#what-it-is)
2. [Decided by the user](#decided-by-the-user)
3. [What exists today](#what-exists-today)
4. [Design](#design)
5. [Still open](#still-open)
6. [Estimate](#estimate)
7. [How it would be checked](#how-it-would-be-checked)
8. [Depends on](#depends-on)
9. [Status](#status)

## What it is

Two kinds of post that hold other posts, made the same way:

1. **A collection** is an album that takes notes, articles, topics, photos,
   videos and sounds alike, put in order by hand, and seen as a slide show.
2. **A timeline** is the same, with a date on each item: posts, one's own or
   anybody's, each with a date, a title and a description, read along a line
   of dates, vertically or horizontally.

Each is given a title and a description, and is then read, liked, replied
to, reposted and shared like any other post. A post put in one is cited by
it, as an article cites what it shows.

## Decided by the user

On 2026-10-06:

1. **Saving stays as it is.** Saved posts are private and are not turned
   into a collection.
2. **A collection is a media node,** with a title and a description. It can
   be liked, replied to, reposted and everything else a media node can.
3. **It has the same levels of privacy** as other media nodes.
4. **Its author can change the order** of what is in it.
5. **A collection can be viewed as a slide show,** in the light box there
   already is.
6. **People, groups and events can have collections.** The Website actor
   is left out until its scope is settled.

On 2026-11-29:

7. **Timelines:** a post, one's own or another's, is added to a list, put
   in order, and given a date, a title and a description. The date is the
   post's own, when it was made, unless one is set by hand. A timeline is a
   node: liked, replied to, reposted and shared, with an audience of its
   own.
8. **Two views of a timeline,** vertical and horizontal, chosen by the
   reader with two buttons above it.
9. **What is in one is cited by it:** each post in a collection or a
   timeline lists it under Cited by, as for an article.
10. **Added from any post** (a media node), by "Add to collection" and "Add
    to timeline" in its ⋮ menu, and by searching for posts while making or
    editing one. This replaces filling them from saved posts alone.
11. **A timeline reaches the fediverse.** A collection still does not.
12. **Every kind of profile can own timelines,** a person, a group, an
    event and a channel: a timeline is a kind of media node, as any
    post is.
13. **A post's author is told** when it is put in somebody's collection or
    timeline, and can take it out, as somebody tagged can take the tag
    away.
14. **On a group,** who may add is the group's to say: its admins, or its
    followers too.
15. **Each item is shown as the post's card,** which leads to the post
    itself, or opens in the theatre, the light box, with a link to the
    post.
16. **A timeline has a cover,** beside its title and description, so that
    it makes a card worth sharing on other servers.

## What exists today

1. **Citations:** `edge.medium.citation.v1`, written by text-service from an
   article or a topic to each post here it shows, counted once for each
   person who cites (`nodes.citation_count`), listed by
   `GET /notes/:id/cited_by` and in a post's Cited by tab
   ([Embeds and citations](../architecture.md#embeds-and-citations)).
2. **Search:** `GET /search/` finds posts of any kind, as the viewer may see
   them ([Search](../search.md)).
3. **Saved posts:** `edge.base.bookmark.v1`, `GET /bookmarks/`, the Saved
   page; not changed by this.
4. **For media:** the access gate (`GraphNodeGRPC.FilterVisible`), the
   handlers media share in `anahita-libs` (access, reply access, quote
   policy, pin, delete), the feature permissions in
   `graph-grpc-defaults/actor_features/`, and on the web the light box in
   `containers/media/Stepper`.
5. **Articles to the fediverse:** an `Article`, its title, a summary and its
   content as HTML ([Federation](../federation.md)); to Bluesky as a card.

## Design

### The two kinds

1. Types `node.medium.collection-service.collection.v1` and
   `node.medium.collection-service.timeline.v1`. Media nodes: `name` is the
   title, `body` the description. A timeline has a cover too, at the shape
   of a link card, 1.91 to 1, kept and served as an article's is
   (`/covers/:id/`).
2. `owner_id` is the profile it is on: for a timeline any profile, a
   person, a group, an event or a channel; for a collection a person, a
   group or an event. `created_by` is who made it.
3. Everything media have comes with the type: `access`, likes, replies and
   who can reply, reposts, quotes and who can quote, pins, hashtags and
   mentions in the description, reports, Interactions, saving, language,
   delete and purge.
4. In feeds and on profiles as a post: its title, its description and its
   first few items. A Collections tab and a Timelines tab on profiles, each
   shown when the profile has one.
5. Who may make one on a group, an event or a channel is a feature
   permission, as for other media, in `actor_features`.

### What is in it

1. **Each item is a citation:** the `edge.medium.citation.v1` from the
   collection or timeline to the post, carrying in its `meta` the item's
   place in the order and, for a timeline, its date, title and description.
   One edge, so being in a collection is being cited, counted once for the
   person who made it, as an article's citations are.
2. Any media node can go in: a note, an article, a topic, a photo, a video,
   a sound. Not a reply, and not another collection or timeline.
3. A post is in one collection once, and in as many as people put it in.
4. **In a timeline,** a new item takes the post's own date and is put in
   date order; a date set by hand moves it there. Its author can still move
   items by hand, for those of one day or with no time of their own.
5. **In a collection,** a new item goes to the end, and moving sends the
   whole order in one request.
6. Putting in, taking out, moving and editing an item are done by whoever
   may edit it: its author; on an event or a channel its hosts or admins;
   on a group its admins, or its followers too where the group's setting
   says so.
7. Taking a post out takes its citation away; deleting the collection or
   timeline takes all of them away, and leaves the posts alone. Deleting a
   post takes it out of every one.
8. Limits, as constants: 100 items, and a rate limit on adding.

### Who sees what

1. The collection or timeline is seen by whoever its `access` admits.
2. Each post in it is seen only by a viewer who could see that post anyway,
   as a post an article shows is: read for the viewer, never for the author.
   A public timeline holding a followers-only post shows that item to
   followers and to nobody else, its date, title and description too.
   Posts by somebody blocked, either way, are left out.
3. Anybody may put a post they can see in one, as anybody may cite it in an
   article: its author is not asked first. They are told, by a
   notification, and can take their post out, which takes the citation
   away, as somebody tagged in a photo can take the tag away.
4. The number of items shown is the number that viewer can see; no count is
   stored that would tell a stranger hidden items are there.

### The service

A new `collection-service`, laid out like text-service and photo-service:
Echo, the shared media handlers, its own dockerfile, compose entry, nginx
location, Kubernetes manifest, Makefile targets and `go.work` entry. It
keeps no tables: the collection is a node and its items are edges, through
graph-grpc RPCs (add, remove, reorder, edit an item, list for a viewer,
which of these posts are in which of mine).

| Endpoint | Who | What |
| --- | --- | --- |
| `POST /collections/:owner_id/` `{ kind, name, body, access }` | whoever may post there | Make one, `kind` a collection or a timeline |
| `GET /collections/:owner_id/?kind=` | anybody | That profile's, as the viewer may see them |
| `GET /collections/:id`, `PATCH`, `DELETE` | as for any medium | Read, edit, delete |
| `GET /collections/:id/items` | whoever its access admits | The items in order, as the viewer may see them |
| `PUT /collections/:id/items/:post_id` `{ date, name, body }` | editors | Put a post in, or edit its item; the post must be one the editor can see |
| `DELETE /collections/:id/items/:post_id` | editors, or the post's author | Take a post out |
| `PATCH /collections/:id/items` `{ order: [...] }` | editors | Put them in a new order |
| `GET /collections/for/:post_id?kind=` | signed in | Which of those the viewer may edit hold this post, for the picker |
| The routes media share | as for any medium | `access`, `reply-access`, `quote-policy`, `pin` |

An installation that does not want them does not deploy it.

### The fediverse and Bluesky

1. **A timeline goes as an `Article`,** as an article does, when it is
   public and its profile federates: `name` its title, `summary` its
   description, `content` its items as HTML, each its date, title,
   description and a link to the post, `image` its cover, and `url` its page here. The items' own pictures are not sent: the cover makes the card. Only items
   a visitor could see are in it. Changes and deletion follow; replies,
   likes and reposts are taken on it.
2. **To Bluesky** as a card, as an article goes: its title, its description
   and its cover.
3. **A collection** is not sent.

### Web

1. **Making one:** Collection and Timeline in the composer, with a title,
   a description and an audience, a cover for a timeline, and a search for
   posts to put in.
2. **Adding from a post:** "Add to collection" and "Add to timeline" in a
   post's ⋮ menu open a picker of those the viewer may edit, a tick beside
   each that holds the post, and a search to find one. For a timeline, the
   item's date, title and description are filled in there, the date the
   post's own.
3. **Arranging:** for an editor, the items in order, dragged to move, each
   with its date, title and description to edit, a way to take it out, and
   the search to add more.
4. **Each item is the post's card,** whatever its kind, which leads to the
   post itself, or opens it in the theatre, the light box, with a link to
   the post; the theatre steps through the items in order.
5. **Reading a collection:** its cards in the masonry the other lists use.
6. **Reading a timeline:** two buttons above it, vertical and horizontal,
   with icons and a tooltip each; the choice is kept in the reader's
   browser, vertical at first.
   1. **Vertical:** the dates down a line, each item beside its date, its
      title, description and the post's card.
   2. **Horizontal:** the dates along a line, the items side by side,
      swiped on a mobile and scrolled sideways on a desktop.
7. **Cited by:** a post in one lists it there, as it lists an article.
8. **Its author is told:** "Ana added your post to her timeline", and
   from the post's ⋮, or from the notification, can take it out.
9. **A group's setting:** who may add to its collections and timelines,
   admins or followers too, beside its other settings of who may post.

## Still open

Nothing: the user settled the last question on 2026-11-29, the timeline's
cover making its card on other servers.

## Estimate

Not scheduled. Roughly: the service, graph RPCs, citations and tests about
3 sessions; timelines' dates and their `Article` about 1; the web forms,
picker with search, arranging, light box and the two timeline views about
4; 8 in all.

## How it would be checked

1. A public timeline holding a followers-only post shows that item to a
   follower and not to a stranger, in the list, the feed preview, the light
   box and the `Article`.
2. A post put in one is listed under its Cited by and its citation counted
   once for the person; taken out, both go.
3. A timeline's new item takes the post's own date and its place by it; a
   date set by hand moves it.
4. A new order is kept, and is refused when it names a post that is not in
   it.
5. A follower of a group cannot add to the group's unless its setting
   lets followers; a channel's admins can make and arrange its timelines;
   a post's author is notified when it is put in, and taking it out takes
   its citation away.
6. It is liked, replied to, reposted, quoted, pinned, reported and saved
   like a note; a timeline reaches Mastodon as an `Article`.
7. Deleting one leaves its posts alone. Deleting a post takes it out of
   every one. Purging a profile removes its collections and timelines and
   their edges.
8. With collection-service not running, nothing about them shows in the web
   app.

## Depends on

1. Citations (done) and Search (done).
2. Events and channels (done), for collections and timelines on them.
3. Videos and audio (done), as items.

## Status

| Item | | Notes |
| --- | --- | --- |
| Collections' shape | ✅ | The user, 2026-10-06 |
| Timelines, citations, adding from any post, notifying the author, groups' setting, cards and the theatre, a timeline's cover | ✅ | The user, 2026-11-29 |
| Open questions | ✅ | None left |
| Work | ⬜ | Not scheduled |
