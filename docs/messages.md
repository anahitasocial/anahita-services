# Messages

[Documentation](README.md) › Messages

On the fediverse and Bluesky: messages are between people here, with
people on other ActivityPub servers, other Anahita servers among them, as
private mentions, and with people on Bluesky, through each person's own
connected account (roadmap row 123, phase 5).

Direct messages between two people, or a few, in chats of their own. A
chat is a small private group, kept for messages: its people are its
followers, and some of them its admins. It stays in message-service, apart
from the graph, so nothing that lists profiles ever shows one. Who may
write to somebody is their own choice; anybody else's message waits as a
request. Every message is kept encrypted, under a key of its chat's own.
This page covers who may message whom, chats and requests, admins and the
invite link, becoming a group, what a message holds, how it is kept,
reading and leaving, vanishing messages, mentions, blocks, reports, downloads, the fediverse,
Bluesky, a server without messages, the settings, and where the code is.

The routes are in the API reference:
[message-service](api/index.html#message-service). The plan is
[Direct messages](plans/done/direct-messages.md) (roadmap row 123).

## Contents

1. [Who may message whom](#who-may-message-whom)
2. [Chats and requests](#chats-and-requests)
3. [Admins, and the invite link](#admins-and-the-invite-link)
4. [Becoming a group](#becoming-a-group)
5. [What a message holds](#what-a-message-holds)
6. [Kept encrypted](#kept-encrypted)
7. [Reading, leaving and deleting](#reading-leaving-and-deleting)
8. [Vanishing messages](#vanishing-messages)
9. [Mentions](#mentions)
10. [Blocks](#blocks)
11. [Translating](#translating)
12. [Reports](#reports)
13. [Downloads and purging](#downloads-and-purging)
14. [The fediverse](#the-fediverse)
15. [Bluesky](#bluesky)
16. [A server without messages](#a-server-without-messages)
17. [Limits and settings](#limits-and-settings)
18. [Where the code is](#where-the-code-is)

## Who may message whom

Each person chooses who may write to them, in Settings › Privacy
(`PUT /messages/settings`):

| Choice | `allow` | Who may write to them |
| --- | --- | --- |
| 1. People I follow | `following` | The default |
| 2. People I follow and my followers | `following_followers` | Their followers too, once they choose it |
| 3. Anyone | `anyone` | Anybody here, and, for somebody with the fediverse on, anybody on another ActivityPub server |
| 4. Nobody | `nobody` | Nobody: no requests either |

Following somebody never lets one write to them: nobody can follow a person
and then message them. A message from anybody else the choice leaves out
waits as a request. A choice changed later leaves the chats there
are as they are.

Nobody else learns the choice. A profile asks only whether the viewer may
write (`GET /messages/people/{id}`, `may`), to offer Message where it may
be written: yes in a chat or as a request; no for oneself, a block either
way, somebody who takes no messages, somebody on another server while
the viewer has the fediverse off, and somebody on Bluesky whom Bluesky
does not let the viewer's own account write to ([Bluesky](#bluesky)).

## Chats and requests

A chat is between the person who begins it and one to nine others here:
ten people at most, a chat, not a community, which a group is. Whoever
begins it is its first admin; the others are its followers.

1. **Beginning one** (`POST /messages/chats`) names the people and says
   the first message. Each of them is in it, or asked, by their own
   choice. If any of them takes no messages from the writer, or either
   blocks the other, the whole is refused (403 `cannot_message`), without
   saying which or why.
2. **A chat of two** is begun with one other person (`direct`). Writing to
   that person again writes in it: there is only ever one between two
   people. It has no name, no invite link, and nobody added to it: a
   chat with a third person is a new chat. `GET /messages/chats?with={person_id}`
   finds it before anything is written, so that an app opens it from the
   person.
3. **A chat of three or more** may have a `name`, up to 100 characters.
   Each one begun is a new chat, whoever is in it.
4. **A request** is listed apart (`state=request`). Its messages can be
   read; whoever wrote is not told they were. Accepting puts the person in
   the chat; answering it does too. Declining takes it from their list,
   and nothing more of it reaches them; whoever wrote is not told.
5. **Leaving a chat of two** takes it off one's list, no more. Opened
   again from the other person, its history is there, and writing in it
   brings it back. The other, if they left, is asked again, or is in it,
   by their choice, when one writes again; one who declined is not.
6. **Suggested to each other.** People in the same chat, both in it, may
   be suggested to each other as people to follow, by
   recommendation-service. The chat is never given as the reason: a
   suggestion found through a chat alone says nothing under it. With
   "Use what I like and post to choose" off in one's suggestions, chats
   are left out too
   ([Recommendations](recommendations.md#why-somebody-is-suggested)).

## Admins, and the invite link

What a chat's admins may do, in a chat of three or more:

| What | Route | Notes |
| --- | --- | --- |
| 1. Name it | `PATCH /messages/chats/{id}` | `""` takes the name away |
| 2. Give it a photo, or take it away | `POST`, `DELETE /messages/chats/{id}/avatar` | Its followers alone see it |
| 3. Add people | `POST /messages/chats/{id}/followers` | Each in it or asked, by their own choice, as when a chat begins; 10 at most. They read only what is written after they join, in their downloads and reports too |
| 4. Take somebody out | `DELETE /messages/chats/{id}/followers/{person_id}` | Nothing more of it reaches them; they are not told |
| 5. Make somebody an admin, or a follower again | `PUT /messages/chats/{id}/followers/{person_id}/role` | A chat keeps at least one admin |
| 6. Make its invite link | `POST /messages/chats/{id}/invite` | In place of the one it had, which stops working |
| 7. End its invite link | `DELETE /messages/chats/{id}/invite` | |

1. **The invite link** carries a code of 16 characters, which its admins
   see with the chat (`invite_code`). Whoever opens it, signed in, sees
   the chat's name and how many are in it, never who (`GET
   /messages/invites/{code}`), and may ask to join (`POST
   /messages/invites/{code}/join`).
2. **Somebody asking to join** reads nothing of the chat until an admin
   accepts them, by adding them (item 3 above), or turns them down, by
   taking them out (item 4). Only its admins see who asks, and `GET
   /messages/unread` counts them (`asking`). The link opens nothing for
   anybody who blocks, or is blocked by, the admin who made it.
3. **When the last admin leaves,** the follower there longest becomes one.
   Somebody who leaves and comes back is a follower again.
4. **A chat's photo** is a picture in the form's `avatar` field, up to
   10 MB and 50 million pixels, HEIC and AVIF too. It is stored in the
   sizes a profile photo is (`small`, `medium`, `large`, `square`), under
   `assets/v1/message-service/chats/{id}/`, and sent with the chat as
   `avatar_urls`: addresses that last a short while, to its followers
   alone. The invite link never shows it. A new photo, taking it away, and
   a chat deleted remove the old one from storage.

## Becoming a group

A chat of three or more may become a group, a private one, when its
followers do not stop it. Most stay chats. It is kept in message-service
until then, and is nothing in the graph
([the plan, Part 3, item 17](plans/done/direct-messages.md#part-3-messages)).

| Step | Who | Route |
| --- | --- | --- |
| 1. Ask, choosing whether its messages are kept (`keep`) | An admin | `POST /messages/chats/{id}/group` |
| 2. Stop it, through the day after it was asked | Any follower | `DELETE /messages/chats/{id}/group` |
| 3. Take one's own messages out of what is kept, or put them back | Any follower | `PUT /messages/chats/{id}/group/kept-out` |
| 4. Stop it, once the day is out | An admin | `DELETE /messages/chats/{id}/group` |
| 5. Make the group, as any group is made, with `from_chat` | An admin | `POST /groups/` |
| 6. Move the chat into it | The same admin | `PUT /messages/chats/{id}/group` |

1. **Where it stands** is the chat's `group`: `stage` is `waiting` through
   the day, then `ready` for seven days (`ready_at`, `lapses_at`), after
   which it lapses and may be asked again. Asking and stopping each write
   a notice in the chat (a message with `notice`, `group_asked` or
   `group_stopped`, in the name of whoever did it), so everybody in it
   knows. Notices are left out of reports and downloads.
2. **The group** is made by actor-service, with what it asks of any group
   ([Groups](groups.md)), and `from_chat` true: it is its followers'
   alone (`followers`), whatever `access` says, and that cannot be
   changed (`PATCH /groups/{id}/access` answers 403,
   `kept_for_its_followers`). Being private, it is in nobody's search or
   suggestions but its followers'. Its address is a UUID, so a chat's
   name never needs changing for it, until the group is renamed. The web
   app fills in the chat's name and photo, and the admin changes what
   they like.
3. **Moving the chat** takes a group the viewer made, with `from_chat`,
   since the chat was asked, and followed by nobody else yet
   (`group_unsuited` otherwise). Its admins become the group's admins and
   its followers follow the group, quietly; then the chat is deleted, with
   its key, its photo and its messages.
4. **Messages kept** become a topic in the group and its replies, oldest
   first, each keeping when it was sent: the first message the topic, named
   for the group, and each other its author's reply. They are no longer
   encrypted, and whoever follows the group later reads them too; the chat
   says so when it is asked. A shared post is kept as its address on this
   server, on a line of its own after the words: the topic shows it as the
   post's card, and a reply as a link. A message with photos is a photo
   post, its author's reply with pictures, its photos no longer encrypted:
   each size is opened and stored where photo-service keeps a post's, as
   photo-service would have made it, with its description. The topic holds
   no pictures, so the photos of a first message are a reply of its
   author's just under it. On a server that offers no photo posts
   (`instance.json`), the words are kept and the photos go with the chat.
   A message that was a voice note alone has no words to keep, and is
   not kept. Notices, and the messages of anybody who took theirs out or
   left, are not kept. The topic is its followers' alone and answered by nobody: who may
   see it, open replies or reply cannot be changed, by anybody (403,
   `kept_for_its_followers`). The graph writes up to 500 at a time, all or
   none (`MediaGRPC.AddArchive`), and tells nobody; if a part cannot be
   written, what was written is deleted and the chat stays as it was.

## What a message holds

Words, up to 1,000 characters, a post shared, up to four photos, or some
of each; or a voice note, alone. No videos; a link is a link, with no
preview, which would have the server visit what a private message holds.

A **photo** is added to the chat first, `POST
/messages/chats/{id}/photos` with the picture in the form's `photo` field,
and named in the message that sends it, `photos: [{id, description}]`
(roadmap row 250 of anahita-web;
[the plan](plans/done/photos-in-messages.md)). It is checked and made as a
post's photo is ([Photos](photos.md)): up to 10 MB and 50 million pixels,
in the same seven sizes, from a 640 square to 2,048 pixels on its longest
side, with the camera's details left behind. Each size is sealed with the
chat's key before it is stored ([Kept encrypted](#kept-encrypted)), and
read at message-service itself, `GET
/messages/chats/{id}/photos/{photo_id}/{size}`, never at an address of the
store's. Until it is sent, only its sender sees it; then whoever may read
its message, as long as the message is there. One never sent is removed
after a day, and one whose message or chat is gone within ten minutes:
message-service sweeps them, files first. A message may be photos alone,
but a chat's first message has none, for a photo is added to a chat there
is. A description is up to 1,500 characters, sealed in the message's body.
A chat on Bluesky takes no photos: Bluesky's chats have no room for them.
In a report, the photos of the messages picked are copied
([Reports](#reports)); a download holds them opened
([Downloads and purging](#downloads-and-purging)); a chat that becomes a
group keeps them, opened ([Becoming a group](#becoming-a-group)); and they
go to and come from the fediverse ([The fediverse](#the-fediverse)).

A **voice note** is recorded in the app, never chosen from a file, up to
five minutes, and is a message by itself: no words, photos or post beside
it, though it may answer another message (roadmap row 256 of anahita-web;
[the plan](plans/done/voice-notes.md)). It is added to the chat first, `POST
/messages/chats/{id}/voice-notes` with the recording in the form's
`voice_note` field, up to 10 MB, and named in the message that sends it,
`voice_note: {id}`. message-service makes every recording, WebM with Opus
from Chrome and Firefox or MP4 with AAC from Safari, into one format: AAC
in an M4A, mono, 32 kbit/s at 44.1 kHz, as Signal makes its voice
messages, a conversation's quality and not music's, its loudness evened
out: our thanks to Signal, whose open code showed us these settings. ffmpeg runs in message-service's own
image, as an unprivileged user and with none of the service's settings,
so the recording is never in the clear outside it. One with no sound is
refused (`voice_note_unreadable`), and so is one longer than five minutes
and a second (`voice_note_too_long`). Its waveform, 48 bars from 0 to
255, is measured as it is made. A message's `voice_note` has its `id`,
its `duration` in seconds, its `peaks` and its `url`, `GET
/messages/chats/{id}/voice-notes/{voice_note_id}`, which answers a part
when asked (`Range`), as Safari asks before it plays. Who hears it, how
long it is kept and how it is swept are a photo's rules: its sender alone
until it is sent, then whoever may read its message. A chat on Bluesky
takes none. A voice note goes in reports and downloads as photos do; a
chat that becomes a group leaves it out, for a reply holds no sound.

A **shared post** is named by its id. The writer must be able to see it; it
is kept as its id and its kind, and each reader reads it through the post's
own route, as they may: somebody who may not see it does not, and a deleted
post is gone from the message too. Nothing of the post is copied.

A **reply** quotes a message of the same chat above it (`reply_to`), kept
in the sealed body by its id. Each reader is sent who wrote it and up to
200 characters of it, as they may still read it; one deleted, removed from
their view, or written before they joined is `gone`.

A **reaction** is one emoji from each person on a message, anybody's, one's
own too (`PUT` and `DELETE
/messages/chats/{id}/messages/{message_id}/reaction`): another replaces it.
Only an emoji is taken, never words. Kept in `message_reactions`, sealed
with the chat's key, and gone with the message, the chat or the person.
Nobody here is told of one; the others see it with the message
(`reactions`). In a chat with people from elsewhere it goes to them too,
on the fediverse and on Bluesky (below). Reactions are not in a download.

## Kept encrypted

Every message is sealed before it is stored, so that a backup or a copy of
the database cannot be read:

1. **A key for each chat,** made when it begins, seals its
   messages with AES-256-GCM. The key is kept in the chat's row,
   sealed under the server's key, `CRYPT_LOCAL_KEY` or KMS
   ([Configuration](configuration.md#oauth-signing-and-encryption)), with
   the version of the server's key that sealed it (`key_version`: `local:`
   and 16 digits of a hash of the key, or `kms:` and the key's id).
2. **Each message is bound** to its chat and its author as it is
   sealed: nobody's words can be moved under another's name. A reaction
   is sealed with the same key, bound to its chat, its message and whoever
   reacted.
3. **Each size of a photo is sealed** with the same key, bound to its
   chat, the photo and the size, before it goes to the store, under
   `assets/v1/message-service/photos/{chat id}/`. The store holds only
   what it cannot read, whatever `STORAGE_SSE` says; message-service opens
   a size for somebody who may see it, and sends it with
   `Cache-Control: private`. Its size in pixels is kept in the clear, in
   `message_photos`, so that a message keeps its place before it arrives.
   A **voice note** is sealed the same way, one file, bound to its chat
   and itself, under `assets/v1/message-service/voice-notes/{chat id}/`;
   its length and waveform are in the clear, in `message_voice_notes`.
4. **Once nobody is in a chat,** it is deleted with its key and its
   messages. A backup taken before then holds its messages, but not the
   key to them unless it holds the server's key too: keep `CRYPT_LOCAL_KEY`
   out of the database's backups.
5. **What a message says is never searched,** and never in the logs. Each
   message's `seal` says what sealed it, `chat` for all of them;
   one encrypted end to end would be another, beside it
   ([the plan, Part 5](plans/done/direct-messages.md#part-5-encryption)).

The server can read the messages while it runs: this keeps them from a
stolen disk or backup, not from the people who run it. Exactly who could
read them:

1. **Whoever has both** the database, or a backup of it, and the server's
   key. With `CRYPT_LOCAL_KEY` that is anybody who can read the server's
   settings (its Kubernetes secret, or `.env`) and its database. With KMS
   the key never leaves the cloud's key service: reading a chat needs
   leave to ask it, every asking is logged, and the leave can be taken
   away.
2. **Whoever can get into the running message-service,** which holds the
   keys of the chats it opens while it runs.
3. **Not administrators and super administrators as such:** the app
   shows them only the messages somebody reports.

What is not sealed: who is in which chat, when each message was written
and how long it is, a chat's name and its photo.

**On its way, a message is encrypted on every hop,** in transit as at
rest; not end to end, for the server reads it, as above
([Internal calls](configuration.md#internal-calls); anahita-web roadmap
row 248):

| From | To | How |
| --- | --- | --- |
| The app | The ingress controller | HTTPS, the server's public certificate |
| The ingress controller | The gateway | Mutual TLS, the installation's own authority (`GATEWAY_TLS`) |
| The gateway | message-service | Mutual TLS, the same authority (`GRPC_TLS`); message-service answers nobody else |
| message-service | MySQL, Valkey, RabbitMQ | TLS ([Configuration](configuration.md#tls-to-mysql)) |
| message-service | The other services, on port 8443, translation-service too | Mutual TLS |
| activitypub-service, atproto-service | Other servers | HTTPS |

Events about chats carry ids alone, never words. With `GRPC_TLS` or
`GATEWAY_TLS` off, as with a service mesh that encrypts the cluster's
network itself, the mesh carries this instead.

## Reading, leaving and deleting

1. **What is unread** is the viewer's alone (`POST
   /messages/chats/{id}/read`); nobody is told that a message was
   read. A chat says how far its reader has read (`read_message_id`),
   to them alone, so that an app draws a line above what is new.
   `POST /messages/chats/read` marks every chat one accepted read at
   once, requests left as they are. `GET /messages/unread` counts the chats with something
   unread, the requests waiting, and the people asking to join the chats
   one is an admin of. That count is how somebody is told
   of a new message: it makes no notification, and is never emailed;
   a mention is the one exception ([Mentions](#mentions)).
2. **Leaving** takes somebody out of a chat; the others no longer
   see them in it. Nobody is told. A chat stays while anybody is in it, or
   asked to be.
3. **Deleting a message** deletes one's own, for everybody.
4. **Removing a message** (`POST
   /messages/chats/{id}/messages/{message_id}/remove`) takes somebody
   else's out of one's own view of the chat, and out of one's download:
   for a message from an account one did not want to hear from. The
   others still see it, and its author is not told. Kept in
   `message_removals`, which goes with the message, the chat or the
   person.

## Vanishing messages

A chat may have a timer: a message sent while it is set vanishes that
long after it was sent, for everybody (roadmap row 132,
[the plan](plans/done/old-posts.md#vanishing-messages)). Off for every chat
until somebody in it sets it.

| Timer (`after`, seconds) | A message vanishes |
| --- | --- |
| 0 | Never: off |
| 86400 | A day after it was sent |
| 604800 | A week after |
| 2419200 | Four weeks after |

1. **Who sets it** (`PUT /messages/chats/{id}/vanish`): either of two in
   a chat of two, an admin in a larger one, in it either way. A change
   says so in the chat, as the notice `vanish` with the timer now; a
   notice itself never vanishes. Never in a chat on Bluesky, which has no
   such thing (`bluesky`).
2. **New messages only.** Each message takes its time when it is sent, or
   when it arrives from another server: `vanish_at`, from the chat's
   timer then. A timer set, changed or turned off later changes nothing
   sent before it. A message says when it vanishes (`vanish_at`), and a
   chat its timer (`vanish_after`).
3. **Past its time** a message is shown to nobody, at once: not in the
   chat, as its newest message, as unread, quoted, reacted to, or in a
   download.
4. **The sweep** deletes it within ten minutes, as its author's Delete
   would, with its photos, voice note, reactions and removals: message-service,
   every ten minutes, 500 at a time. One written here goes from the
   fediverse too (`message.chat.deleted.v1`); one from another server is
   deleted here only, its own server keeping what it keeps.
5. **A report's copy stays,** as it does when a message is deleted by
   hand: a case outlives what it was about ([Reports](#reports)).

## Mentions

In a chat of several, `@alias` mentions somebody in it, as a post does
(`anahita-libs` `ParseMentions`), and only them: somebody on another
server, or not in the chat, is mentioned by nobody here. Those asked and
not yet in it are not told. In a chat of two, the other reads everything
already, and nobody is told.

1. **Told** under the bell, `chat_mention`: who, and in which chat, never
   the words ([Notifications](notifications.md)). message-service sends
   `message.chat.mentioned.v1` once the message is kept, for each person
   mentioned.
2. **Read** once they read the chat further (`message.chat.read.v1`), and
   **gone** once they leave it or are taken out of it
   (`message.chat.left.v1`).
3. **Turned off** with `chats` in Settings › Notifications, as any
   other kind.

## Blocks

A block either way, or of the server the other is on, stops a chat
from beginning. In a chat of two it stops anybody writing in it. In
one of more, what the person blocked writes is left out of what the one who
blocked reads.

## Translating

Somebody's message in another language than the reader's has Translate
under it, where the server runs Bergamot: its words are translated on this
server alone, never by DeepL, and nothing of the translation is kept. Its
language is detected, not said by its writer, and a short message may have
none, nor Translate. The quote of a reply is not translated, only the
reply's own words. How it works is in
[Translation](translation.md#messages).

## Reports

Somebody in a chat, a request included, reports another person's
messages by picking them, at most 10, all that person's: `POST
/abuse-reports` with the person's id and `"messages": { "chat_id",
"ids" }` ([Abuse reports](abuse-reports.md#reporting-something)).

1. **What goes in the report:** the messages picked, the five before the
   first of them, and those between the first and the last, up to 20, as
   the reporter reads them. moderation-service asks message-service for
   them on port 8443, never routed by the gateway
   (`servicecalls.MessagesPath`).
2. **Kept as a copy,** sealed under the server's key, in the report
   (`abuse_reports.messages`): what was reported stays when the messages
   are deleted.
3. **Photos:** those of the messages picked are copied too, each at its
   medium size, 1,080 pixels on its longest side: enough to judge it and
   to read the words in a screenshot, without handing over the whole
   (2026-12-27). message-service opens each with the chat's key and seals
   it again with a key of the report's own, itself sealed under the
   server's key, under `assets/v1/moderation-service/reported/`, a folder
   for each report. Administrators read them at `GET
   /abuse-reports/cases/{id}/reports/{report_id}/messages/{message_id}/photos/{n}`,
   never kept by the browser. The photos of the messages around them are
   only counted, for they are not what was reported. A copy goes when its
   report keeps it no longer: reported again with other messages, a report
   that could not be made, or a reporter purged.
   **A voice note** of a message picked is copied whole, the same way, in
   the same folder; administrators hear it at `GET
   /abuse-reports/cases/{id}/reports/{report_id}/messages/{message_id}/voice-note`.
   That of a message around them is only said to be there, with its
   length.
4. **Only the administrators read it,** in the case, with who wrote each
   message and which were picked. That is all anybody sees of a
   chat: nobody browses chats.
5. **The person reported is not told,** as with any report.

## Downloads and purging

1. **In a download** ([Download your data](data-export.md)): each
   chat somebody took part in, a request never answered left out,
   with their own messages always. Somebody else's go in only where that
   person allows it, with `in_downloads` in their settings: **off by
   default**, set once, for every chat. Nobody is asked when they
   join one. Where messages are left out, the download keeps their place
   and says whose they were: "Not included: 2 messages from Dax, who
   chose not to". The import-export worker asks message-service for them
   on port 8443 (`servicecalls.ChatsPath`,
   `ChatMessagesPath`); they are opened there, and are not
   encrypted in the archive, which is the person's own copy. A message's
   photos go with it, by the same rule, at the largest size kept, opened
   by message-service one at a time (`ChatPhotoPath`), in
   `media/messages/<chat id>/`. A photo that cannot be had is left out
   and counted in `README.txt`, as a post's is. A voice note goes the same
   way (`ChatVoiceNotePath`), as `media/messages/<chat id>/<message
   id>.m4a`, with its length in `data/messages.ndjson` and a player on the
   archive's page.
2. **Purging an account** ([Account lifecycle](account-lifecycle.md))
   deletes every message it wrote, for everybody, takes it out of every
   chat, and deletes its settings. A chat with nobody left
   in it goes, with its key. message-service hears the purge
   (`node.actor.person-service.person.purged.v1`). A copy of its messages
   in a report stays, as a case outlives what it was about.
3. **No archive, and no deletion by age.** Leaving a chat takes it
   out of one's list. Messages are not deleted for being old.

## The fediverse

A chat may have people from other ActivityPub servers in it: a message
there is a private mention, a note addressed to people alone. message-service
knows no network; activitypub-service sends what is written in such a
chat, and hands it what comes from there. The design is in the plan
([The fediverse](plans/done/direct-messages.md#the-fediverse)).

1. **Who may be in one.** Anybody here who has the fediverse on
   ([Federation](federation.md)), and anybody on another ActivityPub
   server, found as a profile is. With somebody from elsewhere in it,
   every person here in the chat must have the fediverse on: their names
   go to that server. Otherwise `422 not_federating`. Such a chat never
   becomes a group (`409 remote`), and only people here open its invite
   link or are its admins. A chat's people from elsewhere are marked
   `remote` in `chat_followers`.
2. **Going out.** Each message written in such a chat is told of on the
   bus (`message.chat.sent.v1`, and `message.chat.deleted.v1` when taken
   back), with no words. activitypub-service asks message-service for the
   message on port 8443 (`servicecalls.OutgoingMessagesPath`) and sends a
   `Create` of a `Note`: to the chat's other people, nobody in `cc`, a
   `Mention` for each, in reply to the message before it, and in the
   chat's `conversation`. Its words go as typed, never read as Markdown,
   with links linked, and a shared post's address when anybody may read
   it. Deleting it sends a `Delete` to the same inboxes. Each photo goes
   as an `Image` attachment, with its description as its `name`, its
   `width` and `height`, at `/ap/message-photos/{token}`: a token of 32
   random bytes, made for the photo the first time its message goes out
   (`message_photos.token`). Servers fetch pictures without signing, so
   the token is the only gate: it is sent only to the chat's people's
   servers, and the address answers, with the largest size, opened, and
   `Cache-Control: no-store`, only while the message is there
   (`servicecalls.MessagePhotoPath`). Their servers keep their own copy,
   as they keep the words. A voice note goes the same way, as a
   `Document` attachment with the media type `audio/mp4`, as Mastodon
   sends a sound, at `/ap/message-voice-notes/{token}`
   (`message_voice_notes.token`, `servicecalls.MessageVoiceNotePath`).
3. **Coming in.** A `Create` of a `Note` or a `ChatMessage` addressed to no Public and no
   followers collection, naming somebody here with the fediverse on, is a
   message. Its chat is the one of the message it answers, or the one its
   `conversation` is known by; or the chat with exactly its people; or a
   new one, begun by its sender. Each person here takes it by their own
   choice of who may write to them; from a limited server it is always a
   request. Its words are made plain text, the names in front of them
   dropped, up to **5,000 characters**, and cut beyond. Its pictures, an
   `Image` or anything with an image `mediaType`, up to four, are fetched
   and checked as a post's pictures from elsewhere are (10 MB, 50 million
   pixels, 2,048 pixels on the longest side), with their descriptions, and
   made and sealed by message-service as a photo sent here. They are kept
   as long as the message, not `REMOTE_MEDIA_DAYS`: its server may not
   answer again, and fetching again would tell it who reads what when. Its
   first sound, an `Audio` or anything with an audio `mediaType`, up to 10
   MB, is fetched too, and made into a voice note as a recording sent here
   is. A fifth picture, a video, a second sound, a file, or a picture or
   sound that cannot be had or made stays a line with 📎 and the note's
   address. A message of photos alone, or of a sound alone, is taken.
   A changed message (`Update`) stays as it first came.
4. **Taken back there,** a message is deleted here; somebody whose
   account closed there, or who is refused here, goes with all their
   messages: message-service hears it as a purge
   (`node.actor.activitypub.person.purged.v1`).
5. **Reactions.** A reaction here goes as a `Like` of the message, the
   emoji in its `content` and in `_misskey_reaction`, to the chat's other
   people; another one first sends an `Undo` of the one before it, and
   taking it back sends an `Undo` alone (`message.chat.reacted.v1`,
   `servicecalls.OutgoingReactionsPath`). Most ActivityPub servers show
   it as a favourite. A `Like` or an `EmojiReact` of a message here, from
   somebody in its chat, is their reaction; a `Like` with no emoji, a
   favourite, is ❤️, and an `Undo` takes it back
   (`servicecalls.RemoteReactionsPath`). Reactions are not likes: they
   are not in the graph, and nothing is ranked by them.
6. **What is kept of ActivityPub** is activitypub-service's:
   `activitypub_messages`, each message's id between servers and, for one
   sent from here, who it went to; and `activitypub_chats`, the
   conversation each chat is known by; and
   `activitypub_message_reactions`, each reaction's id between servers
   and, for one sent from here, who it went to.
7. **Their copy is theirs.** Sealed here, a message sent to another server
   is kept there as that server keeps it, where its administrators could
   read it. NodeInfo says `"messages": { "encryptedAtRest": true }` in
   `metadata` on a server with messages, so that another Anahita server
   can tell. activitypub-service reads it of each server a chat's people
   are on (`activitypub_servers`), the newest NodeInfo version it links
   to, again a week later, or an hour later when it could not be read;
   never the reader's browser, which would tell that server who reads.
   message-service asks it which people are on such a server
   (`servicecalls.SealedPeoplePath`) and marks them `sealed` among a
   chat's `followers`; the web app draws their messages as this server's,
   and the others' quieter.
8. **Reports and downloads.** A report of somebody from elsewhere keeps
   their messages here; the report itself may go to their server without
   them. Their messages are left out of downloads, as anybody's who did
   not let them in.

message-service asks activitypub-service which people here have the
fediverse on (`servicecalls.FederatingPath`), at
`ACTIVITYPUB_INTERNAL_HOST`; activitypub-service finds message-service at
`MESSAGE_INTERNAL_HOST` ([Configuration](configuration.md)).

## Bluesky

Bluesky keeps its chats itself, in a service of its own, reached through
each account's server. A person here whose Bluesky account is connected
with an app password that allows direct messages has their chats there
read in, as that account (atproto-service, `chats_in.go`), and is
written in from here (`chats_out.go`). What Bluesky's app manages is not
done here: a group's people, its name and links are refused, with 409
`bluesky`.

1. **Which accounts.** Whether an app password allows messages is read
   from each token Bluesky gives (`atproto_accounts.messages`), and said
   in `GET /atproto/settings` (`messages`). The web app's Bluesky card
   says so, and Allow messages connects again with one that does
   ([Federation](federation.md)).
2. **The first time,** each chat comes in with its last 50 messages, the
   oldest first, read already, each kept at the time it was written
   there. Where the account's log of its chats is then is kept
   (`atproto_chat_logs`).
3. **From then on,** what changed is read from that log, whichever app
   it was done in: a new message; a delete, which Bluesky makes for the
   account alone, as Remove; an accept; a leave; and a reaction, added or
   taken away. Bluesky lets a person put several on a message; here each
   keeps one, the newest. Somebody joining a
   group comes in when they write.
4. **How often.** Every 10 minutes, and every 15 seconds while the person
   has Anahita open: message-service tells atproto-service when the web
   app asks for the count beside Messages, at most once a minute
   (`servicecalls.BlueskyLookingPath`), and their chats are read at once.
5. **One chat here for each chat there,** on its own network (`atproto`),
   whatever its size: Bluesky's groups are larger than chats begun here.
   Its people on Bluesky are in it as people of another server, kept as
   anybody on Bluesky is; a person here who connected an account is
   themselves. Its messages are sealed as every chat's
   (internal paths `servicecalls.BlueskyMessagesPath`,
   `BlueskyChatStatesPath` and `BlueskyRemovalsPath`, message-service's
   `internal_bluesky.go`).
6. **Each one's choice applies.** Bluesky's own setting of who may write
   to the account has been met already. The person's choice here applies
   too: somebody they would not take a message from here is not shown;
   somebody whose message would be a request here is one; and a chat
   Bluesky has as a request stays one.
7. **Not twice.** Each message is claimed before it is sent
   (`atproto_chat_messages`), so that two people here in one chat do not
   bring it twice; the second is put in the chat with its next message.
   A copy of atproto-service takes an account for a round, so that two
   copies do not read it at once.
8. **Links and posts.** A link Bluesky's app shows cut short is kept
   whole, and a post a message shares is kept as its address on
   bsky.app.
9. **Disconnected,** an account's chats stay here, read only. Connected
   again with messages, they are read again from their recent past, and
   nothing comes twice.
10. **Writing.** A message written here goes to Bluesky at once, as the
    writer's own account, answering the message it answers there; a post
    it shares goes as its address, when anybody may read it. It is kept
    here only once Bluesky has it, and is known as the same message when
    the log tells of it. One that does not go is not kept, and its
    writer is told why: no account that allows messages (409
    `bluesky_account`), Bluesky's refusal, a block or the other's choice
    (403 `cannot_message`), longer than Bluesky's 1,000 characters (422
    `length`), or Bluesky out of reach (502 `not_sent`). The internal path
    is `servicecalls.BlueskySendsPath`.
11. **Remove, not Delete.** Bluesky deletes a message for its writer
    alone, so a message in a chat on Bluesky is never deleted here, and
    any message, one's own too, is removed from one's own view.
12. **Said to Bluesky too.** Removing a message, reacting to it, reading
    a chat, accepting it, and declining or leaving it, which Bluesky counts
    as one,
    are done here first, then on Bluesky as the person's account, beside
    the answer (`servicecalls.BlueskyChatActionsPath`). What does not reach
    Bluesky is in atproto-service's log.
13. **Beginning one here.** Somebody on Bluesky is written to in a chat of
    two with the viewer alone (422 `bluesky_alone` otherwise), if Bluesky
    lets the viewer's own account write to them: their choice of who may
    message them, and blocks. `GET /messages/people/{id}` asks Bluesky
    the same, for a profile's Message. The message goes into the chat
    there is between them on Bluesky, kept here, or a new one, kept as
    theirs on Bluesky once its first message is there; a new chat whose
    first message does not go is not kept
    (`servicecalls.BlueskyConvosPath`). Two people here never write to
    each other through Bluesky.

atproto-service finds message-service at `MESSAGE_INTERNAL_HOST`;
message-service finds atproto-service at `ATPROTO_INTERNAL_HOST`
([Configuration](configuration.md)).

## A server without messages

message-service is optional. A server without it scales it to none and says
so in `instance.json` ([What a server offers](instance-features.md)):

```json
{ "service": "message-service", "enabled": false }
```

NodeInfo then says `"messages": false` in `metadata.offers`, and the web app
shows nothing of messages. It shows them only where that says `true`, so
that it shows none on a server older than them.

## Limits and settings

| What | How much |
| --- | --- |
| People in a chat begun here | 10, the writer among them, those asked and asking too |
| A chat's name | 100 characters |
| A chat's photo | 10 MB, and 50 million pixels |
| A message's photos | 4, each 10 MB and 50 million pixels at most, each description 1,500 characters |
| Photos added | 30 a minute, for each person |
| A voice note | 5 minutes, one in a message and nothing beside it; a recording up to 10 MB |
| Voice notes added | 10 a minute, for each person |
| A message | 1,000 characters; one from another server, 5,000 |
| Chats begun, people added, and chats asked to join | 20 an hour together, for each person |
| Messages written | 30 a minute, for each person |
| A chat's timer | Off, a day, a week or four weeks ([Vanishing messages](#vanishing-messages)) |

Each person's settings, `GET` and `PUT /messages/settings`: `allow`, who
may message them ([Who may message whom](#who-may-message-whom)), and
`in_downloads`, whether their messages go in other people's downloads,
false unless they say so.

message-service reads:

| Setting | What for |
| --- | --- |
| `DSN` | The database |
| Valkey's settings | The counts |
| `GRAPH_SERVICE_ADDR`, `FILE_SERVICE_ADDR` | Who follows and blocks whom; a chat's photo |
| `AMQP_ADDR` | The bus: who is told |
| `OAUTH_ISSUER`, `OAUTH_JWKS_URL` | Checking tokens |
| `SECURE_COOKIE_KEY` | The session cookie, as every service |
| `CRYPT_BACKEND`, `CRYPT_LOCAL_KEY`, `AWS_KMS_KEY_ID`, `CRYPT_KMS_REGION` | The server's key, the same as auth-service's |
| `ACTIVITYPUB_INTERNAL_HOST`, `ATPROTO_INTERNAL_HOST`, `TRANSLATION_INTERNAL_HOST` | Where the other services answer; `activitypub-service`, `atproto-service` and `translation-service` by default |

It refuses to start without the database, the graph, the file service,
the bus, the token settings, the cookie key or the server's key.

Every route needs a token with `messages:read` or `messages:write`
([OAuth](oauth.md#scopes)): no app given anything else reads or sends
messages.

## Where the code is

| What | Where |
| --- | --- |
| The routes | `message-service/cmd/api/routes.go` |
| Who may message whom | `message-service/cmd/api/handlers/consent.go`; `people.go` (whether the viewer may write to somebody) |
| Chats, requests, messages | `message-service/cmd/api/handlers/` |
| Replies and reactions | `message-service/cmd/api/handlers/reactions.go` (`ReactionHandler`, `decorate`), `internal_reactions.go` (reactions from elsewhere); `message-service/seal/seal.go` (`SealReaction`); `activitypub-service/cmd/api/handlers/messages_reactions.go`; `atproto-service/cmd/api/handlers/chats_in.go` (`chatReaction`), `chats_out.go` |
| Removing a message from one's view | `message-service/cmd/api/handlers/messages.go` (`Remove`) |
| Mentions | `message-service/cmd/api/handlers/mentions.go`; `notification-service/cmd/api/handlers/event_chat.go` |
| Admins, followers and the invite link | `message-service/cmd/api/handlers/followers.go` |
| A chat's photo | `message-service/cmd/api/handlers/avatar.go` |
| Photos in messages | `message-service/cmd/api/handlers/photos.go` (`SweepPhotos`, `reportedCopies`); `moderation-service/cmd/api/handlers/reported_photos.go`; `message-service/data/repositories/photos.go`; `message-service/seal/seal.go` (`SealPhoto`); `anahita-libs/federation/pictures.go` (`FetchPhoto`, for those from elsewhere); `file-grpc-service/data/services/uploads.go` (`SealedPrefix`); `migration-job/migrations/20261227000001_message_photos.sql` |
| Voice notes in messages | `message-service/cmd/api/handlers/voice_notes.go`, `internal_remote_photos.go` (the fediverse); `message-service/voice/voice.go` (ffmpeg); `anahita-libs/videos/sound.go` (`AudioContainer`, `PeaksOf`); `message-service/data/repositories/voice_notes.go`; `message-service/seal/seal.go` (`SealVoiceNote`); `moderation-service/cmd/api/handlers/reported_photos.go` (`VoiceNoteRead`); `file-grpc-service/data/services/uploads.go` (`SealedVoiceNotesPrefix`); `dockerfiles/message-service.dockerfile`; `migration-job/migrations/20261228000001_message_voice_notes.sql` |
| Becoming a group | `message-service/cmd/api/handlers/group.go`, `group_move.go`, `group_photos.go` (photos); `actor-service/cmd/api/handlers/group.go` (`from_chat`), `group_access.go`; `anahita-libs/permissions/medium.go` (`FromChat`, `IsChatArchive`); `graph-grpc-service/cmd/server/handlers/medium_thread_add.go` (`flat`, `quiet`) |
| Sealing and the keys kept open | `message-service/seal/seal.go`; `anahita-libs/crypt/keys.go` |
| The tables | `migration-job/migrations/20261225000001_messages.sql`, `20261225000005_chats.sql` (conversations made chats), `20261225000006_chat_avatar.sql`, `20261225000007_chat_group.sql`, `20261226000001_message_removals.sql`, `20261226000002_message_reactions.sql`; `20261225000003_abuse_report_messages.sql` (reports), `20261225000004_message_settings_downloads.sql` (the settings) |
| The scopes | `anahita-libs/constants/oauth_scopes.go`; `migration-job/migrations/20261225000002_messages_scopes.sql` |
| Downloads | `message-service/cmd/api/handlers/internal.go` (`chatMessages`, `chatPhoto`, `chatVoiceNote`); `import-export-service/archive/messages.go`, `import-export-service/worker/messages.go` |
| Purging | `message-service/cmd/api/handlers/events.go`; `message-service/data/repositories/chats.go` (`Purge`) |
| Reports | `message-service/cmd/api/handlers/internal.go`; `moderation-service/cmd/api/handlers/reports.go` (`reportedMessages`) |
| The fediverse | `message-service/cmd/api/handlers/remote.go`, `internal_remote.go`, `internal_remote_photos.go` (photos); `activitypub-service/cmd/api/handlers/messages.go`, `servers.go` (whose server keeps messages encrypted); `activitypub-service/ap/message.go`; `migration-job/migrations/20261226000003_messages_fediverse.sql`, `20261226000004_activitypub_servers.sql`, `20261226000008_messages_reactions_fediverse.sql` |
| Bluesky | `message-service/cmd/api/handlers/internal_bluesky.go`, `bluesky_out.go`, `bluesky_looking.go`; `atproto-service/bsky/chat.go`; `atproto-service/cmd/api/handlers/chats_in.go`, `chats_out.go`; `migration-job/migrations/20261226000005_atproto_accounts_messages.sql`, `20261226000007_atproto_chats.sql` |
| Whether a server has messages | `graph-grpc-service/data/actor_features/instance.go` (`ServicesOff`), `auth-service/cmd/api/handlers/node_info.go` |
