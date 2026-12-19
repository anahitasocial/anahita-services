# Chosen and limited servers (roadmap rows 209 and 210 of anahita-web)

Two more ways for a super administrator to say which servers this server
deals with, beside refusing one ([Servers that are refused](../../federation.md#servers-that-are-refused),
row 108), both raised by the user on 2026-12-12 from FediDB's list:

1. **Only chosen servers** (row 209, "Allowlist federation"): a switch,
   off by default, by which this server federates only with the servers on
   a list, for a school or an organisation that wants a closed circle.
2. **Limited servers** (row 210, "Limit servers"): between allowing a
   server and refusing it. Its posts reach only those who follow its
   profiles, and a follow from it waits for approval. For servers of
   thousands, kept for later on 2026-11-22.

## What exists

1. **One list of refused servers,** `federation_domain_blocks`, read by
   `anahita-libs/federation/blocks.go` (`Blocks.IsBlocked`), remembered for
   30 seconds. Every service that goes out to other servers asks it:
   activitypub-service at the inbox, before each delivery, for every lookup
   and fetch; atproto-service for Bluesky as a whole (`bsky.app`) and each
   handle; video-service before copying a picture or a video.
2. **A name covers every name under it:** `example.net` covers
   `social.example.net`.
3. **Each person's own blocked servers** (`person_domain_blocks`, row 152)
   are left out of what they read by one condition in the graph
   (`mutedCondition` in `graph-grpc-service/data/repositories/mutes.go`),
   applied to custom feeds, a hashtag's and a location's posts, search and
   the home page; Explore and suggestions leave them out too.
4. **Every node from elsewhere has its server** in `nodes.origin_domain`,
   indexed; `bsky.app` for everything from Bluesky.
5. **The file import** takes Mastodon's `suspend` and leaves out `silence`
   (Mastodon's limit) for having nothing like it here.

## Decided

Settled with the user on 2026-12-19. They chose to keep the allowed list in the app, not in a file of settings: one way to keep it, which every copy of the service reads.

1. **The switch is in the app,** in Server settings › Federated, above the
   list of allowed servers, for super administrators. It cannot be turned
   on while the list is empty, and the last server cannot be taken off
   while it is on, so that nobody ends federation by accident. It takes
   hold within 30 seconds, as a refusal does.
2. **Bluesky is one entry** on the allowed list, `bsky.app`, shown as
   "Bluesky": allowed or not as a whole. Refusing a handle's domain works as
   it does now. Limiting Bluesky is the same: `bsky.app`, as a whole.
3. **With the switch on,** a server not on the list is refused exactly as a
   refused server is: not listened to, sent nothing, not looked up. What
   already came from it stays, as with a refusal. A refused server stays
   refused even when a name it is under is allowed (`example.net`
   allowed, `spam.example.net` refused). This server itself is never
   refused.
4. **A limited server's posts and profiles** are left out, for anybody who
   does not follow the profile, and for visitors, of: custom feeds, a
   hashtag's and a location's posts, search, threads (replies), Explore,
   suggestions, trending and What is on. Somebody's home page is made of
   whom they follow, so it is as it was; a repost by somebody here is
   theirs, and shown. A profile is still opened by its address.
5. **A follow from a limited server waits for approval,** whoever is
   followed, an open profile too, and is answered when it is approved or
   declined.
6. **Notifications from a limited server** (mentions, replies, likes,
   reposts, quotes) are not made for somebody who does not follow whoever
   did it. Follow requests still are: they are how a follow from there is
   approved.
7. **One list for refused and limited,** the tab "Refused servers" renamed
   "Servers": each server with a chip, Refused or Limited, and the + dialog
   asks which. A new tab **Allowed servers** holds the switch and its list.
   Four tabs: Servers, Allowed servers, Refused profiles, Remote profiles.
8. **The file import takes `silence` as Limited,** and the download writes
   a limited server as `silence`, so a list goes to and from Mastodon
   whole. `noop` is still left out. The allowed list has no import: a
   closed circle is a few servers.

## Design

### Storage

| Table | Change |
| --- | --- |
| `federation_domain_blocks` | `severity varchar(16) NOT NULL DEFAULT 'refuse'`: `refuse` or `limit` |
| `federation_domain_allows` | New: `domain`, `created_by`, `created_at`, keyed by `domain` |
| `federation_settings` | New: `name`, `value`, `changed_by`, `changed_at`; one row now, `allow_only` `on` or `off` |

### `anahita-libs/federation/blocks.go`

`Blocks` remembers, for 30 seconds, the refused, the limited, the allowed
and the switch, read together.

| Method | Says |
| --- | --- |
| `IsBlocked(domain)` | Refused, or the switch is on and it is not allowed. What every caller asks today, unchanged |
| `IsRefused(domain)` | On the list of refused alone: for a Bluesky handle, when Bluesky itself is allowed |
| `IsLimited(domain)` | On the list of limited |
| `Limited()` | The limited names, for the graph's SQL |

This server's own name (`ROOT_DOMAIN`'s) is never blocked.

### API, activitypub-service

| Request | Does |
| --- | --- |
| `GET /activitypub/blocks` | Each with `severity`, `refuse` or `limit` |
| `POST /activitypub/blocks` `{ domain, reason, severity }` | Refuses or limits a server, or changes which, or why; `severity` is `refuse` unless said |
| `POST /activitypub/blocks/import` | `silence` taken as limit: a new group, `limit`, beside `new` |
| `GET /activitypub/blocks/export` | A limited server as `silence` |
| `GET /activitypub/allows?q=&limit=&start=` | A page of the allowed, and `only`, whether the switch is on |
| `POST /activitypub/allows` `{ domain }` | Allows a server |
| `DELETE /activitypub/allows/:domain` | Takes it off; `409 allowlist_last` for the last while on |
| `PUT /activitypub/allows/only` `{ only }` | The switch; `409 allowlist_empty` with nothing on the list |

Super administrators only, as the list of refused is.

### What is found

One condition beside `mutedCondition`, `limitedCondition`: a node whose
`origin_domain` is on a limited server is kept only when the viewer
follows it (a profile) or follows who wrote it or whose profile it is on
(a post). Nothing is added to the SQL when no server is limited, so a
server that limits none pays nothing. Applied for visitors too.

## Phases

1. **Services: the lists.** Migration, `Blocks`, the API above, the import
   and download, a follow from a limited server waiting, atproto-service's
   handle check, tests.
2. **Services: what is found.** `limitedCondition` in the graph wherever
   `mutedCondition` is, threads, Explore, What is on; trending, suggestions
   and notifications; tests.
3. **Web.** The Servers tab with its chips and dialog, the Allowed servers
   tab with the switch, the import dialog's new sentence, every string in
   the five bases; the docs of both repositories; tried on the dev stack.

## Status

| # | Item | Status |
| --- | --- | --- |
| 1 | Services: the lists | ✅ |
| 2 | Services: what is found | ✅ |
| 3 | Web | ✅ |

Done 2026-12-19. What was built is in
[Servers that are limited](../../federation.md#servers-that-are-limited) and
[Only chosen servers](../../federation.md#only-chosen-servers). Tried on the
dev stack: a limited `bsky.app`'s post left out of search for somebody
not following its author and for a visitor, and kept for a follower; the
switch's two refusals; every page the condition was added to answered
without an error.
