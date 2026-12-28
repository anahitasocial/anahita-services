# Photos in messages

Asked for on 2026-12-26, while trying direct messages with Mastodon (row
123, phase 2): Mastodon sends pictures in private mentions, and Anahita
shows each as a line with 📎 and a link. A message may now carry photos,
sent and received. Roadmap row 250 of anahita-web; planned on 2026-12-27.
How messages work today is in [Messages](../../messages.md).

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | Docs of both repositories checked against the code | ✅ 2026-12-27; what was wrong is fixed first (below) |
| 2 | message-service: photos made, sealed, stored and served | ✅ 2026-12-27; tried on the development stack |
| 3 | file-grpc-service: a place for sealed files | ✅ 2026-12-27 |
| 4 | activitypub-service: photos in and out, deleted with their message | ✅ 2026-12-27; tried on the development stack, by its token; with other servers in item 7 |
| 5 | Download, reports, purging and a chat that becomes a group | ✅ 2026-12-27: reports (the medium size kept, decided that day), purging, downloads, and groups |
| 6 | The web app: attach, show, the light box | ✅ 2026-12-27; looked at in headless Chrome at both sizes on the development stack |
| 7 | Tried with Mastodon and GoToSocial in the federation lab | ✅ GoToSocial 2026-12-27 in the federation lab, everything below; Mastodon 2026-12-27 from banu.io, once released in v1.27.0 |
| 8 | Docs and changelogs | ✅ 2026-12-27; both changelogs, the Upgrading note, the API reference and [Direct messages](direct-messages.md) Part 3, item 14, and Part 5, item 5 |

## What is settled

Decided on 2026-12-27.

1. **Up to four photos in a message,** Mastodon's limit for a private
   mention. A message may be photos alone, with no text.
2. **The same limits and sizes as a post's photos:** 10 MB and 50 million
   pixels for each, at most 4 MB − 64 KB for each size stored, and the
   seven sizes of `node_portrait.go` (2048 down to a 640 square). They are
   made by the same code, `anahita-libs/images`, as photo-service makes a
   post's and message-service a chat's photo. The camera's details (EXIF)
   are dropped, since every size is encoded again; the colour profile is
   kept. A photo may have a description, as a post's has.
3. **Kept as long as their message.** Removing a message removes its
   photos, here, and on the fediverse by the `Delete` already sent for it.
   Remove for me hides them for the one who removes, as it hides the text.
4. **Bluesky chats stay text only.** Bluesky's chat format has no room for
   them: a message's `embed` is a post or a join link, nothing else
   (`chat.bsky.convo.defs#messageInput`, checked 2026-12-27). In a Bluesky
   chat the photo button is not shown, and one line under the message box
   says photos cannot be sent there.
5. **Chats encrypted end to end, later** (row 123, phase 4): the device
   makes the sizes, drops the camera's details and encrypts each photo
   with a new key of its own; the server keeps what it cannot read, and the
   photo's key travels inside the encrypted message, as Signal and WhatsApp
   do it. Nothing is built for it now. Part 5, item 5, of
   [Direct messages](direct-messages.md) ("Text and links only")
   changes to say so.

## How it works

### Sealed by us, not by the store

Each size of a photo is sealed with its chat's key, the key that seals the
chat's messages ([Kept encrypted](../../messages.md#kept-encrypted)), before
it is stored. AES-256-GCM, as for a message, with its own associated data,
so that a sealed photo cannot be moved to another chat, photo or size:

```
anahita photo\x00chat:{chat id}\x00photo:{photo id}\x00size:{size}
```

The store holds only what it cannot read, whatever `STORAGE_SSE` says. No
new setting: the same bucket, under its own place.

| What | Where |
| --- | --- |
| The sealed sizes | `assets/v1/message-service/photos/{chat id}/{name}_{size}.sealed` |
| Which photos a message has, and their sizes in pixels | `message_photos`: id, chat_id, message_id (empty until sent), added_by, name, width, height, address token, created_at |
| A photo's description | In the message's sealed body, beside its text: `photos: [{id, description}]` |

The width and height are kept in the clear, so that a bubble keeps its
place before the photo arrives (rule 11): they say no more than how many
photos a message has, which the table says anyway.

### file-grpc-service

It checks the bytes of every upload against `STORAGE_ALLOWED_TYPES`, and a
sealed photo is no known type. As for videos' uploads and the workers'
files (`uploads.go`), sealed files are let in under one prefix alone,
`assets/v1/message-service/photos/`, as `application/octet-stream`, and
nowhere else.

### Adding photos to a message

1. Choosing a photo uploads it at once, as a post's does:
   `POST /messages/chats/{id}/photos`, by somebody who may write in the
   chat. message-service checks it, makes the sizes, seals them and stores
   them, and answers with the photo's id, width and height.
2. Sending the message names them: `photos: [{id, description}]` beside
   `text`, at most four, each added by the sender in that chat and not yet
   sent.
3. A photo never sent is removed after 24 hours, as unused uploads of
   posts are.

### Showing them

Browsers cannot be given a signed address straight to the bucket: what is
there is sealed. So message-service fetches the size asked for, opens it
and sends it, after checking that the reader is in the chat and has not
removed the message:

`GET /messages/chats/{id}/photos/{photo id}/{size}`

The web app's session cookie goes with an `<img>` as with any other call,
and the web app's server turns it into a token as it does today; to be
confirmed in headless Chrome at the start of item 6. Answered with
`Cache-Control: private` and an `ETag`, so the browser keeps what it has
seen. The traffic goes through message-service rather than the store, and
stays small: at most four photos a message, in chats of at most ten.

### With the fediverse

1. **Out.** A message with photos goes out as today's `Note`, with one
   `Image` attachment for each: `mediaType` `image/jpeg` or `image/png`,
   `width`, `height`, the description as `name`, and `url` an address of
   our own, `https://{server}/ap/message-photos/{token}`, with a token of
   32 random bytes for each photo. activitypub-service answers it by
   asking message-service, which opens the largest size and sends it.
2. **Nobody could guess the address, and it is the only gate.** Mastodon
   fetches pictures without signing the request (its `Remotable` concern
   calls `Request` with no key, 2026-12-27), so a signature cannot be
   asked for. The address is sent only to the chat's people's servers,
   answers only while the message exists, and is marked `no-store` for
   caches between. Other servers keep their own copy in the clear, as they
   keep the text; the line about their copy in the web app says so
   already.
3. **In.** For a private mention with attachments, activitypub-service
   fetches each `Image` (or `Document` with an image `mediaType`), up to
   four, with the limits for pictures from other servers
   (`federation/pictures.go`: 10 MB, 50 million pixels, 2048 on the
   longest side), and hands the bytes to message-service, which makes the
   sizes and seals them as for a photo sent here. A fifth photo, a video,
   a sound, or one that cannot be fetched stays a 📎 line with its link,
   as today.
4. **Kept as long as the message,** not `REMOTE_MEDIA_DAYS`. A post's
   pictures from elsewhere are removed after that many days and fetched
   again when asked for; a message's address may not answer again, and
   fetching it again would tell its server who reads it when.
5. **Deleted:** a `Delete` from the other server removes the message and
   its photos; removing one here sends the `Delete` it sends today.

### Download, reports, purging and groups

1. **Download:** a person's own messages come with their photos, opened,
   the largest size; others' as their author's setting says, as for text.
2. **Reports:** a report keeps its own copy of the photos of the messages
   picked, at the medium size, 1,080 pixels: enough to judge, and to read
   a screenshot's words (decided 2026-12-27). Sealed with a key of the
   report's own, sealed under the server's key, so that it outlasts the
   message and the chat. The photos of the messages around them are only
   counted. moderation-service gives them to administrators, never kept
   by the browser; a copy goes when its report no longer keeps it.
3. **Purging** an account removes the photos of the messages it removes.
4. **A chat that becomes a group:** kept messages become a topic and its
   replies; their photos become the replies' photos, no longer sealed,
   since they are the group's posts from then on. Deleted with the
   history, if the chat chose that. As built (2026-12-27): not made again
   by photo-service, for message-service has every size already, made by
   the same code; each is opened and stored where photo-service keeps a
   post's, and the graph takes them with the thread (`AddArchive`, flat,
   now with images). A first message's photos are a reply under the
   topic, which holds none.

### The web app

1. **Attaching:** a photo button at the start of the message box, beside
   the emoji button on a desktop, opens the picker. What is chosen shows
   as small squares over the line, each with a way to take it out and to
   add a description; Enter sends, as now. Up to four; the button rests
   once there are four.
2. **Bubbles:** one photo at its own shape; two to four in a grid, as a
   post's are, with the text under them. The place is kept from the
   width and height before a photo arrives.
3. **The light box** opens them, the one posts use, with Download in its
   menu (rule 13) and the description under it. No Share: a message's
   photo is not a post.
4. **Bluesky chats:** no photo button; one line under the box says why.

As built (2026-12-27): the web app's photo slide show, not the posts'
light box, whose side panel is a post's (its writer, replies, places and
what cites it), opens a message's photos. It is still for them: it does
not play or go round, and Download is a button in its bar, beside Close,
for there is nothing else to put in a menu. The description is over each
photo's foot. A photo's address is made one at the app's own API base,
for the server names its public address, which on a development stack is
another site than the app's, and the browser would not send the sign-in
there. An administrator's case shows the messages of a report, which it
did not before, with the copies of their photos.

## Tried with GoToSocial

In the federation lab, 2026-12-27, with GoToSocial 0.22.2 and a person
there of our own making:

1. **Out:** a message with two photos, one described, reached them as a
   direct message with both, fetched once each by their tokens and kept
   by GoToSocial at 2048 by 1365, the description with the first. No 📎
   line was added to its words.
2. **In:** their reply, with a PNG and a JPEG, one described, came here
   as a message with two photos, threaded to ours, the PNG kept as a
   JPEG as a post's is, its description kept, the mention taken out of
   its words. The web app drew both at both sizes.
3. **Deletions:** theirs deleted there was deleted here; ours deleted here
   was gone from GoToSocial, and its photo's token answered 404 at once.
   The photos' rows went with the next sweep.

Mastodon cannot run in the lab. It is tried from banu.io once released,
as messages were (Direct messages, phase 4).

## Order

1. Fix what the docs check found (a docs commit of its own, in both
   repositories).
2. Items 2, 3 and 5 in services, then 4, with tests; tried with Mastodon and
   GoToSocial in the federation lab (item 7).
3. Item 6 in anahita-web, looked at in headless Chrome at desktop and
   mobile sizes.
4. Docs in both repositories: [Messages](../../messages.md),
   [Federation](../../federation.md), [Mastodon](../../federation-mastodon.md),
   [Configuration](../../configuration.md#storage), the API reference, and
   [Direct messages](direct-messages.md) Part 5, item 5.

Two or three sessions. A services release with an Upgrading note (a new
table), then the web release.
