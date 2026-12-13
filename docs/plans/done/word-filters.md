# Word filters (roadmap row 211)

Raised by the user on 2026-12-12 from FediDB's list of features ("Word
filters", answered "no" in [features.md](../../features.md)), and settled the
same day: at least what the fediverse's best-known servers offer, since an
organisation choosing a platform looks for it, even if few use it. Planned
the same day, and built the same day, services and web. What is built is
described in [Word filters](../../word-filters.md); where it differs from
this plan is said in [Status](#status).

## Contents

1. [Status](#status)
2. [What is settled](#what-is-settled)
3. [What a person makes](#what-a-person-makes)
4. [Where a filter applies](#where-a-filter-applies)
5. [What is matched, and how](#what-is-matched-and-how)
6. [What each action does](#what-each-action-does)
7. [Where it runs](#where-it-runs)
8. [Storage and the API](#storage-and-the-api)
9. [The web app](#the-web-app)
10. [Out of scope](#out-of-scope)
11. [Phases](#phases)
12. [Documentation](#documentation)

## Status

| Item | Status |
| --- | --- |
| 1. Storage, the API and its limits | ✅ |
| 2. Matching, in `anahita-libs`, with its tests | ✅ |
| 3. Marking and hiding in graph-grpc's `decoratePosts`, and in notifications | ✅ |
| 4. The Word filters card and its dialog | ✅ |
| 5. Warn, blur and hide in feeds, threads, profiles and notifications | ✅ |
| 6. Filter this post, in a post's menu | ✅ |

Done 2026-12-12. Where the work went otherwise than planned:

1. **One row a person,** the filters as JSON in `word_filters`, as content
   choices are kept, not three tables: they are always read and written
   whole, and a person has twenty at most.
2. **The routes are under the person,** `/people/:id/word-filters`, with
   no Read of one filter: Browse gives them all. A filter can be added
   with a post (`post_id`), which is how Filter this post makes a new one.
3. **No rate limit of their own,** and **not in the data download,** as
   content choices are not; both wait until somebody asks.
4. **Trending** is not a place: there is no trending list of posts.
5. **In the web app,** Delete is beside each filter in the list, not in
   its dialog (interface rule 14), and each word is a row with a Whole
   word box rather than a chip with a menu. A notification names a
   post a Warn filter matches rather than folding its row.

## What is settled

1. **As much as Mastodon and Pixelfed, the fediverse's own design.**
   Both offer filters by name, each with its words, the places it applies,
   one of three actions (warn, blur, hide) and an end date; Pixelfed
   copies Mastodon's design and API almost exactly. Anahita has all of
   it, built on its own architecture rather than as a copy, and its API is
   Anahita's own, not Mastodon's.
2. **A person's own, and private.** Filters change only what that person
   sees. Nobody else is told, nothing is sent to other servers, and the
   author of a filtered post never knows.
3. **The content warnings' fold, reused.** Posts with a content warning
   already fold behind a line or a blur that the reader can open
   (`WarningCover.jsx`, row 122). A filtered post folds the same way, so
   there is one way of folding posts, not two.
4. **Matching happens after reading, not in the database query.** Warn and
   blur need the post and the word that matched, which only matching after
   the read gives. Doing hide the same way keeps one path; the page a hide
   shortens is handled in the web app (item 5 of
   [The web app](#the-web-app)).

## What a person makes

Under Settings › Content, a card, **Word filters**, lists a person's
filters by name, with a + in its header. Each filter has:

1. **A name**, the one shown on a folded post: "Filtered: Spoilers".
2. **Words and phrases**, each with **Whole word** on or off. Off, "cat"
   also catches "education"; on, it catches "cat" alone, not "cats" or
   "education", since a whole word is matched as written.
3. **Where it applies**, one or more of the five places in
   [Where a filter applies](#where-a-filter-applies); all are ticked at
   first.
4. **What it does:** **Warn** (fold the post behind a line), **Blur** (blur
   only its photos and videos) or **Hide** (leave it out).
5. **Ends:** never, or after 30 minutes, an hour, 6 hours, 12 hours, a day
   or a week, Mastodon's own choices. An ended filter is kept, shown as
   ended, and can be started again.
6. **Posts**, one by one, added from a post's menu (**Filter this post**)
   into a filter chosen there, for a post the words do not catch. Up to 10
   per filter, as on Pixelfed.

Limits, as on Pixelfed, each a constant here:

1. 20 filters a person;
2. 10 words or phrases a filter;
3. a word or phrase of 2 to 40 characters;
4. the first 2,500 characters of a post are matched, no more.

## Where a filter applies

| Place | What it covers here |
| --- | --- |
| **Home and custom feeds** | the home feed, `GET /feeds/leaders/`; custom feeds, `GET /feeds/:id/items` and `POST /feeds/preview` |
| **Notifications** | `GET /notifications/`, the post a notification is about |
| **Public** | Explore's Posts tab, hashtag and location pages, search results, trending |
| **Threads** | the replies under a post, and the post's own page when it is opened from a link |
| **Profiles** | the posts on a person's, group's, channel's or event's page |

Never filtered: a person's own posts, which they can delete; their Saved;
collections and timelines, which are made by hand. A post opened on its
own page from a filter's fold is shown whole.

## What is matched, and how

1. **The text of a post:** its title and body, the description of each of
   its photos, the title and description of its link preview, and the
   words of an "Other" content warning, as Mastodon matches a post's
   text, its media descriptions and its warning.
2. **A repost is matched by the post it repeats.**
3. **Case does not count**; accents do ("resume" does not catch "résumé"),
   as on Mastodon.
4. **A whole word** has no letter or digit just before or after it, in any
   script. A phrase that starts or ends with a sign ("#spoilers", "C++")
   is matched as written at that end.
5. **One compiled pattern a filter**, made from its words, as Mastodon
   and Pixelfed do: Go's `regexp`, which runs in time linear in the text,
   so a long post or a strange word cannot slow a server down.

## What each action does

1. **Warn:** the post is in its place, folded to one line, "Filtered:
   Spoilers", which opens it. In a thread, a filtered reply folds the same
   way, its replies under it still shown.
2. **Blur:** the post is shown with its photos and videos blurred, the
   content warning's blur, with View; text alone, with nothing to blur, is
   shown as it is.
3. **Hide:** the post is left out of the answer. In a thread, a hidden
   reply is left out with what replies to it, as a reply hidden by the
   thread's author is now. A notification about a hidden post is left out.
4. **More than one filter matches:** Hide wins over Warn, which wins over
   Blur; a fold names every filter that matched.

## Where it runs

1. **Matching** is `anahita-libs/wordfilters`: a person's filters in, a
   post's text in, which filters match and on which words out. One package,
   so that graph-grpc and notification-service match the same way.
2. **Posts:** graph-grpc's `decoratePosts`
   (`graph-grpc-service/cmd/server/handlers/decorate_posts.go`), the step
   every list of posts already passes through (`TestEveryListOfPostsIsDecorated`).
   Each handler says which place it serves; `decoratePosts` reads the
   viewer's filters for it once, marks each post with the filters that
   matched and drops those hidden.
3. **Notifications:** notification-service's `notificationHandler.Browse`
   matches the post each notification is about after `BatchRead`, with
   the viewer's filters read through graph-grpc, and leaves out those
   hidden.
4. **Reading a person's filters:** one indexed query per answer, with
   their words and posts. A cache is added only if the load test (row 190)
   shows the need.
5. **A page with fewer posts.** A hidden post leaves its page shorter, but
   the page still says whether there are more, and from where: the cursor
   and offset count the posts read, not the posts sent.

## Storage and the API

1. Three tables, in one migration, in `init.sql` and `upgrade.sql` too:
   1. `word_filters`: `id`, `person_id`, `name`, `places` (a set of the
      five), `action` (`warn`, `blur`, `hide`), `ends_at`, `created_at`,
      `updated_at`;
   2. `word_filter_words`: `id`, `filter_id`, `words`, `whole_word`;
   3. `word_filter_posts`: `filter_id`, `node_id`.
2. In actor-service, beside a person's content choices (`GET` and `PATCH
   /people/:id/content-preferences`):
   1. `GET /people/:id/word-filters`, Browse;
   2. `POST /people/:id/word-filters`, Add, with its words;
   3. `GET`, `PATCH` and `DELETE /word-filters/:id`, Read, Edit and
      Delete, with its words in one go;
   4. `POST` and `DELETE /word-filters/:id/posts/:node_id`, a post added
      or taken out.
3. Each post in an answer gains `filtered`, when a filter matched:
   `[{ id, name, action, words: [...] }]`, the words that matched.
4. Twenty new or changed filters an hour, by the shared rate limiter.
5. A person's filters go in the download of their data
   (import-export-service), and are deleted with their account.

## The web app

1. **The card**, in Settings › Content, after Content choices: the
   filters by name, each with its words in a line under it and, for one
   that ends, when; the + in the header (interface rule 13). A filter
   opens its dialog; Delete is in the dialog, as on the other lists.
2. **The dialog**, full screen on a mobile: Name; the words, each a chip
   with Whole word in its menu, and a field to add one; Where (five
   checkboxes); Action (a select: Warn, Blur, Hide, each with a line that
   says what it does); Ends (a select). Cancel and Save.
3. **The fold**, in `Default.jsx`, `MediumCard.jsx`, `ReplyItem.jsx` and
   a notification's row: `useWarning` gains a filter, so that the content
   warning's `HiddenLine` and `WarningCover` serve both.
4. **Filter this post**, in a post's menu, with its icon: a small dialog
   to choose one of the person's filters or make one.
5. **Short pages:** an infinite list that gets a page with fewer posts, or
   none, but more after it, asks for the next at once, so that nobody
   meets an empty screen with posts still to come.
6. Every string in the five base languages.

## Out of scope

1. **Bluesky's muted words.** Bluesky keeps a person's muted words with
   its own account settings; bringing them here, or sending ours there, is
   for later, when somebody asks.
2. **Filters an operator sets for everybody.** Moderation has its own
   tools: refused servers, reports, content warnings by moderators.
3. **A Mastodon-compatible `/api/v2/filters`.** It comes with a
   Mastodon-compatible API, if that is ever made, not before.
4. **Matching inside photos**, by reading their text.

## Phases

1. **Services:** the tables, the API and its limits, `wordfilters` with its
   tests (whole words in several scripts, phrases, signs, the 2,500
   characters), `decoratePosts` and notifications, the data download;
   tried on the dev seed with a person who has the twenty filters at most,
   and measured against the load test's numbers: about two sessions.
2. **Web:** the card and its dialog, the three actions in feeds, threads,
   profiles and notifications, Filter this post, short pages, five
   languages; tried at both sizes: one and a half to two sessions.

About four sessions in all, services and web.

## Documentation

1. anahita-services: [features.md](../../features.md) ("Word filters" to
   "yes", and FediDB told, one request at a time), a page on filters in
   `docs/`, the API reference, `CHANGELOG.md`.
2. anahita-web: `docs/architecture.md` (Settings › Content), the user
   guide's page on what one sees, `CHANGELOG.md`.
