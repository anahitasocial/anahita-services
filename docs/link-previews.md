# Link previews

Stays on this server.

A note that has a link in it can carry a card for that link: the page's
title, a line about it, the site it is on and a picture. The card is made
when the note is written and is kept with it, so it reads the same later
even when the page it points to has changed or gone.

Its routes are in the API reference: [link-preview-service](api/index.html#link-preview-service).

## Contents

1. [Two halves](#two-halves)
2. [Fetching a page safely](#fetching-a-page-safely)
3. [What is read from the page](#what-is-read-from-the-page)
4. [The picture](#the-picture)
5. [How long a preview is kept](#how-long-a-preview-is-kept)
6. [Endpoints](#endpoints)
7. [The card on a note](#the-card-on-a-note)
8. [Cards in long writing](#cards-in-long-writing)
9. [Running it, and not running it](#running-it-and-not-running-it)
10. [Where the code is](#where-the-code-is)
11. [What is not built](#what-is-not-built)

## Two halves

| Part | Where | What it does |
| --- | --- | --- |
| `link-preview-service` | port 8101, `/link-previews` | Fetches a page from the internet, reads its title and picture, and keeps the result in Valkey |
| `anahita-libs/linkpreviews` | a package | The preview itself, the Valkey store, how an address is normalised, and how a card is written into and read out of a note's `meta` |
| `text-service` | `POST` and `PATCH /notes` | Copies a kept preview onto the note |

Only `link-preview-service` connects to addresses people type. It is a
service of its own for that reason: it has no database access, and what it
may connect to is decided in one file, `fetch/safe.go`.

`text-service` never fetches anything and never takes a title or a picture
from the client. It is given an address, looks it up in the store, and
copies what `link-preview-service` put there. A client cannot write a card
that says something the page did not.

## Fetching a page safely

The address comes from a person, so it is treated as hostile.

1. `http` and `https` only, on ports 80 and 443 only.
2. The name is resolved, and the connection is refused when the address it
   is about to be made to is private, loopback, link-local, multicast,
   unspecified, carrier-grade NAT, or a cloud metadata address. The check is
   on the dialer (`Control`), so it is made on the address actually
   connected to: a name that resolves to something else the second time
   gains nothing.
3. The same check runs again for every redirect. At most 3 are followed.
4. No proxy from the environment is used.
5. It says it is `Anahita/1.0` and no more. Naming the installation's address
   as well, as a crawler usually does, gets the connection dropped by some
   large sites' edges.
6. 5 seconds for the whole request.
7. At most 1 MB of a page is read, and only `text/html`.
8. At most 5 MB of a picture is read.

## What is read from the page

In this order, the first that is there: Open Graph (`og:title`,
`og:description`, `og:image`, `og:site_name`), then `twitter:` tags, then
`<title>` and `<meta name="description">`. Reading stops at the end of
`<head>`.

A link to YouTube is asked of YouTube's oEmbed address first
(`https://www.youtube.com/oembed`), for the video's title, its channel, as
the description, and its picture. YouTube gives a server a page with nothing
of the video in it, so the page is read only when oEmbed has no answer: a
channel's page, or a video that has gone.

A page with no title has no preview. Titles are cut to 200 characters and
descriptions to 300.

## The picture

The picture is fetched by the same fetcher, decoded, made no wider than
800 pixels and encoded again, a WebP or a GIF as a PNG (a GIF as its first
picture), then stored through `file-grpc-service` under
`assets/v1/link-preview-service/`, named by the SHA-256 of its bytes. What is stored is
always a picture this installation encoded itself.

A reader's browser asks this installation for the picture, never the site
the link points to, so reading a note tells that site nothing. It is sent
by `link-preview-service` itself, with no redirect to a signed address in
storage. Its name is the hash of what is in it, so a browser may keep it for
a year.

A preview whose picture could not be fetched or read is kept without one.
A picture that will not load in a reader's browser is left out of the card.

## How long a preview is kept

| What | Kept for |
| --- | --- |
| A preview with its picture | 7 days |
| A preview without one | 1 hour |
| That a page could not be read, or said nothing of itself | 1 hour |

All are in Valkey under the SHA-256 of the normalised address (lower-case
scheme and host, no fragment), so the same link pasted by two people is
fetched once. The card on a note is a copy and does not expire.

## Endpoints

| Method and path | Who | What |
| --- | --- | --- |
| `GET /link-previews?url=` | signed in | The preview: `url`, `title`, `description`, `site_name`, `image`. `204` when there is nothing to show, `400` when it is not an http or https address, `429` past 30 a minute |
| `GET /link-previews/image/:name` | anybody | The stored picture. `:name` is 64 hexadecimal characters and `.jpg`, `.png`, `.gif` or `.webp`; anything else is `404` |

`image` is a path under the API, `/link-previews/image/<name>`.

## The card on a note

`POST /notes/:owner_id/` and `PATCH /notes/:id` take `link_preview_url`. When that
address is in the note's body and a preview of it is in the store, the
preview is copied into the note's `meta` under `link_preview`. Sent empty,
or with an address that is not in the body, a new note has no card.

An edited note keeps the card it has for as long as its link is still in
the body, whatever is sent, and is given another only when the address sent
is another link's and has a preview in the store. With the link taken out
of the note, the card goes too, and `link_preview_remove` takes it off
while the link stays.

A reply with words alone is a note: `POST /notes/:id/replies` takes `link_preview_url` the
same way, and a reply is edited like any note.

Wherever the note is sent, it has `link_preview` with the same fields as
above. A repost carries the card of the note it reposts.

## Cards in long writing

An article or a topic can show several pages, each an address on a line of
its own (see [Embeds and citations](architecture.md#embeds-and-citations)).
The composer asks for a preview of each while it is written. When the post
is added or edited, text-service copies the previews it finds in the store
into the post's `meta` under `link_previews`, in the order the pages come,
at most 10. A card already kept for a page still in the text stays as it
was. A page with no preview in the store is shown as a link.

Wherever the article or topic is sent, it has `link_previews`: a list with
the same fields as a note's card.

## Running it, and not running it

`make link_preview` builds and starts it. It needs Valkey and
`file-grpc-service`, and has no settings of its own.

It is optional. Without it, asking for a preview fails, the composer shows
no card, and notes are written without one. Cards already on notes are
still shown; only their pictures need the service.

## Where the code is

| What | Where |
| --- | --- |
| Fetching a page safely | `link-preview-service/fetch/safe.go`, `fetch.go`, over `anahita-libs/safehttp`; tested in `fetch_test.go` |
| What is read from the page | `link-preview-service/fetch/parse.go`; YouTube, `oembed.go` |
| The picture, no wider than 800 pixels | `link-preview-service/fetch/fetch.go` (`Thumbnail`), `safe.go` (`ThumbnailWidth`), `link-preview-service/cmd/api/handlers/previews.go` (`keepPicture`, `Image`) |
| The endpoints | `link-preview-service/cmd/api/handlers/previews.go` |
| The preview, the Valkey store, how long it is kept, normalising an address | `anahita-libs/linkpreviews/linkpreviews.go` (`FreshFor`, `FailedFor`, `Key`, `Normalise`) |
| The card in a note's `meta` | `anahita-libs/linkpreviews/linkpreviews.go` (`IntoMeta`, `FromMeta`); `text-service/cmd/api/handlers/note.go` (`withLinkPreview`) |
| Cards in long writing | `text-service/cmd/api/handlers/embeds.go` (`withEmbeddedPages`); `SnapshotsIntoMeta` in `anahita-libs/linkpreviews` |

## What is not built

- oEmbed for any site but YouTube, and a favicon for a page with no picture.
- Cards on photo and video posts, and for any link in a note but the first.
- Blocking previews of chosen domains. The list of servers this server refuses
  for federation is not consulted.
