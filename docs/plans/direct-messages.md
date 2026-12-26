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
networks, the fediverse and Bluesky (the Atmosphere), each chat's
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
| 3 | Messages here, in `message-service` | ✅ the service, its API and its docs, reports, the download and purging (2026-12-25); chats as groups in waiting, with followers, admins, a name, a photo and an invite link (2026-12-25); becoming a group (2026-12-26); the web app, in anahita-web's Embryo: the list, chats, requests, details, the settings, Send in a message and making a group (2026-12-26); the "New messages" line, Remove for me, mentions in a chat of several, replies, reactions and an emoji button on a desktop (2026-12-26); docs checked against the code (2026-12-26). Not built: suggesting a chat's followers to each other (decision 16), left for later |
| 4 | Messages with the fediverse, in `activitypub-service` | ⬜ |
| 5 | Messages with Bluesky, in `atproto-service` | ⬜ |
| 6 | Encrypted chats, end to end, between people on Anahita | ⬜ when an operator asks for it (2026-12-24) |
| 7 | Sup | ➖ left out (2026-12-24); looked at again when its version 1 is out, open, with a written protocol |
| 8 | Germ | ➖ left out until it has a fuller specification (2026-12-20) |
| 9 | Chats that mix the two networks | ➡️ roadmap row 230 |
| 10 | Messages optional in the recipes | ⬜ in the release commit: classique, café, rendez-vous and forum (the user, 2026-12-26) |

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

**A chat is a group in waiting** (the user, 2026-12-25): a small private
group, locked to messaging, whose messages are encrypted. It is shaped
like a group, with followers and admins, so that it can become one; it is
kept apart from the graph until it does. "Chat" is the word for it, in the
code and in what people read, and the people in it are its
**followers**, never members.

1. **A chat.** Writing to somebody begins a chat. A chat of two has two
   followers, and one admin, the one who began it; one of three or more
   may have a name and a photo. A chat has at most 10 followers, as a
   group message in Discord and Slack: a conversation, not a community,
   which a group is (the user, 2026-12-25). It may have several admins,
   who add and remove followers, make others admins, and rename it. A chat
   follows nobody. Anybody may leave; when the last admin leaves, the
   follower there longest becomes one. Writing again to the same person
   opens the chat of two already there; a chat of two has nobody added to
   it, no name and no invite link, and a third person makes a new chat.
2. **Kept apart from the graph.** A chat, its followers, its admins and its
   messages are in `message-service` alone, not in the graph, until it
   becomes a group (item 17). So nothing that lists profiles can show one:
   search, Explore, NodeInfo, the lists of whom somebody follows, the
   admins of a profile, and federation never see it, with no rule in each
   of them to keep it out. Following and admins are written again there,
   small: a chat's followers with a role, admin or follower
   (`chat_followers`).
3. **Its address, and an invite.** A chat has an address, which only its
   followers can open. An admin may make an invite link, with a code in
   it, to send to somebody; whoever opens it asks to join, and an admin
   accepts. Making a new link ends the old one. The code is kept as it is,
   so that admins can share it again: it opens nothing alone.
4. **Consent first.** Who may message somebody is their own choice, in
   Settings › Privacy (the user, 2026-12-25):

   | Choice | Who may message them |
   | --- | --- |
   | 1. People I follow | The default |
   | 2. People I follow and my followers | Turned on by the person, never assumed |
   | 3. Anyone | |
   | 4. Nobody | No requests either |

   Following somebody never lets one message them, so nobody can follow a
   person and then write to them. A chat begun, or a follower added, by
   anybody the choice leaves out waits as a request, which they accept or
   decline. Blocks apply either way.
5. **Kept encrypted.** Every message, on either network, is stored
   encrypted, so that a backup or a copy of the database cannot be read.
   Each chat has a key of its own, made when it begins, which seals its
   messages; that key is kept in the chat's row, sealed under the server's
   key, the one that already keeps the Bluesky tokens (`CRYPT_LOCAL_KEY`,
   or KMS), with the version of the server's key that sealed it (the user,
   2026-12-25). So:

   | What | Why |
   | --- | --- |
   | 1. A chat everybody has left loses its key | Its messages can never be read again from the database, nor from a backup taken after; a backup taken before holds the chat's sealed key too, and is read with the server's key until that backup is gone |
   | 2. The server's key is changed | Only each chat's key is sealed again, in the background, not every message |
   | 3. A server on KMS | Asks KMS once for each chat opened, not for each message |

   Each message is also bound to its chat and its author as it is sealed,
   so that nobody's words can be moved under another's name. The server's
   key lives outside the database, in the environment or a Kubernetes
   secret, and there is nothing new to set up. The server can still read
   the messages while it runs; only [Part 5](#part-5-encryption) stops
   that. The copy on the other's server is theirs to keep, and the chat
   says so. Kept encrypted all the same (the user, 2026-12-24): many chats
   never leave this server, a stolen backup is the commonest leak, and it
   is this server's copy its operator answers for.
6. **One shape for both kinds.** A message's body is stored as a sealed
   payload with what seals it: this server's key, or MLS. Phase 4, if it
   comes, adds the second kind beside the first, with nothing to migrate;
   nothing else of it is designed before then.
7. **Not searched on the server.** What is stored encrypted cannot be
   searched there; searching messages, if it comes, is on the device.
8. **Said plainly:** where a message is written, a chat that is not
   encrypted end to end says so, with who can read it: the administrators
   of this server, and of the other's server.
9. **Safety.** A message can be reported. The person reporting picks the
   messages; those, up to five before them and up to 20 between them,
   are copied into the report, and that is all an administrator sees of a
   chat: nobody browses chats (the user, 2026-12-25).
10. **Kept, and deleted.** Deleting a message deletes it for everybody
    where the network allows it, and says so where it does not (Bluesky).
    1. **The download** of somebody's data holds each chat they follow,
       and always their own messages in it. Somebody else's go in only
       when that person allows it, by a setting of their own, beside who
       may message them: "Include my messages in other people's
       downloads", **off by default**, given once, in advance, for every
       chat; nobody is asked when they join one (the user, 2026-12-25).
       Where messages are left out, the chat keeps its order and says
       whose are not included, so that nothing is read out of its place.
       A request never answered is left out. A report's copy is not a
       download, and is not affected.
    2. **Purging an account** deletes its messages for everybody and its
       settings; a chat with no followers left goes with its key. A copy
       in a report stays, as a case outlives what it was about.
    3. **No archive:** leaving a chat takes it out of one's list.
    4. **No deletion by age yet.** When deleting old posts automatically
       is built ([Deleting old posts](old-posts.md)), messages join it,
       kept unless the person says otherwise.
    5. **Disappearing messages, later,** designed with deleting old posts
       (the user, 2026-12-25): the chat holds the timer, not each message;
       a message past it is no longer shown, and one sweep a day deletes
       what has passed, messages and old posts alike.
11. **Told.** By the count of unread chats on Messages, and only there: a
    new message is not a notification, so nothing is said twice, and who
    messages whom stays out of the notifications (the user, 2026-12-25).
    Never emailed. The one exception is a mention in a chat of several,
    only of somebody in it: a notification says who and where, never the
    words, and `chats` in Settings › Notifications turns it off (the
    user, 2026-12-26).
    Reactions tell nobody: one emoji from each person, another replacing
    it, sealed with the chat's key like a message (the user, 2026-12-26).
12. **Live.** In phase 1 the web app asks: every few seconds for the chat
    that is open, every 30 to 60 seconds for the count, and not at all
    while its tab is hidden. Later, if asking costs too much, the server
    pushes them (server-sent events, `GET /messages/stream`, over Valkey).
    Nobody is shown as typing, nor told when a message was read.
13. **Seen.** One list of chats, whatever their network. A chat's bubbles
    are tinted by its network, lightly; its header shows the network's
    icon and name, so that colour is never the only sign. A chat encrypted
    end to end shows a lock and "Encrypted" there. Bubbles in the primary
    colour are for this server, and for other Anahita servers that say in
    their NodeInfo that they keep messages encrypted; any other server's,
    an Anahita server's that does not say so among them, are quieter, and
    a lock in the header and a line at the top of the chat say it in words
    (the user, 2026-12-26). Another Anahita server is taken at its word
    (NodeInfo's `metadata`, as `messages.encrypted_at_rest`): anybody can
    run changed software. Built with item 4, when such a chat can first
    be; phase 1 has this server's alone.
14. **Text and links only,** and kept that way (the user, 2026-12-25): no
    pictures, videos or sounds in a message. A link is a link, with no
    preview: a preview would have the server visit what a private message
    holds.
15. **Sharing a post.** A post's Share menu has Send, to a chat or to
    somebody, with a line of one's own if one likes. The message holds
    the post's address; the app shows it as the post's card, its author,
    its first picture and its opening, read by each reader with their own
    permissions. Nothing is copied into the message, so somebody who may
    not see the post sees "A post you can't see", and a deleted post's
    card goes with it. A post from another server that this server keeps
    is shown the same way; any other address stays a link.
16. **Suggested to each other.** Followers of the same chat may be
    suggested to each other as people to follow (the user, 2026-12-25):
    `recommendation-service` asks `message-service`, inside the cluster.
    The chat is never given as the reason.
17. **Becoming a group.** A chat of this server's people may become a
    group, through steps the admins are walked through (the user,
    2026-12-25). It is a choice, seldom made: most chats stay chats, and
    nothing in a chat leads towards it. Its followers stay its followers,
    its admins its admins.
    1. **Asked.** An admin asks for it from the chat's menu, and chooses
       there what becomes of the messages (step 3), so that everybody
       knows before they are asked to agree.
    2. **A day to stop it.** Everybody in the chat is told in the chat,
       with what becomes of the messages, and nothing changes for 24 hours
       (the user, 2026-12-25). Until then any one follower may stop it,
       and anybody may leave, or take their own messages out of what is
       kept. When the day has passed, the chat shows its admins that they
       may go on (its `group` is `ready`: nothing runs on a clock); if
       none does within seven days, it lapses, and is asked for again,
       since the chat's followers may have changed.
    3. **Kept or deleted.** Kept, the messages become one topic in the new
       group, the first message, with the rest as its replies, each its
       own author's, in order; seen by the group's followers and admins
       alone (`followers`), with replies closed (`nobody`). They are made
       by the service, so a message of 1,000 characters is kept whole as a
       reply. They are no longer encrypted, as no post is, and the chat
       says so before. Followers who join the group later read them too,
       and the chat says that as well. Deleted, they go with the chat's
       key. The topic's audience is set on the topic itself, so it stays
       with the followers whatever becomes of the group (the user,
       2026-12-25): a post is never seen more widely than its group, nor
       than its own audience. Nobody can change it, admins included, where
       any other post's audience can be.
    4. **Its steps.** One admin goes on, through the steps of making a
       group, mobile first, as the composer's, with what the chat has
       filled in already: its name and photo, then a cover photo, what it
       is about, a link, and whatever else making a group asks, each
       changed or kept. Who can see it is shown, not asked: its followers
       alone (step 5). Cancel leaves it a chat, asked for again from
       step 1. Create makes it a group, from that moment treated as one.
    5. **Private, and kept so.** The group can be seen by its followers
       alone (`followers`), and it stays so: making it public would show
       its followers to people they never chose, so it needs their
       consent, asked in a way of its own for groups, not yet designed.
       Until then the group's Access cannot be changed. Being private, it
       stays out of search and suggestions for anybody who does not follow
       it, as every followers-only group does, with nothing new to build
       (the user, 2026-12-25).
    6. **Then the graph.** Only at Create is it a profile: the group is
       made by actor-service as any group is (`POST /groups/` with
       `from_chat`), then the chat moves into it (`PUT
       /messages/chats/{id}/group`): its messages kept, if they are, its
       admins and follows with it, and the chat gone from
       `message-service`, its key with it
       ([Messages](../messages.md#becoming-a-group)).
18. **To be decided:** an event from a chat, its followers invited to it
    (the user, 2026-12-25). A private group that federates, or is seen as
    a chat on other servers: a roadmap row of its own, after phase 2. Who
    may see something by a list of people, rather than an audience: not
    now.
19. **Optional.** `message-service` is optional in the recipes: a server
    that leaves it out has no messages, and says nothing of them.

## Part 4: the two networks

**One network for each chat** (the user, 2026-12-20). There are
two kinds, never both in one:

| Kind | Who can be in it | Carried by | Encrypted end to end |
| --- | --- | --- | --- |
| **Anahita and the fediverse** | People here, on other Anahita servers, and on other ActivityPub servers | ActivityPub, by `activitypub-service` | When it is begun as an encrypted chat, everybody in it on Anahita ([Part 5](#part-5-encryption)) |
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
   them, lands as a message in the chat it answers, or begins one,
   where today it is dropped.
3. **Groups** are loose on the fediverse: there is no conversation object,
   each note names its people, and somebody added later does not see what
   came before.
4. **Text and links only,** as here: nothing goes out attached. A private
   mention that comes in with a picture is kept as its text, with a line
   that a picture was left out and a link to it on its own server.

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
3. **What Bluesky's chat allows** is what a chat there has: a
   message up to 1,000 characters; deleting it for oneself alone; groups of
   up to 50, joined by a link, without pictures (since 2026-06). A group
   larger than 10 that somebody here is in is shown whole: the 10 is for
   those begun here. Text and links only, as everywhere.
4. **Bluesky's own settings** for who may message somebody are theirs to
   keep; Anahita's apply on top of them.

## Part 5: encryption

**End to end, between people on Anahita**, on the same server or on two
(the user, 2026-12-20). Neither of the others can have it: the fediverse
has no messages encrypted end to end that its servers use, and Bluesky's
chat is not encrypted end to end, nor can anything else be read in
Bluesky's app.

**A choice, and built when it is asked for** (the user, 2026-12-24).
Somebody starting a chat with people on Anahita may make it an
**encrypted chat**; the others stay as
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
   to face, and says plainly in the chat when somebody's key
   changes.
4. **Post-quantum:** the hybrid suite MLS is adding
   (`MLS_128_MLKEM768X25519_CHACHA20POLY1305_SHA384_MLDSA44`), if OpenMLS
   has it by then, as [Post-quantum](../post-quantum.md) has it for the
   rest.
5. **Text and links only,** as in [Part 3](#part-3-messages): nothing
   attached, so nothing to encrypt beside the messages.
6. **No falling back.** When somebody in a chat cannot have
   encryption end to end (their server does not have it), the
   chat says so and asks before it sends without it.
7. **Said plainly:** the web app comes from the server it keeps the
   messages from, a known limit of encryption in a web app; a mobile app
   (`anahita-mobile`) does better.
8. **Reports** of an encrypted chat carry only what the person who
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

1. Chats that mix the fediverse and Bluesky: roadmap row 230.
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
| 1 | `message-service`: chats with followers and admins, an invite link, text and links, consent and requests, the unread count, reports, kept encrypted under a key for each chat; sharing a post; becoming a group; the web app's list and chats; optional in the recipes | 5–6 |
| 2 | The fediverse: private mentions in and out | 2 |
| 3 | Bluesky: its chat in and out, and connecting again with messages allowed | 2–3 |
| 4 | Encrypted chats, end to end, between people on Anahita, its design written first | 10–15 |

Phases 1 to 3 are built now and can be released on their own. Phase 4
waits until an operator asks for it, and the user says when.
