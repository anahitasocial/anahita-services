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

Sup itself left out by the user on 2026-12-24: messages are built for
Anahita's own sake, and a Sup user reaches people here through the
fediverse like anybody else ([Part 6](#part-6-sup)).

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | Found on FediDB | ✅ 2026-11-03: banu.io and Anahita listed |
| 2 | FediDB's feature list answered | ✅ 2026-11-03: [Features](../features.md) |
| 3 | Messages here, in `message-service` | ⬜ |
| 4 | Messages with the fediverse, in `activitypub-service` | ⬜ |
| 5 | Messages with Bluesky, in `atproto-service` | ⬜ |
| 6 | Encrypted conversations, end to end, between people on Anahita | ⬜ when an operator asks for it (2026-12-24) |
| 7 | Sup | ➖ left out (2026-12-24); looked at again when its version 1 is out, open, with a written protocol |
| 8 | Germ | ➖ left out until it has a fuller specification (2026-12-20) |
| 9 | Conversations that mix the two networks | ➡️ roadmap row 230 |
| 10 | Messages optional in the recipes | ⬜ with item 3 |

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
3. **Kept encrypted.** Every message, on either network, is stored
   encrypted under the key that already keeps the Bluesky tokens
   (`CRYPT_LOCAL_KEY`), so that a backup or a copy of the database cannot
   be read. Each message records the version of the key that sealed it,
   so that the key can be changed and the old messages sealed again in
   the background. The key lives outside the database, in the environment
   or a Kubernetes secret, and there is nothing new to set up. The server
   can still read the messages while it runs; only
   [Part 5](#part-5-encryption) stops that. The copy on the other's server
   is theirs to keep, and the conversation says so. Kept encrypted all the
   same (the user, 2026-12-24): many conversations never leave this
   server, a stolen backup is the commonest leak, and it is this server's
   copy its operator answers for.
4. **One shape for both kinds.** A message's body is stored as a sealed
   payload with what seals it: this server's key, or MLS. Phase 4, if it
   comes, adds the second kind beside the first, with nothing to migrate;
   nothing else of it is designed before then.
5. **Not searched on the server.** What is stored encrypted cannot be
   searched there; searching messages, if it comes, is on the device.
6. **Said plainly:** where a message is written, a conversation that is
   not encrypted end to end says so, with who can read it: the
   administrators of this server, and of the other's server.
7. **Safety.** A message can be reported; what an administrator sees of a
   conversation, and when, is written down before it is built.
8. **Kept, and deleted.** Deleting a message deletes it for everybody where
   the network allows it, and says so where it does not (Bluesky). Messages
   are in the download of somebody's data.
9. **Told.** A new message is a notification of its own, grouped by
   conversation, and never emailed.
10. **Seen.** One list of conversations, whatever their network. A
    conversation's bubbles are tinted by its network, lightly; its header
    shows the network's icon and name, so that colour is never the only
    sign. A conversation encrypted end to end shows a lock and
    "Encrypted" there.
11. **Pictures and videos** in a conversation that is not encrypted end to
    end are stored as other files are: encrypted at rest by the store
    (`STORAGE_SSE`, SSE-S3 on AWS) and read through signed addresses that
    stop working after a while. That keeps them from a stolen disk and
    from anybody without an address, not from somebody holding the
    bucket's keys; each is also sealed with this server's key before it is
    stored, and served through the service that holds that key, not
    straight from the store. In a conversation encrypted end to end they
    are encrypted on the device ([Part 5](#part-5-encryption)).
12. **Optional.** `message-service` is optional in the recipes: a server
    that leaves it out has no messages, and says nothing of them.

## Part 4: the two networks

**One network for each conversation** (the user, 2026-12-20). There are
two kinds, never both in one:

| Kind | Who can be in it | Carried by | Encrypted end to end |
| --- | --- | --- | --- |
| **Anahita and the fediverse** | People here, on other Anahita servers, and on other ActivityPub servers | ActivityPub, by `activitypub-service` | When it is begun as an encrypted conversation, everybody in it on Anahita ([Part 5](#part-5-encryption)) |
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
4. **Pictures and videos** go out as attachments the other server fetches
   and keeps as it likes. Whether the servers that matter sign that fetch
   is tried in the lab: if they do, a conversation's files answer only
   signed fetches from its own servers; if not, they are at addresses that
   cannot be guessed, as other servers do it.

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
   up to 50, joined by a link, without pictures (since 2026-06). Which
   pictures and videos a conversation of two takes is checked against
   Bluesky's chat API when phase 3 begins.
4. **Bluesky's own settings** for who may message somebody are theirs to
   keep; Anahita's apply on top of them.

## Part 5: encryption

**End to end, between people on Anahita**, on the same server or on two
(the user, 2026-12-20). Neither of the others can have it: the fediverse
has no messages encrypted end to end that its servers use, and Bluesky's
chat is not encrypted end to end, nor can anything else be read in
Bluesky's app.

**A choice, and built when it is asked for** (the user, 2026-12-24).
Somebody starting a conversation with people on Anahita may make it an
**encrypted conversation**; the others stay as
[Part 3](#part-3-messages) has them. Only those who choose it meet keys on
each device, a lost mobile and a backup passphrase, and a college can
still follow up a report of harassment in the rest. Phase 4 is built when
an operator asks for it, a newsroom keeping its sources, say; its design
is written when it begins. It adds nothing to installing Anahita: the keys
are on people's devices, and the server keeps and passes on what it
cannot read.

1. **The standard:** MLS (Messaging Layer Security, from the IETF), carried
   over ActivityPub as the W3C's Social Web Community Group drafts it
   (https://swicg.github.io/activitypub-e2ee/mls). Following the draft
   rather than a format of our own means Emissary and Bonfire, built to it
   with the Sovereign Tech Fund, and any server that takes it up later,
   could talk to Anahita too; to be tried, not promised. The draft is
   still unpublished; it was last revised on 2026-07-28, and those two
   work together with it. MLS keeps what Signal's protocol keeps (old
   messages safe after a key is stolen, new ones safe again after a
   break-in), and is built for groups and for apps that talk to each
   other.
2. **Keys on each device,** never on the server, with MLS from OpenMLS
   (built to WebAssembly for the browser):

   | Where | Kept in | Sealed by |
   | --- | --- | --- |
   | A mobile app (`anahita-mobile`) | The app's own storage | A key in the iOS Keychain or the Android Keystore, held in the device's secure hardware |
   | The browser | IndexedDB | A key made from a passkey (WebAuthn's PRF extension), so the passkey in the device's keychain unlocks it; where a browser lacks PRF, a key the page can use and never read (WebCrypto, not extractable) |

   That keeps the keys from a copied disk or browser profile. It does not
   keep them from a script running in the page, which can use them while
   it runs: hence item 7. Still to design when phase 4 begins: more than
   one device, a lost device, a backup sealed with a key only the person
   holds, and what the server can still see (who writes to whom, when,
   and how much).
3. **Trusting the keys,** the draft's weak point: it leaves a choice
   between trusting the server, a central authority, or checking by hand.
   Anahita shows a safety number for each pair of people, to compare face
   to face, and says plainly in the conversation when somebody's key
   changes.
4. **Post-quantum:** the hybrid suite MLS is adding
   (`MLS_128_MLKEM768X25519_CHACHA20POLY1305_SHA384_MLDSA44`), if OpenMLS
   has it by then, as [Post-quantum](../post-quantum.md) has it for the
   rest.
5. **Pictures and videos** are encrypted on the device with a key of their
   own, which travels inside the MLS message; the server stores only what
   it cannot read. So the device makes the preview, and a video goes as
   it was recorded, with a limit on its size, not through `video-service`.
6. **No falling back.** When somebody in a conversation cannot have
   encryption end to end (their server does not have it), the
   conversation says so and asks before it sends without it.
7. **Said plainly:** the web app comes from the server it keeps the
   messages from, a known limit of encryption in a web app; a mobile app
   (`anahita-mobile`) does better.
8. **Reports** of an encrypted conversation carry only what the person who
   reports chooses to send, decrypted on their device.
9. **Germ** (https://github.com/germ-network/autonomous-comm-protocol)
   brings messages encrypted end to end to Bluesky on MLS, and has an
   Android app since 2026-11. Left out on 2026-12-20 until it has a fuller
   specification: today it has no written protocol, and only Germ's own
   service carries messages. Looked at again when that changes.

## Part 6: Sup

**Left out** by the user on 2026-12-24. What its site said that day
(https://getsup.net/features):

1. **Due in 2027,** from Pixelfed Inc.; open source at version 1, with a
   Sup Server one can run oneself.
2. **Signs in** through a server's Mastodon client API: "Mastodon and
   servers compatible with its API, plus Pixelfed and Loops". It checks a
   server on FediDB first, so banu.io cannot join its waiting list.
3. **Sends** through the person's server, as a private mention, or, when
   both people use Sup, past it ("skip federation"): through Sup's own
   server, kept there a year, or 24 hours in its vanishing mode. Whole
   groups that skip federation are on its roadmap.
4. **Not encrypted end to end** in its first version; then "for Private
   on Sup chats first, using open standards", with no protocol named.

With [Part 4](#part-4-the-two-networks), a Sup user anywhere messages
somebody here as a private mention, with nothing more built. Somebody here
signing in to Sup would need part of Mastodon's client API, or Sup
supporting Anahita. Looked at again when version 1 is out, open, with a
written protocol; if Sup takes up MLS over ActivityPub,
[Part 5](#part-5-encryption) may talk to it as it is.

## Out of scope

1. Conversations that mix the fediverse and Bluesky: roadmap row 230.
2. Germ, for now ([Part 5](#part-5-encryption)).
3. Sup, for now ([Part 6](#part-6-sup)).
4. Mastodon's client API as a whole.
5. A hosted messaging service of Anahita's own, as Sup is: all messages
   through one server is what Anahita is there to replace (the user,
   2026-12-24).
6. Calls, voice and video (roadmap row 69).

## Phases

| Phase | What | Sessions |
| --- | --- | --- |
| 1 | `message-service`: messages here, consent and requests, notifications, reports, kept encrypted under this server's key; the web app's list and conversations; optional in the recipes | 4–5 |
| 2 | The fediverse: private mentions in and out | 2 |
| 3 | Bluesky: its chat in and out, and connecting again with messages allowed | 2–3 |
| 4 | Encrypted conversations, end to end, between people on Anahita, its design written first | 10–15 |

Phases 1 to 3 are built now and can be released on their own. Phase 4
waits until an operator asks for it, and the user says when.
