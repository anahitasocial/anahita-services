# Federation: ActivityPub and AT Protocol

*Roadmap item 8, planned 2026-09-28. See the [roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md) for order and dependencies.*

## Context
We want local people to follow Mastodon and Bluesky accounts, those accounts to follow back, local posts to go out, and remote posts to show up in the leaders feed.

**Today:**
- There's no federation code. The one exception is NodeInfo 2.1 in auth-service (`auth-service/cmd/api/handlers/node_info.go`), which deliberately reports `protocols: []`.
- The design groundwork is decided but not built:
  1. nodes get a **UUID**, used for federated ids and the DID (`docs/plans/actor-profile-management.md:498-545, 673-697`);
  2. purged actors keep a tombstone and should answer with `410 Gone` (`nodes_purge.go:18-34`);
  3. lifecycle states map to protocol behaviour (`done/actor-lifecycle-states.md:401-437`);
  4. there's one alias namespace across all actor types, because of WebFinger.

**What fits well already:**
1. **The leaders feed works as is.** It selects media whose `owner_id` is followed by the viewer (`graph-grpc-service/data/repositories/feed_leaders.go:130-200`). A remote note stored as a `note.v1` node owned by a remote actor node, with a local follow edge to that actor, appears in feeds with **no feed changes**.
2. **Follow requests match the protocols.** Accepting rewrites a follow-request edge into a follow and publishes an event (`socialgraph_follow.go:40-88`), which maps directly onto ActivityPub `Follow` / `Accept`.
3. **Anonymous reads of public profiles and notes already work** (`SetViewer` with viewer 0), so actor and object JSON can be served through graph-grpc.
4. **Reusable pieces:**
   - encryption at rest: `anahita-libs/crypt` (the TOTP secrets precedent);
   - a key table to copy: the `oauth_signing_keys` shape;
   - the job pattern: the sweeper's advisory lock (`graph-grpc-service/sweeper/sweeper.go`).

**Decisions:**
- **Native on both protocols.** ActivityPub is built in Go. AT Protocol uses the official Bluesky PDS container plus Jetstream.
- **Per-person opt-in,** with separate toggles for ActivityPub and Bluesky. Only public profiles and public posts federate.

## Phase 0 — groundwork (needed by both protocols)

| # | Work | Why | Estimate |
| --- | --- | --- | --- |
| 0.1 | **Confirm the production hosting layout.** `anahita-web/docs/deploying.md` says the web app is on a static host (Amplify) and the API on `api.DOMAIN`, but `nginx.conf:307` says "same-origin production". | Decides where WebFinger, host-meta, `atproto-did` and content negotiation are served. **Settled by item 10:** the web app is served through our nginx plus the `web-shell`, on the same front as the API. | 0.5 h |
| 0.2 | **UUIDs on nodes** (already decided). A `uuid` column with a unique index, backfilled, and set on create. | Federated ids must not be alias- or integer-based | 3–4 h |
| 0.3 | **Public base URL config in `anahita-libs`:** `PUBLIC_DOMAIN` (the handle domain) and `PUBLIC_API_URL`. Only auth-service knows the domain today, and k8s sets none of it. | Every federated URL is built from these | 1 h |
| 0.4 | **Stable media URLs.** Media is private S3 with 15-minute presigned URLs (`file-grpc-service/data/services/aws_s3.go:180-226`). Add a public proxy, `GET /media/<key>` → 302 to a fresh presigned URL with cache headers. Also guard the presign step so absolute remote URLs pass through unchanged. | Remote servers cache avatar and attachment URLs | 2–3 h |
| 0.5 | **Remote identity in the data model:** see below | | 4–5 h |
| 0.6 | **Content conversion.** Outbound: Markdown → HTML (goldmark) sanitised with bluemonday. Inbound: HTML sanitised → Markdown (html-to-markdown). Server mention parsing that understands `@user@host` (`anahita-libs/data/entities/node_mention.go:5` captures only `user` today). | The web app renders bodies as Markdown (`NodeBody.jsx`); Mastodon sends HTML | 2–3 h |
| 0.7 | **Durable delivery queue:** see below | The RabbitMQ bus can lose events and delivers one copy per replica (`anahita-libs/event/event.go:24-35`, `consumer.go:65-84`) | 4–5 h |
| 0.8 | **Routing and the dev TLS lab:** a TLS listener in nginx for dev; `location = /.well-known/webfinger`, `= /.well-known/host-meta`, `/ap/`, `= /inbox` → activitypub-service, `/.well-known/atproto-did` on `*.DOMAIN` → atproto-service; and the apex rewrite from 0.1. Also fix `k8s/99-ingress.yml`, which is stale, has no TLS and already routes `/users` to auth-service. | Federation needs HTTPS on a stable hostname | 3–4 h |
| — | **Item 0 (feed gate fix) must be done.** | Restricted posts must never be served or federated | — |
| | **Phase 0 total** | | **about 20–25 h, 5–6 sessions** |

**0.5 in detail:**
1. **New columns on `nodes`:** `uri` (the ActivityPub id or `at://` URI, with a unique index) and `origin_domain`.
2. **New remote-actor types, one per protocol,** following the `node.<family>.<service>.<entity>.v1` convention: `node.actor.activitypub-service.person.v1` and `node.actor.atproto-service.person.v1`. The web app picks the badge from the type. Remote posts stay `node.medium.text-service.note.v1` (with `uri` set), so feeds need no changes; they are written by the protocol services through graph-grpc. Using separate actor types keeps remote actors out of local people browse, mention resolution, NodeInfo counts and admin queries automatically.
   - The web app treats it as person-like (`isPerson` and the feed's `ActorEntityTypes` include it).
   - Remote aliases are domain-qualified, for example `alice@mastodon.social` or `alice.bsky.social`. The `@` and `.` mean they can never collide with local aliases in `uq_unique_alias`.
3. **New table `federation_actors`:**
   - `node_id`, `protocol` (`ap` | `atproto`), `uri` or `did`, `handle`;
   - `inbox`, `shared_inbox`, `public_key_pem`, `followers_url`, `fetched_at`.
4. **New table `federation_edges`:** `edge_id`, `protocol`, `activity_id` or `record_uri` (plus `rkey`). This is needed for `Undo(Follow)` and for deleting follow records, because edges are hard-deleted today and carry no activity id.
5. **New table `actor_keys`:**
   - `node_id`, `key_id`, `algorithm` (RSA-2048 for ActivityPub), `public_key`, `private_key_encrypted` (encrypted with `crypt`), `created_at`, `revoked_at`.

**0.7 in detail:**
- **Table `federation_deliveries`:** `id`, `protocol`, `payload_json`, `target` (an inbox URL, or the PDS for AT), `actor_id`, `attempts`, `next_attempt_at`, `status`, `last_error`.
- **Filling it:** each protocol service owns its own queue table (`activitypub_deliveries`, `atproto_writes`) with the same shape. The queue code is shared through `anahita-libs/federation`. Rows are enqueued by the service's event listener, plus a **reconciler** that sweeps recently changed public notes of opted-in people, so lost events are caught.
- **Draining it:** a single worker uses `SELECT … FOR UPDATE SKIP LOCKED`, with exponential backoff for up to about 48 hours.

## Service layout: two protocol services, one shared library
**Separate services: `activitypub-service` and `atproto-service`.** Existing services only get small hooks.

**Why separate services:**
1. **The two protocols run differently.**
   - ActivityPub is HTTP both ways: an inbox that must answer quickly and can scale to several replicas, plus a push-delivery worker.
   - AT Protocol is a PDS client plus one long-lived Jetstream websocket that **must run as a single consumer**, with a saved cursor.
   - Mixing the two in one service forces the single-consumer constraint onto the inbox.
2. **They take untrusted internet input.** Signature checks, HTML sanitising and remote fetches stay isolated from the core services, so a parser bug or a flood from a remote server can't take down text-service or actor-service.
3. **Servers choose.** A server runs one protocol by deploying only that service (and the PDS for AT). Turning a protocol off means stopping a container. The same swappable pattern as the recommendation and abuse-report services.
4. **They change at different speeds.** Protocol churn (FEPs, new lexicons) stays out of the core services' release cycle.

**Shared code in `anahita-libs/federation`** (a package, not a service):
1. `UpsertRemoteActor` / `UpsertRemoteNote` helpers, which call new graph-grpc RPCs keyed by `uri`;
2. Markdown ↔ HTML conversion and sanitising;
3. the `@user@host` mention parser;
4. the durable queue worker (each service has its own table);
5. the domain-blocklist check;
6. access helpers for the rule "only public posts of opted-in people".

**What each service owns:**

| | activitypub-service | atproto-service |
| --- | --- | --- |
| Routes | `/.well-known/webfinger`, `/.well-known/host-meta`, `/ap/*`, `/inbox`, `/activitypub/lookup`, `/activitypub/settings` (opt-in), `/activitypub/blocks` (admin domain blocklist) | `/.well-known/atproto-did` on `*.DOMAIN`, `/atproto/lookup`, `/atproto/settings` (opt-in and handle) |
| Tables | `activitypub_accounts` (opt-in and key id), `actor_keys`, `activitypub_actors` (remote inbox, shared inbox and public key), `activitypub_deliveries`, `federation_domain_blocks` | `atproto_accounts` (opt-in, DID, handle, encrypted PDS credentials), `atproto_actors` (remote DID and handle), `atproto_writes`, `atproto_cursor` |
| Runs | HTTP (can have several replicas) + a delivery worker (single, with an advisory lock) | HTTP + the Jetstream consumer + the PDS writer (single replica) |
| Also deploys | — | the Bluesky PDS container at `pds.DOMAIN` |

- Edge-to-activity mapping (`federation_edges`) is split the same way: each service keeps its own ids.
- `federation_domain_blocks` lives in activitypub-service but is read by both through the shared package. For AT it matches on the handle or PDS host.
  - **For row 26:** the list is edited through `/activitypub/blocks` only, so the screen in Server settings says the service is absent on an installation that runs AT Protocol alone. When atproto-service is built, either it serves the same list at its own address or the list moves to an address neither protocol owns, and the screen asks whichever is there.

**Hooks in existing services** (small, and part of phase 0):
1. **graph-grpc-service:** the `uuid` and `uri` columns, the two remote actor types, `UpsertRemoteActor` / `UpsertRemoteNote` / `ReadByURI` RPCs, and remote types included where person-like actors are expected (and excluded from local people browse and counts).
2. **auth-service:** NodeInfo reports the protocols of the services that are actually running (config lists them) and excludes remote nodes from the counts.
3. **file-grpc-service / nginx:** the stable media proxy (phase 0.4).
4. **actor-service:** mention resolution skips remote types until phase 2.
5. **text-service, socialgraph-service and feed-service: no changes.** Following a remote actor uses the existing follow endpoints, and the protocol services react to the follow events.

**Web:**
- The Fediverse settings section calls `/activitypub/settings` and `/atproto/settings`, and shows only the protocols whose service responds.
- The lookup box sends inputs with `@host` to `/activitypub/lookup` and bare handles (`alice.bsky.social`) to `/atproto/lookup`.

## Phase 1 — ActivityPub (new `activitypub-service`, Go)
Written by hand with small JSON structs and an HTTP-signature library (`github.com/superseriousbusiness/httpsig`, which GoToSocial uses) rather than a full ActivityStreams framework.

1. **Discovery:**
   - `/.well-known/webfinger` resolves `acct:alias@PUBLIC_DOMAIN`, only for people who opted in.
   - NodeInfo stays in auth-service, and `protocols` becomes `["activitypub"]` once inbound works.
   - NodeInfo counts must exclude remote actors and remote posts (`auth-service/data/repositories/users.go:655-700` counts every enabled person and every medium today).
2. **Actor JSON** at `/ap/users/<uuid>`:
   1. a `Person` with `preferredUsername` = alias, and `url` = the web profile URL;
   2. `inbox`, `outbox`, `followers`, `following`;
   3. `publicKey`;
   4. the avatar via the 0.4 proxy.

   Also:
   - a purged actor answers `410 Gone` with a Tombstone;
   - a disabled, archived or opted-out actor answers 404 or 410;
   - `Accept: application/activity+json` on profile URLs redirects to the actor.
3. **Objects:**
   - `/ap/notes/<uuid>` serves a `Note` (HTML content, `published`, `attributedTo`, `to: Public`, `cc: followers`).
   - The outbox is an `OrderedCollection` of recent `Create`s.
   - The followers and following collections show totals only.
4. **HTTP Signatures:**
   - Sign every outbound POST (and GET) with the actor's key. A per-server actor, `/ap/actor`, signs fetches.
   - Verify every inbound POST: fetch and cache the key, check the `Digest`, and reject old `Date`s.
5. **Inbox** (per user and shared `/inbox`). Handled activities:

   | Activity | What Anahita does |
   | --- | --- |
   | `Follow` | Creates the remote actor node if needed. For a public local profile without `allow_follow_request`, creates the follow edge and sends `Accept`. Otherwise creates a follow-request edge; when the local person approves, the existing follow-request event triggers `Accept`, and a rejection sends `Reject`. |
   | `Undo(Follow)` | Deletes the edge |
   | `Accept` / `Reject` of our Follow | Turns the pending follow-request edge into a follow, or deletes it |
   | `Create(Note)` | Stored **only** from actors that some local person follows (or that mention a local person; that part is phase 2) |
   | `Update` | Profile or note changes |
   | `Delete` | Actor or note, which becomes a tombstone locally |
   | Anything else | Ignored, answered with 202 |
6. **Outbound:**
   1. A local follow of a remote actor creates a follow-request edge and sends `Follow`.
   2. A local unfollow sends `Undo(Follow)`.
   3. A new, edited or deleted public note of an opted-in person sends `Create`, `Update` or `Delete` to followers' inboxes, deduplicated by shared inbox.
   4. A profile edit sends `Update(Person)`.
   5. Opting out sends `Delete(Person)`.
7. **Looking up remote accounts:**
   - `GET /activitypub/lookup?q=@alice@mastodon.social` runs WebFinger, fetches the actor and creates or refreshes the remote actor node.
   - On first follow, backfill the last 20 posts from the outbox.
8. **Safety, minimal:**
   - Blocking a remote actor works through the existing block edge; nothing is delivered to them and their posts are dropped.
   - An admin **domain blocklist** (a table plus a Settings tab in the item 4a admin area) rejects inbound activity from blocked domains and stops deliveries to them.
9. **Tests** run against the local lab (below).

**ActivityPub estimate:**

| Part | Estimate |
| --- | --- |
| Discovery, actor, objects, collections | 4–5 h |
| Signatures and keys | 4–5 h |
| Inbox handlers | 6–8 h |
| Outbound delivery | 4–5 h |
| Lookup and backfill | 3–4 h |
| Domain blocklist | 2 h |
| Lab tests | 4–6 h |
| **Total** | **about 27–35 h, 7–9 sessions** |

## Phase 1 — AT Protocol (native: PDS + Jetstream)

> **How it is to be built, settled on 2026-10-13 before starting.** In two
> parts, because they need different things of the installation:
>
> 1. **Reading Bluesky.** Somebody here looks up a Bluesky account, follows
>    it, and its posts arrive, with what it posted lately read at the first
>    follow: steps 4 and 5 below. This needs nothing of the installation
>    but a way out to the internet. No PDS, no name of its own: it can be
>    built and tried on a developer's machine as it is. The follow is kept
>    here and the account followed is not told, since telling it is a
>    record written to a PDS, which is the second part.
> 2. **Being on Bluesky.** People here have a Bluesky identity, their posts
>    go out, their follows are told, and who follows them is known: steps 1
>    to 3. This needs a PDS at a name of its own and a handle for each
>    person under a domain the installation owns, with a wildcard DNS record
>    for it. **It cannot be tried under the tunnel's name** used for
>    ActivityPub on 2026-10-12: a name lent by a tunnel has no names under
>    it. It waits for a domain.
>
> What was built for ActivityPub is used by both parts as it is: remote
> people and their posts in the graph (`UpsertRemote` takes an `at://`
> address already), pictures copied into storage, cards for links, the
> event that gives a kept post its hashtags, and the rule that a post from
> elsewhere is kept only when somebody here follows whoever wrote it.
1. **Run the official PDS** (`ghcr.io/bluesky-social/pds`, SQLite, lightweight) at `pds.DOMAIN`, alongside the stack in compose and k8s.
2. **Provisioning on opt-in:**
   1. atproto-service creates the person's PDS account through the PDS admin API, then stores the DID and credentials encrypted with `crypt`.
   2. Their handle is `alias.DOMAIN`: wildcard DNS plus nginx `server_name *.DOMAIN` serving `/.well-known/atproto-did` from atproto-service.
   3. **Handle rules:** handles are DNS labels, so aliases are lowercased and `_` becomes `-`. On a collision, or if the result isn't a valid label, opt-in explains why and offers `alias.pds.DOMAIN` instead.
   4. Only public profiles can opt in, because Bluesky has no follow approval.
3. **Outbound:** atproto-service writes records to the PDS through XRPC.
   1. Profile: `app.bsky.actor.profile` (display name, bio, avatar as an uploaded blob).
   2. Notes: `app.bsky.feed.post`, with facets for links, mentions and hashtags.
      - Bluesky posts are limited to **300 graphemes**. Longer notes are cut off and end with a link to the note on Anahita.
      - Bluesky takes images of at most **2 MB each**: 4 in `app.bsky.embed.images`, and more in `app.bsky.embed.gallery`, which the check on 2026-10-04 missed; see [How many photos a post can hold](#open-how-many-photos-a-post-can-hold-noted-2026-10-05). Mastodon takes 4 of 16 MB. So a photo sent to Bluesky is the largest stored size that fits in 2 MB, re-encoded smaller if none does.
   3. Follows: `app.bsky.graph.follow`. Unfollow and delete become `deleteRecord`.
   4. Record URIs and rkeys go in `federation_edges`, or in node `uri` for posts.
4. **Inbound:** a single Jetstream consumer (`wss://jetstream*.bsky.network/subscribe`).
   1. It subscribes to `wantedCollections=app.bsky.feed.post,app.bsky.graph.follow`, and `wantedDids` = the Bluesky accounts local people follow plus our own DIDs.
   2. Posts by followed accounts become remote notes.
   3. `app.bsky.graph.follow` records whose subject is one of our DIDs become follow edges from the remote actor to the local person ("they follow back"). Deleted follow records remove the edge.
   4. The cursor is saved, so a restart resumes where it stopped.
5. **Looking up remote accounts:**
   - Resolve the handle to a DID, then read the profile from the public AppView (`app.bsky.actor.getProfile`).
   - On first follow, backfill 20 posts with `getAuthorFeed`.
   - The same lookup box handles `alice.bsky.social` and `@alice@host`.
6. **Tests:** reading from the real Jetstream works locally. Outbound needs a public PDS (see the lab).

**AT Protocol estimate:**

| Part | Estimate |
| --- | --- |
| PDS deploy, provisioning, handles | 6–8 h |
| Outbound records (with the 300-grapheme cut and facets) | 5–6 h |
| Jetstream consumer + cursor | 6–8 h |
| Lookup and backfill | 3–4 h |
| Tests | 3–4 h |
| **Total** | **about 23–30 h, 6–8 sessions** |

## Web (anahita-web), shared by both protocols

| Part | Estimate |
| --- | --- |
| **Settings → "Fediverse" section:** separate toggles for ActivityPub and Bluesky; shows your handles (`@alice@DOMAIN`, `alice.DOMAIN`); explains that posts sent out can't be fully recalled | 2 h |
| **Remote lookup box** in search, then a remote profile page with a Follow button (pending until accepted) | 2–3 h |
| **Remote badges** on actors and posts (a Mastodon/ActivityPub or Bluesky icon plus the domain) and "View original" links | 1–2 h |
| **Remote posts in the feed:** likes and replies are disabled on them in phase 1, with "Reply on mastodon.social" or "Reply on Bluesky" links instead | 1–2 h |
| **Admin domain blocklist tab** | 1–2 h |
| **Total** | **about 7–11 h, about 2–3 sessions** |

## Total for phase 0 + phase 1
**About 77–101 h, roughly 19–25 sessions.** Suggested order: phase 0, then ActivityPub (tested against GoToSocial locally, then the real network through a tunnel), then AT Protocol. Ship ActivityPub on its own first.

## Can it be tested locally? Mostly yes.
1. **ActivityPub: fully local.**
   1. A compose profile `fedi-lab` adds **GoToSocial** (one Go binary with SQLite; far lighter than Mastodon). A Mastodon container is optional for checking compatibility.
   2. Use a fresh mkcert CA and certs for `anahita.test` and `gts.test`. The existing `anahita.local` certs expired on 2026-03-31 and aren't wired in anywhere.
   3. Both containers trust the CA; GoToSocial also has an insecure TLS option for dev. Docker network aliases handle container-to-container traffic and `/etc/hosts` handles the browser.
   4. Everything (follow, accept, posts, deletes) can be exercised offline and in CI.
2. **Real network before any cloud deploy:**
   - Run a **Cloudflare named tunnel** (or an ngrok reserved domain) on a real throwaway subdomain, for example `fedi-dev.yourdomain`, straight from the laptop.
   - The hostname **must be stable**: actor ids are URLs, and remote servers cache actors and keys indefinitely. Never test on a hostname you'll later use for production.
3. **AT Protocol:**
   1. **Inbound works locally.** The Jetstream consumer is an outbound websocket, so following real Bluesky accounts and seeing their posts needs no public exposure.
   2. **Outbound needs a public PDS.** The Bluesky relay crawls your PDS over public HTTPS, and your DID document points at its URL. The same tunnel works, including the wildcard handle subdomains through Cloudflare DNS.
   3. For a fully offline lab, Bluesky's `atproto` dev-env runs PLC, PDS, relay and AppView locally. It's heavy (Node plus Postgres), so treat it as optional.
   4. Test DIDs created on the real PLC directory are effectively permanent, so use throwaway accounts.
4. **Conclusion:** no cloud deploy is needed for phase 1. It all runs locally, plus a tunnel for real-network tests. A cloud deploy is only needed for production.

## Later phases (what more we can build)
1. **Phase 2, interaction:**
   1. replies in and out (after item 7: `inReplyTo`, AT `reply {root, parent}`). For ActivityPub this is [phase 2a](#phase-2a--replies-both-ways-activitypub-agreed-2026-10-12), begun;
   2. likes (`Like`, `app.bsky.feed.like`);
   3. reposts (`Announce`, `app.bsky.feed.repost`);
   4. notifications for remote follows, likes, replies and mentions;
   5. mentions of remote people (`@user@host`) and Create delivery to the people mentioned.
2. **Phase 3, richer content:**
   1. photos and attachments both ways (AT blobs, AP `Document` / `Image`);
   2. **articles and topics**, designed with the user on 2026-10-16 (who likes
      how the fediverse handles long writing):
      1. **An article goes as an ActivityPub `Article`:** its title as `name`,
         its excerpt as `summary`, its cover as `image` (the public
         `/covers/<uuid>/large`), its text as HTML in `content` by the same
         `federation.ToHTML` notes use, and its Markdown as `source`
         (`text/markdown`). Mastodon shows an Article as its title, its summary
         and a link to it here, by design; Akkoma, Misskey, Hubzilla and others
         show it whole.
      2. **A topic goes as a `Note`** whose text begins with its title, in
         bold: it is there to be talked about, and a Note is what Mastodon lets
         people read and answer in place. A topic in a group can go as a
         `Page`, as Lemmy shows one, once groups federate (phase 4).
      3. **What a post embeds** (an address on a line of its own) stays the link
         it is in `content`; the servers draw their own cards for links. The
         pictures of a cited photo post are not sent as attachments at first:
         apart from their place in the text they read oddly, and the link leads
         to them.
      4. **On Bluesky,** where a post is 300 characters: the title and the
         excerpt, with a card that links to the article and carries its cover
         (`WithCard`). An edit is sent to the fediverse as an `Update`, as a
         note's is; Bluesky only adds and deletes, so its card stays as it was.
   3. hashtags federated as `Hashtag` tags and AT facets;
   4. quote posts;
   5. custom emojis.
3. **Phase 4, groups and audiences:**
   1. groups as ActivityPub `Group` actors (FEP-1b12, Lemmy-compatible);
   2. followers-only posts on ActivityPub (AT can't do this);
   3. "authorized fetch" (servers must sign every fetch), roadmap row 157, kept for later;
   4. reply controls (AT threadgates and the AP equivalents).
4. **Phase 5, moderation and trust:**
   1. sending reports as `Flag` activities and to Bluesky moderation (ties into item 4b's `atproto_reason`);
   2. consuming Bluesky labelers;
   3. user-level domain mutes;
   4. **block lists, for blocking many accounts at once** (asked for by the user on 2026-10-04, after Bluesky's moderation lists): a person makes or subscribes to a list of accounts and blocks or mutes everybody on it in one step, and the block follows the list as it changes. On Bluesky these are `app.bsky.graph.list` records with `listblock`, so subscribing to an existing Bluesky list can work directly. ActivityPub has no shared format; Mastodon imports and exports blocks as CSV, which is the least to support there. Locally a list is a node and a subscription an edge, checked by the same block rule the access gates already apply;
   5. relays.
5. **Phase 6, portability:**
   1. account `Move` in and out;
   2. keeping an Anahita-held did:plc rotation key so people can take their Bluesky identity elsewhere;
   3. eventually a Go PDS (indigo) instead of the TypeScript container;
   4. exposing feed generators to Bluesky.

## Phase 2a — replies, both ways (ActivityPub; agreed 2026-10-12)

Asked for by the user once following and posting worked against Mastodon
itself: the next thing anybody does is answer. It is done before AT
Protocol, and it is the first part of phase 2; likes, reposts and mentions
of people elsewhere are separate steps after it.

A reply here is a note with a parent and a root (`parent_id`, `root_id`),
its author's own, seen by whoever may see the root. That is the shape
ActivityPub has (`inReplyTo`), so nothing about replies changes: what is
added is which of them cross between servers, and how.

### Which replies go out

A reply written here is sent to other servers when all of this is so:

- its author is on the fediverse;
- the thread's root is open to everybody, and the reply is not hidden or
  removed;
- **what it answers is something other servers can see:** a note that came
  from another server, or a note here that itself went out. So a thread of
  one's own notes goes out whole, and a reply under a note that never went
  out stays here.

It is sent as a `Note` with `inReplyTo` set to what it answers, by the
address that has between servers. It goes to its author's followers, and to
whoever wrote what it answers when they are on another server: they are
named beside the text as mentioned (a `Mention`), which is what has
Mastodon tell them, without their name being written into the reply.

Changed, it is sent again; removed or hidden, other servers are told to
drop it; the sweep finds a reply the bus lost as it finds a note.

### Which replies come in

A note from another server that answers something is kept when what it
answers is known here, and:

- **under a thread that began here:** its author may reply by the thread's
  own rule, as anybody here must. Who may reply is the root's choice
  (anyone, nobody, the author's followers, the people the author follows,
  the people mentioned), measured for somebody elsewhere by the follows
  between them and the author, which are in the graph like any other. The
  profile's rule for who may comment counts somebody elsewhere as a
  registered reader: somebody who chose to be on the fediverse has chosen
  to be answered from it. Somebody the author has blocked is refused, and
  so is a server that is refused;
- **under a thread that began elsewhere:** only when somebody here follows
  its author, the rule every note from elsewhere is kept by.

Whoever wrote it need not be known already: they are looked up and kept,
as somebody who follows from elsewhere is. A reply whose parent is not
known here is dropped, as now. Fetching the rest of a thread from its own
server is not part of this.

It is kept as a reply like any other: under its parent, counted, seen by
whoever may see the root, never wider. Whoever it answers here is notified
as for a reply written here. It can be hidden or removed here by whoever
looks after the thread; that changes nothing on its own server.

### Replying from here to something from elsewhere

Today nobody may. With this, somebody here may reply to a note from another
server that they can see.

- **On the fediverse:** their reply goes to its author and their own
  followers.
- **Not on the fediverse:** their reply stays here, as a conversation among
  the people of this installation about something from elsewhere. The web
  app says so before it is posted, as it says of a note kept to followers.
  (Decided for now; the other course is to refuse, which needs every
  service that takes a reply to know who is on the fediverse.)

Liking something from elsewhere stays refused until likes are sent.

### What changes where

| Where | What |
| --- | --- |
| graph-grpc-service | `UpsertRemote` takes a note with a parent: the parent must be a note that is there, and the reply is given its root and counted. `DeleteRemote` counts again |
| anahita-libs | The rule that nobody replies to something from elsewhere is lifted; a reader from elsewhere can be measured by the reply rules |
| activitypub-service | Out: `goesOut` for a reply, `inReplyTo`, the `Mention`, the parent's author's inbox. In: a note with `inReplyTo`, by the rules above; the event that says it was kept. The sweep's queries take replies in |
| notification-service | Tells whoever was answered, from the event for a note kept from elsewhere |
| anahita-web | Reply is offered on a note from elsewhere; the composer says when a reply will stay here |

### How it is tried

Unit tests for each rule, the graph against a real MySQL, and then against
Mastodon itself through the tunnel: a thread of one's own notes, a reply
from Mastodon to a note here, a reply from here to a note on Mastodon, and
an edit and a deletion of each.

## Phase 2b — likes and reposts, both ways (ActivityPub; agreed 2026-10-12)

Asked for by the user after replies worked against Mastodon: "Do the likes
and reposts work?" They did not cross. Done before AT Protocol, likes
first.

### Likes

A like here is an edge from whoever likes to what is liked
(`edge.base.voteup.v1`), made through like-service and said on the bus.
Between servers it is a `Like`, taken back with an `Undo`.

- **Going out.** Somebody on the fediverse likes a note or a reply that
  came from another server: its author's server is sent a `Like`. Taken
  back, it is sent an `Undo`. The `Like` is named from who liked and what,
  so that taking it back can name it again without anything being kept.
  A like by somebody who is not on the fediverse stays here, as their
  reply does.
- **Coming in.** A `Like` of a note or a reply here that went out is kept
  as a like by the person kept for whoever sent it: counted, and its author
  told, as for a like made here. Somebody the author has blocked is
  ignored. `Undo` takes it away.
- **The rule that nothing from elsewhere is liked is lifted.**

### Reposts

A repost here is a node of its own on the reposter's profile
(`node.base.repost-service.repost.v1`). Between servers it is an
`Announce`, what Mastodon calls a boost.

- **Going out.** Somebody on the fediverse reposts a note that other
  servers can see (one from elsewhere, or one here that went out): their
  followers' servers, and the note's author's when it is from elsewhere,
  are sent an `Announce`. Taken back, an `Undo`.
- **Coming in, of something here.** Counted, and the author told.
- **Coming in, of something from elsewhere,** by somebody followed from
  here: the post and whoever wrote it are read from their own server and
  kept, and the repost is shown on the reposter's profile and in the feeds
  of who follows them. This is the part that reads from a third server,
  and is done last.

### How it is tried

Unit tests, then against Mastodon through the tunnel: a favourite and a
boost each way, and each taken back.

## Open: reading the fediverse from a private server (noted 2026-10-04)

A members-only or preview installation does not federate (see
`instance-privacy.md`): nothing on it is public, so there is nothing to send.
What that rules out along the way is *reading*: following accounts elsewhere
from inside a private server. It need not.

- **Bluesky:** possible with nothing exposed. Followed accounts are read from
  the public stream, and the installation never has to be reachable.
- **ActivityPub:** only with a minimal public identity for each member who
  follows somebody. The other server has to look up the follower's handle and
  signing key before it accepts the follow, though the member's posts can all
  stay private.

Not decided. It is a choice for when phase 1 is built: either leave private
servers cut off, or add a "read only" setting with those two behaviours.

## Open: how many photos a post can hold (noted 2026-10-05)

A photo post holds 4 images today (`constants.PhotoMaxFiles`, item 17). To be
looked at again once federation is built, when what other servers do with a
longer post can be seen and not guessed. The user would like 10.

**What is known.**
- **Bluesky allows more than 4.** `app.bsky.embed.images` stops at 4, but
  `app.bsky.embed.gallery`, added to their repository on 2026-06-03, takes up
  to 20 items, with a note that clients should currently stop at 10. Each is
  an image of at most 2 MB and **must carry its aspect ratio**. We record
  width and height for photos uploaded since item 17; older photos have none.
  Read on 2026-10-05 from
  `https://raw.githubusercontent.com/bluesky-social/atproto/main/lexicons/app/bsky/embed/gallery.json`.
  The earlier "4 on Bluesky, fixed for everyone" in this plan and in the
  photo plan came from reading the images schema alone, and was wrong.
- **ActivityPub has no limit of its own.** Each piece of software sets one,
  for what its users post and for what it keeps from a post that arrives.
  Stock Mastodon lets its users attach 4.

**What is not known, and should be tested in the lab before deciding.**
- What stock Mastodon does with a post that arrives with more than 4
  attachments. Expected: it keeps the first 4.
- How many Threads keeps. Its own posts hold more than 10; what it does with
  one from another server has not been checked.
- Pixelfed, Misskey and its forks, Pleroma and Akkoma: believed to allow more
  than 4, set per server. Not checked.

**The approach, if the limit is raised.**
1. The limit becomes a setting, `PHOTO_MAX_FILES`, with 10 as the most it can
   be. Whether 10 or 4 is the default is the decision to take then.
2. **To Bluesky:** a post of up to 4 photos as `app.bsky.embed.images`, which
   every client understands; one of 5 or more as `app.bsky.embed.gallery`.
   The gallery type is recent, so it is used only when it is needed.
3. **To ActivityPub:** every photo as an attachment, in order. When there are
   more than 4, one line is added to the end of the text sent, with **one
   link to the post**: "6 more photos: https://…". A server that keeps 4 then
   gives its readers one tap to the rest; one that keeps them all shows a
   harmless link to the original.

**Considered and not chosen: a link to each image beyond the fourth.** The
text of a post is the same for every server, since each fetches it from the
one address, so the links would also sit under a full carousel wherever all
the photos are shown. A bare image file has no description, where the post's
page shows each photo with its own. Mastodon would make its preview card from
the first of them. And links to files go on working wherever they were copied
after the post is deleted.

## Decisions (item 8)
- **Native on both protocols:** ActivityPub in Go; AT Protocol through the official PDS plus Jetstream.
- **Per-person opt-in,** a toggle per protocol. Only public profiles and posts federate, and Bluesky requires a public profile.

## Dependencies
- **Hard:** item 0 (feed gate) and phase 0 (UUIDs, media URLs, delivery queue, routing).
- **Soft:**
  1. Item 7 (notes as replies) is needed before phase 2 replies.
  2. Item 4a (admin area) hosts the domain blocklist.
  3. Item 4b's reasons already carry `atproto_reason` for phase 5.
  4. Item 5's purge should also send `Delete(Person)` and delete the PDS account for opted-in people. Add that here, or to item 5 if it lands after.

## Documentation

A phase is finished only when these pages match the code. anahita-services pages are under its `docs/`, anahita-web pages under its `docs/`. When a page is added, add it to that repo's `docs/README.md` contents too.

**Phase 0**
- **services `configuration.md`**: `PUBLIC_DOMAIN`, `PUBLIC_API_URL`, and the media proxy.
- **services `architecture.md`**: UUIDs, remote actor types, `anahita-libs/federation`, the durable delivery queue.

**Phase 1, ActivityPub**
1. **New services page `federation.md`** (operator view): turning a protocol on, handles, the domain blocklist, what federates and what doesn't, and the local `fedi-lab` setup with GoToSocial and tunnels.
2. **services `architecture.md`**: activitypub-service and its routes.
3. **services `registration.md`**, *NodeInfo*: `protocols` now lists what is deployed.
4. **services `permissions.md`**: only public posts of people who opted in federate.
5. **services `getting-started.md`**: the `fedi-lab` compose profile.
6. **web `architecture.md`**: the Fediverse settings section, remote lookup and remote badges.

**Phase 1, AT Protocol**
- **services `federation.md`**: the PDS, wildcard DNS for handles, handle rules, Jetstream.
- **services `configuration.md`** and **`deploying.md`**: PDS settings and DNS.

## Status

| Item | State |
| --- | --- |
| Plan | written 2026-09-28 |
| 0.1 Hosting layout | settled by item 10, 2026-10-11: see below |
| 0.2 UUIDs on nodes | done 2026-10-11 |
| 0.3 Public addresses | done 2026-10-11 |
| 0.4 Stable media addresses | done 2026-10-12, for avatars and covers |
| 0.5 Remote identity | the graph's part done 2026-10-11; the protocols' own tables come with each service |
| 0.6 Content conversion | done 2026-10-11 |
| 0.7 Durable delivery queue | done 2026-10-12 |
| 0.8 Routing and the TLS lab | done 2026-10-12; the gateway's routes to `activitypub-service` come with that service |
| Phase 1, ActivityPub: the service, opting in, keys, discovery, a person's description | done 2026-10-12 |
| Phase 1, ActivityPub: signing and checking requests, fetching, looking somebody up | done 2026-10-12 |
| Phase 1, ActivityPub: the inbox, being followed from elsewhere, the delivery worker | done 2026-10-13 |
| Phase 1, ActivityPub: following from here, and the other server's yes or no | done 2026-10-13 |
| Phase 1, ActivityPub: notes out and in, with their changes and deletions | done 2026-10-13 |
| Phase 1, ActivityPub: the web app: the switch, people and posts from elsewhere, the lookup | done 2026-10-13 |
| Phase 1, ActivityPub: leaving, profile changes, accounts closed elsewhere, refused servers, a limit on the inbox, NodeInfo | done 2026-10-13 |
| Phase 1, ActivityPub: avatars of people elsewhere, their earlier posts | done 2026-10-13 |
| Phase 1, ActivityPub: covers of people elsewhere; refused servers kept by super administrators, with a screen in Server settings | done 2026-10-12 |
| Phase 1, ActivityPub: hashtags of posts from elsewhere; the sweep for what the bus lost; no notifications made for people elsewhere | done 2026-10-12 |
| Phase 1, ActivityPub: a test against Mastodon itself with a real name | begun 2026-10-12, through a tunnel: following both ways, a note out and its deletion worked with mastodon.world (Mastodon 4.7.3). Replies arrived by themselves, through the same inbox a note does; a note's own edit going out was tried by a reply's |
| Phase 1, ActivityPub: the sweep also finds a lost edit of a note or a profile, by what is on record of what other servers were last sent (`told_updated_at`, migration `20261102000001`) | done 2026-10-12 |
| Phase 2a, ActivityPub: replies both ways | done 2026-10-12, and tried against mastodon.world: new, changed and taken away, each way |
| Phase 2b, ActivityPub: likes and reposts both ways | done 2026-10-12, and tried with mastodon.world: a like and a repost each way, and each taken back |
| Phase 3a, ActivityPub: cards, pictures and custom emoji of posts from elsewhere | done 2026-10-12, and tried with mastodon.world |
| Phase 1, AT Protocol, part 1: reading Bluesky (look up, follow, posts arriving) | built 2026-10-12, and tried against Bluesky itself for looking up, reading recent posts and hearing new ones; following through the web app is still to be tried by a person |
| Phase 1, AT Protocol, part 2: being on Bluesky (PDS, handles, posts and follows going out) | not started: needs a domain of the installation's own |

## What was built

### Phase 1, ActivityPub, begun 2026-10-12

**The service, and being found.** `activitypub-service` (port 8105), with
the gateway's routes to it; tables `activitypub_accounts` and `actor_keys`
(migration `20261027000001_activitypub.sql`); the page `docs/federation.md`.

- A person turns it on for themselves (`/activitypub/settings`), and only
  when their profile is open to everybody on a server that is open to read and
  can be reached. A key is made for them then.
- WebFinger, host-meta, a person's description, and the lengths of their
  followers and following.
- **Tried in the lab against GoToSocial:** asked to find
  `rastin@anahita.test`, it asked the web app's host, was sent on to the
  API, fetched the description, and answered with the account, its name, its
  page, when it joined, what it says of itself with the hashtags as links,
  and the avatar and cover, which it fetched through the addresses that
  stay.

**Cards for links in posts from elsewhere (the first of phase 3).**
`cards.go`; link-preview-service's `ReadInternal`.

1. **Asked for after a BBC News post arrived as its words alone.** A post
   from another server with a link in it is given a card made by this
   installation's own link-preview-service, asked at an address only the
   other services reach. Tried on that post, read again from Flipboard with
   the new `reread` command: it has its title, its description and its
   picture.
2. **Pictures that come with a post.** `pictures.go`; the graph keeps a
   photo post from another server. A post with pictures is a photo post
   here, its pictures copied into storage at the sizes an upload is kept
   at. One marked sensitive is kept without them. Tried with
   mastodon.world: a post with a picture arrived as a photo post, with what
   its author said the picture shows; and a like of it from here was sent.
3. **A custom emoji is taken out of names and posts,** where it showed as
   the word between colons.
4. **A photo post written here goes out with its pictures,** as a note
   with them attached, each fetched from an address of this installation's
   that answers only while the post goes out. Tried by unit tests; against
   Mastodon, still to try.
5. **Still to do in phase 3:** the pictures that stand for custom emoji; a
   picture behind a warning; and removing from storage the pictures of somebody whose account
   is closed elsewhere, which today goes only for a post taken away one at a
   time.

**Likes and reposts, both ways (phase 2b).** `likes.go`, `reposts.go`;
migration `20261104000001` (`activitypub_objects.kind`).

1. **Built as planned,** the third part included: a note boosted by
   somebody followed from here, that nobody here had seen, is read from its
   own server and kept with whoever wrote it. Tried by unit tests; against
   Mastodon, still to try.
2. **The rule that nothing from elsewhere is liked is lifted.** A like by
   somebody who is not on the fediverse stays here, as their reply does;
   there is no word for it in the web app as there is for a reply.
3. **Tried against the fediverse the same evening,** and by strangers before
   by design: a boost of a note from here by an account on a Misskey server
   was kept, counted and told; boosts from mastodon.world were kept and, taken
   back, removed; and a BBC News post on Flipboard, boosted by somebody
   followed from here, was read from its own server and kept with its
   author. A repost made here went out and was taken back; a like made
   here reached Mastodon; and favourites from Mastodon, of a note and of a
   reply here, were kept and their author told.
4. **The news of a repost from elsewhere goes when it is taken back**
   (`federation.repost.repost.note.deleted.v1`), which at first it did not.
5. **Seen in that trial, and for phase 3:** a post that is mostly a link and
   a picture arrives as its text alone. Neither the picture nor a card for
   the link is kept yet.
6. **Not done:** the sweep does not find a like or a repost the bus lost.

**Replies, both ways (phase 2a).** `replies_in.go`, `notes.go`
(`answers`), the graph's `nodes_remote.go`, `permissions/reply.go`,
notification-service's `event_node_reply.go`; migration `20261103000001`.

1. **Built as planned, and tried against mastodon.world:** a reply written
   here under a note that had gone out appeared there as a reply, and a
   reply written there appeared here under the note, counted, with its
   writer told. A reply from here to something written on Mastodon went to
   that server's inbox, and a reply changed on either side was changed on
   the other; taken away on either side, it went from the other, and the
   news of it with it.
2. **A reply from elsewhere that people here answered is emptied and kept**
   when it is taken away there, not removed: found by reading the code
   after the tests, since removing it left their answers hanging from
   nothing.
3. **Somebody here named at the start of a reply from Mastodon** is kept as
   the name alone, so that it reads as a mention here and not as a link out
   to their own page.
4. **Where a reply went beyond its author's followers is kept**
   (`activitypub_objects.reply_inbox`), which the plan did not have: a
   reply that is deleted is gone by the time anybody hears of it, and
   whoever it answered has to be told as well.
5. **Nobody elsewhere is notified here.** Somebody here who answers a note
   from another server made a notification for its author, who can never
   read it; that is stopped.
6. **Hashtags are told to other servers at `/tags/<name>`,** which leads to
   the web app's own page. Found against Mastodon: its website opened a
   hashtag in a note from here as its own, and its phone app opened the
   link in a browser. What Mastodon stored was whole, with every hashtag
   registered; what differed from a note written on Mastodon was the shape
   of the link's address, and the app is taken to go by that. To be
   confirmed with a note sent after the change.

**Mastodon itself, both ways.** The development machine, reached from the
internet through a tunnel (Tailscale Funnel) under a name of its own, with
the three `PUBLIC_` settings saying that one name for the web app and the API
alike.

1. **Everything the setup guide's checks ask for answered** from the
   internet: the installation's own actor and key, a person found by their
   handle, their description. One name for both the web app and the API works.
2. **Somebody here followed an account on mastodon.world:** the signed
   `Follow` was accepted within ten seconds, and the account's recent public
   posts were read, 17 of the last 20 (the others were replies and boosts),
   with their emoji and quotation marks whole.
3. **That account followed back:** the `Follow` arrived, was checked, and
   was answered with an `Accept` that Mastodon took.
4. **A public note written here reached Mastodon's home feed.** One written
   for followers only was not sent, and deleting it sent nothing.
5. **Still to try:** a post arriving from Mastodon by itself, and an edit
   and a deletion going out.
6. **Found:** the composer does not say that a post kept to followers will
   not be shared with the fediverse, which the plan asked for.
7. **To look at with a note that is left up:** the user's click on a hashtag
   in a note of theirs, on Mastodon, went to this installation's address
   and not to Mastodon's own page for the hashtag. What was sent has the
   shape Mastodon's own notes have (a link marked as a hashtag, and the
   hashtags listed beside the text). Whether Mastodon kept the hashtags can
   be read from its public API while such a note is there. In this test the
   address leads to the tunnel, which is the API and shows nothing; on a
   live server it is the server's own page for the hashtag.

**Hashtags of posts from elsewhere.** `federation.PostToMarkdown`,
`anahita-libs/event/remote.go`, hashtag-service.

- **A note from another server is given its hashtags as any note is:** the
  link around each is taken off on the way in, and hashtag-service, told by
  an event of its own, makes the ones that are not here and ties the note
  to them. Tried in the lab: `#gardening` did not exist, and after alice's
  note was read again it did, with her note under it.
- **Found on the way: no new hashtag had been made by anybody,** here or
  elsewhere, since the graph began to ask who made each node:
  hashtag-service named the author and not `created_by`, and the graph
  refused. A post with a hashtag that already existed was tied to it; one
  with a new hashtag was not. Fixed.

**Pictures, and earlier posts.** `avatar.go`, `backfill.go`.

1. **An avatar is copied into this installation's storage,** re-made at its
   own sizes, and never shown from where it came from. Tried with a real
   account: the avatar of `rastin@mastodon.world` was fetched, stored and
   served through the API like anybody's.
2. **So is their cover** (`image` in their description, Mastodon's header),
   by the same path: `activitypub_actors.header_url` says when it changes,
   the graph keeps `cover_filename` for a remote person. Tried with the same
   account: its header was stored and comes back in `cover_urls`.
3. **On a first follow, up to twenty recent public notes are read** from the
   person's own server. Tried in the lab: two notes alice had posted before
   anybody followed her arrived when she was followed.
4. **First contact with Mastodon itself,** by accident and to good effect:
   the user looked up their own account on mastodon.world from the lab, and
   it was found and understood. The lab reaches the internet, and Mastodon
   answers for a public profile without being able to check who asks. So
   **the lab now writes only to servers whose names end in `.test`**: what
   it sent a real server could not be checked there, and would be tried for
   two days.
5. **Found on the way:** the command-line lookup stopped before the picture
   was copied, since that is done beside the answer; the commands now do all
   of their own work before they stop.

**Leaving, changes, and refusing servers.** `leaving.go`; the inbox's
`Update` and `Delete` of a person; the graph's `DeleteRemoteActor`;
`blocks.go` and table `federation_domain_blocks` (migration
`20261031000001`); a limit of 600 a minute on the inbox;
`FEDERATION_PROTOCOLS` for NodeInfo; and the page `docs/federation.md`
rewritten around a guide to setting it up.

1. **Leaving sends a `Delete` of the person,** to every server with a
   follower of theirs or somebody they follow, and undoes the follows here.
   The same when somebody stops being eligible: profile made private,
   disabled, archived, deleted.
2. **Tried in the lab, and what was learned:** with follows both ways round,
   leaving removed them on both sides and GoToSocial marked the account
   suspended. **Joining again was not accepted:** GoToSocial still answered
   with the suspended, emptied account. So leaving is for good as far as a
   server that was told goes. The web app now asks before it is turned off
   and says that making a profile private does the same. This is the
   consequence of two rules that are both right (only public profiles
   federate; a person who leaves is removed elsewhere), and is the one thing
   in this phase a person can do by accident and not undo.
3. **A warning where a profile's audience is chosen** (user, 2026-10-13),
   and a second asking before it is saved: the one choice on that card that
   is confirmed. An administrator may read whether somebody else is on the
   fediverse, so as to be warned too.
4. **Considered and not chosen: leaving quietly,** by simply not answering
   any more. Other servers would keep the profile and every post they were
   sent, in public, for good, which is the opposite of what somebody who
   turns it off or makes their profile private is asking for. The user
   chose to keep to what the fediverse does (2026-10-13).
5. **A stranger's `Delete` of themselves is taken unchecked.** Checking
   would mean asking a server for the key of an account it has just
   removed, once for every account closed anywhere on a large server.
6. **Refusing a server does not remove what came from it.** Not in the plan
   either way; removing people in bulk is a decision for an administrator to
   take one at a time until there is a screen that shows what would go.
7. **Refused servers are the super administrators' to keep,** not every
   administrator's: the three requests answer `403` to anybody else, and the
   web app has the list in Server settings, under Federated.
8. **Still to do:** the limit is by address and fixed at 600 a minute.

**The web app, and what may be done with what came from elsewhere.**

1. **Web:** the Fediverse card under Settings › Privacy; a remote person
   opened at `/people/<handle>` by the same page as anybody, with their
   whole handle, a notice that they are on another server and a link to
   their page there; "View on <server>" on a remote post; the lookup card on
   the search page. Tests for the helpers; the app builds.
2. **Services:** `GET /people/<handle>` in actor-service serves a remote
   person, read-only; responses carry `uri` and `origin_domain`; and the
   shared permissions refuse posting on a remote profile, changing a remote
   post, and liking or replying to one, for everybody, administrators
   included (`permissions/remote_test.go`). An administrator could do all of
   these before this.
3. **Different from the plan:** the plan had the app choose a badge by the
   person's type and show "Reply on <server>" links. The notice and the
   "View on" link are what was built; a reply there is one click further.
   Likes and replies are refused by the server, not merely hidden.
4. **Not tried in a browser by me.** The API was: a remote person's profile
   and feed answer for a visitor, and nobody@nowhere is not found.

**Notes, out and in.** `notes.go` and `ap/note.go`; the inbox's `Create`,
`Update` and `Delete`; `/ap/notes/<uuid>` and the outbox; the graph's
`DeleteRemote`; table `activitypub_objects` (migration `20261030000001`).

1. **Tried in the lab, all four ways:** a note posted here appeared in
   alice's home timeline on GoToSocial, with its bold text and its hashtag
   as a link, and went from it when deleted here; a note she posted was kept
   here in her name, in French as she said, and went when she deleted it.
2. **Which notes went out is recorded,** which the plan did not have. A
   deleted note's node is gone before anybody hears of the deletion, so
   without a record there is nothing left to say what it was called; and the
   record is what makes a note go out once though every copy of the service
   hears of it.
3. **A note that stops being public is taken back,** with a `Delete`. Not in
   the plan, and the only safe reading of "only public posts federate".
4. **The graph removes a note from elsewhere only for its author**
   (`DeleteRemote`): the service passes on what it was sent, and is not
   trusted with deleting nodes by number.
5. **The outbox says how many and not which.** The plan had it list recent
   posts; nothing here reads another server's outbox yet either, so there is
   no backfill in either direction. With the web app's part.
6. **Still to do, found here:**
   - an account closed elsewhere (`Delete` of the person): their follows and
     posts here stay until that is handled;
   - what a note mentions is linked and listed, but the person mentioned is
     not sent it unless they follow (phase 2, with replies).

**Following from here.** `events.go` listens for `edge.follow.*` on the bus
and sends `Follow` and `Undo`; the inbox takes `Accept` and `Reject`.

1. **Tried in the lab:** somebody here followed alice on GoToSocial, whose
   account approves its followers. The request appeared for her there and
   was pending here; she approved it and it was accepted here; unfollowed
   from here, GoToSocial no longer listed the follower.
2. **The follow is made at once and settled afterwards,** where the plan had
   a request to follow that became a follow on `Accept`. Following had to use
   the existing button and the existing service unchanged, as the plan also
   says, and those make a follow of a profile that is open to everybody, not
   a request. So the follow is there from the start, recorded as pending, and
   a `Reject` takes it away. The web app can say "requested" from the record.
3. **Nobody on the fediverse approves their followers,** where the plan held
   a follow from elsewhere for anybody with `allow_follow_request`. That
   setting is for a profile that is *not* open to everybody, which does not
   federate; a public profile is followed by any stranger here, and a
   stranger elsewhere is held to the same and no more. It also removes what
   was listed below as still to do: answering a request that was held.
4. **The sweep for what the bus lost is written** (`sweep.go`, `missed.go`):
   follows never asked about and follows that are over, notes never sent and
   notes that are gone, and people who may no longer be on the fediverse.
   Each is handed to what handles the event, which does its work once. Its
   first run on the development data found a follow of somebody on a real
   server that the lab should have taken away when it was made, and took it
   away. A lost edit of a note or a profile is found since, by
   `told_updated_at` on what was sent.

**The inbox, and being followed.** `POST /inbox` and each person's own;
`Follow` and `Undo(Follow)`; the queue's table `activitypub_deliveries` and
its worker; `activitypub_follows` (migration `20261029000001`).

1. **Tried in the lab:** alice on GoToSocial followed somebody here. It
   showed "requested", this installation checked her signed `Follow`, made
   the follow and sent a signed `Accept`, and within seconds GoToSocial
   showed "following". She unfollowed, and the follow was gone here.
2. **The worker runs inside the service,** not as a process of its own with
   a lock, as the plan had it. The queue hands a row to one worker at a
   time, so any number of copies may run.
3. **A key may have an address of its own.** Mastodon names a key as its
   owner's address with `#main-key`; GoToSocial gives it a path
   (`…/users/alice/main-key`). Who signed is found from the key's own
   address either way, and must be on the key's server.
4. **Still to do, found here:**
   - **A follower from elsewhere was subscribed to the person they follow,**
     as every follower is (`edge.base.subscription.v1`), so
     notification-service would have made notifications for somebody who can
     never read them. Stopped there since: a follower from elsewhere is not
     subscribed, and nothing is made for somebody elsewhere who is followed
     from here. Somebody here is still told that they were followed, and
     the web app can now show who by.
   - **No limit yet on how much one server may send,** and no list of servers
     that are refused. Both before any live server federates.

**Signed requests, and looking somebody up.** `httpsig/` (signing and
checking), `fetch/` (reading from other servers, guarded and signed),
`remote/` (who somebody elsewhere is and what is believed of it), the
installation's own actor at `/ap/actor`, `GET /activitypub/lookup`, and the
table `activitypub_actors` (migration `20261028000001`).

1. **Tried in the lab against GoToSocial,** which answers nobody without a
   signature it can check: `app-binary lookup @alice@gts.test` found her and
   kept her. On the way GoToSocial fetched this installation's key and asked
   WebFinger who it belongs to.
2. **Signatures are written here and not taken from the library the plan
   named.** The scheme is a hundred lines and fixed; every line of it is
   something an attacker will try, and each check has its own test.
3. **Found by trying, not by reading:**
   - A server that is shown a key asks WebFinger for `name@<the host in the
     key's address>`. Here that host is the API's and not the handle's, so
     WebFinger answers for both and names the real one. Without this,
     GoToSocial refused every signed request.
   - The installation's own actor has to be found by WebFinger too, as
     `example.org@example.org`.
   - A proxy that does not pass on the `Host` it was asked for breaks every
     signature. The lab's own front door did, for GoToSocial.
4. **The guarded HTTP client moved** from link-preview-service to
   `anahita-libs/safehttp`, for both services.
5. **Avatars of people elsewhere are not shown yet.** Their address is kept
   (`activitypub_actors.icon_url`); copying the picture into this
   installation's storage, so that no reader's browser calls another server,
   is still to do.
6. **A handle that somebody else kept here already has** falls back to
   `name@<the server they are on>`; when that is taken too the lookup fails.
   Rare, and to be looked at again with profile updates.

**Different from the plan, or decided on the way:**
1. **Somebody who is not on the fediverse answers `404`, always,** and never
   `410`. The plan had a purged person answer `410 Gone`. That would tell
   anybody who asks that an address was once somebody's, and of every other
   reason the plan itself says "404 or 410". Telling the servers that knew
   somebody to forget them is done by sending them a `Delete`, which is for
   the part that sends.
2. **`setViewer` is on every route other servers use,** though a server has
   no token: it is what answers for a server that is for members only, and the
   test that every route names its viewer holds this service to it like the
   rest.
3. **A person's description is not served at their page's address** by
   asking for it as JSON. Their page is on the web app's host, which the
   shell serves; WebFinger gives the address directly, which is what servers
   use. Left for when something needs it.
4. **Opening one's account to the fediverse again after turning it off** will
   need care once turning it off sends a `Delete`: Mastodon treats a deleted
   person as gone for good. To be decided with the part that sends.

### Phase 0, begun 2026-10-11

**0.1, the hosting layout.** Settled when the web shell was built (item 10),
and not as this plan expected. The web app is on its own host, sent by
`web-shell`, and the API on another (`api.DOMAIN_NAME`): page addresses and
API addresses collide (`/people/ana` is both), so one front could not serve
both. What follows for federation:

- **A person's handle is on the web app's host,** `ana@example.org`, since
  that is the name people know the server by.
- **Everything another server fetches is on the API's host:** a person at
  `https://api.example.org/ap/users/<uuid>`, their inbox, their posts.
- **So the web app's host must answer `/.well-known/webfinger`** by sending
  the asker on to the API. That is for 0.8, in `web-shell` and for whoever
  hosts the web app some other way.

**0.2, UUIDs.** `nodes.uuid`, unique, version 4 (migration
`20261025000001_node_uuid.sql`, and the same in `schema/init.sql` and
`legacy/upgrade.sql`). Read with every node, and a node is found by it
(`ReadByUUID` in the graph and in `anahita-libs/data/services`).

- **The database gives it, as the column's default,** and not the code that
  adds a node. Nodes are added in more than one place, and by tests and the
  upgrade from the PHP application; a default cannot be forgotten by any of
  them. Version 4 and not MySQL's own `UUID()`, which is made of the time and
  of the machine's network address.
- **Added in three steps.** A default that differs each time cannot be given
  to the rows already there by adding the column with it (MySQL error 1674),
  so the column is added empty, filled, and then made required.
- **Not sent to browsers.** The web app has no use for it.

**0.3, public addresses.** `anahita-libs/site`: the domain of a handle, the
web app's address and the API's, from `PUBLIC_DOMAIN`, `PUBLIC_WEB_URL` and
`PUBLIC_API_URL`, each worked out from `DOMAIN_NAME` and `ENV` when it is not
set, the way auth-service works out its own. `CanFederate` refuses addresses
no other server could reach: this machine, a private network, anything not
https.

- **Different from the plan:** `PUBLIC_WEB_URL` existed already (the web
  shell and the export worker go by it), so it is the third setting and not a
  new one; and nothing has to be set on a server whose hosts are the usual ones.
- **The services that have their own idea of these addresses were left as
  they are** (auth-service's `FRONTEND_URL`, actor-service's `WEB_ORIGIN`).
  They agree with this package wherever the usual hosts are used, and it
  reads `FRONTEND_URL` too.

**0.4, an address for a picture that does not change.**
`GET /avatars/<uuid>/<size>` and `GET /covers/<uuid>/<size>`, in
`identity-image-service`, answer with a redirect to a freshly signed
address, kept for five minutes.

1. **Only for what anybody may see.** The node is asked about as somebody not
   signed in and must say of itself that it is public; a members-only server
   answers for nothing. Everything else is not found, with nothing said.
2. **By UUID and by the node, not by the file's key** as the plan had it
   (`/media/<key>`). An address made of a key would have sent anybody on to
   any file whose name they could work out, whoever it was meant for.
3. **Avatars and covers only.** They are what a person's description to
   another server carries. A photo post's images get theirs when photos
   federate (phase 3).
4. **Not built: letting another server's address for a picture pass through
   unsigned.** A picture shown straight from another server tells that server
   who looked. A remote person's avatar is to be copied into this
   installation's storage, as a link preview's picture already is; that is
   for phase 1, with the service that fetches them.

**0.7, the queue of what is to be sent.** `anahita-libs/federation`
(`queue.go`): `Enqueue`, `Claim`, `Done`, `Fail` and `Run`, over a table
whose shape is `TableSQL`. Each protocol's service has a table of its own.

1. **A row is taken by putting off when it is next due,** and not by a state
   of its own. A worker that stops leaves nothing to put right: its row is
   simply due again ten minutes on. The first version marked a row as being
   sent and reset the ones held too long, and eight workers on one table
   deadlocked on it.
2. **Tried again after 1, 4, 16, 64 and 256 minutes, then every six hours,
   for two days;** given up at once when the other server says the address is
   gone (`Permanent`). What is given up is kept, with why.
3. **Added once** when given a key, so that whatever sweeps for what the bus
   lost can add again what is already waiting.
4. Tested against MySQL with `FEDERATION_TEST_DSN`: eight workers, two
   hundred rows, each sent once.

**0.8, routing and the lab.**

1. **The web app's host sends on what other servers ask it.** `web-shell`
   answers `/.well-known/webfinger`, `/.well-known/host-meta` and
   `/.well-known/nodeinfo` with a redirect to the same path on the API
   (`PUBLIC_API_URL`). Whoever hosts the web app some other way has to do the
   same; that is in `docs/web-shell.md`.
2. **The lab** (`make fedi_lab`, `docs/federation-lab.md`): https at
   `anahita.test`, `api.anahita.test` and `gts.test` on one machine, with a
   GoToSocial to talk to. Tried: from inside the network, GoToSocial and this
   installation's API each answer by name over https to a caller that trusts
   only the lab's authority, and an account made on GoToSocial is found by
   WebFinger.
3. **Not done here: the gateway's routes to `activitypub-service`** (`/ap/`,
   `/inbox`, `/.well-known/webfinger` on the API). nginx will not start with
   a route to a service that does not exist, so they are added with the
   service, first thing in row 25.
4. **Nothing to fix in `k8s/99-ingress.yml`:** item 9 replaced it with the
   overlays' own ingress, which has TLS from cert-manager.

**0.5, what comes from another server.** The graph's part.

1. **`nodes.uri` and `nodes.origin_domain`** (migration
   `20261026000001_node_remote.sql`, and the same in the other two places).
   A node with a `uri` came from elsewhere; one without was made here.
2. **Two types of person,** `node.actor.activitypub-service.person.v1` and
   `node.actor.atproto-service.person.v1`. A note from elsewhere is an
   ordinary note.
3. **`UpsertRemote` and `ReadByURI`** in the graph and in
   `anahita-libs/data/services`. One call for a person or a note, not the two
   the plan named: what differs between them is what is refused, and that is
   decided in one place.
4. **What the graph refuses, whatever the caller sends** (`nodes_remote.go`,
   each with a test): anything but a person of another server or a note; a
   note on the profile of somebody here, or by them; an address that is one
   of this installation's own, or not https or `at://`; a name that could be
   a username here; and, for something already known, any change to what kind
   of thing it is or whose it is. The services that will call this read the
   internet, so none of it is left to them.
5. **Who is counted.** Everything that asks for people by their type leaves
   people elsewhere out without being told. Two places asked for "an actor
   that is not a person" or "any post", and were told: the server's count of
   posts in NodeInfo, and the count of groups before making everything
   private. Search finds people elsewhere who are kept here, which is meant.
6. **Not built here: `federation_actors`, `federation_edges`, `actor_keys`.**
   The plan's own table of what each service owns gives them to
   `activitypub-service` and `atproto-service`, so they are made with those.
7. **A name already held.** If somebody elsewhere takes a handle that another
   kept person still has here, the second is refused
   (`ErrRemoteAlias`). The protocol service has to bring the first up to date
   and try again; noted for phase 1.

**0.6, the text of a post.** `anahita-libs/federation`:

1. **`ToHTML`**: a post's Markdown as the HTML other servers are sent
   (goldmark, with the same GitHub flavour the web app reads), the people and
   hashtags it names made into links marked up as Mastodon marks them, and
   listed beside the text for the protocol to carry. Who a name is, is asked
   of the caller; somebody who cannot be found is left as written.
2. **`ToMarkdown`**: the HTML of a post that arrived, as the Markdown a post
   here is kept as (html-to-markdown).
3. **Both pass through one short list of what a post may be made of**
   (bluemonday): paragraphs, emphasis, quotations, lists, code, headings and
   links to the web. No pictures, which travel beside the text; nothing that
   runs or styles. HTML typed into a post is not passed on as HTML.
4. **`entities.ParseMentions` understands `@user@host`.** This was a fault
   already, with or without federation: `@alice@mastodon.social` was read as
   `@alice`, so whoever is called alice here was told they had been
   mentioned. Somebody named on another server is now nobody here, unless the
   host is this installation's own. The web app's filter was made to agree:
   it also made a link of the end of an email address.
5. **The libraries were added at versions that leave the rest of the module
   alone** (html-to-markdown 2.3.3, goldmark 1.7.13, bluemonday 1.0.27). The
   newest of each asked for a newer Go and newer `golang.org/x` modules than
   the services are built with. `go mod tidy` is not run on `anahita-libs`:
   it upgrades what it has no reason to.

### Phase 1, AT Protocol, part 1: reading Bluesky, 2026-10-12

**The service.** `atproto-service` (port 8106), with the gateway's route
`/atproto/`, the compose entry, the Kubernetes manifest and the Makefile
targets; tables `atproto_actors` and `atproto_cursor` (migration
`20261105000001_atproto.sql`); the section "Reading Bluesky" in
`docs/federation.md`.

**What it does.** Looks an account up through Bluesky's public reader
(`app.bsky.actor.getProfile`) and keeps it as
`node.actor.atproto-service.person.v1`, with its avatar and banner copied
here. When somebody here follows it, reads its twenty most recent posts
(`app.bsky.feed.getAuthorFeed`), and from then on hears its posts from
Jetstream. One copy of the service listens, holding a lock in the database;
the time of the last thing dealt with is kept, so a listener that begins
again asks for what it missed. Posts taken away, profiles changed and
accounts closed are heard the same way.

**What both protocols now share.** Keeping pictures, cards for links and
the list of refused servers were in `activitypub-service` and were moved to
`anahita-libs/federation`, where this service uses the same code.
`actor-service` reads a handle with a dot in it as somebody on Bluesky.

**Decided while building, to be overruled if wrong:**

1. **The follow is an edge in the graph and nothing more.** There is no
   table of follows as ActivityPub has, since nobody is told and there is
   nothing to wait for.
2. **Everybody on Bluesky is kept as coming from `bsky.app`,** whichever
   server their account is on: it is where people read Bluesky, and where
   "View on" leads.
3. **It runs on a server for members only.** The rule that such a server does
   not federate is about what leaves, and nothing leaves here. An operator
   who wants none of it leaves the service out.
4. **Refusing `bsky.app` refuses the whole of Bluesky;** refusing a name
   refuses the handles under it.
5. **No part of this is somebody's choice to make in their settings:**
   following an account on Bluesky tells nobody anything.

**Left for later, each noticed while building:**

1. Replies, and reposts by the accounts followed, are not kept.
2. A video is not kept; a post with one leads to its page on Bluesky, and one
   that is only a video is kept as that line.
3. The listener's place moves only when something is heard. After days in
   which nobody followed posts, a listener that begins again asks from far
   back, and Jetstream takes a few minutes to play that through before
   what is new arrives.
4. Posts are dealt with one at a time, in order. With a great many accounts
   followed, a slow card for a link holds up the ones behind it; the
   listener then falls behind and catches up, and loses nothing.
5. More than ten thousand accounts followed are more than one connection
   may ask for: the rest are not heard.
6. The list of refused servers is edited through `activitypub-service`
   only (see "For row 26" above); this service reads it.
7. What is stored of a closed account's posts' pictures is not removed, as
   for ActivityPub.
8. `FEDERATION_PROTOCOLS` says nothing of this, rightly: NodeInfo's
   `protocols` is what the installation speaks, and it does not yet speak
   this one.

**Put right the same day: a Jetstream that kept posts back.** The first
post written on Bluesky to try this did not arrive. Bluesky had it; the one
Jetstream the service listened to (`jetstream2.us-east`) did not pass it
on, though it answered and stayed connected, and its three siblings each
had the post. The listener now takes turns across all four, ten minutes
each, and each turn begins three turns back when nothing was heard, so
what one keeps back is heard from the next. The post arrived eight seconds
after the service was started again with this. `ATPROTO_JETSTREAM_URL`
takes several addresses, with commas between.

**Added the same day, asked for by the user ("So, read only main posts?
Nothing else?"): replies and reposts coming in.** A reply by somebody
followed is kept under what it answers, when that is kept here; the first
reading of somebody's posts takes their answers to themselves too
(`posts_and_author_threads`). A repost by somebody followed is kept as
their repost, with what was reposted read from Bluesky
(`app.bsky.feed.getPosts`) together with whoever wrote it; table
`atproto_reposts` (migration `20261106000001`) remembers which post each
repost was of, for when it is taken back. Still not read: likes, counts,
replies by people nobody here follows, videos.

### AT Protocol, two ways by a connected account, 2026-10-12

**Decided by the user on 2026-10-12, in place of waiting for a domain:**
asked whose account somebody here should act as on Bluesky, they chose
"link existing account": each person connects the Bluesky account they
already have, and what they do here goes out as it. Running a PDS and
giving everybody a handle under the installation's domain (part 2 as first
planned) is not what is being built now; it remains the way for people
who have no Bluesky account, if it is wanted later.

**Built.** Connecting an account with a handle and an app password
(`/atproto/settings`; the password exchanged for tokens at the account's
own server and not kept, the long token kept encrypted); likes, reposts
and replies to what came from Bluesky written there as the account, from a
queue (`atproto_writes`), and taken back when they are taken back here;
what was written remembered (`atproto_sent`) so that it is not kept again
when Bluesky tells of it. Migration `20261107000001`. In the web app, a
Bluesky card in a person's settings under Privacy, and the note under a
reply that says it stays here is shown only to somebody who has not
connected.

**Not tried against Bluesky itself:** connecting needs the user's own app
password. Everything up to the account's server is covered by tests with
that server stood in for.

**Next, in this order:**

1. Reading what people on Bluesky do to what was written from here: their
   replies, likes and reposts, by asking as the connected account
   (`app.bsky.notification.listNotifications`), since Jetstream is only
   asked about the accounts followed.
2. A person's own public notes going to Bluesky, as their choice, with
   pictures.
3. Telling Bluesky of a follow, for somebody connected.
4. OAuth in place of app passwords, when the installation has a public
   address to be a client at.

**Built after that, the same day, in the order agreed:** a person's own
public notes and photo posts going out, with pictures and the card of a
link (`uploadBlob`; a megabyte each, made smaller or written again as
JPEG); a follow told to Bluesky, only when the account does not follow
already, and only what was written from here taken back; and what people
on Bluesky do to what was written from here read back once a minute
(`listNotifications`; `atproto_accounts.notified_at`, migration
`20261108000001`). A connected account is no longer also kept as somebody
of another server. Fixed on the way: a like taken back before it reached
Bluesky was written afterwards.

**Tried against Bluesky itself by the user:** connecting, a note going
out, a reply. **Not yet:** a photo post, a card's picture, a follow, and
what comes back.

**Still to do:** the person's own posts made on Bluesky coming in as
theirs; videos either way; an import of the accounts already followed on
Bluesky; OAuth in place of app passwords.

**And the person's own posts made on Bluesky coming in as theirs**
(`own.go`): the listener also asks for the connected accounts; a post of
one is made here through the graph as the person's own, marked in its meta
(`bluesky`) so that whoever hears it was made does not send it back, and
remembered in `atproto_sent` like what is written from here. Not their
replies yet, nor what they posted before connecting.

**2026-10-13, after a day of the user's own use.** A follow, three likes
and a repost made from here were each found among the records of the
user's Bluesky account, written within two seconds of being made here. The
listener had dropped its connection a number of times with "the connection
went quiet": it asked the connection whether it was there from inside the
loop that takes what is heard, and while it waited for the answer nothing
was taken, so the reader that would have read the answer stood still. The
asking is now done beside the loop. Following here whoever is followed on
Bluesky now takes a number (25 unless said, 500 at most) and can be asked
about first (`GET /atproto/settings/import-follows`).

**What is taken back on Bluesky, 2026-10-13.** The user had an account
like and repost two posts that went out from here, and then undo both;
they stayed here. An account is not told of an undoing. The service now
asks Bluesky's reader, every five minutes, who likes and has reposted each
such post (`getLikes`, `getRepostedBy`), whether each answer kept is still
there (`getPosts`) and whether each follower still follows
(`getRelationships`), and removes what is no longer so (`verify.go`,
`data/repositories/kept.go`). No table was added: what is kept is read
from the graph, and what is so now is read from Bluesky.

