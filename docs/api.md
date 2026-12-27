# The API

What is true of every route of Anahita's API. What each route takes and sends
is in the reference beside this page, [`docs/api/`](api/), made from the code.

## Contents

1. [The reference](#the-reference)
2. [Reading and writing](#reading-and-writing)
3. [Lists](#lists)
4. [Lengths](#lengths)
5. [What the viewer may do](#what-the-viewer-may-do)
6. [Signing in](#signing-in)
7. [Refusals](#refusals)
8. [Services an installation may not run](#services-an-installation-may-not-run)
9. [Describing a route](#describing-a-route)

## The reference

[`docs/api/`](api/) holds an [OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0)
document for each service whose routes are described (`hashtag-service.json`),
and `anahita.json`, all of them in one. Any OpenAPI tool reads them: a
reference viewer, a client generator, a test tool, an agent asked to call the
API. Every service with routes is described.

**For reading, open [`docs/api/index.html`](api/index.html) in a browser.** It
is the same reference as a page: a section for each service, under the same
groups as these docs (Profiles, Accounts and the graph, Posts, Fediverse and
Bluesky, Run a server), each route with
what it takes and answers, and every shape by name, with a box that filters
them. It is one file and fetches nothing, so it opens with the network off. A
route is linked to by its `operationId` (`api/index.html#getHashtagsByAlias`),
a service by its name (`#hashtag-service`), a shape by `#schema-` and its
name; each prose page links to its routes.

**On [www.anahita.io/api/](https://www.anahita.io/api/)** the same reference
is pages of the site, made from these files: a page for each service, each
route beside its request in curl, JavaScript and Python and an example of
its answer, and the services in a sidebar under their groups.

They are made from the code, not written by hand, and `make test` fails when
they are out of date (see [Describing a route](#describing-a-route)). Each
operation says:

- who may call it, in words and as `x-viewer`: `anyone` (signed in or not),
  `signed_in`, `admin` (an administrator, or a super administrator) or
  `super_admin`, with the OAuth scope its token must carry, and `x-step-up`
  where the person must just have proved who they are again;
- what it takes: values in the path, the query and the body, with what each
  may be. A rule JSON Schema has no word for is kept as it is written in the
  code, as `x-validate` (`hashtag` is a hashtag's own rule);
- what it sends, and what it refuses, with why.

The documents describe the wire, as a client sees it. The web app turns what
it is sent into camelCase and back (`src/api` in anahita-web), so its own code
is no guide to the names.

## Reading and writing

1. **Names are snake_case:** `created_at`, `likes_count`.
2. **A post has a `title` and `content`**, as WordPress and ActivityPub
   call them: every kind of post, a reply among them, is sent and taken
   with these. A profile (a person, a group, an event), a custom feed and a
   hashtag have a `name`, and a profile or a feed says what it is in
   `body`. A list that holds both sends each with its own words; the type
   (`node.medium.…` for a post) says which it is.
3. **Ids are numbers.** A person is also found by their username
   (`/people/ana`), and `GET /actors/<alias>` says what kind of profile an
   alias is, with its id.
4. **Times** are RFC 3339 in UTC, and their names end in `_at`. A date with no
   time ends in `_on`.
5. **A field that is empty is often left out** rather than sent empty: the
   reference marks as required only what is always there. A list with nothing
   in it may be `null`.
6. **Bodies** are JSON, except where a file is sent, which is
   `multipart/form-data`. auth-service's sign-in, sign-up and recovery
   pages are HTML, and their forms post `application/x-www-form-urlencoded`;
   its OAuth routes take forms, as RFC 6749 has them.

## Lists

A route that lists is paged by two values in the query:

| Value | Means |
| --- | --- |
| `start` | How many to pass over. 0 unless asked |
| `limit` | The most to send: 20 unless asked, and 100 at most, more being taken as 100. A few lists hold fewer, and the reference says so |

and answers with what is on the page and where it is:

```json
{
  "data": [ … ],
  "pagination": { "offset": 40, "limit": 20, "total": 113 }
}
```

`data` is `null` when the page is empty. A few lists are not paged and send an
array alone (the hashtags used most lately, for one), or `data` alone; the
reference says which. A few answers of one thing come in the same envelope,
`{ "data": { … } }`.

**Custom feeds are paged by what came before**, since counting one would mean
reading all of it: `GET /feeds/<id>/items` takes `cursor` instead of `start`,
and answers with `pagination.next_cursor` and `pagination.has_more`, and no
total ([feeds.md](feeds.md)). **The home feed** (`GET /feeds/leaders/`) is
paged by `start`, as other lists are, but is not counted either: it answers
with `pagination.has_more` and a `total` of 0. **A profile's**
(`GET /feeds/actor/<id>/`) is paged and answered the same way.

## Lengths

How long what people write may be. The same in every service and in the
web app, and fit for the networks it goes to. Counted in characters; a
longer one is refused with `400`.

| What | Most | Why |
| --- | --- | --- |
| A display name: a person's, a group's, an event's | 64 | Bluesky's limit. Mastodon writes 40 and accepts longer from other servers |
| A username, and so a handle | 3 to 30 | Mastodon's |
| What a person or a group says of itself | 500 | Mastodon's. Bluesky's is 256, but a profile here is never written there |
| A post's title | 100 | |
| What a short post says: a note, a reply, a thread's note, a photo's, a video's or a sound's words, when written and when edited | 500, a link counted as 23 however long, a Markdown link as its words (`posts.MaxLength`, `post_length`; roadmap row 144) | Mastodon's and Threads'. On a profile with a Bluesky account connected, a person's or a channel's, 300 whoever the post is for, refused past it with 422 and `post_too_long`, with `max_length` (roadmap row 224 of anahita-web; [Federation](federation.md#a-profiles-posts-held-to-300)); the web app counts the same and offers a thread past it (roadmap row 179); longer is a thread, an article or a topic. NodeInfo says it: `postMaxLength`, `postLinkLength` |
| What an article or a topic says; an event's details | 8,000 | Mastodon shows a post of any length from another server |
| A location's name | 100 | |
| An image's description, written here | 2,000 | Bluesky's own app. One from another server is kept up to 10,000, Mastodon's |
| A video's caption file, added in the composer | 1 MB; 20,000 bytes in a post that goes to Bluesky; 20 a video | Bluesky's, where the post goes there: a post is held to the smallest limit of the networks it goes to. Refused past it with 422 and `captions_too_large`, with `max_bytes` ([Videos](videos.md#captions)) |

The numbers are `anahita-libs/constants/limits.go`, mirrored in the web
app's `src/constants/limits.js`; `requests/limits_test.go` holds the shared
requests to them. A few older profiles and posts are longer than these: they
show as they are, and are shortened only when somebody next edits them.

## What the viewer may do

A post, a reply or a profile is sent with `authorized`: what the viewer may do
with it, as the server's own rules answer, so that a client offers only what
will work. `edit`, `delete` and `administration` are always there; the rest
are there when they were worked out for this answer, and their absence is not
a no:

| Field | On | Says whether the viewer may |
| --- | --- | --- |
| `comment` | a post, a reply | reply to it |
| `like` | a post, a reply | like it |
| `quote` | a post | quote it |
| `pin` | a post | pin it to the profile it is on |
| `hide` | a reply | hide it from its thread, or show it again |
| `block_from_owner` | a post or a reply in a group or an event | block its writer from there, as the group |
| `download` | a photo, video or sound post, in every list too | download what it holds |
| `add_follower`, `invite` | a profile | add a follower, invite people to follow it |
| `composers`, `audiences` | a profile; a post | what may be posted there, and who it may be shown to |

Who may do what, and why, is in [permissions.md](permissions.md).

## Signing in

A route for somebody signed in takes an access token from auth-service:
`Authorization: Bearer <token>`. How a person signs in is in
[signing-in.md](signing-in.md); how a client is registered, and the scopes a
token carries, in [oauth.md](oauth.md). A route for anyone also reads a token
when there is one: the viewer decides what is seen.

## Refusals

| Status | Means here |
| --- | --- |
| `400` | The request is not well formed, or a value in it is not one it may be |
| `401` | No token, or one that has expired |
| `403` | The viewer may not do this, or may not see it |
| `404` | There is no such thing |
| `409` | It clashes with something there already: a name that is taken |
| `410` | It was there and has been removed |
| `422` | Well formed, and not something that can be done to it: pinning a reply |
| `429` | Too many requests of this kind lately; try again later |
| `501` | Registered, and not built |

Most refusals have no body. Some say why, as `{ "error": "<reason>" }`, often
with `description`, the same in words, and the reasons are listed with the
route. The OAuth routes (`/oauth/token`, `/oauth/revoke`, `/oauth/introspect`,
`/oauth/userinfo`) answer as RFC 6749 has it: `error` and
`error_description`. What one route answers for something the
viewer may not see is not always what another does: each route's refusals are
in the reference.

## Services an installation may not run

Some services are optional: recommendations, moderation (abuse reports,
appeals and the moderation log), link previews,
video, data export, channels' feeds, and the two for other servers
([architecture.md](architecture.md)). Where one is not run, its routes are
not there, and a client takes a `404`, or a `501` or above from the gateway,
for there being nothing, not for a failure, as the web app does. What an installation speaks
to other servers is in its NodeInfo (`/.well-known/nodeinfo`,
[federation.md](federation.md)).

## Describing a route

A route is described where it is registered, through `anahita-libs/apidoc`,
which registers it with echo and keeps its description, so its path is
written once:

```go
api := doc.On(e)
hashtags := api.Group("hashtags")
hashtags.GET("/:alias", r.handler.Hashtag.Read, r.setViewer).
    Summary("One hashtag").
    Viewer(apidoc.Anyone).
    Takes(requests.NewHashtagRequest().Read).
    Sends(http.StatusOK, responses.HashtagNodeItem{}).
    Refuses(http.StatusNotFound, "there is no such hashtag")
```

1. **`Takes`** is the struct the handler binds, as the handler makes it: its
   `param`, `query`, `header`, `json` and `form` tags say where each value
   comes from, its `validate` tags what it may be, and a value set before
   binding is the default.
2. **`Sends`** is what the handler answers with. A list's answer is
   `responses.List[T]`, the one shape every list has.
3. **The first paragraph of the comment on each field is its description,**
   read from the source, so nothing is worded twice. As in Go's own
   documentation, the first paragraph says what the field is, for whoever
   calls the API; what follows it (why it is never left out, what broke
   before) is for whoever works on the code, and stays out of the reference.
   A field with no comment has no description.
4. `SendsNothing`, `Describe`, `Scope`, `StepUp`, `Internal` and `NotBuilt`
   say the rest. A handler that reads its values one by one is described
   with a struct it does not bind, marked `Unbound`, and an upload's file is
   an `apidoc.File`. `Media` is the type of a route's bodies where it is
   not JSON (`application/activity+json`, `text/html`), `TakesBody` a body
   that is one value and not the fields of a struct, and `Router.Static` a
   directory of files.
   `400`, `401` and `403` are added where a route of its kind can answer them.

**Register each route in a call of its own,** beginning a line with its
group (`hashtags.GET("/:alias", …)`); its handler and middleware may go on
the lines after, up to the `)` that ends one. The members-only guard in
anahita-libs/middleware reads a service's routes files as text, `routes.go`
and the `routes_*.go` beside it, and checks that each route says who may
call it. A route registered in a loop is not seen. Two routes that share a
description take it with `With`:
`previews.GET("/", h, r.authorize).With(readPreview)`.

**Laid out for people to read** (the user, 2026-11-18): a blank line between
routes; each group opened by a heading, `// --- Custom feeds ---`, and a
sentence or two on what it is for and who may call it (`r.authorize`, a
token needed; `r.setViewer`, open, the caller known when a token is sent);
the values and helpers `Init` shares, each with a comment; and a long
description wrapped at about 100 columns with `+`. Where `Init` grows long,
each area of routes is a method in a file of its own beside it
(`routes_people.go`, `peopleRoutes`), and `Init` reads as their list, in
the order they are registered.

A named struct of anahita-libs is described once and named as it is
(`NodeItem`); one of a service is named with its module
(`hashtag.HashtagNodeItem`).

Three checks run in `make test`, from a test beside each described service's
routes (`cmd/api/apidoc_test.go`), one in anahita-libs for `anahita.json`
and the page, and the handler tests:

1. **Every route registered is described, and every description is of a
   route.** A route added with echo directly, past apidoc, fails by name.
2. **What is committed in `docs/api/` is what the code makes now.** After
   changing a route, or a struct it takes or sends, run `make api_docs` and
   commit what it writes with the change.
3. **What a handler answers in its tests is what the reference says.** The
   status must be one the route lists, an answer it sends with nothing in it
   must have nothing in it, and a body must be of its shape: no field
   missing that is always there, none of the wrong type or not one of its
   values, and none the reference does not name. A 500 is not checked. Each
   service's handler tests keep their answers in `answers_test.go`
   (`answers.Handler(h.Read, rec)` after calling a handler, or
   `answers.Route("GET /notes/7", rec)`), and they are checked once the
   tests have run; a test with a `*testing.T` at hand can call
   `apidoc.Conforms` itself. A new handler test should keep its answers too.

Each operation also says, as `x-handler`, the Go function that answers it.

A service is added to `make api_docs` when its routes are described, and to a
group in `anahita-libs/apidoc/groups.go`: `anahita.json` carries the groups
as `x-tagGroups`, which Redoc and Scalar show as headings, and `make test`
fails while a service is in none.

**One service, several kinds.** A service that serves several kinds of thing
names each a section (`Service.Section`), and registers each kind's routes
through a Router put in it (`api.In("groups")`). Each section is a tag of its
own in the document, in place of the service's, with `x-service` naming the
service and `x-about` what is particular to it, and goes in a group as a
service does. actor-service has five: **profiles**, what every kind has, then
**people**, **groups**, **events** and **channels**. A route each kind has at
its own address alike is marked `Shared("profiles")`, written `x-shared`, and
the reference lists it under its kind after the kind's own, pointing to the
section that explains it ([Profiles](profiles.md#the-api)).

**Where it goes.** Every tag says which networks what its routes make goes
out to, as `x-federated`: `["fediverse", "bluesky"]`, one of them, or `[]`
for what stays on this server. It is said where the routes are described,
`NewService(...).Federates(apidoc.Fediverse, apidoc.Bluesky)` for a
service's own and as `Section`'s last arguments for a section, with
`apidoc.Here` for none, and `make test` fails for a tag that says nothing.
The reference's page says it under each heading in the words the docs open
their pages with ("On the fediverse; not on Bluesky."), and so does
anahita.io, with the networks' marks.

**A shape for each kind.** A shape can be another one without what it never
has, by a field that describes only, `` _ struct{} `json:"-" apidoc:"omit=event"` ``:
a group is sent as `ActorNode`, and described as `actor.GroupNode`, which is
`ActorNode` without `event`. Since the handler tests check every answer
against the reference, and an answer with a field the shape does not name
fails, a field left out must be one that kind is never sent.
