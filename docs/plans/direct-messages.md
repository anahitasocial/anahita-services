# Direct messages, and being found on the fediverse (roadmap row 123)

Asked for by the user on 2026-11-03: "Considering that there are many
Mastodon instances out there, shall we build a direct messaging feature?",
after asking whether Anahita can use Sup (https://getsup.net), a messenger
for the fediverse from the makers of Pixelfed. Its maker answered the user's
question from banu.io the same day: "It checks the server on FediDB first,
does your software have nodeinfo support? If not, that is why." Then the
user: "we need to list Anahita on FediDB and also I like to run a check with
you against their feature matrix."

Planned again by the user on 2026-12-20: messaging that works with both
networks, the fediverse and Bluesky (the Atmosphere), each conversation's
network shown in the colour of its bubbles, and encryption end to end
where it can be had.

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | Found on FediDB | ✅ 2026-11-03: banu.io and Anahita listed |
| 2 | FediDB's feature list answered | ✅ 2026-11-03: [Features](../features.md) |
| 3 | Messages here, in `message-service` | ⬜ |
| 4 | Messages with the fediverse, in `activitypub-service` | ⬜ |
| 5 | Messages with Bluesky, in `atproto-service` | ⬜ |
| 6 | Encryption end to end, between people on Anahita | ⬜ |
| 7 | Sup | ⬜ decided when Sup is out |
| 8 | Germ | ➖ left out until it has a fuller specification (2026-12-20) |
| 9 | Conversations that mix the two networks | ➡️ roadmap row 230 |

## Contents

1. [Why](#why)
2. [What there is now](#what-there-is-now)
3. [Part 1: found on FediDB](#part-1-found-on-fedidb)
4. [Part 2: the feature list, answered](#part-2-the-feature-list-answered)
5. [Part 3: messages](#part-3-messages)
6. [Part 4: the two networks](#part-4-the-two-networks)
7. [Part 5: encryption](#part-5-encryption)
8. [Part 6: Sup](#part-6-sup)
9. [Out of scope](#out-of-scope)
10. [Phases](#phases)

## Why

The fediverse is thousands of servers that speak ActivityPub. A person
there who sends somebody on Anahita a private message today is not heard:
Anahita keeps a post from another server only when it is addressed to
everybody ([Federation](../federation.md#posts-coming-in)), so the message
is dropped, and neither of them is told. Somebody here who has connected
Bluesky reads their Bluesky messages in Bluesky's app alone. And people
here cannot write to each other at all.

## What there is now

1. **NodeInfo is served,** and FediDB lists banu.io and Anahita (parts 1
   and 2).
2. **Anahita is compatible with Mastodon in federation**, and not with its
   apps: it does not offer Mastodon's client API (`/api/v1/…`). Decided
   against for Anahita's own clients on 2026-10-12
   ([cli-client.md](cli-client.md)).
3. **A Bluesky account is connected with an app password**
   ([Federation](../federation.md)). Bluesky asks, when one is made,
   whether it may read and send messages; those made for Anahita so far
   were not asked to.
4. **There are no messages.** Nor a post seen only by those it mentions.

## Part 1: found on FediDB

**Done 2026-11-03.** banu.io submitted at https://fedidb.com/servers/submit,
and Anahita known to FediDB as a software of its own. Each server from then
on is found by its own NodeInfo; [Setting up](../setting-up.md) says how to
submit one.

## Part 2: the feature list, answered

**Done 2026-11-03.** FediDB compares software by 128 questions, in eleven
groups (https://fedidb.com/software/features). Each is answered for Anahita
in [Features](../features.md), from the code, with each "no" either a row
of the roadmap or left out on purpose, with why. Kept up to date as rows
are done.

## Part 3: messages

What is Anahita's own, whatever the network: a new **`message-service`**,
which knows no network. The two network services are its adapters
([Part 4](#part-4-the-two-networks)), so that ActivityPub and AT Protocol
code stays in the services that are theirs.

1. **A conversation** is between two people, or a few, and is on one
   network: see [Part 4](#part-4-the-two-networks). Each message is seen
   only by those in it.
2. **Consent first.** Who may message somebody is their choice: anyone,
   people they follow, people who follow them, or nobody. A message from
   anybody else waits as a request, which they accept or decline. Blocks
   apply either way.
3. **Kept encrypted.** Messages are stored encrypted under the key that
   already keeps the Bluesky tokens (`CRYPT_LOCAL_KEY`), so that a backup
   or a copy of the database cannot be read. The server can still read
   them; only [Part 5](#part-5-encryption) stops that.
4. **Said plainly:** where a message is written, a conversation that is
   not encrypted end to end says so, with who can read it: the
   administrators of this server, and of the other's server.
5. **Safety.** A message can be reported; what an administrator sees of a
   conversation, and when, is written down before it is built.
6. **Kept, and deleted.** Deleting a message deletes it for everybody where
   the network allows it, and says so where it does not (Bluesky). Messages
   are in the download of somebody's data.
7. **Told.** A new message is a notification of its own, grouped by
   conversation, and never emailed.
8. **Seen.** One list of conversations, whatever their network. A
   conversation's bubbles are tinted by its network, lightly; its header
   shows the network's icon and name, so that colour is never the only
   sign. A conversation encrypted end to end shows a lock and
   "Encrypted" there.

## Part 4: the two networks

**One network for each conversation** (the user, 2026-12-20). There are
two kinds, never both in one:

| Kind | Who can be in it | Carried by | Encrypted end to end |
| --- | --- | --- | --- |
| **Anahita and the fediverse** | People here, on other Anahita servers, and on other ActivityPub servers | ActivityPub, by `activitypub-service` | When everybody in it is on Anahita ([Part 5](#part-5-encryption)) |
| **Anahita and Bluesky** | People here who have connected Bluesky, each through their own account, and people on Bluesky | Bluesky's chat, by `atproto-service` | No |

Mixing them would make Anahita a bridge that speaks for people on the
network they did not write to: a message from the fediverse would go to
Bluesky under the account of whoever here joins the two, without its
author choosing that network; the group would fall apart when that person
left; and deletes, pictures, length, blocks and reports differ between the
two. It is roadmap row 230, its scope to be decided.

### The fediverse

1. **Out:** a message to somebody on another server is a private mention:
   a note addressed only to the people it names, which Mastodon and nearly
   every server show as a direct message.
2. **In:** a note addressed to nobody but named people, somebody here among
   them, lands as a message in the conversation it answers, or begins one,
   where today it is dropped.
3. **Groups** are loose on the fediverse: there is no conversation object,
   each note names its people, and somebody added later does not see what
   came before.

### Bluesky

Bluesky's chat is not in the AT Protocol: it is a service Bluesky runs
(`chat.bsky.convo.*`), reached through the person's own server, which
passes the request on to `did:web:api.bsky.chat`.

1. **Needs consent from Bluesky's side too:** an app password made with
   "Allow access to your direct messages". The Bluesky card says so, and
   offers to connect again with one; a profile connected without it keeps
   everything else.
2. **In:** Bluesky pushes nothing to other apps. `atproto-service` asks for
   each connected account's log of what has changed
   (`chat.bsky.convo.getLog`), often while somebody is looking and seldom
   when not.
3. **What Bluesky's chat allows** is what such a conversation has: a
   message up to 1,000 characters; deleting it for oneself alone; groups of
   up to 50, joined by a link, without pictures (since 2026-06).
4. **Bluesky's own settings** for who may message somebody are theirs to
   keep; Anahita's apply on top of them.

## Part 5: encryption

**End to end, between people on Anahita**, on the same server or on two
(the user, 2026-12-20). Neither of the others can have it: the fediverse
has no messages encrypted end to end that its servers use, and Bluesky's
chat is not encrypted end to end, nor can anything else be read in
Bluesky's app.

1. **The standard:** MLS (Messaging Layer Security, from the IETF), carried
   over ActivityPub as the W3C's Social Web Community Group drafts it
   (https://swicg.github.io/activitypub-e2ee/mls). Following the draft
   rather than a format of our own means Emissary and Bonfire, built to it
   with the Sovereign Tech Fund, and any server that takes it up later,
   could talk to Anahita too; to be tried, not promised.
2. **Keys on each device,** never on the server: in the browser, MLS from
   OpenMLS built to WebAssembly. To design before it is built: more than
   one device, a lost device, and what the server can still see (who
   writes to whom, and when).
3. **Said plainly:** the web app comes from the server it keeps the
   messages from, a known limit of encryption in a web app; a mobile app
   (`anahita-mobile`) does better.
4. **Reports** of an encrypted conversation carry only what the person who
   reports chooses to send, decrypted on their device.
5. **Germ** (https://github.com/germ-network/autonomous-comm-protocol)
   brings messages encrypted end to end to Bluesky on MLS. Left out on
   2026-12-20 until it has a fuller specification: today it has a Swift
   library and no written protocol, and only Germ's own service carries
   messages. Looked at again when that changes.

## Part 6: Sup

Sup, due in 2027, signs in through a server's Mastodon client API, and
sends either through the server, as a private mention, or past it, between
two people who both use Sup. With part 4, a Sup user anywhere can message
somebody here. Somebody here signing in to Sup themselves would need part
of Mastodon's client API, or Sup supporting Anahita: decided once Sup is
out and says what it needs.

## Out of scope

1. Conversations that mix the fediverse and Bluesky: roadmap row 230.
2. Germ, for now ([Part 5](#part-5-encryption)).
3. Mastodon's client API as a whole.
4. Calls, voice and video (roadmap row 69).

## Phases

| Phase | What | Sessions |
| --- | --- | --- |
| 1 | `message-service`: messages here, consent and requests, notifications, reports, kept encrypted; the web app's list and conversations | 4–5 |
| 2 | The fediverse: private mentions in and out | 2 |
| 3 | Bluesky: its chat in and out, and connecting again with messages allowed | 2–3 |
| 4 | Encryption end to end between people on Anahita, after its design is written | 10–15 |

Phases 1 to 3 can be released on their own; phase 4 waits for the user to
say when.
