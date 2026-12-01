# Podcasts (roadmap row 191)

*Asked about by the user on 2026-12-01, after a sound posted on banu.io
played from its profile's RSS feed in a reader: "does that mean I can
start a podcast now?" Brainstormed the same day; what a podcast is, a
channel or a kind of profile of its own, is to be decided. Not begun. See
anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order.*

## Contents

1. [Why](#why)
2. [What there is](#what-there-is)
3. [To be decided](#to-be-decided)
4. [Proposed](#proposed)
5. [Left for later](#left-for-later)
6. [Phases](#phases)
7. [Documentation](#documentation)
8. [Status](#status)

## Why

A profile's sounds can be followed in a podcast app today, by its feed's
address, `/@ana.rss`. A podcast needs more: to be listed in Apple
Podcasts' and Spotify's directories, which ask a feed for tags it does not
have; every episode, not the newest 20; and a show of its own, not a
person's notes and photos with its sounds among them.

## What there is

1. **The sound:** AAC at 128 kbit/s in an M4A, at -16 LUFS, the loudness
   podcasts are made at; a cover for each; up to an hour,
   `AUDIO_MAX_SECONDS` ([Audio posts](../audio.md)).
2. **RSS feeds** of a profile's newest 20 public posts, each sound as an
   `<enclosure>` and `<media:content>`
   ([Web shell](../web-shell.md#rss-feeds)).
3. **Channels:** an organisation or a project posting as itself, looked
   after by its admins, on the fediverse and Bluesky as any profile is
   ([Channels](../channels.md)).

## To be decided

**What a podcast is** (the user, 2026-12-01: "we'll decide later. Right
now we're just brainstorming"):

| Way | What it is | About |
| --- | --- | --- |
| A channel with a podcast switch | A channel's settings gain "This channel is a podcast"; everything a channel has comes with it. Seen as a channel | 1½ sessions |
| A channel, shown as a podcast | The same underneath, with a Podcasts page and menu entry, its own icon and a Podcast section in its settings | 2 sessions |
| A kind of profile of its own | A podcast, as an event is one, in actor-service with a table of its details: `/podcasts/…`, its own page, settings, list, and kind of actor on the fediverse. Every service that knows the kinds of profile learns a fifth: the graph and permissions, search, federation, downloads and purging, administration, the web app's pages and menu, and its name in five languages | 3 to 4 sessions |

Castopod, the fediverse's own podcast software, makes each show an actor
of its own. Claude suggested the middle way.

## Proposed

Claude's, on 2026-12-01, for the user to confirm when it is begun,
written for a channel; the same for a kind of profile of its own, but
for where it is kept and shown.

1. **A switch in a channel's settings, "This channel is a podcast",** and
   once on, the show's details: a category (Apple's list), explicit or
   not, the owner's email (which Apple writes to, to confirm the show is
   theirs; kept out of every page but the feed), an author's name, and a
   language. Its profile photo is the show's picture, with a word when it
   is smaller than Apple's 1400 pixels.
2. **Its feed is the podcast,** at the same address, `/@show.rss`: its
   sounds alone, every episode, newest first, with the `itunes:` tags Apple
   Podcasts and Spotify read (`itunes:image`, `itunes:category`,
   `itunes:explicit`, `itunes:owner`, `itunes:author`, `itunes:duration`
   for each episode, `itunes:type`), and its language.
3. **An episode is a sound posted on the channel,** by its admins, as any
   is: its title, its words as the show notes, its cover as the episode's
   picture (`itunes:image` on the item). It goes to the fediverse and to
   Bluesky as a sound does, a video there.
4. **Longer episodes:** a word in the docs that a server hosting podcasts
   raises `AUDIO_MAX_SECONDS`, an hour unless set, and `AUDIO_MAX_BYTES`.
5. **Found:** a channel that is a podcast says so on its page, beside its
   feed's address to copy, which a podcast app is given.

## Left for later

1. Chapters and transcripts, Podcasting 2.0's `podcast:chapters` and
   `podcast:transcript`.
2. A Podcasts filter in the Channels list, and on Explore.
3. A person's own podcast, without a channel.

## Phases

1. **The podcast feed:** the channel's switch and its details kept,
   `itunes:` tags, every episode, each episode's length, in web-shell and
   actor-service. About a session.
2. **The settings and the page:** the channel's Podcast settings in the
   web app, the word on its page with its feed's address, the docs. About
   half a session.

## Documentation

1. `docs/channels.md`: a channel that is a podcast.
2. `docs/web-shell.md`: what a podcast's feed holds.
3. `docs/audio.md` and `docs/configuration.md`: longer episodes.
4. `docs/features.md`: Podcast feeds.
5. anahita-web: the channel's settings, and both changelogs.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. The podcast feed | ⬜ | |
| 2. The settings and the page | ⬜ | |

Planned 2026-12-01.
