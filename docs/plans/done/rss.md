# RSS feeds (roadmap row 186)

Asked for by the user on 2026-11-29: "Will it make sense to add an RSS
feed of our browse views?" Mastodon has one for every profile
(`/@ana.rss`) and for every hashtag (`/tags/climate.rss`); Bluesky has one
for every profile. A reader is how many people follow a blog, a newsroom
or a library without an account anywhere, and RSS needs no consent beyond
what a visitor may already read.

## Contents

1. [What has a feed](#what-has-a-feed)
2. [What is in it](#what-is-in-it)
3. [How it is served](#how-it-is-served)
4. [Left out](#left-out)
5. [Phases](#phases)
6. [Documentation](#documentation)
7. [Status](#status)

## What has a feed

| What | Address | Posts |
| --- | --- | --- |
| A profile: a person, a group, an event, a channel | `/@ana.rss` | Its own posts, not its replies to others |
| A hashtag | `/hashtags/climate.rss` | Public posts with it, newest first, where its page puts the most relevant first |
| A location | `/locations/12.rss` | Public posts tagged with it, newest first |
| A custom feed, shared | `/feeds/12-arts-design.rss` | What the feed shows a visitor, in its own order |

A profile from elsewhere (one on the fediverse or Bluesky, cached here) has
none: its own server offers one.

## What is in it

1. RSS 2.0, the newest 20 posts, as a visitor sees them, by the same
   audiences as everywhere else ([privacy](../../privacy.md)): a reader is
   never signed in, so `public` is in a feed and `registered` is not (the
   user, 2026-11-29).
   1. **A post:** only those whose audience is `public`. One for
      `registered`, followers or anybody narrower is left out, as it is
      for a visitor on its page.
   2. **A profile:** a feed only while the profile itself is `public`. A
      profile made `registered` answers 404 at its `.rss`, and its
      `<link rel="alternate">` goes.
   3. **A site:** none on a members-only site (`SITE_READ_ACCESS` of
      `registered`).
2. Each item: a title from the post's title, or its opening for a note;
   its words as HTML; its first picture, video or sound as an
   `<enclosure>`; its address, its date, and its author for a list of
   several.
3. The channel: the profile's, hashtag's, location's or feed's name and
   description, its address, and its picture.
4. Nothing counted: no reader is tracked, and no number of subscribers is
   kept (product principle 3).

## How it is served

By web-shell, which already reads a profile, a post and a feed as a
visitor to describe them to link previews, through the graph. It gets a
list of posts for each kind, an RSS template beside the HTML one, and a
`<link rel="alternate" type="application/rss+xml">` in the head of each
page that has a feed, which is how readers and browsers find one. Cached
for 15 minutes (`Cache-Control`). The web app shows no RSS button, as
Mastodon and Bluesky show none: the address is found from the page.

## Left out

1. Directory lists (People, Groups, Hashtags, Locations): they are lists
   of profiles, not of posts, and nobody reads them in a reader.
2. A post's replies: a conversation, followed in the app or on the
   fediverse.
3. Atom and JSON Feed: RSS 2.0 alone is read by every reader.

A profile that asked search engines not to index it (Settings › Privacy,
`search_engines`) still has a feed (the user, 2026-11-29): a reader is not
a search engine, and what is in it is public.

## Phases

1. **Profiles:** the template, the list of a profile's own posts, the
   `<link rel="alternate">` on its page. About half a session.
2. **Hashtags, locations and custom feeds:** a list for each; a custom
   feed's through feed-service, as a visitor, shared feeds only. About
   half a session to a session.

## Documentation

1. `docs/web-shell.md`: the addresses and what is in a feed.
2. `docs/profiles.md`, `docs/hashtags.md` (hashtags and locations) and
   `docs/feeds.md`: a line each that it has a feed.
3. anahita-web's `docs/architecture.md` where it says what web-shell
   serves, and both changelogs.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. Profiles | ✅ | 2026-11-30: `/@ana.rss`, `web-shell/shell/rss.go`, the `<link rel="alternate">` in a profile's page |
| 2. Hashtags, locations and custom feeds | ✅ | 2026-11-30: each read as a custom feed of one hashtag or one location, or as the shared feed itself, as a visitor; a location's page given its name too |

Planned 2026-11-29, done 2026-11-30. The documentation is
[Web shell](../../web-shell.md#rss-feeds).
