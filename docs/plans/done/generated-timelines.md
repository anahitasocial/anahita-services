# Auto-generated timelines (roadmap row 203)

*Raised by the user on 2026-12-08 as a way to make a timeline, and built on
2026-12-09. Recording, phase 2, row 206, built on 2026-12-15.
See anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md).*

## Why

A timeline (row 66) is made one post at a time, with Add to collection.
What happened over a few hours or days (a conference, a story as it
unfolded, a class's field trip) is many posts by many people, found the
way a custom feed finds them. An auto-generated timeline gathers them at
once: what was posted, matching a feed's terms, between two moments.

## Decided by the user

1. **A way to make a timeline,** from a custom feed's terms and a start and
   an end (2026-12-08).
2. **The terms must be tight,** or the timeline is too busy (2026-12-08).
3. **Called an auto-generated timeline,** not Happening, which sounds like
   a product's or a website's name (2026-12-09).
4. **One source of truth for the terms:** what a feed may ask for and what
   a timeline may gather are one and the same, so that refining one
   refines both (2026-12-09).
5. **Add timeline:** the Drafts card's header goes; a profile's Timelines
   tab begins with one button, **Add timeline**, and its dialog asks for a
   title, who can see it, and **Auto-generate**, which, ticked, asks for
   the terms and the times. Hashtags and locations to begin with, any of
   them matching, and kinds of post (2026-12-09).
6. **Collections are made empty:** Add collection, the same button and
   dialog, without Auto-generate (2026-12-09).
7. **Drafts are in the list,** first, each card with its Draft chip, for
   their maker alone (2026-12-09).
8. **Recording later, as a scheduled job,** not a listener on every post:
   it gathers again every hour or every 24 hours, as the server's
   administrators allow, and stops by itself after a limit, a number of
   runs or a duration under a constant (3 days, 10 days, a conference's
   length) (2026-12-09).
9. **Administrators allow, the maker picks:** the server's settings say
   which of hourly and daily may be chosen, and the timeline's maker picks
   one; the end is at most 10 days ahead unless the settings say otherwise,
   set in the Kubernetes configuration (`k8s/base/config.env`), not in the
   app (2026-12-15).

## How it works

1. **The terms are a feed's definition,** sent as `generate.definition`
   and read by `feeds.Parse`, under the feeds' rules and limits. In the web
   app, the fields are the feed form's own (`TermsFields.jsx`: kinds of
   post, hashtags, locations), and the definition is made by
   `utils/customFeeds`.
2. **Read as a feed is,** by graph-grpc-service's custom feed query, as
   the maker may see the posts, a page at a time from the end back to the
   start. No new query: the feed's `before` cursor is the end.
3. **At most 100 posts,** a timeline's limit; past it, nothing is made,
   and the terms are to be narrowed. The dialog counts them first, as the
   terms change.
4. **A draft,** each post at the minute it was posted, with no caption,
   newest first, what happened last on top (the user, 2026-12-09).
   Its authors are told on Publish, as for any draft.
5. **Never wider than a reader's view:** a published timeline shows each
   post only to whoever could see it anyway, as every timeline does.

The reference is [Auto-generated timelines](../../collections.md#auto-generated-timelines).

## Still open

1. More of a feed's terms in the dialog (profiles, keywords, an area), now
   that the fields are shared.
2. Bluesky's posts, which the server has only when somebody here follows
   their authors.

## Phases

1. Gathering, Add timeline's Auto-generate, drafts in the list.
2. Recording: a scheduled job that gathers again until its limit.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. Gathering, Add timeline, drafts in the list | ✅ | 2026-12-09: `generate` on `POST /timelines/:owner_id/`, `POST /timelines/generate/preview`; in the web app, Add timeline and Add collection, Auto-generate, the feed form's fields shared, drafts first in the list with their chip |
| 2. Recording, as a scheduled job | ✅ | Row 206, 2026-12-15: `every` on `generate`, `GET /timelines/recording`, `GET` and `DELETE /timelines/:id/recording`, gathered each minute by one copy of curation-service from `curation_recordings`, its terms seen by the maker alone; in the web app, Gather in Add timeline and Recording on the timeline's page; decisions 8 and 9 |
