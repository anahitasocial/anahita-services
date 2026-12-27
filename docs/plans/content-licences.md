# Licences on posts (roadmap row 71)

*Roadmap item 19, planned on 2026-09-28, kept for later on 2026-10-04, and
planned again on 2026-12-06 with ActivityPub's specifications and Flickr as
its references (in our words: "Flickr has been using their CC since the
beginning of CC. They are a good example"). Not scheduled. See the
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md).*

Whoever posts says what others may do with it: all rights reserved, a
Creative Commons licence, or public domain. The licence is shown on the
post, travels with it to other servers, and can be searched by.

## Status

| # | What | Status |
| --- | --- | --- |
| 1 | The catalogue, a licence on every post, the defaults, the attribution line | ⬜ |
| 2 | Licences on other servers, both ways | ⬜ |
| 3 | Searching by licence | ⬜ |
| 4 | The web app | ⬜ |
| 5 | The docs and the changelogs | ⬜ |

## Contents

1. [What there is](#what-there-is)
2. [The references](#the-references)
3. [Settled](#settled)
4. [Design](#design)
5. [Phases](#phases)
6. [How it would be checked](#how-it-would-be-checked)
7. [Documentation](#documentation)

## What there is

1. **No licences.** A post says nothing of what others may do with it.
2. **Downloading is built** (row 17 of the first plan,
   [Permissions](../permissions.md#downloading-photos-and-videos)): each
   post says whether what it holds may be downloaded (`allow_download`),
   no until its author says yes, with a default for each profile. The first
   plan's download endpoint is not needed.
3. **Why it was kept for later** (2026-10-04): the licence would not reach
   Mastodon or Bluesky. Since then FEP-6757 has been written, photo-sharing
   servers on the fediverse send and read it, and the posts that are works in themselves (photos
   with several pictures, videos, sounds) are built.

## The references

### ActivityPub: FEP-6757

[FEP-6757](https://codeberg.org/fediverse/fep/src/branch/main/fep/6757/fep-6757.md),
"Content License Metadata in ActivityPub", by Evan Prodromou, received on
2026-10-02, a draft. Read on 2026-12-06.

1. **`license`** on a post (`Note`, `Article`, `Image`, `Video`, `Audio`),
   Dublin Core's term (`http://purl.org/dc/terms/license`), its value the
   licence's address. Several values are licences to choose from.
2. **`preferredLicense`** on a profile: the licence its new posts take.
3. **Addresses, never names:** Creative Commons' canonical ones
   (`https://creativecommons.org/licenses/by/4.0/`, not the deed in a
   language or the legal code); CC0's and the Public Domain Mark's; and
   rightsstatements.org's for the rest, `https://rightsstatements.org/vocab/InC/1.0/`
   ("In copyright") standing for all rights reserved.
4. Photo-sharing servers send and read both (October 2026), on each picture and on
   the post; it reads an address with or without its last `/`. Mastodon
   passes over them. Bluesky has no field for one.

### Flickr

Using Creative Commons since it began, and a good example. Its
help page, "Copyright Licenses on Flickr", as we gave it on
2026-12-06:

1. **Standard:** All Rights Reserved, Public Domain Work, and CC0 (Public
   Domain Dedication).
2. **Creative Commons 4.0,** all six: BY, BY-SA, BY-ND, BY-NC, BY-NC-SA and
   BY-NC-ND. New uploads default to 4.0, and an account whose default was a
   2.0 licence was moved to the matching 4.0; photos already under 2.0 stay
   so until their owner changes them, and 2.0 is no longer offered.
3. **Special, on request:** United States Government Work, and No Known
   Copyright Restrictions for institutions in Flickr Commons. Flickr sets
   one up for an account, which then uploads under that one alone; for
   simply giving a work away, it points to Public Domain or CC0 instead.
4. **A default for future uploads,** and the licences of photos already
   up changed from one's settings.
5. **Where it shows:** on each photo's page, with a question mark beside it
   that says what the licence means.

Flickr also lets photos be searched by licence (from what is known of
Flickr, not from that page).

## Settled

On 2026-09-28, and still so:

1. **A field on posts, not a service of its own.**
2. **Every kind of post:** notes, articles, topics, photos, videos,
   sounds, and the collections of row 66.
3. **A catalogue in a file** the server can change, with the server's
   default (`DEFAULT_CONTENT_LICENSE`, all rights reserved unless set).
4. **The default is resolved** from the composer's choice, then the
   profile it is posted on, then its author's, then the server's.
5. **Changing a licence later is allowed,** with the warning that a
   Creative Commons licence cannot be taken back from copies already made.
6. **An attribution line made by the server**, to copy.

On 2026-12-06, proposed here for us to read:

7. **The catalogue is Flickr's,** in this order:

   | Key | Shown as | Address |
   | --- | --- | --- |
   | `arr` | All rights reserved | `https://rightsstatements.org/vocab/InC/1.0/` |
   | `by` | CC BY 4.0 | `https://creativecommons.org/licenses/by/4.0/` |
   | `by-sa` | CC BY-SA 4.0 | `https://creativecommons.org/licenses/by-sa/4.0/` |
   | `by-nd` | CC BY-ND 4.0 | `https://creativecommons.org/licenses/by-nd/4.0/` |
   | `by-nc` | CC BY-NC 4.0 | `https://creativecommons.org/licenses/by-nc/4.0/` |
   | `by-nc-sa` | CC BY-NC-SA 4.0 | `https://creativecommons.org/licenses/by-nc-sa/4.0/` |
   | `by-nc-nd` | CC BY-NC-ND 4.0 | `https://creativecommons.org/licenses/by-nc-nd/4.0/` |
   | `cc0` | CC0, public domain dedication | `https://creativecommons.org/publicdomain/zero/1.0/` |
   | `pdm` | Public domain | `https://creativecommons.org/publicdomain/mark/1.0/` |
   | `nkc` | No known copyright restrictions | `https://rightsstatements.org/vocab/NKC/1.0/` |
   | `us-gov` | United States Government work | `https://rightsstatements.org/vocab/NoC-US/1.0/` |

   Public domain (the Public Domain Mark, Flickr's Public Domain Work) is
   for a work already out of copyright: an old photograph of the Titanic
   in a timeline. The last two are Flickr's special licences: in the file,
   off unless the server turns them on, and then, as on Flickr, set for a
   profile by an administrator, which posts under it alone. A library's,
   a museum's or an archive's channel, say. The rest choose from the
   others.
8. **On the fediverse by FEP-6757:** `license` on each post and on each
   picture, video and sound it holds, and `preferredLicense` on a profile
   whose default is not all rights reserved, as photo-sharing servers omit it then.
   Addresses as in the table. A post from elsewhere keeps the `license` it
   comes with, shown as ours when it is one of ours, and as its address
   otherwise (an older Creative Commons licence, say).
9. **Bluesky:** nothing; the post's page here, which its card links to,
   shows the licence.
10. **A licence that lets others share** (every one but `arr`) allows
    downloading as well, since what may be shared must be had: choosing
    one turns `allow_download` on, and the switch is offered again only
    for `arr`.
11. **Searching by licence** (`license=` in search, and "Can be reused"
    in the web app's search, meaning any licence but `arr`).
12. **Changing many at once,** as Flickr does: a profile's licence put on
    all its posts, or on all its photos, from its settings, after asking.

## Design

### The catalogue

`license-defaults/licenses.json`, as the other catalogues are kept
(`feed-defaults`): built into the images at `/app/defaults`, replaceable
by mounting another, read by `anahita-libs/licenses`. Each entry: `key`,
`url`, a label in each base language, `enabled`, and what it allows
(`allows_sharing`, `allows_commercial`, `allows_derivatives`,
`requires_attribution`, `share_alike`). A key a server took out still
shows on the posts that have it, and cannot be chosen.

### Kept

| Where | What |
| --- | --- |
| `nodes.license` | The post's key, `varchar(32)`; empty on posts made before this, read as `arr` |
| `nodes.license_changed_at` | When it was last changed |
| A profile's `default_license` | Beside its download default: a person's, a group's, a channel's, an event's |
| A profile's `special_license` | `nkc` or `us-gov`, set by an administrator; its posts then take that one alone |
| A post from elsewhere | Its `license` address, as it came |

### The API

1. Making and editing a post take `license`, checked against the
   catalogue.
2. A post is sent with `license: { key, label, url, allows_… }` and
   `attribution`: `"Sunset at Jericho Beach" by Ana
   (https://example.org/photos/123) is licensed under CC BY 4.0
   (https://creativecommons.org/licenses/by/4.0/)`, the post's title, or
   its first words.
3. `GET /licenses`, the catalogue as this server has it, public and kept
   in caches.
4. `PUT /profiles/:id/license` `{ default_license, apply: none | all | photos }`,
   by whoever may edit the profile.
5. `license=` on `GET /search/`, a key or `reusable`.

## Phases

1. **Licences here:** the catalogue and its loader, the columns and the
   migration, the defaults, the attribution line, `/licenses`, changing
   many at once, `allow_download` following the licence. text-service,
   photo-service, video-service, curation-service when there is one,
   actor-service.
2. **Other servers:** `license` and `preferredLicense` out, and kept when
   they come in. activitypub-service.
3. **Search** by licence.
4. **The web app:** the licence among the composer's choices, beside the
   audience, as its default says; on a post, its licence with a question
   mark beside it that says in a line what it means, as Flickr has it, and
   leads to the licence's own page; with Copy attribution beside Download when it allows
   sharing; the profile's default and Apply to all in its settings; the
   warning when a licence is changed; Can be reused in search; the labels
   in every base language.
5. **The docs.**

About three sessions: one and a half for the services, one and a half for
the web app.

## How it would be checked

1. A post made with no choice takes the profile's default, then its
   author's, then the server's; a choice overrides them.
2. Choosing a Creative Commons licence turns downloading on; `arr` leaves
   it as it was.
3. A followers-only CC0 photo is not downloaded by a stranger.
4. A post goes to a photo-sharing server with `license` on it and on each picture, and is
   shown there with its licence; a profile with a default sends
   `preferredLicense`. A post from a photo-sharing server keeps its licence here.
5. `nkc` and `us-gov` are not offered until the server turns them on, and
   then only to a profile an administrator set one for, which can post
   under no other; a licence taken out of the file still shows on the
   posts that have it.
6. Search with `license=reusable` finds no `arr` post.
7. Apply to all changes every post of the profile, and only after asking.

## Documentation

1. anahita-services: `docs/configuration.md` (the catalogue and
   `DEFAULT_CONTENT_LICENSE`), `docs/permissions.md` (downloading and
   licences), `docs/federation.md` (FEP-6757), `docs/search.md`, the API
   reference, `CHANGELOG.md`.
2. anahita-web: `docs/architecture.md` (the picker, the mark, Copy
   attribution), `CHANGELOG.md`.
