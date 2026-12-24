# Unlisted posts from other servers (item 229)

Raised by the user on 2026-12-20: a post its author on another server
asked to be left out of where posts are found, kept here as public today
and so shown there. Planned on 2026-12-23. Roadmap row 229 of anahita-web.

## Status

| Item | What | Status |
| --- | --- | --- |
| 1 | Marked as unlisted when it arrives | ✅ |
| 2 | Left out of where posts are found | ✅ |
| 3 | Left out of trending and related posts | ✅ |
| 4 | Not gathered into a timeline | ✅ |
| 5 | Docs | ✅ |

Done on 2026-12-24. Tried on dev: a hashtag's posts with one marked
unlisted, for a visitor, for somebody not following its author and for a
follower; a timeline's preview with a post unlisted and its author not
discoverable. Not tried against a real server on the fediverse sending an
unlisted post: the inbox's test does that.

## What there is

| What | Where it stands |
| --- | --- |
| How a post is addressed | On the fediverse, `Public` in `to` is public, `Public` only in `cc` unlisted ("quiet public" on Mastodon), the author's followers alone followers-only ([Mastodon](../../federation-mastodon.md#posts)) |
| What is kept | A post addressed to everybody, in `to` or in `cc` (`ReceivedNote.IsPublic` in `activitypub-service/ap/note.go`), kept as public: which of the two it was is not kept |
| Where posts are found | Custom feeds, Explore's Posts tab among them; a hashtag's and a location's posts; search; What is on; trending; related posts; a timeline's gathering, which reads a custom feed (`curation-service`, `mayGather`) |
| Row 210's filter | `SetLimitedQuery` in `graph-grpc-service/data/repositories/limited.go`, in each of those but trending and related posts: a limited server's post is kept only for whoever follows its author or the profile it is on, never for a visitor. Related posts leave limited servers out for everybody (`recommendation-service/data/repositories/similar.go`) |
| `nodes.discoverable` | A profile's choice to be discovered. Every post has `0`, so it cannot mark one |
| Bluesky | Has no unlisted posts |

## How it works

### 1. Marked as unlisted when it arrives

1. A new column, `nodes.unlisted`, `tinyint(1) NOT NULL DEFAULT 0`: 1 for a
   post from another server addressed to everybody only in `cc`. MySQL
   rebuilds `nodes` to add it, in place, while it is written to: it cannot
   add a column at once to a table with a full-text index.
2. activitypub-service sets it wherever it keeps a post: a note, a photo,
   video or audio post, a reply, a post in a group, the post a repost
   carries (`storeAs`, which all of them go through). An event from
   another server is kept as a profile, not a post, and is not marked. An Update sets it again, as it is now.
3. Posts kept before stay public: how they were addressed was not kept.
   Only posts that arrive after this is built are marked.
4. Nothing here writes one. Offering unlisted in the composer stays decided
   against (2026-11-22).

### 2. Left out of where posts are found

One condition beside `limitedCondition`, in the same places: an unlisted
post is kept only when the viewer follows its author or the profile it is
on; never for a visitor. That is custom feeds (and so Explore's Posts
tab, which leaves out whom the viewer follows), a hashtag's and a
location's posts, and search. Not What is on: it lists events, and an
event from another server is a profile, never unlisted. Nothing is joined when the row is
not unlisted.

These stay as they are: somebody's home page, the author's profile and
its feeds, a group's or an event's page, a post opened by its address,
the replies in a thread, notifications.

### 3. Left out of trending and related posts

Both are counted once for everybody, so an unlisted post is left out for
everybody: it never makes a tag trend, and is never a related post. The
same as a limited server's posts in related posts.

### 4. Not gathered into a timeline

A timeline is read by others, so gathering leaves out, even when its
maker follows the author:

1. an unlisted post;
2. a post by somebody on another server who did not choose to be
   discovered (`discoverable` 0 on their profile), as Explore and a feed
   of Discoverable only do.

Asked of the graph with the custom feed it reads, so it is not filtered
after a page is read. A post put in by hand stays its maker's choice.

## Documentation

| Page | What changes |
| --- | --- |
| `docs/features.md` | Unlisted posts: respected, not offered; the "Decided against" line says so |
| `docs/federation.md` | Posts coming in: kept as unlisted, and what that leaves it out of |
| `docs/federation-mastodon.md`, `federation-gotosocial.md`, `federation-pixelfed.md` | The addressing tables: what an unlisted post is here |
| `docs/feeds.md`, `docs/search.md`, `docs/hashtags.md`, `docs/how-things-are-found.md`, `docs/collections.md` (timelines) | Each says it leaves unlisted posts out |
| The schema (`migration-job`) | `nodes.unlisted` |
| `CHANGELOG.md` | Upgrading (the migration) and Added |

## Settled

Settled with the user on 2026-12-20, in the row:

1. Left out of those places **for anybody who does not follow its
   author**, with the same filters as limited servers (row 210).
2. **Somebody's home page, the author's profile and the post opened by
   its address** stay as they are.
3. **Timelines:** gathering leaves out an unlisted post, and a post by
   somebody on another server who did not choose to be discovered; a post
   put in by hand stays its maker's choice.
4. **Offering unlisted in the composer** stays decided against
   (2026-11-22).
