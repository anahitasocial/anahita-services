# Word filters

[Documentation](README.md) › Word filters

Stays on this server: a person's filters are never sent.

Each person can keep words and phrases that fold, blur or hide the posts
they read, in the places they choose, until the filter ends: as much as
Mastodon and Pixelfed offer, with Pixelfed's limits. A filter changes only
what its owner sees. Nobody else is told, and the author of a filtered post
never knows. This page covers what a filter is, where it applies, how a post
is matched, and what the web app does.

The routes are in the API reference: [actor-service](api/index.html#actor-service).
The plan was [Word filters](plans/done/word-filters.md) (roadmap row 211).

## Contents

1. [A filter](#a-filter)
2. [Where a filter applies](#where-a-filter-applies)
3. [How a post is matched](#how-a-post-is-matched)
4. [What each action does](#what-each-action-does)
5. [Stored, and read](#stored-and-read)
6. [What the web app does](#what-the-web-app-does)
7. [Where the code is](#where-the-code-is)
8. [What is not built](#what-is-not-built)

## A filter

| Field | What it is |
| --- | --- |
| `id` | Its number among its owner's filters, one more than the highest |
| `name` | Up to 100 characters; a folded post says "Filtered: <name>" |
| `words` | Up to 10, each `{ text, whole_word }`, 2 to 40 characters |
| `places` | One or more of `feeds`, `notifications`, `threads`, `profiles`; all four when left out |
| `action` | `warn` (when left out), `blur` or `hide` |
| `ends_at` | When it ends, or none for never; asked for as `ends_in`, in seconds: 1800, 3600, 21600, 43200, 86400 or 604800, 0 for never |
| `posts` | Up to 10 posts added one by one, matched whatever they say |

A person has 20 filters at most (`word_filters_full`). What is wrong with
one is refused as `word_filter_invalid`, with what is wrong in the refusal's
description. A word given twice, ignoring case, is kept once. An ended
filter is kept, matches nothing, and can be started again with a new
`ends_in`.

## Where a filter applies

| Place | Lists |
| --- | --- |
| `feeds` | every feed: the home feed, `GET /feeds/leaders/`; custom feeds, `GET /feeds/:id/items` and `POST /feeds/preview`; Explore's Posts, `GET /feeds/explore/items`; a hashtag's and a location's posts; search; a kind of post from everybody (`GET /photos/` and the like) |
| `notifications` | `GET /notifications/`: the post a notification is about, the reply itself for a reply |
| `threads` | the replies under a post, `GET /notes/:id/thread`, and a post's quotes |
| `profiles` | a profile's posts, `GET /feeds/actor/:id/`, and its photos, videos, notes, topics and articles |

Until 2026-12-14 feeds were two places, `home` (the home feed and custom
feeds) and `public` (the rest). A filter saved before then is read as
naming `feeds`, and saved so when it next changes; a request that names
either is taken as naming `feeds`.

Never filtered: the viewer's own posts, and posts on their own profile; a
post read on its own page; Saved; collections and timelines, which are made
by hand; a collection gathered from a feed.

## How a post is matched

1. **What is read:** a post's title, its body, the words of an "Other"
   content warning, its link preview's title and description, and its
   pictures' descriptions (not in notifications, which show a post's words
   alone). Only the first 2,500 characters of all of it.
2. **A repost** is matched by the post it repeats.
3. **Case does not count**; accents do: "resume" does not catch "résumé".
4. **A whole word** has no letter, digit or underscore just before or after
   it, in any script, at an end where it starts or ends with one. "cat"
   whole catches "cat!" but not "cats" or "education"; "#spoilers" is found
   after any letter, as written.
5. **One pattern a filter,** made with Go's `regexp`, which runs in time
   linear in the text. Each matching filter names the first of its words
   the post has.

## What each action does

| `action` | The answer | The web app |
| --- | --- | --- |
| `warn` | the post, with `filtered` | folds it to one line, "Filtered: <name>", which opens it |
| `blur` | the post, with `filtered` | blurs its photos and videos, with View; a post with none, its link preview |
| `hide` | left out | nothing |

Each post a filter matches is sent with `filtered`, to the viewer alone:
`[{ id, name, action, words }]`, every filter that matched, each with the
first of its words found (none for a post added to it). A notification
carries the same `filtered`.

A hidden post is marked by the graph and left in its list, so that the
list's pages are counted as read: the next page starts where the last one
read ended, not where the last one sent did. It is left out when the answer
is written (`entities.HiddenByFilter`, in `MapNodeItems` and
`MapMediumNodeItems`). A page can therefore hold fewer posts than asked for,
or none, and still say there are more. A totalled list, such as search,
still counts what it leaves out.

In a thread, a hidden reply goes with every reply under it, as a reply
hidden by the thread's author does. A hidden notification leaves the count
too.

## Stored, and read

One row a person in `word_filters` (`person_id`, `filters` as JSON,
`updated_at`), read by its key once for each list of posts they are sent,
and deleted with their account. The graph keeps and reads it
(`WordFiltersRepo`); actor-service changes it through graph-grpc
(`ReadWordFilters`, `SaveWordFilters`).

| Route | What it does |
| --- | --- |
| `GET /people/:id/word-filters` | the viewer's filters, `{ filters: [...] }` |
| `POST /people/:id/word-filters` | adds one: `201`, the filter; given `post_id`, it starts with that post and needs no word |
| `PATCH /people/:id/word-filters/:filter_id` | changes one: what is left out stays as it was |
| `DELETE /people/:id/word-filters/:filter_id` | deletes one: `204` |
| `POST /people/:id/word-filters/:filter_id/posts` | adds a post, `{ post_id }` |
| `DELETE /people/:id/word-filters/:filter_id/posts/:post_id` | takes a post out; refused when the filter would hold nothing |

Each is the viewer's own alone (`403` otherwise).

## What the web app does

1. **Settings › Content › Word filters:** a card listing the filters by
   name, each with its words, where it applies, what it does and when it
   ends; a + in its header adds one, and Delete is beside each. A filter
   opens its dialog, full screen on a mobile: name, words (each whole or
   not), places, action and end.
2. **In a list:** a post a Warn filter matches folds as a post with a
   content warning folds (`HiddenLine`); one a Blur filter matches has its
   pictures blurred (`WarningCover`), or with none, its link preview, its
   words shown as they are. A page left less than half full by
   hidden posts, with more after it, is followed by the next at once; the
   posts hidden are counted as read (`useBrowse`).
3. **Filter this post** ("Filter", in the menu of a post or a reply) adds
   it to one of the viewer's filters, or to a new one named there. The
   lists already open fold it, blur it or take it out at once; a thread
   does when it is read again.
4. **A notification** about a post a Warn filter matches names the post
   "Filtered: Spoilers" in place of its words.

## Where the code is

| What | Where |
| --- | --- |
| A filter, its limits and checks | `anahita-libs/data/entities/word_filter.go` |
| Matching | `anahita-libs/wordfilters` |
| Marking lists of posts | `graph-grpc-service/cmd/server/handlers/decorate_posts.go` (`markFiltered`) |
| Keeping a person's filters | `graph-grpc-service/data/repositories/word_filters.go` |
| The routes | `actor-service/cmd/api/handlers/person_word_filters.go` |
| Notifications | `notification-service/cmd/api/handlers/word_filters.go` |
| Threads | `anahita-libs/data/services/media_thread.go` (`WithoutFiltered`) |

## What is not built

1. Bluesky's muted words, kept with a Bluesky account, are neither read nor
   sent.
2. Filters an operator sets for everybody: moderation has its own tools.
3. Mastodon's `/api/v2/filters`, which would come with a Mastodon-compatible
   API.
4. Matching the text inside pictures.
