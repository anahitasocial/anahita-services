# Collections: posts gathered, in order

*Roadmap item 34, row 66, raised by the user on 2026-10-06; timelines added
on 2026-11-29; albums, playlists, dates as precise as they are known, and
federation by the specifications on 2026-12-06; the service's name and
what an item may be on 2026-12-07. **Begun 2026-12-07.** Narrowed the same
evening to two kinds, collections and timelines: a post of many photos is
an album already, and a collection lives on after it is published
(decisions 41 to 48), and curated outside the composer (49 to 53). **Done 2026-12-09;** music
albums are row 205.*

## Contents

1. [What it is](#what-it-is)
2. [Decided by the user](#decided-by-the-user)
3. [What exists today](#what-exists-today)
4. [What the others do](#what-the-others-do)
5. [Design](#design)
6. [Estimate](#estimate)
7. [How it would be checked](#how-it-would-be-checked)
8. [Depends on](#depends-on)
9. [Status](#status)

## What it is

Two kinds of post that hold other posts, made the same way, each with a
title, a description and a cover, and both under a profile's Collections
tab:

| Kind | Holds | Read as |
| --- | --- | --- |
| Collection | Any post: notes, articles, topics, photos, videos, sounds | Its cards in the masonry the other lists use; the light box steps through it |
| Timeline | Any post, each with a date and a caption (decision 58) | Down a line of dates, oldest or newest first |

Each is read, liked, replied to, reposted and shared like any other post.
A post put in one is cited by it, as an article cites what it shows. Both
are curated for as long as they live: posts are put in, taken out and
moved after they are published (decision 44).

A list of one kind is a post, not a collection (decision 41): a photo post
of up to twenty photos is an album, shown in more ways than one, and an
audio post of many recordings will be an audio album. Videos are gathered in a
collection.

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

On 2026-11-29:

6. **Timelines:** a post, one's own or another's, is added to a list, put
   in order, and given a date, a title and a description. The date is the
   post's own, when it was made, unless one is set by hand. (A date and a
   short label since 2026-12-07, decision 28.)
7. **Two views of a timeline,** vertical and horizontal, chosen by the
   reader with two buttons above it. (Vertical only since 2026-12-07,
   decision 29.)
8. **What is in one is cited by it:** each post in one lists it under Cited
   by, as for an article.
9. **Added from any post** (a media node), from its ⋮ menu, and by
   searching for posts while making or editing one. This replaces filling
   them from saved posts alone.
10. **A post's author is told** when it is put in somebody's, and can take
    it out, as somebody tagged can take the tag away.
11. **On a group,** who may add is the group's to say: its admins, or its
    followers too.
12. **Each item is shown as the post's card,** which leads to the post
    itself, or opens in the theatre, the light box, with a link to the
    post.

On 2026-12-06:

13. **Four kinds, one service:** collections, albums, playlists and
    timelines are all collections, in curation-service, and shown
    together under one **Collections** tab on a profile. (Two kinds since
    decision 41: collections and timelines.)
14. **Collections of profiles are lists,** roadmap row 189, with Bluesky's
    starter packs and Mastodon's featured collections; collections hold
    posts.
15. **ActivityPub's specifications are the basis,** and Anahita builds more
    where it needs to. A collection is federated as the specifications
    have it, an `OrderedCollection`; an album, a playlist and a timeline,
    which are Anahita's own, go as a post that links back to their page
    here. (A timeline is an `OrderedCollection` too since decision 47.)
16. **A timeline's date is as precise as it is known,** picked with a date
    picker: a year, a month, a day, or a day and a time. The Moon landing
    has its minute; the Titanic's sinking, its day.
17. **The layouts there are now,** masonry and the lists the app has;
    further layouts (a grid, and others, for every list of posts) are
    built later, as interface work. The services first.
18. **A full-screen editor,** first planned with collections, which came
    to need only Arrange (decision 24); taken up by the article composer at
    the end of the year ([imports.md](../imports.md), row 142). Two sizes of composer: the
    small one there is now, for a quick post, and full screen; a middle
    size would be one more choice to make.
19. **Add to collection on any post,** as Pinterest saves a pin to a
    board: from any post one can see, into one's own collections, or a
    group's one may add to, or a new one made there and then.
20. **Pinned collections:** a profile pins some of its collections to the
    top of its Collections tab, in an order it chooses.

On 2026-12-07:

21. **curation-service,** not collection-service, which reads as garbage
    or data collection. First named anthology-service, then renamed on the
    same day: an anthology is finished, and a collection is curated for as
    long as it lives. People see **Collections**.
22. **Posts only.** Profiles, locations and hashtags are not items:
    profiles are lists (row 189), and the others wait until somebody asks.
    An item is an edge to a node, so allowing another kind of node later
    rebuilds nothing.
23. **Each kind is a node type of its own,** `album.v1`, `playlist.v1`
    and `timeline.v1` beside `collection.v1`, each with its own page
    (`/albums/12`) and layout, as every other kind of post has: what each
    holds is checked by its type, and each federates its own way. The kind
    is chosen when one is made and never changes. An album holds photos
    only and a playlist videos only (the user, 2026-12-07). Each kind has
    its own tab on a profile and its own item in a post's menu, "Add to
    album" or "Add to timeline", as "Add to collection" is. (Collections
    and timelines alone since decision 41.)
24. **Every kind is arranged the same way,** with Arrange in its menu: a
    dialog of its posts as short rows, dragged into order by a handle, and
    kept on Save (`PATCH .../items {order}`). Rows, not the page's cards,
    because a card can fill a mobile's screen; an album's and a playlist's
    rows show a larger picture (the user, 2026-12-07).
25. **A timeline's label for each post is on its edge,** the short text
    beside the post, such as a date or a stage: written with the post's
    place, and shown and edited in its row in Arrange.

On 2026-12-07, after the web app's collections:

26. *(Made smaller by decision 60.)* **Who can add,** a setting of each collection of any kind, as Who can
    reply is: only its owner (the default), mutuals, people the owner
    follows, the owner's followers, or invited people, who are told and
    may add once they accept. Not anybody with an account here, which
    would let a stranger's post stand under the owner's name. Whoever put
    a post in may take it out; the owner may take out any; arranging stays
    the owner's. A post put in by somebody else says so on its card
    ("Added by Dax"). A group keeps its own setting. Not people on other
    servers, for now.
27. **A timeline is MUI's Timeline** (`@mui/lab`): on a desktop the date and
    label opposite the post's card, across the line; on a mobile no
    opposite side, the date and label above each card, beside the line. Not
    alternating. **Newest first** is a setting of the timeline, its owner's,
    oldest first by default.
28. **Each post in a timeline carries a date and a short label,** on its
    edge: the date as precise as it is known, and a label such as "Launch"
    or "Stage 2". No description: the post is the description. Both are
    edited in its row in Arrange.
29. *(Superseded by decision 59.)* **No horizontal timeline,** for now: there is no example of one to
    follow.
30. *(Superseded by decision 41.)* **An album is MUI's masonry Image List:** pictures alone, no cards,
    three columns, two on a mobile. A post of several photos shows its
    first, marked with how many; a picture opens the light box, which steps
    through the whole album.
31. *(Superseded by decision 42.)* **A playlist holds video and audio posts,** no photos and no text: the
    player and, beside it on a desktop or under it on a mobile, the list,
    the one playing marked, the next played after it. Shuffle and loop
    above the list, the listener's, kept in their browser. A sound plays
    with its cover. Its light box, the player full screen with the list in
    its side panel, comes after the page.
32. *(Superseded by decision 48's order.)* **The order of work:** albums,
    playlists, timelines, then Who can add for every kind.
33. *(Superseded by decision 41.)* **Photos are put up into an album many at once,** each a photo post of
    its own on the album's profile, with the album's audience, put in at
    the end in the order chosen. Such a post is **quiet**: in its profile's
    Photos tab, its album and search, but in no feed, and nobody is told
    of it, here or on other servers; the album is what people see (the
    user, 2026-12-07). Since decision 34, put up from the composer.

On 2026-12-07, before albums went out:

34. *(Its albums superseded by decision 41; the principle stands.)* **The
    composer is the one place posts are made,** a guided workflow
    that makes sure nothing incomplete goes to other servers. A post with
    many pictures stays the default: up to twenty photos are picked in the
    short box, and in its second step a row puts them in an album instead,
    **a new album** or **an album one has**.
35. *(Superseded by decision 41.)* **A new album** takes a title, the words as its description, and a
    cover, its first photo unless another is chosen. It is published and
    goes out at once, complete. **Photos put into an album one has** go in
    quietly, with no `Update`; then a line offers to quote the album, the
    composer opening with it quoted, so that its owner can say in their
    own words that there is more in it. An album needs no draft: it is
    made in one sitting from photos at hand.
36. *(Superseded by decision 41.)* **No uploader of an album's own:** its + in the header, the dialog and
    dropping photos on its page go. Photos come in from the composer, or
    one at a time with Add to album on a photo post, the photos list
    included. Remove photos, many at once, stays, with Remove from album
    one at a time.
37. *(Superseded by decision 49.)* **A collection, and later a timeline, is a draft in the long
    composer,** beside Article and Topic: what it holds is of any kind and
    is found among posts there already, which takes time. It is kept on
    the server, as an article's draft is (`draft`), seen by its author
    alone, and listed in Drafts on any device. In the composer: its title,
    its description and its posts as Arrange's rows, dragged into order,
    with **Add posts** opening a picker of one's saved posts, one's own (a
    group's, for a group's), and search, which takes a post's address too.
    Add to collection on any post lists one's drafts as well, marked
    Draft, so that posts are gathered where they are found. "New
    collection" there, and the + in a profile's Collections tab, open the
    composer. A draft is in nobody's Cited by, its posts' authors are not
    told, and nothing of it goes out.
38. *(Superseded by decisions 50 and 51.)* **Publish is its last step:** who can see it, then a step of its own
    for its **cover**, with "A cover helps it stand out where it's shared";
    offered, not required, the first picture among its posts chosen
    already where there is one. Then its citations are made and its posts'
    authors told, as an article's are, and it goes out once, complete.
    Collections there were before count as published.
39. *(Its sending nothing later superseded by decision 45.)* **Going out,
    once, led by its cover:** an album and a collection go to
    the fediverse as a post, its cover shown large, its title, its
    description, how many photos or posts, and the link to its page here;
    to Bluesky as its title and description with a card of its cover,
    which leads to its page. A collection goes as its `OrderedCollection`
    too, typed `PostCollection` beside it, so that Pixelfed, with half a
    million accounts, and other Anahita servers keep the collection itself
    and follow it through its `Add` and `Remove`; the post is what
    everybody else sees (the user, 2026-12-07). What is added later sends
    no `Update`: Bluesky cannot edit a post, and Mastodon would mark it
    edited and tell nobody; the link shows it as it is now.
40. *(Playlists superseded by decision 42.)* **Playlists and timelines
    wait:** what is built is released first, to
    be thought about more.

On 2026-12-07, in the evening, when the scope was narrowed:

41. **An album is a post.** A photo post holds up to twenty photos: that
    is an album, a list of one kind, and is shown in more ways rather than
    made into a collection, which is a list of many kinds. On its own
    page: Masonry; Grid, squares of one size; the carousel there is; and
    a Slide show, full screen. Not Stacked, one under another: a photo
    was too large to be seen whole on the screen (the user, 2026-12-07). The album kind
    that was built that day, its uploader and quiet photo posts were taken
    out before any release.
42. **An audio album is an audio post of many recordings,** as a photo post is
    of many photos: a row of its own, later. No video album: twenty videos
    at once weigh too much on a server, and videos are gathered in a
    collection.
43. **A published post's pictures are final:** the same ones, in the same
    order, as other servers were sent them. Its title, its words, what
    each picture shows and where its subject is stay editable, and go to
    the fediverse as an `Update`; Bluesky has no changing a post. For
    other pictures, the post is deleted and posted again.
44. **A collection lives on after it is published:** posts are put in,
    taken out and moved, and its title, description and cover changed, as
    a reading list, a newsroom's page on a story or a library's new
    arrivals are kept up. Publishing is when it is complete enough to be
    announced.
45. **By ActivityPub's specifications,** so that Anahita servers keep each
    other's collections exactly: a `Create` of the `OrderedCollection`
    when it is published, an `Update` of the whole of it for every change
    (a complete replacement, §7.3), and an `Add` or a `Remove` for each
    post put in or taken out. Its order is its curator's, as Mastodon's
    `featured` is, though §5 says reverse chronological. Paged with
    `CollectionPage` only if it ever holds more than fits in one answer.
    The post with its cover goes out once, when it is published, for
    followers' timelines and for Bluesky; what changes after sends no
    post. Servers that do not read collections get that post and no more
    (decision 55).
46. **curation-service** holds the two kinds; decision 21 says why the
    name.
47. **A timeline is an `OrderedCollection` as well,** each item an object
    of its own in `orderedItems`: the post as its `object`, its label as
    `name`, its date as `startTime`, and how precise the date is as a term
    of Anahita's own. Another Anahita server reads all of it; others find
    the posts through `object`. Designed when timelines are built.
48. **Receiving as well as sending:** a collection from another server is
    kept from its own server alone, for a profile somebody here follows:
    its `Create`, `Update`, `Delete`, `Add` and `Remove`, its posts fetched
    as other servers' posts are, at most 200 posts and 100 collections a
    profile, and fetched again after a day; shown read-only in that
    profile's Collections tab. From Pixelfed, its `PostCollection` is a
    collection. **The order:** a photo post's views; then a release; then
    collections as drafts with Publish and its cover; then receiving;
    timelines and Who can add after. (Drafts made outside the composer
    since decision 49.)

Later on 2026-12-07, when curating was taken out of the composer:

49. **Curating is not making.** The composer is for making posts;
    collections and timelines are formed outside it, where posts are
    found (AGENTS.md, principle 7). A post's **Add to collection** lists
    one's collections, drafts marked **Draft**, published ones as they
    are; ticking one puts the post in it. **New collection** there takes
    a title and **who can see it**, with the audience control posts have
    (everyone, followers, mutuals, only me and the rest), and makes a
    draft holding the post, without leaving the dialog. The + in a
    profile's Collections tab makes one the same way, empty.
50. **A draft** is seen by whoever made it alone, as an article's draft
    is, a group's too, and sent nowhere. Its page shows a **Draft** chip beside its
    title and **Publish** as the main action at the foot of its card; its
    cover is put in the band at its top, as any collection's is, before
    or after. Its citations and who added each post (Added by) are made
    as posts are put in, draft or not (the user, 2026-12-07): Cited by
    already shows only what its viewer may see, so a draft's are seen by
    its owner alone. A post's author is told when the draft is published,
    of the posts in it then, and not before: told earlier, they would be
    sent to a page they cannot open (the user, 2026-12-07). Told once for
    the collection, however many of theirs it holds ("Worf added 3 of your
    posts to Mornings aboard"); after, posts of theirs put in the same
    collection within a day are folded into that one, as likes on a post
    are. Cited by alone is not enough: it is read a post at a time, and
    knowing is what lets an author take their post out (the user,
    2026-12-07). It stays in the Reposts kind, to be turned off there.
51. **Publish** sends a collection to other servers once, as a `Create`
    of its `OrderedCollection`, with its announcement post (decision 45);
    from then, a post put in or taken out is an `Add` or a `Remove`, any
    other change an `Update`. Only a public collection goes out, as only
    public posts do: one for followers, mutuals or its owner alone stays
    on this server. Publishing at a time chosen ahead comes later, in a
    row of its own (the user, 2026-12-07).
52. **Suggested collections,** in this row: Add to collection lists first
    those likely to fit the post, from curation-service, which reads the
    owner's own collections and the post alone, nothing anybody did: those
    holding posts with its hashtags, then those holding its author's
    posts, then those added to most recently. The first few are marked
    **Suggested**.
53. **Saved stays apart** for now (the user, 2026-12-07): bookmarks, private,
    many more than a collection's 200, and not citations. Add to collection
    is on posts in Saved as on any other, so what was saved can be
    curated later.
54. **An author takes their post out from Cited by too:** each
    collection's row there has a ⋮, for the post's author alone, with
    **Remove from collection**, asked first as on the collection's page,
    so that it is done without opening the collection. Taking one's post
    out of anybody's collection is built already, here and by a `Remove`
    from the author's own server (the user, 2026-12-07).
55. **Anahita gives Anahita everything; others get a post** (the user,
    2026-12-07). Between Anahita servers a collection, and a timeline when
    it is built, goes whole and stays current: its `Create`, an `Update`
    for every change, an `Add` or a `Remove` for each post, its `Delete`.
    Anahita provides more than the others do. Servers that show no
    `OrderedCollection` in their timelines (Mastodon and most others)
    get the **announcement**, a `Note` sent once, the first time the
    collection is both published and public: its title, its description,
    its cover as a picture, its hashtags and the address of its page
    here. It is at `/ap/collections/<uuid>/announcement`, and carries the
    collection's own address as an object link (FEP-e232), so that an
    Anahita server that keeps the collection, once receiving is built
    (decision 48), knows the two are one and shows the collection alone;
    until then it keeps the announcement as any server does. Deleting
    the collection, or closing it to the public, deletes the announcement
    too; nothing else about it changes after.

On 2026-12-08, when timelines were begun:

56. **A Timelines tab of its own** on a profile, beside Collections,
    shown when it has any, as decision 23 has it; Design's "one
    Collections tab" is for collections alone. Its + makes one, a draft,
    as the Collections tab's does, and its pins are its own.
57. **Add to timeline,** an item of its own in a post's ⋮, beside Add to
    collection, opening the same dialog for timelines (decision 23). The
    post goes in with its own date, to the minute, and no label; its date
    and label are edited in its row in Arrange (decision 28).

Later on 2026-12-08, after the first timeline of a history was tried:

58. **A caption, as a gallery's wall card, in place of the label**
    (decisions 25 and 28 superseded in this). A timeline of history is
    made of posts whose own time says nothing of the event, and each
    needs words of the curator's beside it. Each post's place in a
    timeline keeps, beside its date, an optional **caption**: a few
    words or a short paragraph, at most 500 letters, its lines kept, in
    the edge's `meta` with the date, where what belongs to the link and
    not to either node goes. Not a reply, which belongs to the post's
    conversation, notifies its author, may be deleted by them, follows
    the post's audience rather than the timeline's draft, and goes to
    other servers as a reply; not a new kind of node, which would be a
    post made outside the composer (principle 7). The caption is the
    timeline's, different in each timeline a post is in, and the post
    never changes. On the timeline's page it is shown in place of the
    post's own title, added, changed and removed from the card's ⋮;
    to other servers it is each item's `summary`. Labels, never
    released, became captions.

On 2026-12-08, evening, after the timeline was tried in the light box:

59. **A timeline's light box is a carousel** (decision 29 superseded):
    the card on show large, its neighbours faded at the sides, and under
    it a line of dates with a thumbnail for each post. It is a row the
    browser scrolls and brings to rest on one card for one swipe, as a
    profile's photos are, not gestures of our own, which a trackpad's
    glide defeated. Its cards are read there, not pressed; the post is on
    its own page. A card's ⋮ (Edit, Reset, Remove) replaced Arrange in a
    timeline, and its posts glide to their places after a change.
60. **Who can add, as built** (decision 26 made smaller): consent in
    the act of adding, as a wiki has it (the user, 2026-12-08). A
    profile's collections and timelines are made and filled by the
    profile and its admins (an event's hosts) alone. Its Permissions tab
    says whether its followers may ask: "Only me" (admins on a group or
    an event), the default, or "Followers, approved first". A follower's
    post then waits, seen by them and whoever may change the collection,
    who is told and approves or declines it, from the notification or a
    Waiting list on the collection's page; approved, it goes in as put in
    by whoever asked, and says "Added by" and their name. Its date and
    caption are then the profile's; whoever asked may take it out. No
    invitations, and nobody adds at once to somebody else's collection.
    Working on one together is done on a group or an event, by its
    admins.

On 2026-12-09:

61. **An audio album as a photo album is** (decision 42 made precise): an
    audio post of up to 20 recordings, uploaded at once as a photo post's
    photos are, with a cover image, shown as a list of its recordings with
    one player that plays them in order or shuffled, as music players do.
    Not only music: birdsong or a telescope's recordings too, so named
    "audio album", not "music album" (the user, 2026-12-12). Row 205.
62. **Receiving now, as part of this row:** collections and timelines
    from other servers are received (decision 48), not left for later.

## What exists today

1. **Citations:** `edge.medium.citation.v1`, written by text-service from an
   article or a topic to each post here it shows, counted once for each
   person who cites (`nodes.citation_count`), listed by
   `GET /notes/:id/cited_by` and in a post's Cited by tab
   ([Embeds and citations](../../architecture.md#embeds-and-citations)).
2. **Search:** `GET /search/` finds posts of any kind, as the viewer may see
   them ([Search](../../search.md)).
3. **Saved posts:** `edge.base.bookmark.v1`, `GET /bookmarks/`, the Saved
   page; not changed by this.
4. **For media:** the access gate (`GraphNodeGRPC.FilterVisible`), the
   handlers media share in `anahita-libs` (access, reply access, quote
   policy, pin, delete), the feature permissions in
   `graph-grpc-defaults/actor_features/`, and on the web the light box in
   `containers/media/Stepper`.
5. **Articles to the fediverse:** an `Article`, its title, a summary and its
   content as HTML ([Federation](../../federation.md)); to Bluesky as a card.
6. **Composers:** the short and the long one are full screen on a mobile
   and a dialog on a desktop (`fullScreen={mobile}` in the web app's
   `containers/media/Composer/Short.jsx` and `Long.jsx`).
7. **Dates:** an event's are picked with the browser's own inputs
   (`type="datetime-local"`, `containers/events/Form.jsx`); there is no
   date picker library in the web app.

## What the others do

Read in their code on 2026-12-06, to check that what is sent is
understood; what is sent follows the specifications.

1. **Pixelfed** (its `newui` branch, 2026-12-05) federates its collections
   as an `OrderedCollection` of its posts' addresses, with `name`,
   `summary`, `image`, `attributedTo` and `url`: `Create`, `Update` and
   `Delete` to its owner's followers, and `Add` and `Remove` of each item
   with the collection as `target`, sent to the post's author too, who can
   `Remove` their post from it. It recognises one only when its `type`
   also says `PostCollection`, a word of its own: added beside
   `OrderedCollection` if it is wanted, as the specifications allow
   several types.
2. **Mastodon's featured collections** are lists of profiles, each
   profile's server asked first (`FeatureRequest`): row 189, not this.
3. **Bluesky** has no collections of posts. Its starter packs are lists of
   profiles: row 189.

## Design

### The two kinds

1. Types `node.medium.curation-service.collection.v1` and, later,
   `timeline.v1`. Media nodes: `name` is the title,
   `body` the description, and a cover at the shape of a link card, 1.91
   to 1, kept and served as an article's is (`/covers/:id/`).
2. `owner_id` is the profile it is on, of any kind: a person, a group, an
   event or a channel. `created_by` is who made it.
3. Everything media have comes with the types: `access`, likes, replies and
   who can reply, reposts, quotes and who can quote, pins, hashtags and
   mentions in the description, reports, Interactions, saving, language,
   delete and purge.
4. In feeds and on profiles as a post: its cover, title and description,
   and its first few items. A **Collections** tab on a profile, and a
   **Timelines** tab, each shown when it has any (decision 56).
5. Who may make one on a group, an event or a channel is a feature
   permission, as for other media, in `actor_features`.
6. **Pinned collections** come first in the Collections tab, in the order
   the profile chose, then the rest, newest first. Pinning is an edge from
   the profile to the collection, `edge.medium.collection-pin.v1`, its
   place in `ordering`, as a feed is kept on the home page
   (`edge.feed.pin.v1`); at most six, a constant. It is set by whoever
   runs the profile (`permissions.RunsProfile`), changes the order and
   nothing else, and is apart from the profile's one pinned post
   ([Pinned posts](../../permissions.md#pinned-posts)), which a collection
   can also be. Other servers are not told: no specification says how.

### What is in it

1. **Each item is a citation:** the `edge.medium.citation.v1` from the
   collection to the post, carrying in its `meta` the item's place in the
   order and, for a timeline, its date and label (decision 28). One edge,
   so being in a collection is being cited, counted once for the person
   who made it, as an article's citations are.
2. **What each holds:** any media node. Not a reply, and not another
   collection. A post is in one collection once, and in as
   many as people put it in.
3. **In a timeline,** an item's date is kept with how precise it is:

   | Precision | Kept as | Shown as |
   | --- | --- | --- |
   | `year` | `1912` | 1912 |
   | `month` | `1912-04` | April 1912 |
   | `day` | `1912-04-15` | 15 April 1912 |
   | `minute` | `1969-07-20T20:17Z`, with the zone it was given in | 20 July 1969, 20:17 UTC |

   A new item takes the post's own date, to the minute. Items are in date
   order, the earliest first; of two on the same day or year, the one with
   less precision first, then as moved by hand. Years from 1 to 9999, as
   the browser's own date inputs take them.
4. **In the others,** a new item goes to the end, and moving sends the
   whole order in one request.
5. Putting in, taking out, moving and editing an item are done by whoever
   may edit it: its author; on an event or a channel its hosts or admins;
   on a group its admins, or its followers too where the group's setting
   says so.
6. Taking a post out takes its citation away; deleting the collection takes
   all of them away, and leaves the posts alone. Deleting a post takes it
   out of every one.
7. Limits, as constants: 100 items, and a rate limit on adding.

### Who sees what

1. The collection is seen by whoever its `access` admits.
2. Each post in it is seen only by a viewer who could see that post anyway,
   as a post an article shows is: read for the viewer, never for the author.
   A public timeline holding a followers-only post shows that item to
   followers and to nobody else, its date and label too.
   Posts by somebody blocked, either way, are left out.
3. Anybody may put a post they can see in one, as anybody may cite it in an
   article: its author is not asked first. They are told, by a
   notification, and can take their post out, which takes the citation
   away, as somebody tagged in a photo can take the tag away.
4. The number of items shown is the number that viewer can see; no count is
   stored that would tell a stranger hidden items are there.

### The service

A new `curation-service`, laid out like text-service and photo-service:
Echo, the shared media handlers, its own dockerfile, compose entry, nginx
location, Kubernetes manifest, Makefile targets and `go.work` entry. It
keeps no tables: a collection is a node and its items are edges, through
graph-grpc RPCs (add, remove, reorder, edit an item, list for a viewer,
which of these posts are in which of mine).

| Endpoint | Who | What |
| --- | --- | --- |
| `POST /collections/:owner_id/` `{ kind, name, body, access }` | whoever may post there | Make one, `kind` a collection or, later, a timeline: its node type, never changed after (decision 23) |
| `GET /collections/:owner_id/?kind=` | anybody | That profile's, as the viewer may see them, of every kind unless one is named |
| `GET /collections/:id`, `PATCH`, `DELETE` | as for any medium | Read, edit, delete |
| `GET /collections/:id/items` | whoever its access admits | The items in order, as the viewer may see them |
| `PUT /collections/:id/items/:post_id` `{ date, precision, name, body }` | editors | Put a post in, or edit its item; the post must be one the editor can see, and of a kind this one holds |
| `DELETE /collections/:id/items/:post_id` | editors, or the post's author | Take a post out |
| `PATCH /collections/:id/items` `{ order: [...] }` | editors | Put them in a new order |
| `GET /collections/for/:post_id?kind=` | signed in | Which of those the viewer may edit hold this post, for the picker |
| `GET /collections/:owner_id/pins` | anybody | Its pinned ones, in order, as the viewer may see them |
| `PUT /collections/:owner_id/pins` `{ ids: [...] }` | whoever runs the profile | Pin these, in this order: pinning, unpinning and ordering alike (`/collections/:id/pin` is the profile's one pinned post, as for any post) |
| The routes media share | as for any medium | `access`, `reply-access`, `quote-policy`, `pin` |

An installation that does not want them does not deploy it.

### The fediverse and Bluesky

When it is public and its profile federates (decisions 39, 44, 45, 47):

1. **A collection** is an `OrderedCollection`, typed `PostCollection` too
   for Pixelfed, at `/ap/collections/<uuid>`: `name` its title, `summary`
   its description, `image` its cover, `attributedTo` its profile, `url`
   its page here, and `orderedItems` the addresses of the posts in it, in
   order, that a visitor could see and that other servers have (a post
   that went out, or came from elsewhere). It is sent by its profile to
   its followers' servers as a `Create` when it is published; every
   change as an `Update` of the whole of it, its deletion as a `Delete`.
   Putting a post in or taking it out is an `Add` or a `Remove` with the
   collection as `target`, sent to the post's author's server too. An
   author elsewhere who sends a `Remove` of their post from it takes it
   out, as an author here can.
2. **Its announcement,** once, when it is published: a post with its cover
   large, its title, its description, how many posts it holds and the
   address of its page here.
3. **A timeline** the same, each item an object carrying its post, label
   and date (decision 47).
4. **To Bluesky,** the announcement alone, as a post with a link card (its
   cover, title and description), from the connected account of whoever
   made it.
5. **From other servers,** collections are received as decision 48 says,
   not yet built.

### Web

1. **Arrange,** in a collection's menu (decision 24): its posts as rows,
   dragged into order, kept on Save. Its title, description, audience and
   cover are changed as any post's are, with Edit; the full-screen editor
   (decision 18) waits for the article composer at the end of the year.
2. **Making one:** a draft, from New collection in Add to collection or
   the + in a profile's Collections tab, with a title and its audience;
   Publish on its page (decisions 49 to 51).
3. **Adding from a post:** "Add to collection" in the ⋮ menu of any post
   the viewer can see opens a picker of those they may edit that can hold
   that post, the ones used last first, a tick beside each that holds it,
   a search to find one, and New collection at the top, which makes one
   of a kind that can hold the post and puts it in. For a timeline, the
   item's date is filled in there, the post's own.
4. **Arranging,** in the editor: the items in order, dragged to move, each
   with what it carries to edit, a way to take it out, and the search to
   add more. A timeline's date: its precision first (year, month, day, day
   and time), then the browser's own input for it (a number, `month`,
   `date`, `datetime-local`), as the event form picks its times.
5. **Each item is the post's card,** whatever its kind, which leads to the
   post itself, or opens it in the theatre, the light box, with a link to
   the post; the theatre steps through the items in order.
6. **The Collections tab:** the pinned ones first, marked, then the rest;
   Pin and Unpin in a collection's ⋮ for whoever runs the profile, and
   the pinned ones dragged into order.
7. **Reading:** a collection in the masonry the other lists use, or beside
   its details; a timeline down its line of dates, each post's date and label opposite
   its card, above it on a mobile (decisions 27 to 29).
8. **Cited by:** a post in one lists it there, as it lists an article.
9. **Its author is told:** "Naomi added your post to her timeline", and
   from the post's ⋮, or from the notification, can take it out.
10. **A group's setting:** who may add to its collections is who may post
   collections there, the setting it has already (the user, 2026-12-07).

## Estimate

Roughly, as first planned: the service, its types, graph RPCs, citations
and tests about 4 sessions; dates and federation about 2; the editor, the
picker with search, arranging and reading about 5. What is left, from
2026-12-07: a photo post's views 1; drafts and Publish 2; receiving 2;
timelines 2; Who can add 1.

## How it would be checked

1. A public timeline holding a followers-only post shows that item to a
   follower and not to a stranger, in the list, the feed preview, the light
   box and what goes to other servers.
2. A post put in one is listed under its Cited by and its citation counted
   once for the person; taken out, both go.
3. A timeline's new item takes the post's own date and its place by it; a
   date set by hand, of any precision, moves it, and is shown as precise
   as it was given.
4. A new order is kept, and is refused when it names a post that is not in
   it; another Anahita server is sent the collection as it is now.
5. A follower of a group cannot add to the group's unless its setting
   lets followers; a channel's admins can make and arrange them; a post's
   author is notified when it is put in, and taking it out takes its
   citation away.
6. It is liked, replied to, reposted, quoted, pinned, reported and saved
   like a note. A collection reaches the fediverse as an
   `OrderedCollection` with its `Add` and `Remove`, and an author's
   `Remove` from elsewhere takes their post out; its announcement reaches
   Mastodon as a post with a picture and a link, once.
7. Deleting one leaves its posts alone. Deleting a post takes it out of
   every one. Purging a profile removes its collections and their edges.
9. A profile pins up to six, in the order it chose, first in its tab; a
   seventh is refused; somebody who does not run the profile cannot pin.
8. With curation-service not running, nothing about them shows in the web
   app.

## Depends on

1. Citations (done) and Search (done).
2. Events and channels (done), for collections on them.
3. Videos and audio (done), as items.

## Status

| Item | | Notes |
| --- | --- | --- |
| Collections' shape | ✅ | The user, 2026-10-06 |
| Timelines, citations, adding from any post, notifying the author, groups' setting, cards and the theatre, a timeline's cover | ✅ | The user, 2026-11-29 |
| Federation by the specifications, dates as precise as known, Arrange, Add to collection on any post, pinned collections | ✅ | The user, 2026-12-06 |
| Two kinds, curation-service; albums are posts; living collections; receiving | ✅ | The user, 2026-12-07, decisions 41 to 48 |
| Curating outside the composer, drafts with their audience, Publish, suggestions, Saved apart | ✅ | The user, 2026-12-07, decisions 49 to 53; authors told on Publish |
| 1. Collections, end to end: curation-service, items as citations, who sees what, pins, the author told, an `OrderedCollection` to the fediverse, the Collections tab, Add to collection, Remove, Arrange, reading beside its details or in the masonry, and the light box | ✅ | The services and the web app, 2026-12-07 |
| 2. Albums as a kind of collection | ➖ | Built and taken out on 2026-12-07, before any release (decision 41) |
| 3. A published post's pictures final, their descriptions and focal points in its Edit | ✅ | 2026-12-07 (decision 43) |
| 4. A photo post's views: Masonry, Grid, the carousel, a Slide show | ✅ | The web app, 2026-12-07 (decision 41); Stacked built and taken out the same day, its photos too large to be seen whole |
| 5. Drafts made from Add to collection with their audience, the Draft chip and Publish, the announcement post, authors told once, suggested collections, Remove in Cited by | ✅ | Done 2026-12-08; begun 2026-12-07 (decisions 49 to 52, 54, 55); drafts, Publish, authors told once, suggested collections and Remove in Cited by in the services and the web app; the announcement post in activitypub-service |
| 6. Receiving collections from other servers | ✅ | Done 2026-12-09 (decisions 48, 62): from another Anahita server and from Pixelfed, kept from their own servers, read-only, in the profile's tabs when some are kept ([Posts coming in](../../federation.md#posts-coming-in)); at most 100 posts each, as a collection here holds, not 200 |
| 7. Timelines: dates as precise as known and captions, MUI's Timeline, newest first, sent as decision 47 says | ✅ | Done 2026-12-08 (decisions 27 to 29, 47, 56 to 58): `timeline.v1` at `/timelines/` with dates, captions, their order and newest first ([Timelines](../../collections.md#timelines)), sent to other servers as decision 47 says ([Posts going out](../../federation.md#posts-going-out)); in the web app, a Timelines tab, Add to timeline, a card's ⋮ with Edit (its date and caption together), Reset and Remove, the cards gliding to their new places, no Arrange, the page on MUI's Timeline (`@mui/lab`), small cards alternating on either side, Oldest first or Newest first on the page |
| 8. Who can add: the profile's setting, Added by | ✅ | Decisions 26, 60 |
| 9. Audio albums, audio posts of many recordings | ➡️ | Row 205 (decision 42, made precise by 61) |
| 10. The docs and the changelogs of each, as each lands | ✅ | 2026-12-09 |

Notes, 2026-12-07:

1. **curation-service is up,** with collections and their posts: made,
   read, changed, deleted, listed on a profile and in feeds; posts put
   in, taken out by an editor or their author, and ordered; each item a
   citation, its place the edge's `ordering`, read through
   `BrowseNeighbours` with the new `arranged` ordering, so each is shown
   only to whoever could see it anyway. Tried on the development stack
   with three people ([Collections](../../collections.md)).
2. **The author told,** 2026-12-07: `collection_item_add`, from
   curation-service's `edge.item` events.
3. **Which of mine hold this post,** 2026-12-07:
   `GET /collections/for/:post_id`, for the picker. Unit tests of the
   handlers, and an integration test of the order and who sees which.
4. **Pinned collections,** 2026-12-07: `GET` and `PUT
   /collections/:owner_id/pins`, the whole list at once, as the home
   page's feeds are kept; `/collections/:id/pin` stays the profile's one
   pinned post.
5. **A rate limit,** 2026-12-07: 200 posts put in an hour, for each
   person, every attempt counted.
6. **A group's followers adding,** 2026-12-07: by the group's own
   setting of who may post collections there, no new setting (the
   user's choice); they put posts in, and taking out and ordering stay
   with its admins.
7. **To the fediverse,** 2026-12-07: an `OrderedCollection` at
   `/ap/collections/<uuid>`, its `Create`, `Update` and `Delete`, and an
   `Add` or a `Remove` for each post put in or taken out, to the post's
   author's server too; their `Remove` from elsewhere takes their post
   out. Kept as a collection in `activitypub_objects`, which an
   integration test holds to ([Posts going
   out](../../federation.md#posts-going-out)).
8. **To Bluesky,** 2026-12-07: as an article goes, its title and
   description with a card to its page here and its cover.
9. **In the export,** 2026-12-07: each collection with its posts in
   order, `items` in `posts.ndjson`, and its own address between servers.
10. **The web app,** 2026-12-07: the Collections tab, Add to collection
    and Remove, Arrange, pins, and a collection's page beside its details
    or alone in the masonry.
11. **Albums taken out,** 2026-12-07, and the service renamed from
    anthology-service: neither was released.
