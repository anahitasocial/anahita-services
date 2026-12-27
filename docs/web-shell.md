# The web shell

A link to a profile or a post, pasted into a post on the fediverse or Bluesky, into Slack
or a message, is shown with a title, a line of text and a picture. The site it
is pasted into gets those by fetching the page and reading the tags in its
`<head>`. It runs no JavaScript, and the web app is nothing but JavaScript:
every page of it is the same `index.html`, so every link looked the same.

`web-shell` is what sends the web app. For every page it sends that same
`index.html` with the page's own tags written in. Everybody gets the same
page: a browser starts the app from it, and a crawler reads the tags. Nobody
is told apart by what they say they are.

## Contents

1. [What it sends](#what-it-sends)
2. [Which pages are described](#which-pages-are-described)
3. [What is never described](#what-is-never-described)
4. [Search engines](#search-engines)
5. [Pictures](#pictures)
6. [A profile's link card](#a-profiles-link-card)
7. [A page's card](#a-pages-card)
8. [RSS feeds](#rss-feeds)
9. [What other servers ask this host](#what-other-servers-ask-this-host)
10. [Running it](#running-it)
11. [Settings](#settings)
12. [Not running it](#not-running-it)
13. [Where the code is](#where-the-code-is)
14. [What is not built](#what-is-not-built)

## What it sends

| Asked for | Sent |
| --- | --- |
| A file of the build (`/static/…`, `/manifest.json`, `/favicon.ico`, `/statics/…`) | The file. Those under `/static/` are named by their contents and may be kept for a year; the rest for an hour. Scripts and styles under `/static/` go compressed (gzip) to a browser that takes it, each compressed once and kept in memory (`shell/compress.go`) |
| A file under `/static/` that is not there | `404`, and not the app: a missing script answered with a page fails in a way nobody can read |
| `/_shell/image/<name>` | A redirect to a page's picture; see [Pictures](#pictures) |
| An address ending in `.rss`, `/@ana.rss` | An RSS feed; see [RSS feeds](#rss-feeds) |
| Anything else | `index.html` with the page's tags, kept by browsers for a minute at most |

The tags are `<title>`, `description`, `og:title`, `og:description`,
`og:type`, `og:site_name`, `og:url`, `og:image`, `og:image:alt`,
`twitter:card`, `<link rel="canonical">`, `robots` when search engines
are asked not to index the page ([Search engines](#search-engines)), and
`<link rel="alternate" type="application/rss+xml">` for a page with an RSS
feed ([RSS feeds](#rss-feeds)). Whatever the build had of these
is taken out first, so each is said once. Everything written is escaped: a
name or a post is somebody's text.

The server's own name and description, used for every page that has nothing
of its own to say, are read from the build's `index.html`, where
`REACT_APP_NAME` and `REACT_APP_DESCRIPTION` put them. They are not set
twice.

## Which pages are described

| Page | Title | Description | Picture |
| --- | --- | --- | --- |
| `/@<alias>` and its tabs: a person, a group, an event or a channel at its alias | Its name | Its bio, or what it says of itself | Its [link card](#a-profiles-link-card); for a profile from another server, its profile photo |
| `/people/<alias>` and its tabs | The person's name | Their bio | Their link card |
| `/groups/<id>`, `/events/<id>`, `/channels/<id>` and their tabs | Its name | What it says of itself | Its link card |
| `/photos/<id>` | The photo's title | Its text | The photo |
| `/videos/<id>` | The video's title | Its text | Its poster: for a GIF, its first picture |
| `/audio/<id>` | Its title | Its text | Its listening card, at the API |
| `/articles/<id>`, `/topics/<id>` | Its title | The start of its text | Its cover; without one, the first picture it shows (see [Pictures](#pictures)) |
| `/notes/<id>` | Its writer's name | The start of the note | The picture of the link it carries a card for; without one, its writer's profile photo |
| `/hashtags/<tag>`, and `/tags/<tag>`, the address other servers are given | `#tag` | The server's | Its [page's card](#a-pages-card) |
| `/locations/<id>` | Its name | What is said of it | Its page's card |
| `/feeds/<id>` and `/feeds/<id>-<name>`, a custom feed open to anybody, of a profile open to anybody (roadmap row 176) | Its name | What it is for | Its page's card |
| `/explore`, `/recommendations`, `/people`, `/groups`, `/events`, `/channels`, `/hashtags`, `/locations`, `/feeds` | Its name, "People" | What it is, "People on banu.io" | Its page's card |
| Any other | The server's name | The server's | `/statics/media/ogimage.jpg` |

A post with a content warning gives no picture, so the server's is used, and
the warning in place of its words: "Content warning: graphic media", or
"Content warning: " and the author's own words ([Content warnings](content-warnings.md)).

Text is made plain, with Markdown and HTML taken out, and cut to 200
characters. A profile's address in its tags (`og:url`, the canonical link)
is always its alias, `/@ana`, however its page was reached, so a link
shared from an old `/people/ana` or `/groups/12-garden` is taken by the
networks that read it as `/@ana` or `/@garden`. A feed's is its readable
address, `/feeds/12-arts-design`, however it was reached.

## What is never described

A tag is copied by every site the link is pasted into and cannot be taken
back, so the rule is stricter than who may read the page.

1. The page is read as somebody who is **not signed in**, through the same
   calls and access rules as the API.
2. What comes back is described only if it says of itself that it is
   `public`, **and** the profile it is on says the same, and it is not
   deleted, archived or disabled. A public note on a profile for registered
   people is not described.
3. A reply is described only if the post at the top of its thread passes
   the same test.
4. Settings and notification pages are nobody's to describe.
5. With `SITE_READ_ACCESS=registered`, a server for members, no page is
   described and nothing is read at all.

Everything else is sent with what the server says of itself, exactly like a
page that does not exist. The answer does not tell the two apart.

What a page says is read again after a minute, so something made private
stops being described within that time. What another site already copied is
that site's to forget.

## Search engines

Each profile says whether search engines may index it and its posts
(roadmap row 174): `search_engines` on the profile, set with
`PATCH /people|groups|events|channels/:id/search-engines`. When they may
not, its pages carry `<meta name="robots" content="noindex"/>` and the
header `X-Robots-Tag: noindex`.

| Page | Asks not to be indexed when |
| --- | --- |
| A profile, at any of its addresses, and its tabs | The profile said no |
| A post | Its author, or the profile it is on, said no |
| A profile or a post from another server, `/@ana@social.example`, or an event of another server at `/events/<id>` | Always: its own server's page is the one to be found |
| Hashtags, locations, feeds and every other page | Never |

1. **It hides nothing.** The page is described and shown as before; who
   may see it is the profile's privacy ([Privacy](privacy.md)). `noindex`
   asks search engines to leave it out of what they index, and the
   well-behaved ones do, when they next visit.
2. **Off for a person who signs up** from 2026-11-22, on for every profile
   made before and for a new group, event or channel. Each changes it under
   Settings › Privacy.
3. **A page listing posts,** a hashtag's, a location's or a feed's, may
   show a post from somebody who said no, as Mastodon's do.
4. **The fediverse's own search** is another choice, "Include me in
   search" in the Federated tab ([Federation](federation.md#listed-and-found)).

## Pictures

A post's picture is its photo, an article's cover, a video's poster (for a
GIF made into a clip, its first picture), an audio post's listening card,
or the picture of the link card a note carries. A post with none of its own
is shown by a picture it shows, and then by its author's:

1. Its own: the photo, the cover, the poster, the listening card, or the
   picture of a note's link card, in the wide card (`summary_large_image`).
2. The first photo or video of this server it shows on a line of its own,
   of the first three it shows, that anybody may see and that has no content
   warning; then the picture of the first page elsewhere it shows by its
   card ([Embeds and citations](architecture.md#embeds-and-citations)). Also wide.
3. Its author's profile photo, in the small, square card (`summary`), as a
   profile's own link is shown. Whoever may read the post sees that photo
   beside it already.
4. The server's own, `/statics/media/ogimage.jpg`, wide.

The listening card is the one picture given at the API's address,
`/videos/<id>/files/card.jpg`, which draws it when it is first asked for
and asks each time who may see it ([Audio posts](audio.md#the-listening-card)).

Stored pictures are read through signed addresses that stop working after a
few minutes, and a crawler keeps a picture's address for days. So a page's
picture is given as an address on the shell that does not change,
`/_shell/image/person-5` or `/_shell/image/post-170203`, which redirects to
a freshly signed one each time it is asked for.

The redirect is made by the same rules as the page: for what is not public
it answers `404`. A picture is never easier to reach than the page it is
the picture of.

## A profile's link card

A profile of this server that anybody may see is shown, where its link is
shared, by a card of its own (roadmap row 172 of anahita-web), wide
(`summary_large_image`), its `og:image:alt` its handle:

1. 1200 × 630, a JPEG, on the theme's dark page, the charcoal the app is in
   dark mode (`#303030` unless the theme says otherwise).
2. Its cover photo across the top, cut around its focal point
   ([Focal points](photos.md#focal-points)). With no cover, no band: the
   photo and the handle in the card's middle.
3. Its profile photo in a circle over the band's lower edge, cut around
   its focal point too; with none, its
   initials in a grey circle, as the web app draws them, or its handle's
   where its name is in a script the font does not have.
4. Its handle, `@ana@example.org`, in white, smaller where it is long. The
   name is not on it: it is in the preview's title, which the reader's
   device draws in any script; the card has one small Latin font,
   Roboto Medium, under the SIL Open Font License, built into the shell.

**Where its ground comes from.** The web app's build writes the theme's
dark page into `index.html` as `anahita-dark-page` (anahita-web
`vite.config.mjs` and [Themes](https://github.com/anahitasocial/anahita-web/blob/main/docs/customising.md#themes)),
and the shell reads it when it starts. A build from before it gives the
app's own, `#303030`.

**Drawn once, kept.** The card is drawn the first time its picture is
asked for, and kept under
`assets/v1/web-shell/cards/<kind>/<id>/<name>.jpg`, the name made of what
is on it: the handle, the photo, the cover, their focal points, the
ground. A new one of any of them is a new name, so a new address, which link previews fetch
again. A file named `current` in the same folder names the card, so that
the one before is deleted when a new one is drawn. Where a card cannot be
drawn or kept, the profile photo is given instead.

A profile from another server keeps its profile photo, small: its own
server describes it.

## A page's card

A page that is not a profile or a post, a hashtag's, a location's, a shared
feed's or a directory page's, is shown by a card of its own (anahita-web
roadmap row 227), 1200 × 630, in the layout of a server's own card: the
page's icon, the one the app's menu gives it, white in a circle on the
left; its name large; a short rule; and one plain line saying what it is,
naming the server: "Posts tagged #caturday on banu.io", "Posts from
Vancouver on banu.io", "A feed by Ana on banu.io", "People on banu.io". In
Material UI's greys, the same on every server: the card `grey[800]`, the
circle `grey[900]`, the name white, the line `grey[300]`, the rule
`grey[500]`.

1. **The icons** are Google's Material Icons (Apache License 2.0), as
   `@mui/icons-material` draws them, their paths drawn by the shell
   (`web-shell/shell/cards/icons.go`).
2. **Drawn the first time it is asked for,** at `/_shell/image/hashtag-<tag>`,
   `location-<id>`, `feed-<id>` or `page-<name>`, by the same rules as the
   page, and kept at `assets/v1/web-shell/cards/<kind>/<name>/`, named by
   what is on it: a feed renamed is a new card, the one before deleted.
3. **In English,** as the pages the shell describes are (`index.html`'s
   `lang`). A page whose name is in letters the card's font has not, a
   hashtag in Persian, keeps the server's own card.

## RSS feeds

Mastodon and Bluesky give every profile an RSS feed, which is how many
people follow a blog, a newsroom or a library without an account anywhere
(roadmap row 186 of anahita-web). The shell gives four kinds:

| Feed | Address | What is in it |
| --- | --- | --- |
| A profile made here: a person, a group, an event, a channel | `/@ana.rss` | What was posted on it, of every kind, not its owner's replies or reposts |
| A hashtag | `/hashtags/garden.rss` (`/tags/garden.rss` too) | Public posts carrying it, from here and elsewhere, newest first, where its page puts the most relevant first |
| A location | `/locations/12.rss` | Public posts tagged with it, newest first |
| A shared custom feed | `/feeds/12-arts-design.rss` | What the feed shows a visitor, its owner's follows read as its owner's ([Custom feeds](feeds.md)) |

1. **RSS 2.0, the newest 20,** read as somebody not signed in, by the same
   rules as a page's tags ([What is never described](#what-is-never-described)):
   a post that is `public`, on a profile that is `public`, and no replies.
   A profile made `registered`, one from another server (its own server
   has its feed), a custom feed not open to anybody or of what is near its
   reader, and every feed on a server for members answer `404`, as one that
   is not there does.
2. **Each item:** its title, or the opening of a note; its words as HTML,
   made from its Markdown as the fediverse is sent them, the people and
   hashtags in it linked here; its address, its date and its author; and
   its first picture, at the shell's `/_shell/image/post-<id>`, or its video
   or sound, at the API's `/videos/<id>/files/…`, as an `<enclosure>`, and
   again as Media RSS's `<media:content>` with its `medium`, as Mastodon's
   feeds give it, for readers that read only that. A photo post of several
   pictures lists every one as `<media:content>`, in order, each with what
   it shows as `<media:description>`, the second on at
   `/_shell/image/post-<id>-<n>`; an audio album lists every recording,
   each with its name as `<media:title>` (anahita-web roadmap row 226).
   The enclosure stays the first, which podcast apps play. A post
   with a content warning says its warning and nothing of itself. On a server
   that shows visitors only the start of things (`SITE_READ_ACCESS=preview`),
   an item holds the start.
3. **The channel:** the profile's, hashtag's, location's or feed's name and
   description, its address, and a profile's picture.
4. **Found from the page:** each page with a feed names it in its head,
   `<link rel="alternate" type="application/rss+xml">`, which is how
   readers and browsers find one. The web app shows no RSS button, as
   Mastodon and Bluesky show none.
5. **Kept** for 15 minutes by readers (`Cache-Control`), and written here
   at most once a minute.
6. **Nothing counted:** no reader is told apart from anybody else, and no
   number of subscribers is kept. A profile that asked search engines not
   to index it still has a feed: a reader is not a search engine.

## What other servers ask this host

Somebody here is known elsewhere as `ana@example.org`, so a server that
wants to find them asks `example.org`, the web app's host, where they are. The
shell knows nothing of people; the API does. So for three addresses the
shell asks the API the same question, at the same path, and gives its answer
as it came: its status, its `Content-Type` and its body, with
`Access-Control-Allow-Origin: *`. A redirect would be allowed (RFC 7033), but
not every server follows one, and some servers' groups do not:

| Address | What it is for |
| --- | --- |
| `/.well-known/webfinger` | Finding somebody by their handle |
| `/.well-known/host-meta` | The older way of asking where WebFinger is |
| `/.well-known/nodeinfo` | What software this is and how many use it |

The API's address is `PUBLIC_API_URL`, or `https://api.DOMAIN_NAME` when
that is not set. activitypub-service answers WebFinger there. The shell
waits ten seconds for it and answers 502 when it does not answer; a redirect
the API answers with is passed on, not followed.

## Running it

It needs the web app's build, the `build/` folder that `yarn build` makes
in anahita-web, and reaches `graph-grpc-service` and `file-grpc-service`.
It has no database access and takes no session: it reads as a visitor.

The web app and the API have different hosts (`www.example.org` and
`api.example.org`), because their paths overlap: `/people/alice` is a page
on one and a call on the other. The shell answers on the web app's host,
behind whatever ends TLS for it, and the gateway goes on answering on the
API's.

**docker-compose.** It is not started by `up`, having nothing to send
without a build:

```sh
make web_shell WEB_BUILD=/path/to/anahita-web/build
```

It listens on port 8102. `WEB_BUILD` copies the build into
`web-shell/web/`. To have it read anahita-web's folder in place, so a new
build of the app is picked up by a restart, set `WEB_BUILD_PATH` in `.env`
to that folder and run `make web_shell`.

**Kubernetes.** Build the image with the app in it, `make build_web_shell
WEB_BUILD=<folder>` then `docker build -f dockerfiles/web-shell.dockerfile`,
add `k8s/base/services/web-shell.yml` to the overlay's resources, and send
the web app's host to the `web-shell` Service in the Ingress.

`index.html` is read once, when it starts. Start it again after a new build.

## Settings

| Variable | Value |
| --- | --- |
| `PUBLIC_WEB_URL` | The address people reach the web app at, `https://www.example.org`. Written into `og:url`, the canonical link and the address of each picture. Left out, the host each request came to is used, with `https` when `X-Forwarded-Proto` says so |
| `PUBLIC_API_URL`, `DOMAIN_NAME`, `ENV` | Where the API is, for what other servers ask this host. See [Server identity](configuration.md#server-identity) |
| `WEB_BUILD_PATH` | docker-compose only: the folder mounted as the build. Defaults to `web-shell/web` |
| `WEB_BUILD_DIR` | Where the build is inside the container. Defaults to `/app/web` |
| `SITE_READ_ACCESS` | As for every service; see [Configuration](configuration.md#privacy-of-the-installation) |

## Not running it

The web app is a static site and can still be put on any static host, as
anahita-web's `docs/deploying.md` describes. It works the same; links to it
all show the server's own title and picture.

**A server that federates and does not run the shell** has to have its host
do what the shell does for other servers: redirect the three addresses
[above](#what-other-servers-ask-this-host) to the same paths on the API.
Without that, nobody here can be found by their handle.

## Where the code is

| What | Where |
| --- | --- |
| What it sends, and the API's answers under `/.well-known` | `web-shell/shell/server.go` (`ServeHTTP`, `file`, `page`, `image`, `wellKnown`) |
| Which pages are described | `web-shell/shell/pages.go` (`Resolve`, `ResolveImage`) |
| What is never described | `web-shell/shell/pages.go` (`IsPublic`), with `anahita-libs/policy/policy.go` (`MembersOnly`) |
| Writing the tags into `index.html` | `web-shell/shell/template.go` (`NewTemplate`, `Render`) |
| RSS feeds | `web-shell/shell/rss.go`, tested in `rss_test.go` |
| Reading as a visitor, and signing picture addresses | `web-shell/shell/graph.go` |
| A profile's link card: drawing it and keeping it | `web-shell/shell/cards/cards.go`, its font in `web-shell/shell/cards/fonts/`; the ground from `index.html` in `web-shell/shell/template.go` |
| A page's card: drawing it, its icons, and which pages have one | `web-shell/shell/cards/page.go`, `web-shell/shell/cards/icons.go`, `web-shell/shell/pagecards.go` |
| Settings | `web-shell/config/config.go` (`PUBLIC_WEB_URL`, `WEB_BUILD_DIR`), `anahita-libs/site/addresses.go` (`FromEnv`) |
| Running it | `web-shell/cmd/api/main.go`, `make web_shell` and `make build_web_shell` in `Makefile`, `dockerfiles/web-shell.dockerfile`, `k8s/base/services/web-shell.yml` |
| Tests of the rules | `web-shell/shell/shell_test.go` (`TestWhatIsNotPublicIsNotDescribed`) |

## What is not built

- `og:image:width` and `height`.
- The `alternate` link to a page's ActivityPub form.
- Atom and JSON Feed: RSS 2.0 alone is read by every reader.
