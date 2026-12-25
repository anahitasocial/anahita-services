# A server in numbers (item 233)

Asked for by the user on 2026-12-19, after `make stats` on banu.io, and
placed after appeals on 2026-12-20. Roadmap row 233 of anahita-web. Planned
on 2026-12-24, its two open choices settled by the user the same day, and
built the same day.

A server with few people of its own may be busy with many elsewhere: banu.io
keeps nine people and over a thousand from other servers. NodeInfo's `usage`
says only the first. This row says the rest, for every Anahita server, in
NodeInfo and on the default Home.

It is not row 171, [A server in numbers](../public-numbers.md) for the
operator, with the cost: that one stays planned. This one says no cost and
no machine's figures, only what the server holds and handles.

## Status

| Item | What | Status |
| --- | --- | --- |
| 1 | The graph counts, every hour | ✅ |
| 2 | NodeInfo: `metadata.stats` | ✅ |
| 3 | Web: This server in numbers, on the default Home | ✅ |
| 4 | Docs | ✅ |

## Contents

1. [Settled](#settled)
2. [What is counted](#what-is-counted)
3. [Items](#items)
4. [Not in this plan](#not-in-this-plan)

## Settled

1. **`usage` stays as the standard has it:** this server's own people and
   posts, as FediDB and crawlers read it. Everything else goes under
   `metadata.stats` (the user, 2026-12-20).
2. **Counted every hour,** by graph-grpc-service, and asked of it by
   auth-service as `ReadInstance` is: never counted on a request.
3. **Five lines on the default Home** (the user, 2026-12-20): people here and
   on other servers; groups here and elsewhere; events coming up here and
   elsewhere; active this month here and elsewhere; things kept. Edges and
   what was sent stay in NodeInfo alone.
4. **A section of their own,** "This server in numbers", after the four
   reasons; the strip under Sign in and Join keeps only the two networks,
   so that no count is said twice (the user, 2026-12-24).
5. **A server closed to anybody not signed in** (`readAccess` `registered`)
   publishes no `metadata.stats`, and its Home shows none, as its
   `protocols` are empty already (the user, 2026-12-24).

## What is counted

Counts only: nothing that names or picks out anybody. Every live node
counts, whoever may see it: a number says nothing of any one profile.

| `metadata.stats` | Counted |
| --- | --- |
| `people.local` | People here, live (enabled, not deleted) |
| `people.fediverse`, `people.bluesky` | People from the fediverse and from Bluesky this server keeps, not deleted |
| `groups.local`, `groups.fediverse` | Groups here, live; groups from the fediverse |
| `events.local`, `events.fediverse` | Events here, live; events from the fediverse |
| `eventsComingUp.local`, `eventsComingUp.fediverse` | The same, not cancelled, whose start is still to come |
| `activeMonth.local` | People here who visited in the last 30 days |
| `activeMonth.elsewhere` | People of other servers whose posts reached this server in the last 30 days |
| `nodes`, `edges` | Everything kept |
| `lastMonth.items` | Nodes and edges made in the last 30 days, here and arrived from elsewhere |
| `lastMonth.fediverse` | Posts sent to the fediverse in the last 30 days (`activitypub_objects`) |
| `lastMonth.bluesky` | Things written to Bluesky in the last 30 days (`atproto_sent`) |
| `countedAt` | When it was counted |

Bluesky has no groups or events. What is still here is what is counted: a
deliveries' table forgets what was sent, and posts of people nobody here
follows go after 30 days, as banu.io's `make stats` says of itself.

## Items

### 1. The graph counts, every hour

1. **A count** of the table above, in one repository, its queries laid out
   one clause a line, by type, `deleted_at`, `enabled`, `starts_at` and
   `created_at`, which have indexes.
2. **Kept in memory,** counted when the service starts and every hour
   after; a copy of the service counts for itself.
3. **`ReadServerStats`,** a gRPC call answering the last count, as
   `ReadInstance` answers what the server offers.
4. **Tests:** an integration test of the counts against a schema made from
   `init.sql`, with people, groups and events of each kind.

### 2. NodeInfo: `metadata.stats`

1. auth-service asks for the count with the document, best-effort as
   `usage` is: unanswered, `stats` is left out.
2. Left out too when `readAccess` is `registered`.
3. The document's description in the API reference, and `registration.md`'s
   NodeInfo, which also lists every `metadata` field the code sends today
   (`channelsFrom`, `logoUrl`, `siteRules`, `offers` and the limits of
   posts, audio and video are missing).

### 3. Web: This server in numbers

1. **The section,** after the four reasons, before Have a look around: a
   heading and five lines, each with an icon, as "68 people here, 1,240
   on other servers". A count elsewhere that is nought is not said ("68
   people here"); a line with nothing in it is left out.
2. **The strip** under Sign in and Join keeps Part of the fediverse and
   Connected to Bluesky; its people and posts go.
3. **Numbers** in the reader's language's way (1,240, 1 240, 1.240).
4. **Strings** in the five bases; tests; looked at in headless Chrome at
   both sizes, on dev and against banu.io's numbers.

### 4. Docs

`registration.md` (NodeInfo), `how-things-are-found.md` if it says what
the Home shows, the API reference, web `architecture.md` (the Home), both
changelogs. Then the plan moves to `plans/done/`.

## Built

Built on 2026-12-24 ([NodeInfo, Its numbers](../../registration.md#its-numbers),
anahita-web `docs/architecture.md`):

1. **The graph** counts in `data/repositories/server_stats.go`, one query
   for the profiles, then events coming up, people active elsewhere, and
   the plain counts; `cmd/server/handlers/server_stats.go` keeps the last
   count and answers `ReadServerStats`, counted at start and every hour.
   An integration test seeds every kind.
2. **NodeInfo** adds `stats`, left out for `readAccess` `registered`, and
   before the first count; `preview` shows it, unlike `protocols`. On dev
   it agreed with the rows in MySQL and with `usage`.
3. **The Home:** the five lines, two to a row from a tablet up. The line
   of people active was shortened to "12 active this month, 14 on other
   servers", so that it does not wrap on a mobile. Where a server says no
   numbers, the top keeps its people and posts.
4. **banu.io**, invite-only but open to read, shows them (the user asked).

## Not in this plan

1. The cost, the machine's figures, and a line kept each month: row 171.
2. A setting to turn the numbers off on an open server: left out, as a
   rare need (product principle 6); `usage` has none either.
3. Channels: not among the five lines, nor asked for.
