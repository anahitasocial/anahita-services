# Federation

On the fediverse and Bluesky.

How people here take part in the fediverse (the servers that speak
ActivityPub) and in Bluesky (the AT Protocol), and what an installation
has to do for that to happen.

Its routes are in the API reference: [activitypub-service](api/index.html#activitypub-service) and [atproto-service](api/index.html#atproto-service).

**This is being built.** What is described here is what works today: a
person can choose to be found, people follow each other across servers
either way round, their public notes travel with the follow, a person can
leave again, a super administrator can refuse a server, and the web app has the
switch, the lookup, and shows people and posts from other servers.
Replies, likes and reposts cross both ways. Posts cross with their
pictures, and arrive with a card for the link in them.

Bluesky is read for everybody, and written to for whoever connects the
Bluesky account they already have. See [Bluesky](#bluesky).

## Contents

1. [What it is](#what-it-is)
2. [A server on one network, an app on the other](#a-server-on-one-network-an-app-on-the-other)
3. [Setting it up](#setting-it-up)
4. [Keeping it running](#keeping-it-running)
5. [When something does not work](#when-something-does-not-work)
6. [Who is on the fediverse](#who-is-on-the-fediverse)
7. [What a person is called](#what-a-person-is-called)
8. [What other servers are told](#what-other-servers-are-told)
9. [Listed and found](#listed-and-found)
10. [Looking somebody up on another server](#looking-somebody-up-on-another-server)
11. [Being followed from another server](#being-followed-from-another-server)
12. [Following somebody on another server](#following-somebody-on-another-server)
13. [Following a group on another server](#following-a-group-on-another-server)
14. [From a page on another server](#from-a-page-on-another-server)
15. [Somebody who moved](#somebody-who-moved)
16. [Moving one's own account](#moving-ones-own-account)
17. [Posts going out](#posts-going-out)
18. [Events going out](#events-going-out)
19. [Events from other servers](#events-from-other-servers)
20. [Quotes](#quotes)
21. [Posts coming in](#posts-coming-in)
22. [What can be done with what came from elsewhere](#what-can-be-done-with-what-came-from-elsewhere)
23. [The inbox](#the-inbox)
24. [What is sent, and when it does not arrive](#what-is-sent-and-when-it-does-not-arrive)
25. [Signing keys and signed requests](#signing-keys-and-signed-requests)
26. [The API](#the-api)
27. [Leaving, and what follows a person's changes](#leaving-and-what-follows-a-persons-changes)
28. [Replies](#replies)
29. [Likes and reposts](#likes-and-reposts)
30. [Servers that are refused](#servers-that-are-refused)
31. [Servers that are limited](#servers-that-are-limited)
32. [Only chosen servers](#only-chosen-servers)
33. [Profiles that are refused](#profiles-that-are-refused)
34. [Pictures that are removed](#pictures-that-are-removed)
35. [Posts and people that are removed](#posts-and-people-that-are-removed)
36. [Bluesky](#bluesky)
37. [Where the code is](#where-the-code-is)
38. [Further reading](#further-reading)

## What it is

Mastodon, GoToSocial, Pixelfed and many others speak one protocol,
ActivityPub, and somebody on any of them can follow somebody on any other.
`activitypub-service` makes this installation one of them. It is a service
of its own because it is the one that reads what the internet sends it, and
because an installation may not want it at all.

Bluesky speaks a different protocol, and is a different service:
`atproto-service`, which reads Bluesky for everybody here, and writes to it
for whoever connects the Bluesky account they already have. See
[Bluesky](#bluesky).

## A server on one network, an app on the other

Anahita takes part in the two networks in two different ways, and what
people own, and where, follows from that.

| | ActivityPub (the fediverse) | AT Protocol (Bluesky) |
| --- | --- | --- |
| Anahita is | a server, as any other ActivityPub server is | an app, as a Bluesky client is, with a small reader of its own |
| Somebody's identity there | `@name@your-site.example`, made by Anahita when they turn federation on | the Bluesky account they already have, which they connect |
| Who holds the keys that sign for them | Anahita, encrypted | their own Bluesky server; Anahita keeps only a token to post as them, encrypted |
| Needed to take part | turning it on in their settings | a Bluesky account of their own |
| Where the original of what they post lives | here | here, with a copy of their public posts in their Bluesky repository |

### On the fediverse: a server

Anahita is an ActivityPub server in its own right. Somebody who turns
federation on becomes `@name@your-site.example`: other servers find them by
WebFinger, read their profile from Anahita at an address on the server's
domain, and deliver follows, replies, likes and reposts to its inbox, each
request signed and checked. Anahita delivers their public posts, replies,
likes, reposts and follows to their followers' servers itself, signed with
a key it made for them.

Nobody needs an account anywhere else. The identity belongs to the server's
domain, as on any fediverse server: if the server goes, or changes its
domain, the identities go with it (moving an account to another server,
ActivityPub's `Move`, is not built). Other servers keep copies of what they
received, as they do of any federated post; deletions are sent to them, and
no server can be made to honour one.

### On Bluesky: an app

On the AT Protocol each person's posts are records in their own repository,
kept by their personal data server (PDS) and tied to their identity (a DID),
which they can move from one server to another. Anahita is not a PDS. It
hosts nobody's repository and gives nobody a Bluesky identity:

- **Writing, as a client.** For somebody who connects their account,
  Anahita signs in to their own PDS and writes their public notes and photo
  posts there, and their replies, likes, reposts and follows, as Bluesky's
  own app would. Their PDS signs the records and keeps them.
- **Reading, as a small indexer.** It listens to Jetstream for the accounts
  people here follow, reads profiles and posts from Bluesky's public
  AppView, and keeps what it finds in its own database.

Somebody with no Bluesky account is not on Bluesky through Anahita. Running
a PDS beside Anahita, so that members get an identity under the server's
domain, is written down for later (`docs/plans/atproto-server.md`).

### Who owns what

1. **Everything posted here is kept here,** in the installation's database
   and storage, run by whoever runs the server. That is the fediverse's sense
   of owning: choosing one's host, or being it.
2. **A copy of a connected person's public posts goes to Bluesky.** Each
   picture is uploaded, made small enough for Bluesky's limit of two
   megabytes,
   to their PDS: Bluesky's own hosting for most people, or their own server
   if they run one. Those copies are theirs in the AT Protocol's sense: in
   their repository, under their identity, moving with it. From there
   Bluesky's relay and its image and video services spread and cache them,
   and anybody reading the public firehose may keep a copy.
3. **What a post names on Bluesky is a file, not a server.** A picture is
   named by its content's hash and the account it belongs to; the original
   is fetched from that account's PDS. Bluesky's app shows its own resized
   copies from its image servers (`cdn.bsky.app`) and plays videos from its
   video service, so most viewing comes from Bluesky's caches even when the
   original is on somebody's own server.
4. **Deleting a post here deletes it from their Bluesky account,** a
   thread with every part of it, and Bluesky takes it out of its app. Copies others already took from the
   public network cannot be called back, there or on the fediverse.
5. **Disconnecting stops new copies and takes nothing back.** What was
   written to Bluesky stays there, and can no longer be removed from here.
6. **Only what is public goes out,** on either network: followers-only and
   members-only posts, a server kept to its members, and anybody who did not
   turn federation on or connect an account send nothing. A message in a
   chat with somebody from another ActivityPub server is the exception: it
   goes to them alone, as a private mention
   ([Messages](messages.md#the-fediverse)).
7. **What comes in is copied in,** pictures included, into the
   installation's own storage, so that a reader's browser never asks another
   server for them. A message's are kept sealed with its words, as long as
   the message, up to four; what is not kept is a line with 📎 and a link
   to it on its own server ([Messages](messages.md#the-fediverse)).
   Pictures of posts from elsewhere are removed after a while unless
   somebody here holds to the post (see
   [Pictures that are removed](#pictures-that-are-removed)).
8. **Each person can take a copy of everything,** with
   [Download your data](data-export.md), including an archive shaped as
   ActivityPub has it. Their Bluesky repository is not in it: they can
   export that from Bluesky itself.

### Groups, events and the rest

What only Anahita has (topics, followers-only posts, likes and follows
between people here, custom feeds) stays here, on either network. An event
goes to the fediverse with its host
([Events going out](#events-going-out)), and to Bluesky as a calendar
record in its host's connected account ([Events on Bluesky](#events-on-bluesky)).
A group is on the fediverse when its admins put it there
([A group here on the fediverse](#a-group-here-on-the-fediverse)), and not
on Bluesky; a group on another server is followed here, as a person is
([Following a group on another server](#following-a-group-on-another-server)).
An app built on the AT Protocol may keep such things as records of its own
kinds in people's repositories; Anahita does not, since a repository is
public and much of this is not.

## Setting it up

For whoever runs the installation. Federation is off until all of this is
done, and after that it is still off **for every person** until they turn
it on for themselves: sharing with other servers is each person's own
choice, and nothing an operator sets makes it for them.

### 1. Choose the names, for good

Two names are told to other servers and kept by them for ever:

| | Example | What it is |
| --- | --- | --- |
| The handle domain | `example.org` | The part of `ana@example.org` after the `@`. The host people know the server by, which is the web app's |
| The API's address | `https://api.example.org` | Where other servers fetch people and posts, and send what they have for people here |

**Change either afterwards and everybody here becomes somebody new on
every other server, with no followers.** Settle them before the first
person turns federation on. Try things out under a name you will throw
away, never the one you mean to keep (see step 8).

### 2. Be a server that can federate

- **Reachable over https at those names,** with a certificate other
  servers trust. [Deploying](deploying.md) covers the ingress and
  cert-manager.
- **Open to read:** `SITE_READ_ACCESS=public`, which is the default. A server
  for members, or one that shows visitors a preview, does not federate:
  federating would send out what it keeps in ([Privacy](privacy.md)).

### 3. Settings

On a server whose web app is at `https://DOMAIN_NAME` and whose API is at
`https://api.DOMAIN_NAME`, with `ENV=prod`, **nothing has to be set**: the
names are worked out. Otherwise say them
([Configuration](configuration.md#server-identity)):

~~~
PUBLIC_DOMAIN=example.org
PUBLIC_WEB_URL=https://example.org
PUBLIC_API_URL=https://api.example.org
~~~

`activitypub-service` also needs what the other services have, all of it
already in `config.env` and `secrets.env`:

| Setting | Why |
| --- | --- |
| `DSN` | Its own tables |
| `GRAPH_SERVICE_ADDR` | People, posts and follows are the graph's |
| `FILE_SERVICE_ADDR` | The avatars of people on other servers are copied into this installation's storage |
| `LINK_PREVIEW_URL` | Optional. Where link-preview-service is (`http://link-preview-service`), for the card of a link in a post from another server. Left out, such posts have none |
| `AMQP_ADDR` | It hears there that somebody here followed, posted or changed their profile |
| `VALKEY_ADDR` | Limits on lookups and on what one address may send |
| `SECURE_COOKIE_KEY`, `OAUTH_ISSUER` | Knowing who is signed in, for a person's own switch |
| `CRYPT_BACKEND`, `CRYPT_LOCAL_KEY` | What each person's signing key is kept under. **The same values auth-service has** |

And tell NodeInfo, which auth-service serves, that the installation speaks
ActivityPub, so that other servers and the directories that list servers
know:

~~~
FEDERATION_PROTOCOLS=activitypub
~~~

### 4. Run it

- **The migrations,** as for any upgrade: the migration job adds the
  service's tables.
- **The service.** On Kubernetes it is in `k8s/base`
  (`services/activitypub.yml`); with docker-compose it is started by
  `make up`. One copy is enough to begin with, and any number may run.
- **The gateway** already sends it what is its own: `/.well-known/webfinger`,
  `/.well-known/host-meta`, `/inbox`, `/ap/` and `/activitypub/`. Rebuild the
  gateway's image with the rest.

At its start the service says which it is:

~~~
on the fediverse as example.org, reached at https://api.example.org
this installation is not on the fediverse: …
~~~

### 5. Have the web app's host answer with the API's answers

A server that meets `ana@example.org` asks `example.org`, the web app's
host, who that is. That host has to ask the API and give its answer, with a
200, from its own address. A redirect is allowed by RFC 7033, but not every
server follows one: Pixelfed's groups do not, and an Anahita group is then
not found by its handle there.

| Asked of the web app's host | Answered by |
| --- | --- |
| `/.well-known/webfinger?…` | `https://api.example.org/.well-known/webfinger?…`, with the same question |
| `/.well-known/host-meta` | `https://api.example.org/.well-known/host-meta` |
| `/.well-known/nodeinfo` | `https://api.example.org/.well-known/nodeinfo` |

- **With the web shell,** this is done: it asks the API all three
  ([The web shell](web-shell.md#what-other-servers-ask-this-host)).
- **On a static host,** pass the three on to the API, keeping the query. In
  nginx:

  ~~~nginx
  location ~ ^/\.well-known/(webfinger|host-meta|nodeinfo)$ {
      proxy_pass https://api.example.org;
      proxy_set_header Host api.example.org;
      proxy_ssl_server_name on;
      proxy_hide_header Access-Control-Allow-Origin;
      add_header Access-Control-Allow-Origin * always;
  }
  ~~~

**Whatever is in front of the API must pass on the `Host` it was asked
for.** The host is part of what every request between servers is signed
over; a proxy that replaces it makes every signature fail, both ways. The
gateway and the manifests here pass it on.

### 6. Check it, before anybody is told

From anywhere on the internet:

~~~sh
# The installation itself, which signs what it asks of other servers.
curl -s "https://example.org/.well-known/webfinger?resource=acct:example.org@example.org" -L
curl -s -H "Accept: application/activity+json" https://api.example.org/ap/actor

# What it says it speaks.
curl -s https://api.example.org/nodeinfo/2.1 | grep protocols
~~~

The first answers with a `subject` and a link to `/ap/actor`; the second
with an `Application` that has a `publicKey`. And that it can reach and be
understood by another server, with any account you know of on one:

~~~sh
docker compose exec activitypub-service /app/app-binary lookup @someone@social.example
kubectl exec deploy/activitypub-service -- /app/app-binary lookup @someone@social.example
~~~

It prints who was found. This is the one command that tries everything at
once: names, certificates, the signature, and the other server's opinion
of all three.

### 7. The first person

Signed in, somebody turns it on under **Settings › Federated**.
Their profile has to be open to everybody. Then, from an account on
another server, search for their handle, `@ana@example.org`, and follow
them. A public note they post arrives there within seconds.

### 8. Trying it without going live

- **On one machine:** [the federation lab](federation-lab.md) runs this
  installation and another server side by side, with names and
  certificates of their own. Nothing leaves the machine.
- **Against real servers, before a server is live:** a tunnel from your
  machine to a hostname you will never use for anything else, with the
  three `PUBLIC_` settings saying that name. Remember that the servers you
  try it against keep the people they met under that name. Turning
  federation off for each of them (below) before the tunnel is closed asks
  those servers to remove them.

## Keeping it running

1. **Back up `actor_keys`, and the key it is sealed with.** A person's
   signing key is what makes them who they are to other servers. Lose the
   table, or `CRYPT_LOCAL_KEY`, and every person here is somebody whose
   followers' servers refuse what they send. Both are in the backups an
   installation cannot do without.
2. **Watch what could not be sent:**

   ~~~sql
   SELECT target, attempts, last_error, created_at
   FROM activitypub_deliveries
   WHERE status = 'failed'
   ORDER BY created_at DESC;
   ~~~

   A few are ordinary: servers close. Many to one server means it is down,
   or refuses this installation. Rows that failed can be deleted when they
   have been looked at.
3. **Refuse a server** that sends abuse: see
   [Servers that are refused](#servers-that-are-refused).
4. **Refuse one account** that does, here or on Bluesky: see
   [Profiles that are refused](#profiles-that-are-refused).
5. **The service's log** says why anything that arrived was refused
   (`inbox: … refused: …`), and what a lookup could not do.
6. **Clocks.** A request dated more than fifteen minutes from now is
   refused, here and everywhere else. A server whose clock has drifted
   federates with nobody.

## When something does not work

| What is seen | Likely why |
| --- | --- |
| Nobody here is found by their handle from another server | The web app's host does not answer `/.well-known/webfinger` with the API's answer (step 5). Try the `curl` of step 6 |
| A group here is found by its address on Pixelfed, not by its handle | The web app's host answers `/.well-known/webfinger` with a redirect, which Pixelfed does not follow (step 5) |
| Failed deliveries to a Lemmy server, status 400, of what a group here repeated | Ordinary when it was a post or a comment made on that server: Lemmy takes nothing of its own back from another server, and a group repeats to all its followers' servers |
| Somebody whom a group here unbanned is still banned on their Lemmy server | Lemmy ends the follows of whoever is banned, and takes nothing in a group of another server that nobody on it follows, the unban included. Lemmy's own servers have the same between them |
| A second ban of somebody by a group here does not reach their Lemmy server | Lemmy keeps what it was sent for a week, and a group's ban of the same person has the same address each time: a ban within a week of the last is taken as one it had |
| One person is not found | They have not turned it on; or their profile is not open to everybody; or the other server asked earlier and is remembering the answer |
| The Fediverse card says the server has no address other servers can reach | The `PUBLIC_` settings, or `DOMAIN_NAME` and `ENV`, say `localhost`, a private address, or `http` (step 3) |
| The card says the server keeps what is on it to its members | `SITE_READ_ACCESS` is not `public` (step 2) |
| A follow from another server stays "requested" there | This installation's answer did not arrive: look at `activitypub_deliveries`. Or their request was refused: look at the log |
| Everything arriving is refused with "the signature is not this key's" | A proxy in front of the API is replacing `Host`, or rewriting the path |
| Everything arriving is refused with "date is missing or too far from now" | This server's clock, or theirs |
| `lookup` from the command line answers `lookup_failed` | The other server could not be reached, or refused the signed request. The log line above it says which |
| A note did not go out | It is not one that does ([Posts going out](#posts-going-out)); or the bus was down when it was posted. Editing it sends it |

## Who is on the fediverse

Nobody, until they say so. What is sent to another server cannot be called
back: it is copied by servers this one has never heard of.

A person is on the fediverse when all of these are so:

1. they turned it on for themselves;
2. they are a person, made here, enabled, and not on their way to being
   deleted;
3. their profile is open to everybody (`public`): not to members only, and
   not to followers;
4. the graph agrees that a visitor may see them.

The moment one of them stops being so, they are not found: every address of
theirs answers `404`, in the same words as an address nobody has. A server
is never told *why* somebody is not there.

A **channel**, a profile its admins post on as it ([Channels](channels.md)),
is on the fediverse once one of its admins turns it on, off until then as a
person is, and only while it is public, enabled and not on its way to being
deleted, on a server that federates. It is an `Organization`, found by
its handle as a person is.

A **group** is on the fediverse the same way, once one of its admins turns
it on (roadmap row 73): see
[A group here on the fediverse](#a-group-here-on-the-fediverse). Events are
not on the fediverse yet.

### A group here on the fediverse

| What | How |
| --- | --- |
| Turning it on | One of its admins, in its settings (`PUT /activitypub/settings?person_id=<group>`), as for a channel. A server administrator reads it and does not choose for it. Only while the group is public, enabled and not on its way to being deleted |
| What it is | A `Group`, one word, as Lemmy and NodeBB take it, at `/ap/users/<uuid>`, found by WebFinger by its handle; a handle is one profile's, person, channel or group. `manuallyApprovesFollowers` is never sent, which Pixelfed reads as a private group |
| Its moderators | `/ap/users/<uuid>/moderators`, its admins who are on the fediverse themselves, and nobody else; named as `moderators` (Pixelfed's) and `attributedTo` (Lemmy's), in Lemmy's terms |
| Who posts in it | `postingRestrictedToMods` when only its admins may add notes, as its settings say |
| Followed from elsewhere, with no rules | At once, as a person is, and `Accept` is sent |
| Followed from elsewhere, with rules | Asked, and the request waits for its admins, who read the rules for whoever asks: somebody elsewhere cannot agree to them here. Accepted, their server is sent `Accept`; declined, `Reject`. A `Follow` sent again while it waits waits as the same request; an `Undo` takes it back |
| Named in a post here | A link to the group and a `Mention`, as a person is |
| A post in it | Its author's, when they are on the fediverse: their `Create` to their followers' servers, with the group as its `audience`, in `to` and as a `Mention`, its handle at the end of the words unless they name it already; and the group's `Announce` of that `Create`, whole inside it, to the group's followers' servers. A reply in its thread the same way, the group in `cc` |
| A post in it changed or deleted | The author's `Update` or `Delete` to their followers' servers, and the group's `Announce` of it to the group's, as Lemmy and Pixelfed read a group's. Which group repeated a post is kept (`activitypub_group_announces`), so that its `Delete` is repeated after the post is gone |
| What stays here | A post by somebody not on the fediverse, a topic, and a collection or a timeline in it; and everything posted in it while the group is off the fediverse or not public |
| Posted in from elsewhere | A `Note`, a `Page` or an `Article`, NodeBB's topic, that names the group as its `audience`, in `to` or in `cc`, public, from somebody who follows the group, whom it has not blocked, while not only its admins post: kept as the group's, written by them, and repeated by the group to its followers' servers, as they sent it, whole inside its `Announce`. From anybody else it is not kept in the group, and is what it would have been without it: kept on their own profile only when somebody here follows them |
| Changed or taken back from elsewhere | Their `Update` changes it here and their `Delete` takes it away, each repeated by the group the same way. Only by whoever wrote it |
| A reply from elsewhere in its thread | Kept by the rules a reply from elsewhere is ([Replies](#replies)), and repeated by the group, as are its changes and its deletion |
| Removed by its admins | A post or a reply from elsewhere that one of its admins, or an administrator, deletes: a `Delete` of it by them, with the `summary` "Removed by the group's admins", which Lemmy and Pixelfed read as a moderator's removal and Lemmy gives its author as the reason, and the group as its `audience`, repeated by the group to its followers' servers. A post made here goes as its author's own `Delete`, whoever deleted it. Which address it had is kept with which group repeated it, since it is gone here when this is sent |
| Blocked by its admins | Somebody elsewhere blocked from the group: a `Block` of them by the admin, with the group as its `target`, as Lemmy bans from a community, repeated by the group to its followers' servers and to theirs. Unblocked, an `Undo` of that `Block`. What they left in it is hidden here, not removed, and `removeData` is not sent |
| Who is named as having done it | The admin, when they are on the fediverse themselves, as Lemmy asks of a moderator; otherwise the group, which Pixelfed takes and Lemmy does not |

## What a person is called

| | Example | Made of |
| --- | --- | --- |
| Their handle | `ana@example.org` | Their username and `PUBLIC_DOMAIN` |
| Their address | `https://api.example.org/ap/users/0962789f-…` | `PUBLIC_API_URL` and the node's UUID |

The handle is what people type. The address is what servers keep, and it is
made of the UUID so that it never changes: a username can be changed, and a
person who changed theirs must still be the same person to everybody who
follows them.

## What other servers are told

No more than the person's public profile already shows a visitor.

| Address | Answers |
| --- | --- |
| `/.well-known/webfinger?resource=acct:ana@example.org` | Where the person is: their address, and their page, `https://example.org/@ana`, which is also their `url`, the link Mastodon shows for their profile; and where they are sent from a page elsewhere ([From a page on another server](#from-a-page-on-another-server)). Also answered for their address and for their page's, and for the older `/people/ana` |
| `/.well-known/host-meta` | Where WebFinger is, for servers that ask the older way |
| `/ap/users/<uuid>` | Who they are: name, username, what they say of themselves as HTML that is safe to show, their avatar and cover at [addresses that stay](architecture.md#what-a-node-is-called-elsewhere), their verified domain as a link (below), when they joined, whether a follow waits to be approved, and the public half of their signing key |
| `/ap/users/<uuid>/followers`, `/following` | How many, and never who |
| `/ap/users/<uuid>/outbox` | How many posts, and not the posts |
| `/ap/notes/<uuid>` | One public post, as other servers read it |
| `/ap/notes/<uuid>/likes`, `/shares` | How many like the post and how many have reposted it, and never who |
| `/ap/actor` | The installation itself, which signs what it asks of other servers in nobody's name. It has a key and nothing else: nobody follows it and it posts nothing |

WebFinger answers for a handle on the API's host as well as on the handle's
own domain (`ana@api.example.org` as well as `ana@example.org`), and says in
its answer which is the real one. A server that first met somebody by their
address asks the host in that address who they are.

A person's browser that opens `/ap/users/<uuid>` or `/ap/notes/<uuid>`,
asking for `text/html` and no ActivityPub or JSON type, is sent with a 302
to the profile's or the post's page in the web app, its `url`, as Mastodon
does. Some software links to a profile by its address (Bonfire does), and
its readers land on the page, not on the JSON. Servers get the JSON as
before; `Vary: Accept` keeps the two apart in caches.

**A verified domain** ([Profiles](profiles.md#its-domain)) goes as a
profile link, as Mastodon sends a profile's links: a `PropertyValue` in
`attachment`, named Website, its value a link whose text is its address,
`https://example.org`, in punycode. Mastodon ticks it once the site's home
page links back to the profile's `url` with `rel="me"`; it looks at a link
only if its text is its address, on a host in ASCII. When the mark comes
on, changes or comes off, the profile is sent again to its followers'
servers, as an edit of it is: graph-grpc-service says the profile was
edited (`node.actor.…edited.v1`).

## Listed and found

Two choices of each person's own, in their Federated settings, apart from being
on the fediverse at all, and on until they say otherwise:

| Choice | Sent as | What it asks of other servers |
| --- | --- | --- |
| Shown in directories | `discoverable` | That the profile may appear in directories and suggestions |
| Found in search | `indexable` | That they may be found in search |

Either can be changed as often as somebody likes, unlike leaving: the servers of
their followers are sent the change as a changed profile is, and others see it
when they next read the profile. It is a request, which servers that care honour:
what another server has already copied cannot be taken back from here.

A person's choices go in their actor (`ap/actor.go`), read from
`activitypub_accounts`.

**Here, too** (roadmap row 185 of anahita-web): `discoverable` lists a
profile on the server's own Explore page and People page, one list of
people here and from other servers, those here first. It is kept on the profile itself, `nodes.discoverable`:
a person's own choice, written there by the same setting
(`EditDiscoverable`); and for somebody on another server, what their server
sends in their actor, kept each time it is read. A profile read before this
counts as not discoverable until it is read again. Bluesky has no such
choice, so a profile from there is listed unless its owner asked Bluesky
not to show it to people who are not signed in, the `!no-unauthenticated`
label on it (2026-11-30): public, as far as Bluesky can say,
and kept each time atproto-service reads it (`bsky.Public`).

## Looking somebody up on another server

A person here types a handle, `@alice@social.example`, or pastes the
address of a profile. The service asks that server who it is and keeps them
as a person of another server: a node of type
`node.actor.activitypub-service.person.v1`, with their address as its `uri`
([architecture](architecture.md#what-a-node-is-called-elsewhere)), and a row
in `activitypub_actors` with where to write to them and the key they sign
with.

**What another server says is believed only about itself.** A description is
kept only when the address it gives for itself is on the server it was
fetched from, its key is its own, and its inbox is an https address. It is
never believed about this installation. What somebody says of themselves
arrives as HTML and is kept as Markdown with nothing in it that runs.

**It goes only where it is safe to.** The service is told where to go by
people and by other servers, so it fetches through the same guarded client
as link previews (`anahita-libs/safehttp`): https only, public addresses
only, decided at the moment of connecting, a megabyte at most.

**Their pictures are copied here.** Their avatar, and the cover across the
top of their profile (what Mastodon calls the header, `image` in their
description), are each fetched once, checked to be
a picture and nothing else, written again at this installation's own sizes,
and kept in its storage like anybody's (`avatar.go`). They are shown from
there, never from the server it came from: a picture loaded straight from
another server tells that server who looked at whom, for every reader. Each
is fetched again only when their server gives a different address for it
(`activitypub_actors.icon_url`, `header_url`), and both are removed from
storage when the person is.

A lookup is limited to 30 in ten minutes for each person.

## Being followed from another server

Somebody on another server follows somebody here by sending a `Follow` to
the inbox.

| The person here | What happens |
| --- | --- |
| Is on the fediverse | They are followed at once: an ordinary follow in the graph, from the node kept for the person elsewhere. The other server is sent an `Accept` |
| Has blocked whoever asks | Nothing is made, and the other server is sent a `Reject` |
| Is followed from a [limited server](#servers-that-are-limited) | A follow request, which waits for them to approve it. The other server is sent an `Accept` or a `Reject` when they do |
| Is not on the fediverse | Nothing, and nothing is said |

**Nobody on the fediverse approves their followers.** Only a profile open
to everybody is on it, and such a profile is followed by whoever chooses
to, from here or from elsewhere. Letting people *ask* to follow is for a
profile that is not open to everybody, and such a profile does not
federate. So a person's description always says a follow does not wait. The one
exception is a follow from a limited server, which this server holds as a
request whoever is followed.

Taking a follow back (`Undo` of the `Follow`) removes it, or the request.

**Removing a follower who is elsewhere** (roadmap row 150) sends their
server a `Reject` of the `Follow` it asked for, which Mastodon takes as the
follow ended: it stops delivering the person's posts to them. It is not a
block, and they are not told; they may follow again. A follow they took
back themselves is forgotten before its edge goes, so it is not answered
with a `Reject`. A follower on Bluesky is removed here alone: their follow
is a record in their own repository, which nothing here can take away.
Only whoever followed can take their own follow back.

What the other server calls each follow is kept in `activitypub_follows`,
because accepting it or undoing it means quoting it back.

A person followed from elsewhere is told as they are of any follower, and
the notification leads to the follower's profile here.

## Following somebody on another server

Somebody here follows a person kept from another server the way they follow
anybody: the same button, the same request to `socialgraph-service`.
Nothing there was changed. `activitypub-service` hears on the bus that it
happened and asks the other server, with a signed `Follow`.

| Then | What happens here |
| --- | --- |
| The other server says yes (`Accept`) | The follow stands. It is recorded as accepted |
| It says no (`Reject`), then or later | The follow here is taken away. Said before any yes, whoever followed is told by a notification (`actor_follow_request_decline`); a follower dropped later is not |
| The person here unfollows | The other server is sent an `Undo`, quoting the follow |

**Somebody who approves their followers is asked, not followed** (anahita-web
roadmap row 130). Their server says so in `manuallyApprovesFollowers`, which
is kept on their profile here as `allow_follow_request`, from the last time
it was fetched. The button says "Request to follow", then "Requested", as it
does for a profile here seen only by its followers, and the follow rules
refuse following them outright.

| Then | What happens here |
| --- | --- |
| The request is made | A request, not a follow: not counted among their followers. Their server is sent the same `Follow` as for anybody, recorded as pending |
| They say yes (`Accept`) | The follow is recorded as accepted, then the graph's own accept turns the request into a follow: counted, and whoever asked is told by a notification. Their recent posts are fetched |
| They say no (`Reject`) | The request is taken away, and whoever asked is told by a notification (`actor_follow_request_decline`) |
| The person here takes the request back | Their server is sent an `Undo`, quoting the `Follow` |

Their server may say yes at once, to somebody it counts as a follower
already.

What their server says of them is read again when they change it and tell
their followers' servers (`Update`), and, for everybody else, when their
profile is opened here and what was kept is more than an hour old
(`POST /activitypub/people/:id/refresh`, which the web app asks): nobody has
to know to look them up again. The same request reads the latest posts of
somebody nobody here follows ([Posts coming in](#posts-coming-in)).

- **Only somebody who is on the fediverse can follow across it.** The other
  server has to be able to find out who is asking. A follow of somebody
  elsewhere by a person who is not, is taken away again as soon as it is
  heard of; the web app is not to offer it.
- **An answer is matched to the question.** A yes or a no does something
  only when it is from the person who was asked, about a follow this
  installation is waiting on, by the name that follow was sent under. Nobody
  can be made to follow somebody by being told they were accepted.
- **The bus can lose a message.** A follow the other server was never asked
  about stays as it is here and carries nothing, until
  [the sweep](#what-the-bus-lost) finds it, within a few minutes, and asks.
  The same for a request; and a request still waiting is not taken for a
  follow that is gone.

## Following a group on another server

A group on another server, a community on Lemmy or Pixelfed, is a `Group`.
It is followed here as a person is: the same button, the same `Follow` sent
to its server, and found by `!name@server`, as Lemmy writes a group, or by
`@name@server`. It is kept as a group, `node.actor.activitypub-service.group.v1`,
so it is not counted among people. Who follows it is not said, only how many.

What the group repeats is kept on it, and a post in it stays its author's:

| What the group sends | What happens here |
| --- | --- |
| An `Announce` of a post, a `Note`, a `Page` or an `Article` | The post is read from the server it is on. It is kept on the group, written by its author, when it is public, not a reply, and names the group as its audience (`audience`, `to` or `cc`). The title of a `Page` or an `Article`, which NodeBB sends for a topic, is kept as its first line. Neither is kept outside a group |
| An `Announce` of an `Update` of a post | The post is read again, and what is kept is brought up to date |
| An `Announce` of a `Delete` of a post | The post is taken away, as the author's own deletion takes it away |
| Its outbox, when it is first followed | Its `Announce`s are read, up to 20, as a person's recent posts are |
| Its author's own `Update` of a post it repeated | The post is changed on the group, though nobody here follows its author |
| Its author's own `Delete` of a post it repeated | The post is taken away, as the group's server may not repeat the deletion |
| An `Announce` of a comment, a reply in its thread | Read from its own server, kept under what it answers, its writer's own. A reply that answers nothing in the group's thread here is not kept |
| An `Announce` of a `Delete` of a comment | Taken away, as its moderators remove a comment |
| An `Announce` of a post or a reply made here in it | Nothing: it is the group sharing it with its followers, not a repost, though Lemmy sends it to the post's own server too |
| An `Announce` of a `Delete` of a post or a reply made here | Removed here too, in the group's name, when it is in the group or in one of its threads: its moderators removed it, as FEP-1b12 has them do, and the group reads the same on both servers. It goes as a deletion here goes, its thread with it, and its author is told (`removed_by_group`), with the moderator's reason, the `Delete`'s `summary` as text ([Notifications](notifications.md)). With its `Undo` of a repeat, below, the only thing sent from elsewhere that removes what was made here |
| An `Undo` of its `Announce` of a post or a comment | Taken away, as Friendica's groups say that its author deleted it, whose `Delete` goes to the group alone, or that its moderators removed it, as NodeBB's categories say a topic was deleted. The `Announce` may name the post or its author's `Create`. A post or a reply made here goes in the group's name, as for a `Delete`, when it is in the group or in one of its threads |

1. **Only a group somebody here follows.** A group nobody here follows repeats
   nothing here.
2. **The author is kept as a person of their own server,** with nothing to
   follow. A post from an author on another server than the post's is not kept.
3. **Only the group's repeat puts a post in it.** A post that names the group
   but that the group did not repeat is kept only as any post is: when
   somebody here follows its author, and then on its author.
4. **A post is kept once.** One kept already on its author stays there when
   its group repeats it, and one kept on its group stays there; the server
   that sent it is not asked to send it again.
5. **Whether only its moderators post in it** (`postingRestrictedToMods`,
   Lemmy's and Pixelfed's) is kept with the group, for posting in it later.
6. **The sweep** ([What is sent, and when it does not arrive](#what-is-sent-and-when-it-does-not-arrive))
   sends a `Follow` of a group that was missed, as it does a person's.
7. **Its page** is a group's: `GET /actors/:alias` answers `groups` for
   `name@server`, and `GET /groups/:id` reads it as it reads a group here.
   Nobody here may change it, run it, invite to it or add followers to it,
   an administrator included, and its admins are not listed: what it
   answers that a group here would not is `authorized.edit`, `delete`,
   `administration`, `add_follower` and `invite` all false, `asks` empty and
   no `administrators`. Its `composers` and `audiences` are what posting in
   it allows (below).

### Posting in a group on another server

Somebody here who follows a group on another server posts in it, as its
followers there do (roadmap row 73):

| What | The rule |
| --- | --- |
| Who | Somebody signed in who follows it. An administrator here is no exception: the group is not this server's |
| When not | When its server says only its moderators post (`postingRestrictedToMods`), or this server allows no public posts (`MIN_CONTENT_ACCESS=registered`) |
| What | A note, a photo post, a video post, an audio post or an article, which go to other servers. A topic, a collection or a timeline stays here, and is not made in it |
| Audience | Public alone |
| Whose | The group's, written by them (`owner_id` the group, `created_by` them). The graph takes no post made here on a person of another server |

It goes out as any post of theirs goes ([Posts going out](#posts-going-out)),
with the group as its `audience`, in `to` beside the public, and named as
mentioned, as Lemmy, Pixelfed and NodeBB find a group's posts. Its words end
with the group's handle as a mention, unless they name the group already:
Mastodon, which knows no groups, shows a mention only where the words have
it, and so shows where it was posted. It is sent to their followers' servers and to the
group's inbox, which repeats it to the group's followers; a change or a
deletion reaches the group too. Not while the group's server is refused.

A reply under a post in the group, or under a reply in its thread, goes as
replies go ([Replies](#replies)): it answers whoever wrote what it answers,
has the group as its `audience` and in `cc`, and is sent to the group's
inbox, to repeat as Lemmy and Pixelfed repeat comments. Whoever wrote what it
answers hears of it from the group's repeat.

When the group goes from here (its server deleted it, or it was refused), a
post made here in it stays, with the group's node, until its author takes
it away; what came from the group, and every follow of it, goes. The sweep
sends a post in a group that was missed, as it does one's own.

## From a page on another server

Somebody reading a page of another server can follow, answer, like or
repost from where they have an account, without copying an address into a
search box (roadmap row 134). It works both ways.

**Somebody here, on a page of another server on the fediverse.** They give
their handle there, and that server reads this one's WebFinger, which lists,
for everybody on the fediverse here, where to send them:

| `rel` | `template` |
| --- | --- |
| `http://ostatus.org/schema/1.0/subscribe` | `https://example.org/authorize_interaction?uri={uri}` |
| `https://w3id.org/fep/3b86/Object` | `https://example.org/authorize_interaction?uri={object}` |
| `https://w3id.org/fep/3b86/Follow` | `https://example.org/authorize_interaction?uri={object}` |

The first is what Mastodon and Pixelfed publish themselves, at the same
path; the others are FEP-3b86's, still a draft. The web app's
`/authorize_interaction` looks up what `uri` names, a profile or a post,
through `GET /activitypub/lookup`, keeps it, and opens it, + Follow, Like and
Reply at hand. Somebody signed out signs in first and is brought back. A
post is kept as a reposted one is: public, beginning its thread, by somebody
on the server it is on; anything else is said to be not found, with a way
to search for it.

**Somebody from another server, on a page here, not signed in.** A profile
on the fediverse shows them + Follow, and a post of one, in its row of
actions, a way to answer it from their own server. Either asks their
handle, kept in their browser for next time, and
`GET /activitypub/intent?handle=…&node_id=…` answers where to send them:
their server's FEP-3b86 `Follow` or `Object` intent, else its `subscribe`
page, filled in with the profile's or the post's address here. A server
that publishes neither, does not answer, or is refused here is answered
`"error": "intent_none"`, with the `address` to search for on it. Only a
profile that chose the fediverse and a post that went out are offered;
anything else is `404 intent_not_out`. Thirty asked in ten minutes from one
address.

## Somebody who moved

Somebody on another server, followed, blocked or muted from here, moves
their account, as Mastodon, Misskey, GoToSocial and the rest let them: the
new account names the old one as another of its own (`alsoKnownAs`), and
the old one sends its followers' servers a `Move` (roadmap row 124, part 2;
[Moving](plans/done/moving.md#part-2-following-somebody-who-moved)).

**Believed** when it is signed by the old account and names it as what
moved, as everything in the inbox is checked, and when the new account,
read afresh from its own server, names the old one in its `alsoKnownAs`.
Neither may be on a server or an account this server refuses
([Servers that are refused](#servers-that-are-refused),
[Profiles that are refused](#profiles-that-are-refused)). A `Move` of
somebody nobody here has kept does nothing.

**Then,** in the background, after the inbox has answered:

| What | Done |
| --- | --- |
| The new account | Kept, as anybody looked up is |
| The old profile | Points to the new one, by the edge `edge.actor.moved.v1` ([The graph](the-graph.md)); its profile says "Moved to", with View new profile in place of + Follow (`moved_to` in `GET /people/:id`). A move back, from the new account to the old, turns it round |
| Who follows the old account from here, or asked to | Follows the new one, or asks to when it approves its followers, and stops following the old: through the graph, as by hand, so the `Follow` and the `Undo` go out as they would. Not across a block, either way; one who follows the new account already only stops following the old |
| Each of them | Is told: `actor_moved`, or `actor_moved_asked` ([Notifications](notifications.md)) |
| Who blocked the old account here | Blocks the new one too; it is told, as any block is |
| Who muted it | Mutes the new one too, until the same end, with the same choice about its notifications; told to nobody |

What is moved is moved once, so a `Move` heard again finds nothing left to
do. A follow left on a profile that moved, by a restart in the middle of
moving, is found by the sweep (below) and moved then. A move to a person on this installation is heeded when that person names
the old account among their own: moving in
([Moving one's own account](#moving-ones-own-account)).

Tried in [the lab](federation-lab.md), with GoToSocial's own move.

## Moving one's own account

A person here moves their account in from elsewhere, or away to elsewhere,
as Mastodon's people do (roadmap row 124, part 3;
[Moving](plans/done/moving.md#part-3-moving-yourself)). Both are under Settings ›
Fediverse, for somebody on the fediverse. Not to another account on this
server: changing one's username does what that would.

**Moving in.** The person names the old accounts this one also is, at most
five, each found on its own server and kept (`PUT /activitypub/aliases`).
They are this profile's `alsoKnownAs`, which the old server reads before it
lets the move start there. Its `Move` then arrives and is heeded as above:
the followers here of the old account follow this one, and their own
servers move the rest.

**Moving away,** after proving who one is again (step-up), to an account
elsewhere that names this one in its `alsoKnownAs`, read afresh
(`POST /activitypub/move`); not within thirty days of the last move.

| What | Done |
| --- | --- |
| The account | `activitypub_accounts.moved_to` and `moved_at` |
| Its description | Gains `movedTo`; its followers' servers are sent it (`Update`) |
| Its followers elsewhere | Their servers are sent a `Move`, once each, and move them |
| Its followers here | Follow the new account, or ask to, and are told; blocks and mutes of it carry over, as for anybody who moved |
| Its profile | Points to the new one (`edge.actor.moved.v1`): "Moved to", with View new profile; its handle is still found, and its posts stay |
| Its tokens | Minted without `media:write`, `likes:write`, `socialgraph:write` and `taxonomy:write` ([OAuth](oauth.md#scopes)): nothing is posted, liked, followed, blocked, muted or tagged from it. Signing in, settings and the download are left |
| Leaving the fediverse | Refused, `moved`: other servers would be told the account is gone, and the way to the new one with it |

**Coming back** (`DELETE /activitypub/move`): the signpost comes down, the
description no longer says it moved, and the account is whole again. The
followers stay with the new account; the person names the new account here
as one of their own, and moves from there to here to bring them back.
Other servers allow a move to an account only once it no longer says it
moved, as Mastodon's "cancel redirect" is the first step back; GoToSocial
also allows no second move within seven days.

## Posts going out

What is sent to another server cannot be called back, so what is sent is
narrow, and is asked of the post as it is at that moment:

1. a **note, a photo post, a video post, an audio post, an article, a
   collection or a timeline**, written here, by somebody who is on the
   fediverse. A photo post is sent as a note with its pictures, a video
   post as a note with its video, an audio post as a note with its sound,
   an article as an `Article`, and a collection or a timeline as an
   `OrderedCollection`;
2. on **their own profile**, in [a group on another
   server](#posting-in-a-group-on-another-server), or in
   [a group here on the fediverse](#a-group-here-on-the-fediverse), which
   repeats it; not on somebody else's;
3. **open to everybody**: not to members, not to followers;
4. or **a reply**, by [the rule for replies](#replies);
5. and a visitor may see it, by the graph's own reckoning.

Such a note goes to every server that has a follower of its author, once
for each server. It is sent as HTML made from its Markdown, with nothing in
it that runs; the people it names and its first ten hashtags are links, and
are listed beside the text; its language is said when its author said one. It can also
be fetched, at `/ap/notes/<uuid>`.

**A post says how many like it and how many have reposted it,** as its
`likes` and `shares`: each a `Collection` with only its `totalItems`, also
served at `/ap/notes/<uuid>/likes` and `/shares`, and never who. Mastodon
reads them when it is sent the post or fetches it, and shows them with the
likes and reposts made there since; a like made here later shows there
once the post is fetched again or changed (2026-12-27). A like here of a
post here goes nowhere else, as on Mastodon: a `Like` is sent only to the
server of the post's author.

Somebody it names on another server is a link to their profile's page, as
Mastodon writes one, and listed beside the text by their address (a
`Mention`): Mastodon's app opens a link as a profile only when it is the
page it keeps for them (roadmap row 199). Somebody here is a link to their
address: Mastodon keeps a page only on the host of the profile's address,
and ours are on the API's host, so the address is what it keeps as their
page (`linksFor` in activitypub-service's `notes.go`). A Bluesky handle
(`@ana.bsky.social`) is no profile of the fediverse, and stays words.

| Then | Other servers are sent |
| --- | --- |
| The note is changed | An `Update`, with the note as it is now |
| A location is added to it or taken off, from its page | An `Update`, said to be changed then |
| It stops being one that goes out (made for followers only, say) | A `Delete`: it is taken back |
| It is deleted | A `Delete` |

A note that never went out is deleted at nobody. Which notes went out is
kept in `activitypub_objects`: a deleted note's node is gone by the time
anybody hears of it, and that table is what still knows what it was called.

**A photo post goes with its pictures.** Each is listed with the note at an
address of this installation's, `/ap/notes/<uuid>/pictures/<n>`, with what
its author said it shows and how big it is. A server that asks is sent on
to the largest copy kept, at a signed address in storage good for a short
while, and makes its own copy and its own smaller sizes. The address gives
a picture only while its post is one that goes out, which is asked each
time: a post closed to its followers stops giving its pictures to anybody.
A message's photos go the same way, at `/ap/message-photos/<token>`, each
named by a token nobody could guess and answered only while the message
is there ([Messages](messages.md#the-fediverse)), and so does a voice note,
an M4A at `/ap/message-voice-notes/<token>`, listed as a `Document` with
the media type `audio/mp4`.
A photo post is heard of a moment before its pictures are listed, and is
not sent without them: it is looked at again after two seconds, and failing
that is found by the sweep.

**A video post goes with its video**, a GIF made into a clip included. Its
title is the first line of the note, since a note has none of its own. The
video is listed at `/ap/notes/<uuid>/video`, the largest size no taller
than 720 and no heavier than 40 MB (`ap.VideoMax`, which GoToSocial takes
of a video from elsewhere unless told otherwise; Mastodon takes 99 MB), or,
when none is, the smallest taller size that is that light, with its poster
as its `icon` at `/ap/notes/<uuid>/poster`. Both send a server that asks on
to storage, as a picture's address does, and only while the post goes out.
A video with no size that light goes as its words, linking to its page. Mastodon shows a video with no sound as a GIF, silently and on a
loop, so a clip made of a GIF is one there too, with nothing said to make
it so.

**A video's captions or subtitles go with it** (roadmap row 231 of
anahita-web; [Videos](videos.md#captions)), as PeerTube sends them:
`subtitleLanguage` on the note, each track an `identifier`, its language,
a `name` in English, and a `url`, a Link of `text/vtt` at
`/ap/notes/<uuid>/captions/<n>.vtt`, named for the file it is kept in and
sent on to storage as the video is. A track with no language is left out.
The context names them as PeerTube's does, from schema.org. Mastodon,
GoToSocial and Pixelfed leave them out; Anahita servers and PeerTube read
them. When they are changed, the post goes again as an Update.

**An audio post goes with its sound,** as Mastodon's `Audio` attachment
(`audio/mp4`) at `/ap/notes/<uuid>/video`, its square picture as its
`icon` at `/videos/<id>/files/picture.jpg` on the API (its cover, the
file's picture or its author's photo: Mastodon's player cuts a picture to
a square from its middle), and its title as the first line, as a video post's are
([Audio posts](audio.md#elsewhere)).
An audio album goes with its first four recordings, each an `Audio`
attachment named by its recording's name, the first at
`/ap/notes/<uuid>/video` and the rest at `/ap/notes/<uuid>/recordings/<n>`,
from 0; with more than four, its words end with its address here, where
they all are ([Audio albums](audio.md#audio-albums)).

**A post goes with its locations,** the ones its author chose for it (the
user, 2026-10-19: choosing one is their consent, for that post), and goes
no further than the post does:

| Where | What |
| --- | --- |
| `location` | The first location chosen, a `Place` with its `name`, `latitude`, `longitude` and its page here as `url`, as Pixelfed sends and reads one: ActivityStreams allows several, but servers that read it expect one |
| `tag` | Every location, the first included, as a `Place` with its point and its page as `href`, beside the mentions and hashtags |

The composer sends the locations with the post (`location_ids`, up to five,
on adding a note, a photo post, an article or a topic), and the graph ties
them as it makes the post, before it is announced, so the `Create` carries
them. Mastodon shows neither; Bluesky has no field for one, and nothing goes
there. Nobody's own position is ever sent (roadmap row 94). See
[Hashtags and locations](hashtags.md).

**A picture goes with how it was taken,** while its author shares it
(Settings › Privacy, "Show camera details"): `exifData` on each picture, a
list of `PropertyValue`s named after EXIF's tags, as Pixelfed sends them
(FEP-ee3a), and the same read from other servers. Never where it was taken;
Mastodon passes over it ([Camera details](photos.md#camera-details)).

**A picture goes with where its subject is:** `focalPoint` on each picture,
`[x, y]` from −1 to 1, as Mastodon sends it (`toot:focalPoint` in the
note's context), left out for the middle; the same read from other
servers, and moved again by their edits. Not for a profile's pictures,
which no server sends one for ([Focal points](photos.md#focal-points)).

**A photo or a video goes with who is in it** (roadmap row 103): each
person here tagged in it, their tag approved, as a `Mention` in its `tag`,
`@alias@domain` with their address here, beside whoever its words name.
Only somebody whose profile is on the fediverse, as for a name in the
words; a tag tells another server of nobody who has not chosen to be known
there. A tag approved or taken off sends the post again as an `Update`.
Bluesky has no tags, and nothing goes there.

A **channel's posts**, what its admins post as it, the items of its feed and
its replies, go out as a person's posts do, the channel's, to its followers
([Channels](channels.md)).

**An article goes as an `Article`** at the same address a note has
(`/ap/notes/<uuid>`), under the same rules:

| Of the `Article` | From the article |
| --- | --- |
| `name` | Its title |
| `summary` | Its first paragraph of words, as plain text, cut at a word near 300 characters; a heading, a picture, a quotation, a list or an address on a line of its own is passed over |
| `content` | All of it, as HTML made from its Markdown, as a note's is |
| `url` | Its page here, `/articles/<id>` |
| `image` | Its cover, at `/covers/<uuid>/large?v=<file>`: the file's name tells another server when the cover is new |

Mastodon shows an `Article` as its title and a link to its page here;
WriteFreely, Ghost, Friendica and the like show the article itself.
Replies, likes and reposts from elsewhere are taken on it, its changes and
its deletion follow, as for a note. A post the article shows by its
address on a line of its own stays a link.

**A collection goes as an `OrderedCollection`** (roadmap row 66;
[Collections](collections.md)) at `/ap/collections/<uuid>`, under the
same rules, made, changed and deleted as a note is:

| Of the `OrderedCollection` | From the collection |
| --- | --- |
| `name` | Its title |
| `summary` | Its description, as HTML made from its Markdown |
| `image` | Its cover, as an article's is |
| `url` | Its page here |
| `orderedItems`, `totalItems` | The addresses of the posts in it, in its order: only those a visitor could see, and only those other servers have, one sent from here or one from elsewhere |

| Then | Other servers are sent |
| --- | --- |
| A post is put in | An `Add`, the post as its `object` and the collection as its `target`, then an `Update` of the collection as it now is |
| A post is taken out | A `Remove`, likewise, then the `Update` |

Both go to the followers of the collection's author, and, for a post from
another server, to its author's server too, which learns where their post
was kept. Their `Remove` of their own post from a collection here takes it
out, as its author here can; nothing else from elsewhere changes a
collection. A collection's order changed alone is not sent: other servers
read it again when they fetch it.

**Its announcement.** Mastodon and most others have no place for an
`OrderedCollection` that is not a profile's, and show nothing. So with the
collection's `Create` goes, once, a `Note` that tells timelines of it, at
`/ap/collections/<uuid>/announcement`: its title in bold, its
description, a link to its page here, its hashtags, and its cover as a
picture. Its `tag` names the collection's own address as an object link
(FEP-e232: a `Link` whose `mediaType` is
`application/ld+json; profile="https://www.w3.org/ns/activitystreams"`),
so that an Anahita server keeping the collection knows the two are one.
Nothing after changes it; deleting the collection, or closing it to the
public, sends a `Delete` of both (roadmap row 66, decision 55). Between
Anahita servers the collection itself goes whole and stays current.

**Replies to a collection** answer its announcement, the post every
server has of it: a reply written here goes out with `inReplyTo` set to
`/ap/collections/<uuid>/announcement`, so that Mastodon shows it under
that post. A reply from elsewhere to the announcement, or to the
collection's own address, is kept under the collection, by the
collection's rule for who may reply ([Replies](#replies)).

**A timeline goes as a collection does**, at the same address, with its
announcement, its `Add` and `Remove` (decisions 47 and 58; [Timelines](collections.md#timelines)).
Only its `orderedItems` differ: each is an object of its own, in the
order of their dates, which another Anahita server reads whole and any
other finds the post in through `object`:

| Of each item | From the post's place in the timeline |
| --- | --- |
| `type` | `Object` |
| `object` | The post's address, as a collection lists it |
| `summary` | Its caption, when it has one, its lines kept |
| `startTime` | Its date, from the first moment of the year, month or day it names; a day and a time with the zone it was given in |
| `datePrecision` | How precise the date is: `year`, `month`, `day` or `minute`, Anahita's own word, declared in the context as `https://www.anahita.io/ns#datePrecision` |

**Not sent:** topics (2026-10-17: they stay here); anything in a group;
a quoted post itself, which a quote names ([Quotes](#quotes));
the card for a link. Somebody who starts following is sent what is posted
from then on, and nothing from before.

## Events going out

An event, the kind people go to (roadmap row 200), goes to the fediverse
with its **host**: the group or the channel that hosts it, or else the
person who made it. There is no switch of its own. It goes when anybody may
see it and its host is on the fediverse, and the host sends it, as an
`Event` at `/ap/events/<uuid>`, to the host's followers' servers. One a
group here hosts names the group as its `audience`.

| It says | From the event |
| --- | --- |
| `name` | Its name |
| `content` | A first line saying when, in its own zone ("Saturday 19 December 2026, 18:00 to 21:00, Europe/London"), then its description: Mastodon shows only the name and a link |
| `startTime`, `endTime` | When, in UTC |
| `timezone` | The zone it was made in |
| `eventStatus` | `https://schema.org/EventScheduled`, or `EventCancelled` once called off |
| `location`, and a `Place` in `tag` | A public venue tagged on it, as for a post |
| `url`, `image` | Its page here, its cover photo |
| `tag` | Its hashtags and the people its description names |

Never sent: who is going, where it is held, and where to join it online.

| Then | What is sent |
| --- | --- |
| Made | A `Create`, once its details are saved: graph-grpc-service says `event.actor.saved.v1` on the bus |
| Changed | An `Update`, when what would be sent differs from what was: its details are heard of more than once for one change, and what was last sent is kept, short, as `told_print` in `activitypub_objects` |
| Called off | An `Update` with `EventCancelled`, its first line saying so, as Friendica reads no status |
| Deleted, or closed to visitors | A `Delete` |
| Archived | Nothing: what other servers have stays as it was |

Somebody on another server answers it as Friendica does, to the event's
address, and the answer is a follow of the event under the profile kept for
them, made through the same rules as one here: the event goes out, it has
not blocked them or their server, the places are given under the graph's
lock, and nothing is taken once it is over or called off. Nothing is sent
back.

| They send | Here |
| --- | --- |
| `Accept` of the event | Going, or maybe when every place is taken |
| `TentativeAccept` | Maybe |
| `Reject`, or an `Undo` of an answer | The answer taken back, always |

An event with rules takes no answer from elsewhere: nobody there can agree
to them here. The answer's activity is kept in `activitypub_follows`, so an
`Undo` naming it alone finds the event. Whoever looks after the event is
told of somebody going, as of anybody; somebody elsewhere is not told here
of a change or reminded, as their server has the event sent again.

## Events from other servers

An `Event` sent by somebody elsewhere whom somebody here follows is kept as
an event of its own kind, `node.actor.activitypub-service.event.v1`, hosted
by them, its **organiser** (`edge.actor.host.v1`, from their profile). It
must be theirs, at an address on their own server, and for everybody. It is
listed, read and answered as an event here is (`/events/`, `/events/:id`,
the person's own lists), and nothing else is done to it here: it has no
admins, takes no posts and no invitations, and is not sent on.

| It says | Kept as |
| --- | --- |
| `name`, `content` | Its name and its description |
| `startTime`, `endTime` | When it is. One with no end is taken to end an hour after it starts |
| `timezone` | Its zone, when IANA names it |
| `eventStatus` `EventCancelled` | Called off |
| `url` | Its page there, where it is read in full, with where it is held and how to join it as its organiser wrote them |
| `image` | Its cover photo |

| Then | Here |
| --- | --- |
| An `Update` | It is changed. Moved, or called off, whoever answered here is told, as for any event, and reminded the day before |
| An `Update` no longer for everybody, or a `Delete` | It goes, with the answers to it |
| Its organiser removed here: refused, or gone from their server | It goes with them, with the answers to it |

**Answering it** is sent to its organiser, as Friendica reads it, by the
person answering, when they are on the fediverse: going as `Accept` of the
event, maybe as `TentativeAccept`, and taken back as the `Undo` of the last
one sent. graph-grpc-service says `event.actor.rsvp.v1` on the bus for each
answer saved or taken back, and the answer sent is kept in
`activitypub_follows` (`out`, its `state` going or maybe), so that it is sent
once and undone by name. An answer by somebody who is not on the fediverse
stays here.

**In the web app** it is an event like any, at `/events/<id>`, with its
organiser as its host and its server under About, leading to its page
there, which says where it is held. It has no tabs: nothing is posted on it
here. A time with no zone is shown in the reader's own. Search engines are
asked not to index its page here (web-shell), since its own server's page is
the one to be found.

Tried in the lab with Friendica 2026.05, both ways: an event from here in
the calendar of whoever follows its host there, and answered going or
maybe; one of Friendica's kept here, changed there, and answered from here
([Friendica and its groups](federation-lab.md#friendica-and-its-groups)).
Mastodon shows an `Event` as a post with its name and a link to its page,
and answers none.

## Quotes

Quotes between servers follow FEP-044f (roadmap rows 156 and 162), a
fediverse proposal that Mastodon and GoToSocial make quotes by: a post names
what it quotes, and the quoted post's author says, in a stamp their server
keeps, that they let it.

**A quote goes only where the post it quotes is** (roadmap row 162).
Consent to be quoted on one network is not consent to be carried to
another, though the post is public. A quote is always kept here, where both
networks meet; past that:

| A quote here of | Goes to the fediverse |
| --- | --- |
| A post here on the fediverse | As a quote: `quote` (with `quoteUri` and `_misskey_quote` for the servers that read those) naming it, and `quoteAuthorization`, a stamp this installation gives and serves at `/ap/quotes/:uuid`, made from the two posts each time it is asked for and there only while the quote is |
| A post on another server of the fediverse | Only once its author lets it. A `QuoteRequest` is sent first, once, with the quote inlined as its `instrument`, and nothing else goes out. Their `Accept` sends the quote, a `Create` with their stamp. Their `Reject` sends nothing, and takes their post out of the quote here, which keeps its words. A request never answered sends nothing: no answer is not consent. Only the quoted post's author is listened to (`activitypub_quote_requests`) |
| A post from Bluesky, or one here not on the fediverse | Nothing: the quote stays off the fediverse, decided by where the quoted post is even once it is taken out of the quote |
| A post nobody signed out may see | Nothing |

A post that quotes one since removed goes as its words, as any post does.
A post's own address pasted into a post is a link, with its card, and goes
wherever that post goes: crossing from one network to another is somebody's
own doing, never a quote's.

A quote's words end with `RE:` and the quoted post's address, in a
paragraph marked `quote-inline`, which Mastodon hides when it shows the
quote and a server that shows no quotes leads its readers by. Every post
says who may quote it, in `interactionPolicy.canQuote`, by its quote policy
or its author's: everybody (`as:Public`), its author's followers, or, for
nobody and for a reply, its author alone. Without it, Mastodon takes a post
to be one nobody may quote.

**Somebody elsewhere who asks to quote a post here** (`QuoteRequest`) is
answered by that policy: an `Accept` with a stamp, kept in
`activitypub_quote_stamps` and served at `/ap/quotes/:uuid`, or a `Reject`.
Somebody its author blocked, or on a server they blocked, is told no; so
is a request for a reply, or for a post that does not go out.

**A quote that comes in** is kept as one, the quoted post shown inside it,
when it is approved: it quotes its own author, or carries a stamp. For a
post here, the stamp this installation gave; for a post elsewhere, one read
from its author's server and checked (`interactingObject`,
`interactionTarget`, `attributedTo`). Its `quote-inline` line is then taken
out, as it shows. A quoted post not kept here is read and kept, once: what
it quotes in turn is not followed. A quote that is not approved is kept as
the words it is, with the line that leads to the quoted post.

**Who may quote a post that comes in** is read from its
`interactionPolicy.canQuote` and kept as its quote policy, followed when
its author changes it: the public, approved at once or by hand, is
anyone; its author's followers are followers; anything else, or nothing
said, is nobody, as Mastodon has it. Quote is not offered where it says no
([Quotes](permissions.md#quotes)). FEP-044f has the policy only as a hint:
the stamp is what lets a quote go out.

**Taking consent back is not built** (roadmap row 169). FEP-044f has an
author revoke a quote by deleting its stamp. Here, taking one's post out of
a quote from another server changes only what Anahita shows: the stamp is
still served, and no `Delete` is sent. A `Delete` of a stamp that comes in
is not heeded, and a quote's stamp is checked only when the quote arrives
or is changed.

## Posts coming in

A note from another server is kept when all of these are so:

1. **somebody here follows whoever wrote it.** This installation is not a
   copy of the fediverse: what nobody here asked for is not stored;
2. it is **its sender's own**, at an address on their own server;
3. it is **addressed to everybody**;
4. it has some text. A note that **answers another** is kept by
   [the rule for replies](#replies).

A note addressed to people alone, with no Public and no followers
collection, is a message, not a post: it goes to message-service
([Messages](messages.md#the-fediverse)).

It is kept as an ordinary note, owned by the node kept for its author, with
its address as its `uri`. Its HTML is kept as Markdown with nothing in it
that runs, at most 20,000 characters, dated when its author says it was
written, in the language it says. Because it is an ordinary note on the
profile of somebody followed, it is in the feed of whoever follows them
with nothing changed in the feeds.

**With pictures, it is a photo post,** which is what a post with pictures
is here: its words are the caption and its pictures, up to what a photo post
holds here (`PHOTO_MAX_FILES`), are its images,
each with what its author said it shows. From Bluesky, the pictures are a
post's `app.bsky.embed.images`, up to four, or its `app.bsky.embed.gallery`,
more than four, beside a quote or alone. So it is drawn, opened and stepped
through like any photo post, and is in its author's photos. The pictures
are copied into this installation's storage (`pictures.go`) and never shown
from where they came from; each is checked to be a picture and nothing
else, held to the limits an upload is held to, and written out again at
this installation's own sizes. They are fetched after the post is kept and
not waited for, so a post is there a moment before its pictures are.
Told of again, its pictures are not fetched again; taken away where it was
written, what is stored of it is removed.

1. **A post its author marked as sensitive keeps its pictures,** behind
   the warning it is kept with: a Note's `summary` in its author's words,
   or "Sensitive" ([Content warnings](content-warnings.md#on-the-fediverse-and-bluesky)).
2. **What a post was first kept as, it stays:** a note that later gains a
   picture is still a note.
3. **An unlisted post stays out of where posts are found** (roadmap row 229
   of anahita-web). A post addressed to everybody only in `cc`, which the
   fediverse calls unlisted, is kept with `unlisted` set, and set again by
   each Update. For anybody who follows neither its author nor the profile
   it is on, and for visitors, it is left out of custom feeds, Explore's
   Posts tab among them, a hashtag's and a location's posts, and search
   (`unlistedCondition`, `graph-grpc-service/data/repositories/unlisted.go`);
   for everybody, from trending and related posts, which are worked out
   once for all, and from what a timeline gathers
   ([Collections](collections.md#recorded-timelines)). Somebody's home page, the author's profile, its thread and the post
   opened by its address show it as any other. Posts kept before this was
   built are not marked: how they were addressed was not kept. Bluesky has no
   unlisted posts.
4. **Pictures, and a video when it is played.** A video's preview (`icon`)
   is kept as the post's picture when it has none of its own; the video is
   copied here the first time somebody plays it, and played from here
   ([Videos from other servers](videos.md#videos-from-other-servers)), with
   its captions or subtitles when it came with `subtitleLanguage`: the
   `text/vtt` Link of each track, or its plain address, as PeerTube has sent
   both. The
   post ends with a line leading to its page, `▶ the server's name`, for
   whatever reads it as words. A sound is led to as that line, until audio
   (roadmap row 137).

**A custom emoji** in a post, or in somebody's name or what they say of
themselves, is a word between colons with a picture listed beside it. The
picture is not shown yet, so the word is taken out
(`federation.WithoutCustomEmoji`): only a word that is listed as one.

**A link in it is given a card,** as a link in a note written here is:
what the page is called, what it says of itself and its picture, read by
this installation and kept in its own storage. `activitypub-service` asks
link-preview-service for it at an address the gateway sends nobody to
(`GET /internal/link-previews`, `LINK_PREVIEW_URL`), and keeps the answer
in the note's meta where a note keeps its card. Nothing the other server
says of the link is used, and no reader is sent to another site for a
picture. The card is of the first link that is to a page, not of somebody's
name or a hashtag. A post is kept without one where the page says nothing
of itself, or does not answer within six seconds. The card is read after
the post is kept and the server that sent it answered, as its pictures
are, four pages at a time: a post shows for a moment without its card.
A post changed there before its card was read is given the card of what it
says now, not of what it said.

A post that was kept before something about keeping posts was put right
can be read again from its own server:

~~~sh
docker compose exec activitypub-service /app/app-binary reread https://social.example/users/alice/statuses/1
~~~

**Its locations are tagged here** (roadmap row 82, part 4), unless the
installation says `FEDERATION_LOCATIONS=off`. Every `Place` it names, its
`location` (Pixelfed sends one with a post its author placed) and the
`Place`s in its `tag`, at most five, is matched to a location here: one of
the same name within 25 km, since Pixelfed's places are mostly cities whose
point differs from server to server; else any within 100 m. When none
matches, one is made, with its name and its point kept to four decimals
(about 11 m), put down to the post's author as a hashtag is to whoever first
used it. The post then shows among that location's posts, in trending and
nearby. When it is edited there, the locations it no longer names are taken
off. A place's own address (places.pub gives OpenStreetMap places stable
ones) is not kept yet: the graph keeps addresses only for profiles and
posts from elsewhere. Nobody's own position is read: `Arrive` and other
check-ins are not (row 94).

**Its hashtags are this installation's.** A hashtag arrives as a link to
its page on the server the note was written on. It is kept as the hashtag
alone (`federation.PostToMarkdown`), and the note is then given its
hashtags by hashtag-service exactly as a note written here is: one that is
not here yet is made, and the note is found under it with every other post
that has it. So `#gardening` in a note from elsewhere leads to this
installation's own page for it, as it does on other servers. Only its first ten
different hashtags are filed, as for a post written here ([Hashtags and
locations](hashtags.md#at-most-ten-hashtags)); the rest stay words. A hashtag in letters this installation does not take for one (see
`entities.HashtagRegexPattern`) is left the link it came as; so is one in
what somebody says of themselves.

hashtag-service is told by an event of its own,
`federation.medium.text-service.note.added|edited.v1`
(`anahita-libs/event/remote.go`), and not by the one a note written here
is announced with. Everything that listens for those would take the note
for one written here: whoever it names by `@name` would be told they were
mentioned, though the name is somebody's on another server, and its
author's followers would be notified as if by somebody here.

Changed there, it is changed here; taken away there, it is taken away here,
and only by its author: the graph removes a note from another server only
in the name of whoever it belongs to
(`graph-grpc-service/data/repositories/nodes_remote.go`).

**What they posted before they were followed.** A server sends a follower
what is posted from then on, so somebody followed today would have an
empty profile here until they next post. When somebody is first followed,
their most recent public notes, up to twenty, are read once from the list
their server keeps (`backfill.go`), each held to the same rule as a note
that is sent. Only ever from their own server, and in no more than
twenty-five requests whatever it answers. What they reposted there, up to
ten of their `Announce`s, is kept as a repost sent now is
([Likes and reposts](#likes-and-reposts)), the note read from its own server
within the same twenty-five requests, and dated when they reposted it
(`published`), so that it takes its place in their followers' feeds by then
and not at the top; one with no date is left (roadmap row 218).

**Before they are followed.** Somebody signed in opening the profile of a person on the fediverse whom
nobody here follows has the web app ask
`POST /activitypub/people/:id/refresh`, and their three latest posts are
read from their outbox's first page (`refresh.go`, `backfill.go`), so that
they can be judged before they are followed without going to their
server (roadmap row 218):

1. Their own public notes, not replies, not reposts, by the rule a note
   sent is held to, kept without its author being followed.
2. Once a day for a profile at most, whoever opens it, and thirty times in
   ten minutes for one person; in eight requests at most.
3. Not for a group, nor from a server or an account that is refused.
4. The answer waits five seconds at most, `{ refreshed, kept, done }`, and
   the reading goes on when it is not done.
5. Cleared as anything of somebody nobody follows is, after
   `REMOTE_UNFOLLOWED_DAYS` ([Posts and people that are
   removed](#posts-and-people-that-are-removed)).

**Their collections and timelines** (roadmap row 66;
[Collections](collections.md#on-other-servers)) are kept by the rule a
note is: of somebody followed from here, open to everybody, at an address
on their own server, and said to be theirs (`attributedTo`). What arrives
is never taken at its word: the collection is read again from its own
server, after the server that sent it is answered
(`collections_in.go`).

1. **From another Anahita server,** its `Create` and `Update` of an
   `OrderedCollection`, and its `Add` and `Remove` of a post, have the
   collection read again as it now is. A timeline's items carry their
   dates (`startTime`, `datePrecision`) and captions (`summary`), and it
   is kept as a timeline. The post that tells timelines of a collection
   is not kept as a post of its own; a reply to it is kept under the
   collection.
2. **From Pixelfed,** a `PostCollection`, read a page at a time. Its
   `Create` and `Update` are taken as Anahita's are, and the collections
   its profile lists (`postCollections`) are read when somebody there is
   first followed and, at most once a day, when their profile is opened
   here.
3. **Its posts** are kept ones, or read from their own servers as a
   repost's are, in its order, at most 100, as a collection here holds.
   A post that cannot be had is left out and found the next time. At
   most 100 collections are kept of one profile, ten pages of one are
   read, and one collection sent costs its server at most 60 requests.
4. **Read-only here:** a collection from elsewhere is changed only by its
   author's server, and nobody here may ask to put a post in it. Deleted
   there, it is deleted here, as a note is.

**Not kept:** polls, and video and sound that come with a post, which it
leads to with a line at its end.

## Replies

A reply here is a post with a parent and a root, its author's own, seen by
whoever may see the root: a note, or a photo or video post when it carries
pictures or a GIF or a video. Between servers it is a `Note` with
`inReplyTo`, with its pictures or its video attached as a photo or video
post's are; to Bluesky, a reply with its embed. A reply of any kind may
answer a note, a photo post or a video post (tried against Mastodon and
Bluesky on 2026-10-14).
Nothing about replies was changed for this: what is added is which of them
cross, and how.

### Going out

A reply written here is sent when its author is on the fediverse, it is
not hidden or removed, the root of its thread is open to everybody, and
**what it answers is something other servers can see**: a note that came
from another server, a note here that itself went out, or a collection
here that went out, answered at its announcement
([Collections](#posts-going-out)). So a thread of
somebody's own notes goes out whole, each after the one before, and a reply
under a note that stayed here stays here.

**A thread written in one go** (`POST /notes/…/thread`, roadmap row 101) is
heard of in no set order: its notes are announced together. A note whose
part before it, by the same writer and made within a minute of it
(`federation.WrittenTogether`), has not gone out yet sends that part first,
so the thread goes out at once and in order, on the fediverse and on
Bluesky, not at the next sweep. An older note of the writer's that never
went out still does not go out because of a reply. On Bluesky, the part
before is read from the writer's own server (`com.atproto.repo.getRecord`)
rather than the AppView, which may not have seen it yet; a part written
before the one it answers is tried again shortly, and not given up on.
Each post says it was written when it was written here, which is kept to
the second, with its note's id's last three digits as the milliseconds
(`writtenAt` in atproto-service): Bluesky lists only one of an author's
posts of the same moment, and the parts of a thread are written in one
second. A
part with pictures (roadmap row 143) is a photo post, and goes out as any
reply with pictures does. A part with a GIF, a video or a sound is made when
its file is ready, and the parts after it then, each going out as it is
made, in order ([Videos](videos.md#in-a-thread)).

It is sent with `inReplyTo` set to what it answers, by the address that
has between servers, to its author's followers and to whoever wrote what
it answers when they are on another server. They are named beside the text
as mentioned (a `Mention`) and as somebody it is for, which is what has
their server tell them; their name is not written into the reply. In a
group of another server's thread it goes to the group instead, which
repeats it ([Posting in a group on another server](#posting-in-a-group-on-another-server)).
Where it was sent beyond the followers is kept (`activitypub_objects.reply_inbox`),
so that a change or a deletion goes there too, after the reply is gone.

### Coming in

A note from another server that answers something is kept when what it
answers is known here (a note here that went out, a collection here that
went out, by its own address or its announcement's, or a note kept from
elsewhere), it is its sender's own and addressed to everybody, the thread's
root is open to everybody, and:

- **under a thread that began here**, its author may reply by the thread's
  own rule, the one `permissions.CanReply` holds everybody to: whoever the
  root's author lets reply (anyone, nobody, their followers, the people
  they follow, the people mentioned), measured by the follows between them
  in the graph, and the profile's rule for who may comment, where somebody
  elsewhere counts as a registered reader. Somebody the thread's owner or
  author has blocked is refused. Whoever wrote the reply need not be known
  already: they are looked up and kept;
- **under a thread that began elsewhere**, somebody here follows its
  author, as for any note;
- **under a thread a group of another server began**, somebody here follows
  the group, whoever wrote the reply; or the group repeated it (roadmap row
  73, [Following a group on another server](#following-a-group-on-another-server)).

Mastodon begins a reply with the name of whoever is answered, as a link to
their profile. Where that is somebody of this installation the name alone
is kept (`@ana`), which the web app shows as any mention; a link that reads
as one name and leads to another is left as it came.

It is kept under its parent like any reply, counted, and seen by whoever
may see the root and nobody more: the graph gives it its root and takes no
word from outside for which thread it is in. Whoever it answers here is
notified, as for a reply written here (notification-service hears the
event for a note kept from elsewhere). A reply to something not known here
is dropped.

**A thread that began elsewhere, read whole** (roadmap row 217). A post
that came through a repost arrives alone: its author's other parts, and
the replies of people nobody here follows, stay on their servers. So when
somebody signed in opens such a thread, the web app asks
`POST /activitypub/threads/:id/refresh` (`threads.go`), by the post or a
reply in it, and its replies are read from where it began:

1. the post's `replies` collection, as Mastodon and others give it, page
   by page, then each kept reply's own in turn, twenty levels at most;
2. each reply from its own server, signed, and kept when it is a `Note`
   open to everybody, its writer's own, at an address on their server, and
   answers the post whose collection listed it; its writer is looked up
   and kept;
3. never from a server or a profile that is refused, which is not asked;
4. once every fifteen minutes for a thread, as Mastodon does, and thirty
   times in ten minutes for one person; at most 200 replies and 400
   requests a thread. The answer waits ten seconds: `kept`, how many
   replies were kept that were not here, and `done`, whether the reading
   is over; what is not done goes on for a minute at most.

Everybody's public replies, as the thread reads on its own server, and
only when it is opened, never for threads nobody looks at (2026-12-14). A reply sent here later by somebody nobody follows is still
not kept: it is read when the thread is next opened.

Taken away where it was written, it is taken away here, the thread is
counted again (one that people here have answered is emptied and kept, as a
reply here is when it is removed after being answered: what was said under
it is theirs, and nothing sent from outside removes what was made here, but
a group's removal in its own thread, [above](#following-a-group-on-another-server)), and the news of it goes with it: the service says on the bus
that it is gone (`federation.medium.text-service.note.deleted.v1`), and
notification-service removes what it told anybody of the reply.

### Answering from here

Somebody here may reply to a note from another server that they can see.
Who its author lets reply is its own server's to say and to hold to.
Written by somebody on the fediverse, the reply is sent; written by
somebody who is not, it stays here, as a conversation among the people of
this installation, and the web app says so before it is posted.

## Likes and reposts

Both are made here as they always were, through like-service and
feed-service, and said on the bus. `activitypub-service` hears that and
tells other servers; and what other servers send is kept through the same
graph calls those services use, so a like or a repost from elsewhere is
counted, shown and told to its author like any other.

| | Going out | Coming in |
| --- | --- | --- |
| **A like** (`Like`) | Somebody on the fediverse likes a note or a reply that came from another server: its author's server is told. Taken back with an `Undo` | Of a note or a reply here that went out: kept as a like by the person kept for whoever sent it, and the author told. `Undo` takes it away |
| **A repost** (`Announce`, Mastodon's boost) | Somebody on the fediverse reposts a note other servers can see, one from elsewhere or one here that went out: their followers' servers are told, and the note's author's when it is from elsewhere. Taken back with an `Undo` | Of a note here that went out, by anybody: kept as a repost and the author told. Of a note from elsewhere, only by somebody followed from here: the note is read from its own server and kept with whoever wrote it, if it is not here already, and the repost is on the reposter's profile and in the feeds of who follows them |

1. **By somebody who is not on the fediverse,** a like or a repost of
   something from elsewhere stays here, as their reply does.
2. **Somebody the author has blocked** neither likes nor reposts what the
   author wrote; a server that is refused is not listened to at all.
3. **A like is named from who liked and what** (`/ap/activities/like-…`), so
   taking it back names it again with nothing kept. A repost that went out
   is on record like a note (`activitypub_objects`, `kind` `repost`), with
   where it went, because the repost is gone by the time its taking back is
   heard of.
4. **Taken back elsewhere, the news of it goes here:** a repost of
   something here that is undone on its own server is removed, and what its
   author was told of it with it.
5. **Nobody elsewhere is notified here:** whoever wrote something from
   another server is told by their own server.
6. **Not covered by the sweep:** a like or a repost whose word the bus lost
   is not found again. Doing it again puts it right.

## What can be done with what came from elsewhere

Somebody from another server, and what they post, are looked at here and
followed, and little else. The rules are the installation's own, in
`anahita-libs/permissions`, so every service keeps them:

| | Allowed? |
| --- | --- |
| Reading their profile, at `GET /people/<handle>` with the whole handle (`alice@social.example`) | As for any public profile. It answers with `uri` and `origin_domain`, which nothing made here has |
| Following and unfollowing them, blocking them | Yes, through the same routes as for anybody. A block ends every follow between the two, both ways, so that nothing more is delivered to their server, and their server is sent a `Block` by somebody on the fediverse, which Mastodon and what speaks to it keep to: they stop seeing the blocker's posts and answering them. Unblocking sends `Undo` of it; the follows are not made again. The sweep forgets any follow left across a block |
| Changing their profile, their settings, their pictures | Nobody, an administrator included: every route that changes a person reads them as a person of this installation, and does not find them |
| Posting on their profile | Nobody |
| Changing a post of theirs | Nobody. An administrator may remove it from this installation |
| Replying to a post of theirs | Yes: see [Replies](#replies) |
| Liking a post or a reply of theirs | Yes: see [Likes and reposts](#likes-and-reposts) |
| Reposting a post of theirs | Yes, likewise |
| Saving a post of theirs | Yes; it stays here |

## The inbox

`POST /inbox`, and `POST /ap/users/<uuid>/inbox` for each person: the same
door. It is the one place in the installation where anybody on the internet
may send anything, so nothing that arrives is acted on, or read for what it
says, until it is known who sent it:

1. **It must be signed,** and the signature must check against the key of
   whoever it names, read from that person's own server (or kept from the
   last time, and read again if the kept one no longer checks).
2. **Whoever the message says did the thing must be whoever signed it.**
   Nobody is believed about what somebody else did.
3. **Only then is it read,** and only what this installation understands is
   done: `Follow` and its `Undo`; `Accept` or `Reject` of a follow asked
   for from here; `Create`, `Update` and `Delete` of a note, a collection
   or a timeline ([Posts coming in](#posts-coming-in)); `Add` and `Remove`
   of a post in a collection of theirs kept here, and `Remove` of one's
   own post from a collection here ([Posts going
   out](#posts-going-out)); `Like` and
   `Announce` (a repost) and their `Undo`; `Update` and `Delete` of the
   person themselves; `Move` of the person to another account
   ([Somebody who moved](#somebody-who-moved)); `Flag`, a report from that
   server ([Abuse reports](abuse-reports.md#reports-from-other-servers));
   and `Create` and `Delete` of a private mention, a message
   ([Messages](messages.md#the-fediverse)).
   Everything else is answered `202` and ignored.

A message of more than a megabyte is refused. What cannot be checked is
answered `401`, and nothing is kept of whoever sent it.

## What is sent, and when it does not arrive

What is to be sent to another server is written to a table first
(`activitypub_deliveries`) and sent from there, signed by the person it is
sent for, or by the server's own actor when it is sent for nobody
(`actor_id` 0): a report, sent as a `Flag` to the server of what was
reported, when the reporter chose to tell it
([Abuse reports](abuse-reports.md#telling-its-own-server)). A post is written for every server it goes to at once, in a
statement for each five hundred servers: on a test database, a thousand
servers took 0.09 seconds, against 2.6 one row at a time. If the other
server is down it is tried again after 1, 4, 16, 64
and 256 minutes and then every six hours, for two days; if the other server
says the inbox is gone, or that what was sent is wrong, it is given up at
once. What is given up is kept in the table with the reason.

~~~sql
SELECT target, attempts, last_error, created_at
FROM activitypub_deliveries
WHERE status = 'failed'
ORDER BY created_at DESC;
~~~

The sending runs inside `activitypub-service`. Any number of copies of the
service may run: a row is handed to one of them at a time.

### What the bus lost

The service is told of what happens here (a follow, a post, a profile
closed) on a bus that can drop a message, and what it was not told of,
other servers were not told of either. So every five minutes, and a minute
after it starts, it looks for itself (`cmd/api/handlers/sweep.go`,
`data/repositories/missed.go`) at where the graph and its own records
differ:

| Found | Done |
| --- | --- |
| A follow of somebody elsewhere that their server was never asked about | It is asked. Or the follow is taken away, where it is one that cannot be: by somebody not on the fediverse, or from the lab to a real server |
| A follow their server was asked about that is no longer in the graph | Their server is told it is over |
| A public note by somebody on the fediverse, written in the last two days and since they joined, that was never sent | It is sent to their followers; in a group here on the fediverse, the group repeats it |
| A note that was sent and is gone here, deleted with its thread among them, disabled, or no longer open to everybody | Servers that have it are told to drop it |
| A note other servers have that was changed here since they were last sent it | They are sent the change |
| Somebody whose profile was changed since their followers' servers were last sent it | They are sent it as it is now |
| Somebody on the fediverse whose profile is no longer open to everybody, or is disabled or gone | They leave, as they would have |
| A follow, or a request, of somebody elsewhere who moved | It is moved to the new account, as the `Move` would have ([Somebody who moved](#somebody-who-moved)) |

Each is handed to what would have handled the event, which decides again
from the thing as it is now and does its work once however often it is
asked. So a sweep that finds nothing new sends nothing, every copy of the
service may sweep at once, and an event that was only late does no harm.
Something is not taken for lost until two minutes have passed, and at most
200 of each kind are put right in one sweep. A line in the log says what a
sweep put right; one that found nothing says nothing.

**A change is found by what is on record of what was last sent:**
`activitypub_objects.told_updated_at` for a note and
`activitypub_accounts.told_updated_at` for a person, each the thing's own
`updated_at` when other servers were sent it. A change made later than that
was never told. A row from before these were kept has none, and is compared
with when the note was made, or when the person joined the fediverse.

A note that went unsent for more than two days is not sent late, since
followers would be shown it as new.

## Signing keys and signed requests

Whatever is sent in somebody's name is signed with a key of theirs, and the
other server checks it against the public half, which it reads from their
description. What the installation asks for in nobody's name, such as a
lookup, it signs as itself (`/ap/actor`): many servers answer nobody who
does not say who is asking.

Two forms of signature are read and sent (`activitypub-service/httpsig`):

| | Draft-cavage | RFC 9421, HTTP Message Signatures |
| --- | --- | --- |
| Read | When the request has no `Signature-Input` | When it has |
| What must be signed | The target, the host, the date and, with a body, its `Digest` | `@method`, `@target-uri`, `created`, `keyid` and, with a body, its `Content-Digest` |
| Keys | RSA | RSA, ECDSA P-256, Ed25519 and ML-DSA-44, post-quantum |
| Sent | First, every time | After a 400 or 401 to draft-cavage, once; or alone, with `ACTIVITYPUB_HTTP_SIGNATURES=rfc9421` |

Each part that must be signed is one an attack goes through without, and
each has a test. A request dated, or `created`, more than fifteen minutes
from now either way is refused, and so is one past its `expires`.

A key named by a request is the one in the sender's `publicKey`, or one of
the Multikeys (FEP-521a) in their `assertionMethod` or `authentication`:
controlled by them, named on their own server, ten at most. The RSA key is
kept with the profile; the others are read from their description each
time they sign, until somebody signs with them often enough to keep them.

**Behind a proxy, the `Host` the service is given must be the one that was
asked for.** The host is part of what is signed. The gateway and the
manifests here pass it on; a proxy put in front that does not will make
every signature fail, in both directions.

1. A key is made when a person turns federation on (RSA, 2048 bits, which is
   what every server understands), and for anybody on the fediverse who has
   none the first time one is asked for: a website's, for one.
2. Beside it, an ML-DSA-44 key (FIPS 204, post-quantum), made the first time
   the profile's description is read, and published there in
   `assertionMethod` as a Multikey, `#ml-dsa-44-key`. Nothing is signed with
   it yet: that waits for other servers to read it.
3. The private halves are kept in `actor_keys`, one of each kind in use,
   encrypted by the means auth-service keeps its secrets: `CRYPT_BACKEND`
   and `CRYPT_LOCAL_KEY`
   ([Configuration](configuration.md)). **Losing that key loses every
   person's signing key,** and with it their followers elsewhere: it is in
   the backups an installation cannot do without.
4. Everybody is told the same key. A server that was told one will refuse
   what is signed with another.

## The API

Signed in, for the person themselves:

| Request | Does |
| --- | --- |
| `GET /activitypub/settings` | Whether they are on the fediverse, whether they could be, and what they are or would be called. An administrator may ask it of somebody else, with `?person_id=`, to read and not to change |
| `PUT /activitypub/settings` `{ "enabled": true }` | Turns it on or off |
| `PUT /activitypub/settings` `{ "discoverable": false, "indexable": false }` | Whether other servers may list them, and find them in search; either alone. See [Listed and found](#listed-and-found) |
| `GET /activitypub/known-profiles` | Administrators: who from other servers is kept here, for the Remote profiles tab of Server settings › Federated |
| `GET /activitypub/aliases`, `PUT /activitypub/aliases` `{ "also_known_as": ["ana@old.example"] }` | The old accounts the viewer's also is, for moving in ([Moving one's own account](#moving-ones-own-account)) |
| `GET /activitypub/move`, `POST /activitypub/move` `{ "to": "ana@new.example" }`, `DELETE /activitypub/move` | Whether the viewer's account moved; moving it away, after step-up; coming back |
| `GET /activitypub/lookup?q=@alice@social.example` | Finds somebody on another server, by handle or by the address of their profile, and keeps them; or a post, by its address |
| `GET /activitypub/intent?handle=@alice@social.example&node_id=12` | Anybody, signed in or not: where somebody from another server is sent to follow a profile here or act on a post here ([From a page on another server](#from-a-page-on-another-server)) |

~~~json
{
  "available": true,
  "enabled": false,
  "handle": "ana@example.org",
  "actor": "https://api.example.org/ap/users/0962789f-aeca-4850-ac9b-41129e3b6f46"
}
~~~

When `available` is false, `reason` says why:

| `reason` | Means |
| --- | --- |
| `site_private` | The server is for members, or shows visitors a preview |
| `site_unreachable` | The server has no address another server could reach |
| `profile_not_public` | Their profile is not open to everybody |

Turning it on when it is not available is refused with `409` and the reason.
Turning it off is always allowed.

A lookup answers with who was found:

~~~json
{
  "id": 170292,
  "type": "node.actor.activitypub-service.person.v1",
  "name": "Alice",
  "alias": "alice@social.example",
  "body": "Grows **beans**",
  "uri": "https://social.example/users/alice",
  "origin_domain": "social.example",
  "url": "https://social.example/@alice",
  "locked": true
}
~~~

For the address of a post, it answers with the post, kept here: its `id`,
its `type`, a post's, its `uri` and `origin_domain`. Otherwise it answers
with why not: `400 lookup_unreadable` (not a handle or an https address),
`404 lookup_is_here` (somebody on this installation), `404 lookup_not_found`,
`404 lookup_not_a_person` (a group, a post), `502 lookup_failed` (the other
server could not be reached or understood), `429 too_many_lookups`.

**From the command line,** for whoever runs the service and wants to know
whether it and another server can reach and understand each other:

~~~sh
docker compose exec activitypub-service /app/app-binary lookup @alice@social.example
~~~

## Leaving, and what follows a person's changes

**Leaving.** A person leaves the fediverse when they turn it off, and also
when they stop being somebody who may be on it: their profile is no longer
open to everybody, or they are disabled, archived, deleted or purged.
Either way:

- every server that knows them (the ones with a follower of theirs, and
  the ones with somebody they follow) is sent a `Delete` of the person,
  which is the one message the fediverse has for "forget them";
- here, the follows that crossed between servers are removed, both ways
  round, and the record of what they sent;
- from that moment they are not found.

**Leaving is for good, as far as other servers go.** A server told that
somebody is deleted removes them, their posts and their followers, and
remembers that it did. In the lab, GoToSocial marked the account suspended
and did not take the same person back when they turned federation on
again. So turning it on again makes a person findable here, and whether
any server they met before will know them is that server's choice.

This is what the fediverse itself does: a `Delete` of the person is how
ActivityPub servers say an account is gone, and there is no gentler
message that means "stop showing them". Staying silent instead would leave
a person's profile and posts on other servers, in public, for good.

**So that nobody leaves by accident,** the web app asks before the switch
is turned off, and the card where a profile's audience is chosen warns as
soon as anything but "everybody" is picked by somebody who is on the
fediverse, and asks once more before saving.

**A profile changed.** When somebody on the fediverse changes their name,
what they say of themselves or their pictures, their followers' servers are
sent them as they are now (`Update`). A picture's address names the file
(`/avatars/<uuid>/large?v=<file>`), so that a new profile or cover photo is
downloaded again: Mastodon keeps a picture until its address changes. A
connected Bluesky account's profile is the person's own, and is never
written from here.

**From the other side.** A profile changed elsewhere is read again from
its own server, and not taken from the message that says so. An account
closed elsewhere is removed here: the person, what they posted, in groups
too, here or elsewhere, and every follow between them and anybody here. A
post of theirs that somebody here answered is emptied and kept, as one
they take away themselves is, so that the answers keep their thread; the
person is kept as long as such a post, or a post made here in their group,
is left, and removed within two hours of the last of them going.
Only they can say so of themselves, and a stranger saying they are gone is
taken without their server being asked anything: a large server announces
every closed account to every server it knows.

## Servers that are refused

A list kept by super administrators (`federation_domain_blocks`), for the
whole server, of servers refused or limited, each with its `severity`,
`refuse` or `limit` ([Servers that are limited](#servers-that-are-limited)).
Each person may also block a server for themselves alone
([Permissions](permissions.md#blocking-a-server)). Each change to the
list, and to the profiles refused, is in the
[moderation log](moderation-log.md). A server on the server's list:

- is not listened to: what it sends is answered `403` before its key is
  even fetched;
- is sent nothing, including what was queued for it before it was refused;
- cannot have anybody on it looked up.

A name covers every name under it: `example.net` refuses
`social.example.net` too.

**It does not remove what already came from that server.** People from it
who are kept here stay, with their posts and the follows between them and
people here; nothing more arrives and nothing more is sent. They are
removed one by one, as any post or person is.

| Request | Does |
| --- | --- |
| `GET /activitypub/blocks?q=&limit=&start=` | A page of the list, by name, each with its `severity`, and `pagination.total`. `q` narrows it to the names and reasons it is found in; `limit` is 50 unless asked, 200 at most |
| `POST /activitypub/blocks` `{ "domain": "spam.example", "reason": "…", "severity": "refuse" }` | Refuses or limits a server, or changes which, or why. `severity` is `refuse` unless said, `limit` for a limit; anything else is `400 severity_unknown`. The domain may be typed as a name, an address or a handle |
| `DELETE /activitypub/blocks/spam.example` | Stops refusing or limiting it |
| `POST /activitypub/blocks/import`, a form with `file` and `apply` | Refuses and limits servers from a file; see below |
| `GET /activitypub/blocks/export` | The list as Mastodon's CSV, `refused-servers.csv` |

**Super administrators only,** like the rest of what is set for the whole
installation: refusing a server is a choice made for everybody on it, and
an administrator who is not a super administrator is answered `403`. The
reason is for the super administrators who come after, and is never sent to
the server refused. A change takes up to half a minute to take hold in
every copy of the service.

**Refusing servers from a file** (roadmap row 108 of anahita-web): a list
communities share, or another server's own, refused at once. Two shapes are
read:

| Shape | Looks like |
| --- | --- |
| Mastodon's, as it exports its own and shared lists are | `#domain,#severity,#reject_media,#reject_reports,#public_comment,#obfuscate`, a heading and one server a line, the columns in any order |
| One name a line | `spam.example`; a first line `domain` is a heading, a line starting with `#` a comment |

Mastodon's `suspend`, or no severity, is a refusal; `silence` is a limit.
`noop` has nothing like it here, and is left out rather than made into
something nobody asked for. A name obfuscated with
`*`, a line that is not a server's name, and this server itself are left
out too. A server refused already, by its own name or a name it is under,
stays as it is, with its reason. Each new one is refused with the file's
`#public_comment` as its reason, or "From `<file name>`, `<date>`". At most
10,000 lines and 1 MB: more is refused whole (`too_many_lines`,
`file_too_large`), as is a file with nothing in it (`file_empty`).

It is looked at first. Without `apply=true` nothing changes, and the answer
says what would; with it, the new ones are refused or limited in one
transaction and the answer is the same, with `applied`. `new` are the
refusals, `limit` the limits:

```json
{ "applied": false,
  "new":        { "count": 312, "some": ["spam.example", "…"] },
  "limit":      { "count": 9,   "some": ["loud.example", "…"] },
  "already":    { "count": 40,  "some": ["…"] },
  "severity":   { "count": 18,  "some": ["…"] },
  "unreadable": { "count": 2,   "some": ["bad*.example"] } }
```

`some` is the first five of each. The download is the same CSV, a refused
server `suspend`, a limited one `silence`, and its reason the public comment, so a list made here can
be shared or taken to another server, and read back by the import changes
nothing. Nothing is sent to the servers refused, as with one.

In the web app the list is in **Server settings, under Federated**, in
the **Servers** tab: each server with a chip, Refused or Limited, and why,
a search by name or reason, a button beside each to stop refusing or
limiting it, and a + in the card's header that opens a dialog to refuse or
limit another, a select saying which and a line saying what it means.
Import and Download are in the ⋮ beside it. Import first says what a file
may hold, the columns read and an example, for somebody making their own;
a file chosen opens a dialog saying what it would do, a sentence for each
kind, and changes nothing until **Refuse 312**, **Limit 9**, or **Add 321**
when there are both. The list is read a page at a
time as it is scrolled, so a list of thousands is no heavier than a list of
ten.

**How much one address may send** is limited too: 600 messages a minute to
the inbox, counted before anything is read, and answered `429` beyond
that.

## Servers that are limited

Between allowing a server and refusing it (roadmap row 210 of
anahita-web), for a large server with some it would rather not hear from:
on the same list, `severity` `limit`. A limited server is listened to and
sent to as any other, but:

1. **Its posts reach only those who follow its profiles.** For anybody
   else, and for visitors, its profiles and posts are left out of custom
   feeds, a hashtag's and a location's posts, search, the replies in a
   thread, Explore, suggestions, trending and What is on. A post is kept
   for somebody who follows who wrote it, or whose profile it is on. A
   thread started on a limited server keeps its replies from there.
2. **Somebody's home page is as it was,** for it is made of whom they
   follow; a repost by somebody here is theirs, and shown. A profile or a
   post is still opened by its address.
3. **A follow from it waits for approval,** whoever is followed, an open
   profile too, and is answered when it is approved or declined
   ([Being followed from another server](#being-followed-from-another-server)).
   On the fediverse alone: a follow on Bluesky is not asked.
4. **Notifications from it** (mentions, replies, likes, reposts, quotes)
   are not made for somebody who does not follow whoever did it. Follow
   requests still are: they are how a follow from there is approved.
5. **Nothing is removed,** and the follows already made stay.

The graph adds one condition (`limitedCondition`,
`graph-grpc-service/data/repositories/limited.go`) beside each person's own
blocked servers, built from the names `Blocks` remembers: a server that
limits none adds nothing to its queries. Suggestions and notifications ask
the table themselves, by its `severity` key. Limiting Bluesky is limiting
`bsky.app`, as a whole.

## Only chosen servers

A switch, off by default, by which this server federates only with the
servers on a list (roadmap row 209 of anahita-web), for a university
department or an organisation that wants a closed circle. Kept by super administrators, in
`federation_domain_allows`, and the switch in `federation_settings`
(`allow_only`, `on` or `off`).

With it on, a server not on the list is refused exactly as a refused server
is: not listened to, sent nothing, not looked up. What already came from it
stays. A name covers every name under it, as with a refusal, and a server
refused stays refused even when a name it is under is allowed. This server
itself is never refused. **Bluesky is one entry,** `bsky.app`, allowed or
not as a whole; refusing a handle's domain works as it does without the
switch.

| Request | Does |
| --- | --- |
| `GET /activitypub/allows?q=&limit=&start=` | A page of the allowed, by name, with `pagination.total` and `only`, whether the switch is on |
| `POST /activitypub/allows` `{ "domain": "social.example" }` | Allows a server. The domain may be typed as a name, an address or a handle |
| `DELETE /activitypub/allows/social.example` | Takes it off the list; `409 allowlist_last` for the last while the switch is on |
| `PUT /activitypub/allows/only` `{ "only": true }` | Turns the switch on or off; `409 allowlist_empty` on, with nothing on the list |

So that nobody ends federation by accident, the switch cannot be turned on
with the list empty, nor the last server taken off while it is on. A change
takes up to half a minute to take hold, as a refusal does.

In the web app it is the **Allowed servers** tab of **Server settings,
under Federated**: the switch, **Only these servers**, with a line saying
what it does now, a confirmation before it is turned on, and the list, a
search, a button beside each to take it off, and a + in the card's header
to allow another.

## Profiles that are refused

One profile at a time, from another server, refused for the whole
server by an **administrator** (`federation_account_blocks`, planned in
[plans/done/refused-accounts.md](plans/done/refused-accounts.md)). Where a server is
refused for everybody on it, this is for one account that did wrong: a
spammer on a large server, somebody harassing people from Bluesky.

It is kept by what does not change: on the fediverse the account's address
(the actor's `id`), on Bluesky its DID, whatever its handle becomes. A
refused account:

1. **is not listened to:** what it sends to the inbox is answered `403`
   before its key is fetched, and what Bluesky tells of it is passed over;
   the stream asks for it no more;
2. **cannot be looked up, followed or kept again,** by any way it might
   come: a follow, a mention, a repost of something of its;
3. **is sent nothing:** its follows are gone, and a mention of it finds
   nobody;
4. **is removed, with what is here of it:** its profile, posts, replies,
   likes and follows, and what is stored of their pictures; on the fediverse
   at once, on Bluesky within a minute. The other services are told as of a
   purge, so the reports about it are closed and what was chosen about it is
   forgotten.

Let back, it can be looked up and followed again; nothing that was removed
comes back.

| Request | Does |
| --- | --- |
| `GET /activitypub/refused-accounts?q=&limit=&start=` | A page of the list, newest first, with `pagination.total`. `q` narrows it to the names, handles and reasons it is found in |
| `POST /activitypub/refused-accounts` `{ "actor_id": 123, "reason": "…" }` | Refuses the profile kept here as `actor_id`, and removes it |
| `POST /activitypub/refused-accounts` `{ "address": "@bob@example.net", "reason": "…" }` | Refuses an account by a handle or an address, kept here or not: `@user@server`, an actor's address, a Bluesky handle (looked up at Bluesky's public service for its DID) or a DID |
| `DELETE /activitypub/refused-accounts/<id>` | Stops refusing it |

`409 is_local` for a profile made here, `409 already_refused` for one on the
list or on a refused server, `404 account_not_found` for one that cannot be
found. Both lists are served by activitypub-service, the one for Bluesky too,
and read by both services; a change takes up to half a minute to take hold in
every copy of them.

In the web app it is in **Server settings, under Federated**, in the
**Refused profiles** tab beside **Refused servers**; **Refuse on this
server** in the menu of a profile from another server; and **Refuse
account** on a report about one.

## Pictures that are removed

A picture is nearly all of what a post from another server costs to keep:
it is stored at every size a photo is. So the pictures of a post from
elsewhere are removed from storage once the post has been left alone for
`REMOTE_MEDIA_DAYS`, thirty unless said, and copied here again when
somebody asks to see them. It is what Mastodon and GoToSocial do with what
they hold of other servers, and it is on as the installation comes, since
it loses nothing that is still there to be had. `0` keeps pictures for
good.

1. **What stays.** The post, with its words, and what each picture showed.
   It says in its meta (`media_removed`) how many pictures it had, and the
   API sends that with the post: `media_removed: { count, alts, gone }`.
2. **"Left alone"** is by when the post was last written here: when it
   arrived, when its author changed it, and when its pictures were last
   copied again. Pictures that were asked for are kept as long again.
3. **Never** the pictures of a post somebody here liked, saved, answered,
   reposted or quoted, nor of one an open report is about. And nothing
   written here is ever looked at: only what has an address on another
   server.
4. **Asked for again:** `POST /activitypub/posts/:id/pictures` or
   `POST /atproto/posts/:id/pictures`, by anybody signed in who may see the
   post, sixty times in ten minutes. The post is read again from where it
   came from and its pictures are copied as they were the first time. In
   the web app it is a button where the pictures were, and it is asked at
   once on the post's own page.
5. **No longer to be had.** When the post was taken away where it was
   written, or what it is read from says it has no pictures now, the answer
   is `410 media_gone`, and the post says so from then on (`gone`), keeping
   what its pictures showed.
6. **Each service looks after what came through it,** every hour, two
   hundred posts at a time, oldest first: an installation that runs one of
   the two is covered by that one.

Avatars and covers of people elsewhere are small, one of each, and are
kept while the person is. The picture of a link's card is the link
preview service's own.

A cover a server shows for somebody who set none (Mastodon's grey pattern
at `.../headers/original/missing.png`, NodeBB's
`.../assets/images/cover-default.png`) is not copied: such a profile has no
cover here.

## Posts and people that are removed

The words of a post cost very little, and are kept far longer than its
pictures. What goes is what nobody here has a reason to keep.

| Setting | What goes | As it comes |
| --- | --- | --- |
| `REMOTE_UNFOLLOWED_DAYS` | The posts of somebody nobody here follows any more, once they have been left alone this many days | 30 |
| `REMOTE_POSTS_DAYS` | Any post from elsewhere left alone this many days, whoever follows its author | Off |
| `REMOTE_POSTS_KEPT` | All but the newest so many posts of one person elsewhere | Off |

The first is on because it removes only what nobody is reading: somebody
looked up once and never followed, or unfollowed a month ago. The other
two are for an installation that has to hold its database to a size, and
are off because **what they remove is not got back by asking**: a post
that went is read again only if its author is followed anew, and then
only their latest. `0` turns any of the three off.

1. **Never** a post somebody here liked or saved; one that anything stands
   under or on, here or elsewhere (an answer, a repost, a quote); one in a
   thread somebody here wrote in; one an open report is about.
2. **Never an answer.** Only a post that begins a thread is removed by a
   rule. An answer from elsewhere is here because it is part of a
   conversation somebody here is in.
3. **Never anything written here.** Only what has an address on another
   server is looked at, and only what is owned by somebody of another
   server. The operator's settings do not clip what the server's own people
   wrote, at any age or number.
4. **"Left alone"** is as for pictures: by when the post was last written
   here.
5. **It goes as if its author had taken it away:** with what is stored of
   its pictures, and said on the bus, so that its hashtags and any news of
   it go too.
6. **Then the person.** Somebody from elsewhere is removed, with their
   avatar and cover, when all of these hold:
   1. no post of theirs is left here;
   2. nobody here follows them, and they follow nobody here;
   3. nobody here has blocked them, and nothing ties them to anything here
      (no like, no mention);
   4. no open report is about them;
   5. they have been left alone for `REMOTE_UNFOLLOWED_DAYS`.

   Looked up again, they are read again. With that setting at `0` nobody
   is removed. A group from elsewhere ([Following a group on another
   server](#following-a-group-on-another-server)) is removed the same way,
   and its posts with it.
7. **Each service looks after what came through it,** every hour, two
   hundred posts and two hundred people at a time, the longest left alone
   first. Groups from elsewhere are looked after as people are.
8. **What a closed account left behind.** Somebody whose account was
   closed or refused, kept only for an emptied post that somebody here
   answered, or for a group of theirs with posts made here in it, is
   removed in the same round once none of that is left
   (`federation.LeftBehind`), whatever `REMOTE_UNFOLLOWED_DAYS` says.

A video from elsewhere is copied only when played, and its copy removed
`REMOTE_VIDEO_DAYS` after it was last played
([Videos from other servers](videos.md#videos-from-other-servers)).

## Bluesky

`atproto-service` lets somebody here look up an account on Bluesky and
follow it. Its posts are then kept here as they are written, and are in the
feed of whoever follows it, like the posts of anybody else they follow.

**Everybody can read Bluesky; whoever connects their own Bluesky account
can also post, reply, like, repost and follow there.** Nobody is given a
name on Bluesky by this installation. Somebody
who already has an account there can connect it, and from then on their
public notes are posted there, and a like, a repost or a reply they give
here to something from Bluesky is made there too, as that account: see [Answering on Bluesky](#answering-on-bluesky).
A channel's admins connect its own account the same way, and its posts
are posted there ([Channels](channels.md#on-bluesky)).
For everybody else such things stay here, which the web app says under the
reply being written, and their follow of somebody on Bluesky is kept here
without that account being told.

So it asks nothing of the installation but a way out to the internet: no
public name, no certificate. It works on a developer's machine as it is.
**Only a server open to read writes to Bluesky** (`SITE_READ_ACCESS` left
out or `public`), and only for somebody whose profile anybody may see. On
a server kept to its members, or one that shows visitors a preview,
connecting an account is not offered and nothing leaves; reading still
works.

### Running it

`make atproto`, or the `atproto-service` entry in `docker-compose.yml`; in
Kubernetes, `k8s/base/services/atproto.yml`. An installation that leaves it
out follows nobody on Bluesky: the web app's lookup finds no service to
ask, and offers nothing.

| Variable | Value |
| --- | --- |
| `ATPROTO_APPVIEW_URL` | Optional. The reader that is asked who an account is and what it posted. Left out, Bluesky's own, `https://public.api.bsky.app`, which asks for no account |
| `ATPROTO_JETSTREAM_URL` | Optional. Where posts are heard as they are written: one address or several, with commas between. Left out, the four Bluesky runs (`wss://jetstream1.us-east.bsky.network/subscribe` and its three siblings). More than one is better than one: see [Hearing what is posted](#hearing-what-is-posted) |
| `ATPROTO_CDN_URL` | Optional. Where pictures are fetched from, to be copied here. Left out, `https://cdn.bsky.app` |
| `LINK_PREVIEW_URL` | Where `link-preview-service` is, for the card of a link in a post. Left out, such posts have no card |
| `ATPROTO_PLC_URL` | Optional. The directory a DID is looked up in. Left out, Bluesky's, `https://plc.directory` |
| `CRYPT_BACKEND`, `CRYPT_LOCAL_KEY` (or `AWS_KMS_KEY_ID`) | The same as auth-service's. The token of each connected account is kept encrypted under them; without them nobody can connect an account and nothing is written to Bluesky |
| `SITE_READ_ACCESS` | The same as every service's. Anything but `public` (or left out) turns writing to Bluesky off |
| `FEDERATION_PROTOCOLS` | Read by auth-service, not this service: add `atproto` (`activitypub,atproto`) so that NodeInfo says the server is on Bluesky and the web app's front page says so |

The rest is what every service has: the database, the graph and file
services, the bus, and the settings for checking who is signed in.

`app-binary lookup alice.bsky.social`, run in the service's container,
looks somebody up with nobody signed in and prints who was found: the
first thing to try when Bluesky seems not to be reached.

### Looking somebody up

`GET /atproto/lookup?q=`, signed in. `q` is a handle with or without its
`@` (`alice.bsky.social`), the address of a profile
(`https://bsky.app/profile/…`), or an account's lasting name
(`did:plc:…`). The answer is the same as for somebody on the fediverse:
the person, kept here, to be opened and followed. Thirty lookups in ten
minutes for each person.

In the web app it is the same box as for the fediverse, on the search
page. How a handle is written says which network is asked:
`@alice@social.example` has its server after a second `@`, and
`alice.bsky.social` is a name of its own.

| Refused with | When |
| --- | --- |
| `400 lookup_unreadable` | What was typed is not a handle, a DID or the address of a profile |
| `404 lookup_is_here` | The handle is this installation's own name, or one under it |
| `404 lookup_not_found` | Nobody is there: never made, closed, taken down, or put away by its owner |
| `404 lookup_refused` | The handle is under a name on the list of [servers that are refused](#servers-that-are-refused), or `bsky.app` is on it, which refuses the whole of Bluesky; or the account itself is [refused](#profiles-that-are-refused) by its DID |
| `502 lookup_failed` | Bluesky could not be reached or understood |
| `429 too_many_lookups` | The limit |

### Who they are here

A node of type `node.actor.atproto-service.person.v1`, called by their
handle, with what they say of themselves, their avatar and their banner.
Both pictures are copied into this installation's storage, as for somebody
on the fediverse. Their address between servers is `at://` and their DID,
which does not change when their handle does; `origin_domain` is
`bsky.app`, where "View on bsky.app" leads.

A handle can pass from one account to another. When it does, the new
owner of the handle is shown here by their DID, written so it cannot be
mistaken for a handle (`did-plc-….invalid`), until the old account is no
longer kept here; then the new owner gets the handle. An account whose
handle no longer leads to it is shown by its DID in the same way.

Their profile is at `/people/alice.bsky.social`: a username here can have
no dot in it, so a name with one is somebody on Bluesky.

### Their posts

A post is kept only when somebody here follows whoever wrote it.
Everything on Bluesky is open to everybody, so there is no asking who a
post is for.

- **A reply is kept when what it answers is kept here,** and is put under
  it: somebody followed saying a long thing in several posts, or answering
  somebody else who is followed. A reply to something that is not kept
  here is left, since it would stand without what it answers. Replies by
  people nobody here follows are not heard as they are written: they are
  read when the thread is opened, below.
- **A repost by somebody followed is kept as their repost,** and is in
  the feed as anybody's repost is. What was reposted is usually by
  somebody nobody here follows: it is read from Bluesky, with whoever
  wrote it, and kept for the repost's sake. It is the one way a post
  arrives without its author being followed. A repost taken back goes
  (`atproto_reposts` remembers which post each was of, since taking one
  back says only its name).

It is kept the way a post from the fediverse is:

1. **Its words** become Markdown. Links stay links, a name leads to that
   account's page on Bluesky, and a hashtag is a hashtag of this
   installation, made if it is new.
2. **With pictures it is a photo post,** up to four (what Bluesky takes),
   each with what its
   author said it shows, copied into this installation's storage. What its
   author marked as not to be shown plainly (nudity, graphic media) is kept
   for its words, without its pictures.
3. **A link it carries is given a card** read by this installation itself,
   whether or not the address is in its words.
4. **A post it quotes is led to,** with a line at its end; the quoted post
   is not kept.
5. **A video is not kept; its poster is.** The still picture Bluesky's
   video service makes of it (`video.bsky.app/watch/…/thumbnail.jpg`) is
   kept as the post's picture, with the video's alt text, and the post ends
   with a line leading to its page, `▶ bsky.app`. The video itself is
   copied here from its author's own server the first time somebody plays
   it ([Videos from other servers](videos.md#videos-from-other-servers)). A post marked as
   not to be shown plainly keeps no picture, and only the line.

When somebody is first followed, their twenty most recent posts are read,
with their answers to themselves, once, so that their profile here is not empty until they next post. What they reposted
among them, up to ten (`app.bsky.feed.defs#reasonRepost`), is kept as a
repost heard now is, dated when Bluesky saw it, so that it takes its place
in their followers' feeds by then and not at the top; a post pinned out of
its place is left (roadmap row 218).

**Before they are followed:** somebody signed in opening the profile of
somebody on Bluesky whom nobody here follows has the web app ask
`POST /atproto/people/:id/refresh` (`people.go`), and their three latest
posts are read from the public reader in one request
(`app.bsky.feed.getAuthorFeed`): their own, no reply and no repost, none
of somebody who asks not to be shown to people who are not signed in.
Once a day for a profile, thirty times in ten minutes for one person,
cleared after `REMOTE_UNFOLLOWED_DAYS` as on the fediverse ([Posts coming
in](#posts-coming-in)).

A post
taken away on Bluesky goes from here, with what was stored of it. An
account that is closed goes too, with everything of theirs; one that is
only put away for a while is left as it is.

**A post changed on Bluesky** (roadmap row 219) is changed here as
Bluesky allows a change: once, in its first five minutes, and only in its
words, their languages, where its links, mentions and hashtags fall in
them, its pictures' alt text, and labels added, never taken off (Bluesky's
own rule, `post-edit.ts` in its AppView). The server that holds an account
writes whatever it is given, so a change is checked here again, against
what was kept of the post when it first came: a fingerprint of the rest of
it, its labels, and whether it was changed already (`bluesky_edit` in the
post's `meta`; `bsky/edit.go`, `cmd/api/handlers/edits.go`). A change
Bluesky would not show leaves the post as it is, as Bluesky still shows
it, and so does any change to a post kept before this was built. A moderator's
warning here stays, as on the fediverse.

**A thread, read whole when it is opened** (roadmap row 217), as on the
fediverse ([Replies](#coming-in)): somebody signed in opening a thread
from Bluesky has the web app ask `POST /atproto/threads/:id/refresh`
(`threads.go`), and its replies, everybody's, ten levels deep, are read
from the public reader in one request (`app.bsky.feed.getPostThread`),
each kept under what it answers with whoever wrote it, read once. Left
out: a reply by somebody who asks not to be shown to people who are not
signed in (`!no-unauthenticated`), somebody refused, and what Bluesky
says is gone or blocked. The same limits as on the fediverse: once every
fifteen minutes for a thread, at most 200 replies, and 100 profiles read.

### Hearing what is posted

One connection is held open to Jetstream, Bluesky's feed of everything
done on the network, and told which accounts are wanted: those somebody
here follows, ten thousand at most. With nobody followed, no connection is
made.

1. **One copy listens.** Any number of copies of the service may run, and
   one of them holds the turn (a lock in the database). When it stops,
   another takes over within half a minute.
2. **Nothing is missed while nobody listens.** The time of the last thing
   dealt with is kept (`atproto_cursor`), and a connection that begins
   again asks for what came after it. Jetstream keeps what was said for a
   limited time; a service that was down for longer than that loses what
   was posted in between.
3. **No one Jetstream is relied on.** One of them can fall behind, or stop
   passing things on, while still answering: on 2026-10-13 one of Bluesky's
   four had nothing of the last hour and the other three had all of it,
   and that cannot be told from a quiet evening by listening. So each is
   listened to for ten minutes and then the next, and each begins far
   enough back to hear again what the last three were asked for. What one
   of them kept back arrives from the next, some minutes late. With one
   address only, there is no such cover.
4. **A follow that the bus lost** is found within a minute: the service
   asks the graph who is followed, and does not rely on having been told.
5. **A post that the bus lost** is found too, within a minute or so of
   being two minutes old (`cmd/api/handlers/missed.go`,
   `data/repositories/missed.go`): a post of the kinds that go, at the top
   of its author's own profile and open to everybody, made or changed in
   the last two days and since they connected their account, that was
   never written there. It is handed to what would have heard of it, which
   decides again and writes it once (`atproto_sent`); at most 200 a minute.
   As on the fediverse ([What the bus lost](#what-the-bus-lost)), a like or
   a repost whose word was lost is not found again.

A second connection hears answers to events written from here
([Answers from Bluesky](#answers-from-bluesky)). It is told the RSVP
collection alone, from every account, since whoever answers is seldom
somebody followed here, and is made only once an event has been written
to Bluesky. It takes turns and keeps its place as the first does, under a
lock of its own (`anahita_atproto_answers`) and its own row of
`atproto_cursor` (id 2; the first is id 1).

### Answering on Bluesky

Somebody here who has a Bluesky account connects it in their settings,
under Federated, with their handle and **an app password**: a password
Bluesky lets an account make for one app and take back without touching
its own. The card says to use one and where to make it. Once it is
connected, the card offers **Import followers** and **Import following**,
each with a dialog that says how many there are before anything is done
(`import-followers` and `import-follows` below), beside **Disconnect**.
For followers it is the active ones, those Bluesky lists, with Bluesky's
own count beside them, which also takes in deactivated, deleted and
suspended accounts and is often far more;
a channel's card offers the first alone. While one runs, the card shows
how far it has got (`import-progress`), on whichever device it is opened,
and whoever asked is told when it ends.

1. **What is kept.** The password is sent once to the server that holds
   the account, found from the account's lasting name, and exchanged there
   for two tokens. It is not kept. The longer-lived token is kept,
   encrypted under the same key as auth-service's secrets
   (`CRYPT_LOCAL_KEY`); the short one is held in memory. An installation
   with no such key reads Bluesky and writes nothing: nobody is offered the
   card.
2. **What goes.** A like or a repost of a post that came from Bluesky; a
   reply under one, or under a reply that itself went there; and a note, a
   photo or video post, an article or a collection of the person's own
   that everybody may read, on their own profile. A topic does not go. Connecting an account is saying that such posts are
   posted there, as being on the fediverse is. A post on somebody else's
   profile or a group's does not go.
3. **Videos.** A video post goes with its video, a GIF made into a clip
   included, and its title as its first line: the largest size no taller
   than 720 and no heavier than 300 MB, or, when none is, the smallest
   taller size that is that light, read from storage a part at a time
   at an address only the services reach and given to Bluesky's video
   service (`video.bsky.app`), which makes it ready to play and gives it to
   the account's server; the post (`app.bsky.embed.video`) is written once
   it is ready (roadmap row 188 of anahita-web). Up to ten minutes, as
   Bluesky takes since August 2026. The steps are Bluesky's own app's:
   1. A token from the account's server for its own uploads
      (`com.atproto.server.getServiceAuth`, `lxm`
      `com.atproto.repo.uploadBlob`, `aud` the server's `did:web`), and the
      video service asked whether the account may upload one more today
      (`app.bsky.video.getUploadLimits`).
   2. `startUpload`, then each part (`uploadPart`, numbered from 1), then
      `finishUpload`.
   3. The job asked after every two seconds (`getJobStatus`) until it is
      `JOB_STATE_COMPLETED`, with the file, or `JOB_STATE_FAILED`.

   All of it within five minutes (`videoBudget`), so that one video does not
   hold back what waits behind it. A video longer or heavier than Bluesky
   takes goes as a card that leads to its page here, with its poster; so
   does one Bluesky would not take, over the account's daily limit (25
   videos or 10 GB), not made ready, or not ready in time. An account
   Bluesky hosts must have confirmed its email to post videos.

   Its captions or subtitles go with it (roadmap row 231 of anahita-web;
   [Videos](videos.md#captions)): each track with a language and no larger
   than 20,000 bytes, up to 20, uploaded to the account's server as
   `text/vtt` (`com.atproto.repo.uploadBlob`) and listed in the embed's
   `captions`, each `{lang, file}`. A track with no language, a larger one,
   or one that cannot be read or uploaded is left out, and the video goes
   without it. Captions changed here after posting are not sent: Bluesky
   changes nothing of a video once it is posted.

   An audio post goes as a video too, since Bluesky has no sound: its
   picture, the cover or its author's profile photo, still and square for
   the length of the sound, made by the worker beside the M4A
   (`audio.mp4`, [Audio posts](audio.md#elsewhere)). One with no such
   video, longer than ten minutes, with no picture or made before, or one
   Bluesky would not take, goes as its words with a card that leads to it
   here: "Listen on <site> · 0:20", its title under that, and its listening
   card as the picture (roadmap row 184 of anahita-web). An audio album goes
   as its first recording, and its words end with its address here, where
   the rest are (roadmap row 205).
4. **Articles.** An article goes as its title, as the first line, then its
   words, cut to what a post holds, with a card that leads to the article
   here: its title, its opening under it, and its cover as its picture,
   given to the account's server as a photo post's pictures are. A
   collection goes the same way, its description for its words, its card
   leading to its page here, where its posts are: Bluesky has no
   collections of posts. Putting a post in or taking it out changes
   nothing there.
5. **Pictures and cards.** A photo post goes with up to four pictures and
   what each shows; one with more goes with the first four, and its words
   end with the address of the post here, where they all are. A note goes with the card of the link in it, picture
   and all: Bluesky draws no card of its own from an address in a post, so
   the card is this installation's, as it was kept when the note was made.
   Each picture is given to the account's server first. Bluesky takes two
   megabytes for each: one that weighs more is made smaller, and written
   again as a JPEG when that is not enough. Words become
   what Bluesky takes: Markdown's marks are taken out, links and the first
   ten hashtags are marked as such, a link standing alone shown short, as
   Bluesky's app shows one, 23 characters at most with the whole address
   beside it (`bsky.ShortLink`, roadmap row 144), and what is longer than
   three hundred letters is cut
   with a mark to say so. Few are: a profile with an account there is held
   to 300 when it writes ([A profile's posts, held to 300](#a-profiles-posts-held-to-300)),
   so this is for a channel's note from its feed, a post written before
   its account was connected, or one that came while atproto-service could
   not be asked. The people it names are marked as who they are
   there (`bsky.OutPost.WithMentions`, `out_mentions.go`, roadmap row 199):
   a Bluesky handle, `@ana.bsky.social`, as a mention of that account, by
   the DID kept here or asked of Bluesky; somebody here as a mention of
   their own Bluesky account, when their posts go there already and they
   let the author mention them; somebody on the fediverse,
   `@alice@social.example`, as a link to this server's page for them,
   Bluesky having no account for them; anybody else as words; a note so cut carries a card of itself here,
   where the rest is. Not a channel's note from its feed, which is only the
   item's title, summary and link: it keeps the card of its link, picture
   and all, since the whole of it is there. A post with pictures or a video has no room for a
   card, so when it is cut its words end instead with the address of the
   post here, on a line of its own. A post that quotes one that is on
   Bluesky, from there or one of this installation's written there, is a
   quote there: the quoted post embedded as a record
   (`app.bsky.embed.record`, or `recordWithMedia` beside its own pictures,
   video or card; roadmap row 156). A post that quotes one not on Bluesky,
   from the fediverse or one here that is not written there, is not written
   to Bluesky at all, nor anything of the quoted post (roadmap row 162; see
   [Quotes](#quotes)). Whether a post from Bluesky may be quoted here is its
   postgate's say, read as it changes; a quote of it its author takes it
   out of on Bluesky is taken out here too.
   A post or a reply changed here in its first five minutes on Bluesky,
   for the first time, is written again there under its name, as it is
   now, when only what Bluesky lets change has changed: its words, their
   languages, its pictures' alt text, and a warning given, never taken
   off (roadmap row 219; `edits.go`,
   `atproto_sent.edited_at`). Later, a second time, or anything else, and
   it stays there as it was: taking it down to post it again would lose its
   likes, reposts and replies. Other servers on the fediverse are sent every
   change.
6. **Following.** Somebody connected who follows an account on Bluesky from
   here follows it there too, as their account: it is the only kind of
   follow Bluesky has, so whoever is followed is told and sees them among
   their followers. An account that follows them already is left as it is,
   and nothing is written. Unfollowing here takes back only a follow that
   was written from here: one made on Bluesky itself stays until it is
   removed there. Whoever has not connected an account follows here and
   nowhere else, and nobody is told.
7. **Blocking.** Somebody connected who blocks an account on Bluesky from
   here blocks it on Bluesky too: a block (`app.bsky.graph.block`) is
   written to their account, as Bluesky's own app writes one, and taken back
   when they unblock it here. A block made in Bluesky's app is not this
   installation's to take back. Written whatever their profile here is open
   to: a block keeps somebody away and tells nobody else.
8. **Hiding a reply.** Somebody connected who hides a reply from Bluesky
   under a post of theirs that went there, or a reply of somebody's here
   that went there, hides it on Bluesky too: it is added to the post's
   threadgate (`app.bsky.feed.threadgate`, named as the post is), the list
   of hidden replies every Bluesky app reads and tucks away. Shown again
   here, it is taken out. Only that reply is changed: replies hidden in
   Bluesky's own app, and who may reply when that was set there, are left
   as they are. Whether it is hidden is read when the threadgate is
   written, so hiding and showing again quickly writes what is so at the
   end. A threadgate holds 300 hidden replies; past that the oldest go.
   Deleting the post here removes its threadgate with it. A reply hidden in
   Bluesky's own app is not hidden here yet.
9. **What comes back.** Each connected account is asked, once a minute,
   what it was told of on Bluesky, as its own app would show it: who liked
   or reposted something written from here, who answered it, and who
   followed the account. Each is kept as the same thing from the fediverse
   is: whoever did it becomes somebody of another server here, though
   nobody here follows them, and their like, repost, reply or follow is
   theirs. The person here is told as of anybody's. Somebody they have
   blocked does none of it. What happened before the account was connected
   is not gone back for, but for its followers: whoever followed it before
   is brought here when asked, each as a follower here, quietly (see
   `import-followers` below).
10. **What is taken back there.** An account is told when somebody likes,
    reposts, answers or follows, and not when they think better of it. So
    every five minutes, and once soon after the service starts, what is
    kept here of such things is looked for on Bluesky again: who likes and
    has reposted each post that went out from here, whether each answer is
    still there, and whether each follower still follows. What is no longer
    so is removed here, with the news of it. Nothing is removed on a doubt:
    not when Bluesky could not be asked, not from a list too long to read to
    its end (more than five hundred likes), and not what arrived in the last
    three minutes.
11. **What is taken back.** Taking a like or a repost back here, or deleting
    the reply, removes it there.
12. **It arrives.** What is to be written waits in a table
    (`atproto_writes`) and is tried until it is done, for two days, as what
    goes to the fediverse is.
13. **It is not kept twice.** Bluesky tells of everything an account does,
    and whoever follows their own account here would be told of their own
    reply. Each thing written is remembered by the name it was written
    under (`atproto_sent`) and is known for this installation's own.
14. **When it stops working.** An app password that is removed on Bluesky
    ends the connection. The first thing that cannot be written marks the
    account as needing to be connected again, which the card then says.
15. **One person, one profile.** A Bluesky account that somebody here
    connected is that person. It is not also kept as somebody of another
    server: what was kept of it before it was connected (its profile here,
    its posts, and the follows of it) is removed when it is connected, and
    looking it up afterwards finds the person here.
16. **What they post on Bluesky itself is theirs here.** A post made with
    the connected account in Bluesky's own app is kept here as a post of
    the person's own, on their profile, open to everybody as it is there,
    with its pictures and the card of its link. It is a post like any they
    wrote here: it is given its hashtags, and goes to the fediverse if they
    are on it. It is not sent back to Bluesky; a like or an answer given to
    it here reaches it there; changed there as Bluesky allows, once in its
    first five minutes (roadmap row 219), it is changed here, and the
    fediverse is sent the change; deleted there, it goes from here. Only from
    when the account was connected. A reply comes too when what it answers
    is here, and sits under it: the rest of a thread posted there, or an
    answer to a post from Bluesky that is kept here. One that answers
    anything else is left, since it would stand without what it answers.
17. **Disconnecting** forgets the token. What was written stays on Bluesky,
    and can then be removed only there.
18. **Messages.** Bluesky asks, when an app password is made, whether it
    may reach the account's direct messages ("Allow access to your direct
    messages"). Whether it does is read from the short token's scope
    (`com.atproto.appPassPrivileged`, or `com.atproto.access` for the
    account's own password), when it is connected and each time its tokens
    are renewed, and kept (`atproto_accounts.messages`). Without it, a
    person's card says their Bluesky chats are not reached, with **Allow
    messages**, which connects the same account again with a new app
    password; nothing else changes. With it, their chats on Bluesky are
    read into Messages and written in from there, as their account
    ([Messages](messages.md#bluesky); roadmap row 123, phase 5).

| Request | Does |
| --- | --- |
| `GET /atproto/settings` | Whether the viewer has connected an account: `connected`, `handle`, `did`, `broken`, and `messages`, whether its app password allows its direct messages (item 18). `404 bluesky_writing_off` where the installation does not write to Bluesky |
| `PUT /atproto/settings` `{ "handle": "…", "app_password": "…" }` | Connects it. `404 bluesky_not_found`, `403 bluesky_denied` for a password that is not taken, `409 bluesky_taken` when somebody else here connected that account, `502 bluesky_failed`. Ten tries in ten minutes |
| `DELETE /atproto/settings` | Disconnects |
| `GET /atproto/settings/import-follows` | What that would do, before it is done: `following`, how many accounts the viewer follows on Bluesky; `most`, the most followed here in one go; `posts_of_each`, how many posts of each are read |
| `POST /atproto/settings/import-follows` `{ "limit": 25 }` | Follows here the accounts the viewer's Bluesky account follows already, the ones followed most lately first: `limit` of them, 25 when none is said and 500 at most, leaving out whoever is refused or blocked. Answered `202` at once and carried on with afterwards: each account is kept and has its recent posts read, which for a long list takes minutes. Nothing is written to Bluesky. Three times an hour |
| `GET /atproto/settings/import-progress` | How far each import has got, the viewer's or with `profile_id` a channel's: `followers` and `follows`, each `{ state, done, total, added, updated_at }` or null when none was asked for in the last day. `state` is `running`, `done`, or `stopped` for one that stopped before its end, as by a restart, or has not moved for two minutes; asked for again, it brings whoever is still missing. Kept in Valkey a day. Asking for either import while it runs is refused, `409 import_running`. When one ends, whoever asked for it is told (`bluesky_followers_imported`, `bluesky_follows_imported`, [Notifications](notifications.md)) |
| `GET /atproto/settings/import-followers` | How many follow the viewer's Bluesky account, or with `profile_id` a channel's they look after, read from Bluesky's list, up to the most brought here: `followers`, how many it lists, the active ones; `more`, true when it lists more than `most`; `counted`, Bluesky's own count, which takes in accounts it no longer lists (deactivated, deleted or suspended) and is often far more; `most`, the most brought here, the ones who followed most lately (`ATPROTO_FOLLOWERS_MOST`, 1,000 when not set) |
| `POST /atproto/settings/import-followers` | Makes whoever follows that account on Bluesky a follower here, the ones who followed most lately first, up to `most`, leaving out whoever is refused or blocked, or follows here already. Each follow is the follower's own record on Bluesky, checked there with the rest (item 10). Nobody is told of each one (`quiet` on the graph's follow, [Notifications](notifications.md)), and their posts are not read. Answered `202` at once and carried on with afterwards: the list is read first, and the progress's `total` is how many it holds, not Bluesky's count. Nothing is written to Bluesky. Three times an hour |

`ATPROTO_PLC_URL` is where the server that holds an account is looked up:
left out, `https://plc.directory`.

### A profile's posts, held to 300

A profile with a Bluesky account connected, a person's or a channel's, posts
there too, one post on Bluesky for each here. Bluesky takes 300 letters in a
post, so such a profile's notes, replies, a thread's notes, and the words of
its photo, video and audio posts are held to 300 when they are written and
when they are changed, whoever they are for: a post seen only here could be
made public later, and is expected to read the same in both places (roadmap
row 224 of anahita-web). Longer words are refused with 422 and
`post_too_long`, with `max_length`, and nothing is saved. Splitting them
into a thread is the writer's, in the composer, which counts the same; the
server never splits a post.

| What | Where |
| --- | --- |
| Whose limit | The profile a post is written as: a person on their own profile, a channel on its own (`handlers.OwnPost`); a reply's writer, a person or the channel it is written as (`handlers.OwnReply`). A post a person writes on a group or an event is not held to theirs, since it does not go to Bluesky |
| Who says | atproto-service, asked by text-, photo- and video-service over the installation's own calls (`GET /internal/post-limits?profile_id=`, `servicecalls.PostLimitsPath`): 300 while the account is connected and working, nothing otherwise, and nothing where the installation writes nothing to Bluesky (`internal.go`). With it, `caption_max_bytes`, the 20,000 bytes a video's caption file may be in a post that goes to Bluesky (roadmap row 231; [Videos](videos.md#captions)) |
| When it is asked | Only for words longer than 300 (`posts.ShortestElsewhere`), so most posts are never asked about (`handlers.TooLong`) |
| Where it cannot be asked | An installation without atproto-service, or while it is down: posts are held to 500 as everywhere, and one longer than 300 is cut there, with a card back here |
| Where it is | `anahita-libs/posts/limits.go`, `anahita-libs/handlers/post_limit.go` |

Before v1.18.1, atproto-service split a long note into a thread of its own
on Bluesky. That was taken out: the parts it wrote stay on Bluesky, and are
no longer changed or deleted from here.

### Events on Bluesky

An event anybody may see is written to Bluesky by its host, the person who
made it or the channel that hosts it, when the host has connected an
account (roadmap row 200). It goes as Lexicon Community's calendar record,
which Bluesky's app does not show, and a post leading to its page here,
which it does. An event a group hosts is not written: a group connects no
account.

| Record | What it says |
| --- | --- |
| `community.lexicon.calendar.event`, in the host's account | Its name, its description, when it starts and ends, `mode` (`#inperson`, `#virtual` when there is only a way to join online, `#hybrid` when there are both), `status` (`#scheduled`, or `#cancelled` once called off), and its page here in `uris`. Never where it is held, nor how to join |
| A post, in the host's account | Its name, and when it is in its own zone ("Saturday 9 January 2027, 18:00 to 21:00, Europe/London"), with a card to its page |
| `community.lexicon.calendar.rsvp`, in the answerer's account | An answer here, by somebody who connected an account: `#going`, or `#interested` for maybe, naming the event's record by its address and CID |

| Then | On Bluesky |
| --- | --- |
| Changed or called off | The record is written again, under the same name. The post stays as it was: a post cannot be edited there |
| Deleted, or no longer for everybody | The record and the post are taken away |
| Archived | Nothing |
| An answer changed, or taken back | The RSVP record written again, or taken away |

#### Answers from Bluesky

An RSVP record, `community.lexicon.calendar.rsvp`, made in any account and
naming an event's record written from here, is an answer to the event, by
the profile kept here for whoever made it (heard on a connection of its
own: [Hearing what is posted](#hearing-what-is-posted)).

| The record says | Here |
| --- | --- |
| `#going` | Going; maybe when every place is taken |
| `#interested` | Maybe |
| `#notgoing`, or the record taken away | The answer taken back |

It goes through the same rules as an answer here: the event is still one
that goes to Bluesky, its host has not blocked them, they may see it, and
places are given under the graph's lock. An event with rules to agree to
takes no answer from Bluesky, since they cannot be agreed to there. An
RSVP to anything else is passed over, and so are records written from
here, those of an account somebody here connected (whose answers here are
their own) and those of a refused account. Which event each record
answered is kept (`atproto_answers`), since a record taken away is heard as
its name alone.

What is heard on the bus is what is written: `event.actor.saved.v1`, the
event's profile changed or gone, and `event.actor.rsvp.v1`. Nothing looks
for a message the bus lost, and an event made before its host connected an
account is written the next time it is saved.

### Reports

Somebody here who reports a post or a profile from Bluesky, and whose own
Bluesky account is connected, may tick "Also tell Bluesky": the report is
made from their account, through their account's server, to Bluesky's
moderation service, as Bluesky's own app makes it, and Bluesky's
moderators see who made it. Bluesky has no reports from one server to
another ([Abuse reports](abuse-reports.md#telling-its-own-server)).

### What is not there yet

Likes given on Bluesky to
posts that came from there are not read, nor how many a post has; replies
by people nobody here follows are read only when their thread is opened; videos are led to, not kept; a reply
hidden in Bluesky's app is not hidden here.
The list of [servers that are refused](#servers-that-are-refused) is read
by this service and still edited through `activitypub-service`, so an
installation that runs this service alone cannot change it from the web
app.

## Where the code is

| What | Where |
| --- | --- |
| Bluesky | `atproto-service/`: `bsky/` (the reader, a post's words, Jetstream), `cmd/api/handlers/` (`lookup.go`, `posts.go`, `reposts.go`, `threads.go` (a thread read whole when it is opened), `backfill.go` and `people.go` (the latest posts of somebody not followed), `stream.go`, `events.go`, `own.go` (one's own Bluesky posts brought in), `edits.go` and `bsky/edit.go` (a post changed there or here, as Bluesky allows), `import.go` (importing follows), `reactions.go` and `verify.go` (what people on Bluesky do in return, and what they took back), `media.go` and `retention.go` (pictures and posts removed after a while); writing: `settings.go`, `out.go` (what is written, and when), `out_write.go` (a record, as Bluesky takes it), `out_media.go` (its pictures, video and covers), `out_tokens.go`, `out_quotes.go`, `events_out.go` and `events_in.go` (events, and answers to them), `hidden.go` (hidden replies, by threadgate), `reports_out.go` (a report made from a person's own account), `bsky/session.go`, `bsky/outgoing.go`), tables `atproto_actors`, `atproto_answers`, `atproto_cursor`, `atproto_reposts`, `atproto_accounts`, `atproto_sent`, `atproto_writes` |
| What both protocols share | `anahita-libs/federation/`: pictures (`pictures.go`), removing and restoring them (`media.go`), cards (`cards.go`), refused servers (`blocks.go`), a post's words (`content.go`), where a quoted post is (`quoted.go`) |
| The service | `activitypub-service/` |
| Who is on the fediverse | `cmd/api/handlers/handlers.go`: `siteFederates`, `mayFederate`, `federating` |
| WebFinger and host-meta | `cmd/api/handlers/discovery.go` |
| Quotes (FEP-044f) | `cmd/api/handlers/quotes.go` (a quote going out, its stamp, `QuoteRequest`s both ways, quotes coming in), `ap/quote.go`, tables `activitypub_quote_requests` and `activitypub_quote_stamps`; where a quote goes, `quoteStaysHere` and `askFirst`; on Bluesky, `atproto-service/cmd/api/handlers/out_quotes.go` (`quoteStaysOff`, `quotedRef`), `bsky/outgoing.go` (`WithQuote`) and postgates in `posts.go` (`postgated`); both, `anahita-libs/federation/quoted.go`; who may quote a post from elsewhere, `anahita-libs/permissions/quote.go` (`quotePolicyOf`) |
| A person's description | `cmd/api/handlers/actor.go`, `ap/actor.go` |
| The addresses of things | `ap/addresses.go` |
| Keys | `keys/`, `cmd/api/handlers/keys.go`, table `actor_keys` |
| Signing and checking requests | `httpsig/` |
| Reading from other servers | `fetch/`, over `anahita-libs/safehttp` |
| Who somebody elsewhere is, and what is believed of it | `remote/` |
| What the bus lost | `cmd/api/handlers/sweep.go`, `data/repositories/missed.go` |
| Replies | `cmd/api/handlers/replies_in.go`, `notes.go` (`answers`), `threads.go` (a thread read whole when it is opened) |
| Likes and reposts | `cmd/api/handlers/likes.go`, `reposts.go` |
| Pictures and cards of posts from elsewhere | `cmd/api/handlers/pictures.go`, `cards.go`, over `anahita-libs/federation` |
| Looking somebody up | `cmd/api/handlers/lookup.go`, table `activitypub_actors` |
| Their picture, and their earlier posts | `cmd/api/handlers/avatar.go`, `backfill.go` |
| The inbox, and being followed | `cmd/api/handlers/inbox.go`, table `activitypub_follows` |
| Following from here | `cmd/api/handlers/events.go`, listening for `edge.follow.*` on the bus (`AMQP_ADDR`) |
| Posts going out | `cmd/api/handlers/notes.go`, `ap/note.go`, listening for `node.medium.*`, table `activitypub_objects` |
| A group here repeating its posts | `cmd/api/handlers/groups_here.go`, table `activitypub_group_announces` |
| Collections | `cmd/api/handlers/collections.go`, `ap/collection.go`, listening for `edge.item.*` |
| Posts coming in | `cmd/api/handlers/inbox.go`: `received`, `withdrawn` |
| Somebody who moved | `cmd/api/handlers/moving.go`; `alsoKnownAs` read in `remote/actor.go` |
| Moving one's own account | `cmd/api/handlers/moving_yourself.go`; the tokens of a moved account: `auth-service/data/services/jwt.go` (`withheldIfMoved`), `anahita-libs/constants/oauth_scopes.go` (`OAuthScopesWithheldWhenMoved`) |
| Leaving, and profile changes | `cmd/api/handlers/leaving.go`; from the other side, `inbox.go`: `forget`, `refreshed`; the graph's `DeleteRemoteActor` |
| Servers that are refused | `cmd/api/handlers/blocks.go`, `data/repositories/blocks.go`, table `federation_domain_blocks` |
| What NodeInfo says is spoken | `auth-service/cmd/api/handlers/node_info.go`: `federationProtocols` (`FEDERATION_PROTOCOLS`) |
| What may be done with what came from elsewhere | `anahita-libs/permissions` (`remote_test.go` holds the rule); `actor-service/cmd/api/handlers/person.go`: `personTypeOf` |
| What is sent | `cmd/api/handlers/deliver.go`, `ap/activity.go`, table `activitypub_deliveries`, over `anahita-libs/federation` (`queue.go`) |
| The installation's own actor | `cmd/api/handlers/instance.go` |
| A person's choice | `cmd/api/handlers/settings.go`, table `activitypub_accounts` |
| The gateway's routes | `nginx/nginx.conf`: `/.well-known/webfinger`, `/.well-known/host-meta`, `/inbox`, `/ap/`, `/activitypub/` |
| `ACTIVITYPUB_LAB` | Lets the service fetch from private addresses. For [the lab](federation-lab.md) only; refused with `ENV=prod` |
| What it shares with the Bluesky service to come | `anahita-libs/federation`, `anahita-libs/site` |

## Further reading

The standards behind each part, for anybody who wants them from the source.

### ActivityPub and the fediverse

| Read | For |
| --- | --- |
| [ActivityPub](https://www.w3.org/TR/activitypub/) | The protocol: actors, inboxes and outboxes, and the activities between them. A W3C recommendation |
| [Activity Streams 2.0](https://www.w3.org/TR/activitystreams-core/) and [its vocabulary](https://www.w3.org/TR/activitystreams-vocabulary/) | The shape of what is sent: `Note`, `Article`, `Follow`, `Like`, `Place` and the rest |
| [WebFinger, RFC 7033](https://www.rfc-editor.org/rfc/rfc7033) | How `@ana@example.org` is found ([What a person is called](#what-a-person-is-called)) |
| [Mastodon's security notes](https://docs.joinmastodon.org/spec/security/) | HTTP signatures as the fediverse signs requests ([Signing keys and signed requests](#signing-keys-and-signed-requests)) |
| [NodeInfo](https://nodeinfo.diaspora.software/) | How a server says what it is and what it speaks |
| [Fediverse Enhancement Proposals](https://codeberg.org/fediverse/fep) | What servers agree on beyond the standard, one proposal at a time |
| [activitypub.rocks](https://activitypub.rocks/) and [SocialHub](https://socialhub.activitypub.rocks/) | Where the people who build the fediverse write and talk |

### Our neighbours

How to better communicate with three of our neighbours on the fediverse:
what each receives from this server and how it shows it, and how this
server meets it, read from their own code:

| Read | For |
| --- | --- |
| [Federating with Mastodon](federation-mastodon.md) | Our largest neighbour: articles shown as a title and a link, up to four pictures, every id served exactly where it points |
| [Federating with Pixelfed](federation-pixelfed.md) | A home for pictures: picture posts and the conversations under them, each picture in a format it shows |
| [Federating with GoToSocial](federation-gotosocial.md) | The neighbour in the federation lab: everything signed, draft-cavage, and posts that say who may reply, like and repost |

### The AT Protocol and Bluesky

| Read | For |
| --- | --- |
| [The overview](https://atproto.com/guides/overview) | The ideas: identities, repositories, relays and app views |
| [The specifications](https://atproto.com/specs/atp) | The protocol itself, among them [DIDs](https://atproto.com/specs/did) and [Lexicon](https://atproto.com/specs/lexicon), its schemas |
| [Bluesky's API docs](https://docs.bsky.app/) | The app's own records and endpoints, which [Bluesky](#bluesky) here reads and writes |
| [Bluesky and the AT Protocol: Usable Decentralized Social Media](https://arxiv.org/abs/2402.03239) | Why it is designed as it is, by the people who designed it |
