# Deleting old posts, and vanishing messages (roadmap row 132)

Old posts asked for on 2026-11-07, from FediDB's list of features
("Automatically delete old posts", answered "no" in
[features.md](../../features.md)), and planned the same day. Vanishing
messages joined the row on 2026-12-27, as the direct messages plan said
they would ([direct-messages.md](direct-messages.md), Part 3, item
10.5). Its decisions settled on 2026-12-27. Old posts built in services
and web on 2026-12-27; vanishing messages in services and web the same
day. Done 2026-12-27.

## Contents

1. [Status](#status)
2. [Why](#why)
3. [What is settled](#what-is-settled)
4. [Old posts](#old-posts)
5. [Vanishing messages](#vanishing-messages)
6. [Where it runs](#where-it-runs)
7. [Storage and the API](#storage-and-the-api)
8. [Out of scope](#out-of-scope)
9. [Phases](#phases)
10. [Documentation](#documentation)

## Status

| Item | Status |
| --- | --- |
| 1. Plan, both parts | ✅ |
| 2. Old posts: services | ✅ |
| 3. Old posts: web | ✅ |
| 4. Vanishing messages: services | ✅ |
| 5. Vanishing messages: web | ✅ |

## Why

Some people want what they say to last a while, not for good: a journalist
whose old posts are quoted against them out of their time, somebody who
posts about their day and not for an archive, two colleagues who agree
that a chat is not a record. Mastodon gives each person the choice for
posts, and FediDB asks for it; Signal and WhatsApp have taught people to
expect it of messages.

## What is settled

1. **Each person's own choice, off for everybody.** Nothing is ever deleted
   for being old unless its author, or a chat's own people, asked: old and
   useful counts as much as new, and an operator never deletes people's
   posts or messages by a setting
   ([remote-content-limits.md](../remote-content-limits.md)).
2. **A delete like any other.** Each post goes the way a person's own
   Delete takes it, so that the fediverse is sent its `Delete`, Bluesky's
   record is removed, and its files go with it. A message of ours goes the
   way its author's Delete takes it.
3. **Nothing goes by surprise.** Turning old posts on says how many posts
   would go first, and nothing is deleted until a day after it is turned
   on or changed. A chat's timer applies only to the messages sent after it
   is set.
4. **The same idea, two services.** Each service deletes what it owns, in
   the sweep it already runs: posts in graph-grpc-service's sweeper,
   messages in message-service's own. Neither reaches into the other's
   tables.

## Old posts

### What a person chooses

Under Settings › Your data, after the download, one card, **Delete old
posts** (not under Access, which is who can see a profile):

1. **Off**, or older than a month, three months, six months, a year or two
   years.
2. **Keep** (all ticked at first):
   1. pinned posts;
   2. posts they saved themselves;
   3. articles;
   4. posts with at least a number of likes and reposts together, 10 at
      first.
3. A line under it: "143 posts would be deleted tomorrow. Posts are deleted
   on other servers too, and cannot be brought back." The download above it
   is the way to keep a copy.

### What is deleted, and what is not

1. **Deleted:** notes, photos, videos, sounds and topics on their own
   profile, and articles unless kept, and their replies in other people's
   threads, older than the age chosen, but what is kept. Never collections
   or timelines, which are curated, not said.
2. **Not deleted:** what they posted in a group or an event, or replied
   there, which is part of what that group or event keeps; they can delete
   those by hand, as now.
3. **Their age** is when the post was made, not when it was last edited.
4. **A thread of their own** goes whole, once every note of theirs in it
   is past the age and none of them is kept, as their Delete of its first
   note takes it (2026-12-27). Its notes are replies to one another, so the
   first one cannot go alone, as planned at first, without taking the rest.

## Vanishing messages

Decided on 2026-12-27.

1. **The chat holds the timer:** Off, 1 day, 1 week or 4 weeks. Off at
   first.
2. **Who sets it:** either person in a chat of two; an admin in a larger
   chat. Everybody in the chat sees it change, as one quiet line in the
   chat, where the encryption note is.
3. **New messages only.** Each message takes its time to vanish when it is
   sent, or when it arrives from another server: its `created_at` and the
   chat's timer at that moment. A timer set, changed or turned off later
   changes nothing that was sent before it, so that nobody's older messages
   vanish by surprise, nor stay longer than was said.
4. **Past its time, a message is gone.** It is no longer shown at once,
   whatever the sweep has done, and the next sweep deletes it with its
   photos, voice note, reactions and removals, as its author's Delete
   would.
5. **Other servers.** A message of somebody on this server that vanishes
   sends its `Delete` to the fediverse, as its author's Delete does. A
   message that came from another server is deleted here only; its own
   server keeps what it keeps. Bluesky chats offer no timer: Bluesky has
   none, and a message there cannot be deleted for everybody.
6. **A report's copy stays.** A case outlives what it was about, as with
   a purged account ([direct-messages.md](direct-messages.md), item
   10.2).

## Where it runs

1. **Old posts:** in graph-grpc-service's sweeper (`sweeper/`), the
   `account-sweeper` CronJob, every ten minutes, under its lock: for each
   person who has it on, a few hundred posts at a time, oldest first, so
   that a long backlog is worked off over several runs and never holds up
   the server: 100 people a run, the one longest waiting first, 200 posts
   of each and 1,000 in all. Each post goes through the person's own
   Delete, shared as graph-grpc-service's `deletion` package, and publishes
   its events, which the activitypub and atproto services follow; its
   stored files go in the nightly file sweep. Without a message queue the
   sweeper deletes no old posts, for other servers would not be told.
2. **Messages:** in message-service's own sweep, every ten minutes beside
   `SweepPhotos` (one replica), a few hundred at a time, oldest first. Each
   message of ours goes through `DeleteMessage` and the
   `message.chat.deleted.v1` event, which activitypub-service turns into
   the fediverse's `Delete`.

## Storage and the API

1. **Old posts:** a table of their own, `old_posts`, one row for each
   person who has chosen, as `word_filters` is, not columns on every node:
   `after_days` (0 for off), `keep_pinned`, `keep_saved`,
   `keep_articles`, `min_interactions` (0 for none kept by it),
   `starts_at` and `swept_at`. `GET` and `PATCH /people/:id/old-posts`
   `{ after_days, keep: [pinned, saved, articles, interactions],
   min_interactions }`, by actor-service, with `ReadOldPosts` and
   `EditOldPosts` of graph-grpc-service. Both answer with `starts_at` and
   `would_delete`, how many posts go by this time tomorrow; the `GET`,
   given `after_days`, counts that choice without saving it, so that the
   card says it before it is turned on.
2. **Messages:** `chats.vanish_after` (seconds, 0 for off) and
   `messages.vanish_at` (NULL for never), with an index on `vanish_at`. The
   timer has a route of its own, `PUT /messages/chats/{id}/vanish`
   `{ after }`, for the name's `PATCH` is an admin's alone and a chat of
   two has none; a change writes the notice `vanish` in the chat, which
   never vanishes itself. Each message's `vanish_at` is in its answer. A
   message past `vanish_at` is left out of every read, and of the count of
   what is unread.
3. One migration for each, in `init.sql` and `upgrade.sql` too.

## Out of scope

1. An operator's setting deleting people's own posts or messages.
2. Deleting old likes, reposts or saves.
3. Keeping a copy of what is deleted: the download of one's data
   (import-export-service) is there to make one first.
4. A timer on each message, or one a person sets for their own messages
   alone.
5. A timer in Bluesky chats.

## Phases

1. **Old posts, services:** the columns, the API with its count, the
   sweeper's part, tested against a database, and tried on the dev stack
   with the fediverse lab: about a session.
2. **Old posts, web:** the card, its line, in every base language; tried at
   both sizes: half a session to a session.
3. **Vanishing messages, services:** the columns, the timer on the chat,
   `vanish_at` on sending and arriving, reads that leave the past out, the
   sweep; tested against a database and tried with GoToSocial in the lab:
   about a session.
4. **Vanishing messages, web:** the timer in a chat's details, the line in
   the chat, in every base language; tried at both sizes: half a session.

About three to four sessions in all.

## Documentation

1. anahita-services: [features.md](../../features.md) (FediDB's answer to
   "yes"), `docs/account-lifecycle.md` (what the sweeper does),
   `docs/messages.md` (the timer), `docs/architecture.md` (the
   account-sweeper's ten minutes, not hourly), the API reference,
   `CHANGELOG.md`.
2. anahita-web: `docs/architecture.md` (Settings › Your data, a chat's
   details), `CHANGELOG.md`.
