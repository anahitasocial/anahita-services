# Lists of profiles (roadmap row 189)

*Raised on 2026-11-30, for later: "we do need lists for
organizing our followers especially when we are following a lot of
profiles." Kept for later the same day. Not scheduled. See anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md).*

## Why

A custom feed names at most 100 profiles (`feeds.MaxActors`), since each
makes its query cost more. Somebody following a few thousand wants lists of
hundreds. A list is a set of profiles, cheap at a few thousand; a feed is a
query. The two together: a list as a feed's source.

## Decided by us

On 2026-11-30:

1. **Lists, beside feeds:** for organising who one follows, of hundreds of
   profiles, which feeds are not made for.
2. **Shared as feeds are,** and **block lists** shared too.
3. **Shared across Anahita servers and AT Protocol** (the Atmosphere),
   whatever the fediverse does: "If fediverse doesn't do that, then too bad
   for them."
4. **Later,** not now.

On 2026-12-29, thinking through how people outside could follow
Anahita's feeds, and how lists and feeds meet on the home page:

5. **Feeds and lists are nodes, never profiles.** A list is a set of
   profiles: who. A feed is a definition that filters posts, and may one
   day rank them: what. Neither owns a post; a post is on a profile only
   if that profile owns it or reposted it.
6. **Subscribed to, not followed.** Following is for profiles, and is a
   relationship: the profile knows, may approve, and is told on the
   fediverse. Subscribing to a feed or a list is reading it: nobody is
   told and nothing is sent, as with RSS, or with saving a feed on
   Bluesky.
7. **The home page:** Following, always first, then one mixed set of tabs,
   feeds and lists in the person's order, pinned from what they subscribe
   to. Subscribing and pinning are two things, as Bluesky has them: many
   subscriptions, a few tabs. A list's tab is the posts of its profiles,
   newest first; a list is also a feed's source.
8. **Both go to Bluesky, neither to the fediverse.** A feed goes out as an
   `app.bsky.feed.generator`, its posts answered by atproto-service, of the
   posts with an `at://` address; a list as below. ActivityPub has no type
   for either, and a profile made to boost a feed's matches would be a bot
   reposting strangers, which neither network welcomes. RSS serves the
   rest. If ActivityPub gains a type for feeds or lists, we take it up
   then.
9. **Channels stay as they are:** profiles that own their posts, which may
   repost by hand.

## Proposed

Claude Code's, on 2026-11-30, for when it is begun:

1. **A list is a node,** as a feed is, of a purpose: **curation**, to read,
   or **moderation**, to mute; its profiles are edges, up to about 5,000.
2. **Lists here:** added to from a profile's ⋮ and from one's followers and
   following; a list's page with its profiles and a Posts tab; a list as a
   custom feed's source (`sources.lists`); Mastodon's lists CSV, in and out
   (rows 124 and 142).
3. **Shared:** an audience as a feed's, found, copied, and subscribed to,
   changes and all.
4. **To and from AT Protocol:** a list goes out as `app.bsky.graph.list`
   with an `app.bsky.graph.listitem` for each profile, through its owner's
   connected Bluesky account, by a switch on each list, "Also on Bluesky",
   off unless chosen; only profiles with a DID are in it there (from
   Bluesky, and people here who connected Bluesky; bridged fediverse
   profiles later). A list from Bluesky or another Anahita is used here by
   its address, kept in step: a curation list as a feed's source, a
   moderation list to mute those on it, here alone. A large list goes out
   over hours: Bluesky takes about 1,600 new records an hour from one
   account.
5. **A moderation list mutes; it does not block:** a block may send `Block`
   to the other server, one for each profile on the list. Blocking stays
   one's own act. Somebody can report a list.
6. **Bluesky's starter packs,** a shared list with Follow all, after.

## Still open

1. Mute, not block, for a moderation list one subscribes to.
2. Whether people may see the shared moderation lists they are on.
3. A list's limits: how many profiles, how many lists.

## Phases

1. Lists here. About 2 sessions.
2. Shared. About 1.
3. AT Protocol, in and out, and moderation lists. About 2.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. Lists here | ⬜ | |
| 2. Shared | ⬜ | |
| 3. AT Protocol and moderation lists | ⬜ | |

Kept for later, 2026-11-30.
