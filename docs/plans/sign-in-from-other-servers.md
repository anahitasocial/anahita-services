# Signing in with a fediverse or Bluesky account (roadmap row 252)

*Raised by the user on 2026-12-26 while direct messages (row 123) were
refined; planned the same day. Not begun. See anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order.*

## Contents

1. [Why](#why)
2. [What it is and is not](#what-it-is-and-is-not)
3. [Decided by the user](#decided-by-the-user)
4. [How each network proves who somebody is](#how-each-network-proves-who-somebody-is)
5. [The linked account](#the-linked-account)
6. [Still open](#still-open)
7. [What exists today](#what-exists-today)
8. [Phases](#phases)
9. [How it would be checked](#how-it-would-be-checked)
10. [Documentation](#documentation)
11. [Status](#status)

## Why

The user's words, on 2026-12-26: "if we allow authentication using a
fediverse or bluesky account, people can setup their own chat servers and
have people from both universes communicate with each other." People
already sign in to apps of the Atmosphere with their Bluesky account, and
most fediverse servers offer OAuth: somebody should not need a new account
to talk to people on an Anahita server.

It is also the clean way to chats that mix the two networks (row 230):
everybody in such a chat is on the Anahita server as themselves, and
nobody's words are carried to a network they did not write to under
somebody else's account. The messaging recipe (row 253) rests on it.

## What it is and is not

1. **It is signing in, and the first time signing up.** Somebody types
   their handle, `alice@social.example` or `alice.bsky.social`, approves
   on their own server, and is signed in here. The first time, a linked
   account is made for them, by the server's registration rules.
2. **It keeps who they are.** No new handle and no new profile: they are
   the profile Anahita already keeps for them, from their own server.
3. **It takes no password and keeps none.** Their own server proves who
   they are, each time.
4. **It is not Google, GitHub or Facebook buttons** (the user, 2026-12-26).
   It takes identities from servers of the fediverse and the Atmosphere
   alone. An organisation's own accounts are row 159
   ([Signing in with an organisation's own accounts](organisation-sign-in.md)).
5. **It is not moving an account here.** Their home server stays their
   home; moving is [Federation](../federation.md#moving-ones-own-account).

## Decided by the user

On 2026-12-26:

1. **Both networks:** AT Protocol accounts, Bluesky's and any other, and
   ActivityPub accounts on servers that offer OAuth.
2. **A linked account, made at the first sign-in,** not webfinger and a
   profile alone: somebody signed in needs a session, their own settings
   and something the server's administrators can act on.
3. **No sign-in buttons of commercial platforms.**
4. **Anahita supplies identities too, in both ways, each configured for
   what it is for** (the user, 2026-12-26: "Each scenario has its own
   applications; it would be a matter of configuring them for each
   scenario"). For a cluster of servers under one operator, one of them
   the identity provider and the rest its consumers, each with an account
   and a profile of its own: row 159. For anybody from any Anahita server,
   signing in elsewhere as their own profile: this row
   ([Anahita servers](#anahita-servers)).

## How each network proves who somebody is

auth-service is an OAuth server already, for Anahita's own apps. This makes
it an OAuth client of other servers too.

### AT Protocol

AT Protocol has one way, which Bluesky's own apps use:

1. The handle gives the DID, and the DID document the person's PDS.
2. The PDS names its authorization server
   (`/.well-known/oauth-protected-resource`), which says where to send them
   (`/.well-known/oauth-authorization-server`).
3. Anahita is a client known by a document of its own at an address on
   the server, which is its client ID: no registration. A pushed
   authorization request, PKCE and DPoP, as AT Protocol requires.
4. The scope asked for is `atproto` alone: who they are, nothing written
   as them.
5. The token's `sub` is their DID. It must resolve to the same PDS whose
   authorization server gave it, or it is refused: a server cannot vouch
   for somebody it does not host.

### ActivityPub

ActivityPub defines no sign-in. Drafts exist: FEP-d8c2, an OAuth profile
for ActivityPub, and the W3C Social Web Community Group's task force on
OAuth for the ActivityPub API. What most servers people use offer today is
Mastodon's OAuth API (Mastodon, GoToSocial, Pixelfed, Akkoma and others):

1. The handle gives the profile, by webfinger.
2. The profile's server gives its OAuth addresses by
   `/.well-known/oauth-authorization-server` (RFC 8414; Mastodon since
   4.3), or by the addresses in the profile's `endpoints` where a server
   has them (FEP-d8c2).
3. Anahita registers itself once with each server (`POST /api/v1/apps`,
   Mastodon's own, for it has no standard registration), kept per server.
   Where a server accepts a client ID document, as AT Protocol does, it is
   used instead.
4. The scope asked for is the narrowest that reads one's own profile:
   `profile` (Mastodon since 4.3), else `read:accounts`. PKCE.
5. `GET /api/v1/accounts/verify_credentials` says who signed in. Its
   profile must be the one webfinger found, on the same server that gave
   the token, or it is refused.
6. Servers without Mastodon's API (Misskey has MiAuth) are not taken at
   first: when somebody asks.

### Anahita servers

An Anahita server speaks ActivityPub, and could be taken as one above.
auth-service is an OpenID Connect provider already, so another Anahita
server is signed in from by OpenID Connect instead:

1. The profile's server gives its OpenID Connect discovery document
   (`/.well-known/openid-configuration`), which says it is an Anahita
   server, and where to send people.
2. Anahita is known there by its client ID document, with no
   registration: that is row 236 (signing in from any client), which this
   part waits for. Until then, an Anahita server is signed in from as any
   ActivityPub server with Mastodon's API would be, if it offers it, or
   not at all.
3. The ID token's `sub` is the person's id there, its issuer that server,
   checked against its keys, with the audience and a nonce; their
   profile's address read from it must be the one webfinger found.
4. The scope asked for is `openid` and `profile`: who they are, nothing
   written as them.

**Which of the two ways a server takes is the operator's setting,** for
each provider:

| Way | For | An account on the consumer | Set up by |
| --- | --- | --- | --- |
| A provider the operator chooses (row 159) | A cluster under one operator: a university's faculties, a company's teams | Its own, with a profile of its own and its own followers and posts | The operator, naming the provider in the consumer's settings |
| Any Anahita server (this row) | Anybody from any Anahita server, with nothing set up between the two | A linked account, under the profile they have on their own server | Nobody: on when signing in from other servers is on |

### For both

1. **Safety:** PKCE and `state` always; servers over HTTPS only, fetched
   through `safehttp`; a server this one refuses ([Federation](../federation.md))
   cannot be signed in from, nor a limited one where the operator says so.
2. **Nothing kept of theirs** but what proves the link: their server, and
   its name for them (the DID, or the profile's address). Their tokens
   there are dropped once used, unless a later phase asks to write as them
   (Bluesky chat, below).

## The linked account

1. **A row in the table of linked identities** that row 159 adds
   (the supplier, its name for the person, the account here): one table
   for both rows, built by whichever comes first.
2. **Under the profile Anahita keeps for them** (`atproto-service`'s or
   `activitypub-service`'s), not a new person here. A session's viewer is
   that profile.
3. **By the server's registration:** open, by invitation or by approval
   ([Registration](../registration.md)), the terms and the server's rules
   agreed to as by anybody; signing up from other servers can be turned
   off.
4. **What they may do is in their tokens' scopes,** which the server gives
   linked accounts (`messages:read`, `messages:write`, and their own
   settings), so that each service already checks it.
5. **Their settings are their own here:** who may message them, blocks,
   mutes, what they are told of.
6. **The administrators act on it** as on any account: disabled, with an
   appeal, reported.
7. **When their home server is gone or refuses them,** they cannot sign in
   again, and a session ends when it is next renewed. A profile purged
   there takes the linked account with it, as any purge does now.

## Still open

For the user to decide when it is begun. Claude Code's proposals after
each.

1. **Where their chats live.** A chat between somebody signed in here and
   people here: kept on this server alone, or also sent to their home
   server, as it is now? *Proposed:* here alone, no copy on both sides and
   nothing twice; what a messaging recipe wants. A chat begun from their
   home server goes on as now.
2. **What a linked account may do besides messages.** *Proposed:*
   messages only at first, by its scopes; following, replying and
   reacting to posts later if asked, for then they are close to members,
   and the server answers for them more.
3. **The only way in.** May a server take sign-ups from other servers
   alone, with no accounts of its own besides its administrators?
   *Proposed:* yes, a registration mode of its own, for the messaging
   recipe.
4. **Shown on the sign-in page.** *Proposed:* one more line under the
   usual form, "Sign in with your fediverse or Bluesky account", which
   asks for a handle; the operator may turn it off.
5. **Writing in Bluesky chats as themselves.** AT Protocol's OAuth has a
   permission for chat (`transition:chat.bsky`): with it, a Bluesky
   person signed in here could write in their Bluesky chats from here,
   with no app password, and so could people here who connect Bluesky.
   *Proposed:* a later phase, after the sign-in works.

## What exists today

1. **auth-service as an OAuth server and OpenID Connect provider** for
   Anahita's apps ([OAuth scopes and clients](../oauth.md)), with scopes
   each service checks, `messages:read` and `messages:write` among them.
2. **Profiles from other servers,** kept by activitypub-service and
   atproto-service, found by handle ([Federation](../federation.md)).
3. **Registration modes and onboarding** ([Registration](../registration.md)).
4. **Purges** of a profile gone from its own server, which every service
   hears.
5. **Messages** with people of other servers in them
   ([Messages](../messages.md)).

## Phases

1. **The core and AT Protocol:** the table of linked identities (shared
   with row 159), the client document, the flow and its checks, a linked
   account by the server's registration, a session whose viewer is the
   profile kept for them, the scopes given. About a session and a half.
2. **ActivityPub:** discovery, registration per server, the flow,
   `verify_credentials` and its checks; other Anahita servers by OpenID
   Connect once row 236 is built. About a session.
3. **The web app:** the line on the sign-in page, what somebody signed in
   from elsewhere sees (Messages, their settings), the onboarding of a
   first sign-in. About a session.
4. **Messages for linked accounts,** as decided in Still open 1, tried on
   the development stack against Mastodon and GoToSocial in the
   federation lab, and a Bluesky test account. About a session.

## How it would be checked

1. Somebody on a Mastodon server, and somebody on Bluesky, who have never
   been here sign in with registration open and have a linked account
   under their own profile; with registration by invitation, they are
   refused unless invited.
2. A token whose DID resolves to another PDS, or whose
   `verify_credentials` names a profile on another server, is refused.
3. A server this one refuses cannot be signed in from.
4. A linked account's token reaches messages and its own settings, and
   is refused elsewhere.
5. A profile purged on its own server takes its linked account with it;
   a disabled linked account cannot sign in.

## Documentation

1. `docs/signing-in.md`: a way in, from other servers.
2. `docs/registration.md`: linked accounts and the registration modes.
3. `docs/oauth.md`: auth-service as a client of other servers, and the
   scopes of linked accounts.
4. `docs/features.md`: "Sign in with an external provider", which FediDB
   asks, yes once it is built.
5. anahita-web's sign-in page, onboarding and both changelogs.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. The core and AT Protocol | ⬜ | After row 123 is closed; order on the roadmap |
| 2. ActivityPub | ⬜ | Other Anahita servers by OpenID Connect after row 236 |
| 3. The web app | ⬜ | |
| 4. Messages for linked accounts | ⬜ | Waits for Still open 1 |
| Writing in Bluesky chats as themselves | ➖ | Later, Still open 5 |

Planned 2026-12-26, from the user's words that day.
