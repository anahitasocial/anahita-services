# Voice notes in messages

Asked for on 2026-12-27, once photos went into messages: a message may be
a voice note, recorded in the app, made the way photos in messages are
made ([Photos in messages](photos-in-messages.md)). Roadmap row 256 of
anahita-web. How messages work today is in [Messages](../../messages.md).

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | message-service: a voice note made, sealed, stored and served | ✅ |
| 2 | Downloads, reports and a chat that becomes a group | ✅ |
| 3 | activitypub-service: voice notes in and out | ✅ |
| 4 | The web app: record, send, play | ✅ |
| 5 | Tried with GoToSocial in the federation lab; Mastodon from banu.io | ✅ |
| 6 | Docs and changelogs | ✅ |

Item 5, 2026-12-27: with GoToSocial in the federation lab, a voice note
went out as a sound attachment, fetched once by its token, and one Bobbie
sent back, an MP3, came in as a voice note, made into our M4A; deleted
on either side, it was gone on the other. The same day, once v1.27.1 was
released, we tried voice notes and photos with Mastodon from banu.io, and
both worked.

## What is settled

Decided on 2026-12-27.

1. **Recorded in the app, never chosen from a file:** there is no way to
   pick a sound to send (2026-12-27).
2. **One voice note in a message, up to five minutes.** The message is the
   voice note alone: no words, photos or post beside it. It may answer
   another message.
3. **Kept as long as its message,** as photos are. A chat that deletes its
   messages after a time (row 132, vanishing messages) deletes its voice
   notes with them: the time is the chat's, never a voice note's own.
4. **Sealed with the chat's key and read only through message-service,**
   as a photo is. message-service makes the one file it keeps, so the
   recording is never in the clear outside it: ffmpeg is in its image.
5. **One format everywhere:** what a browser records (WebM with Opus in
   Chrome and Firefox, MP4 with AAC in Safari) or another server sends is
   made into AAC in an M4A, mono, at 32 kbit/s and 44.1 kHz, a
   conversation's quality and not music's, labelled an M4A in its
   first bytes, as an audio post is (`video-service/encode`), so that
   Mastodon takes it for a sound. Its waveform, 48 bars from 0 to 255, is
   measured as it is made, for the player. These are Signal's settings
   for a voice message on Android (AAC-LC, mono, 32 kbit/s, 44.1 kHz,
   `AudioCodec.java`); WhatsApp and Instagram do not publish theirs. On
   2026-12-27 we tried 24 kHz against 44.1 kHz and heard no difference in a
   voice, so we kept the common rate; and stereo at 64 kbit/s, as the post
   composer records, which gave a voice nothing for twice the size.
6. **Bluesky chats stay text only:** their format has no room for a sound.
7. **The fediverse:** a voice note goes as a `Document` attachment with
   the media type `audio/mp4`, as Mastodon sends a sound, at an address
   only its token opens, as a photo goes; one sound that comes
   with a message from another server, up to five minutes, is made and
   kept the same way.

## How it works

1. **Recording and adding:** the app records, then adds the recording to
   the chat, `POST /messages/chats/{id}/voice-notes` with the file in the
   form's `voice_note` field, up to 10 MB. message-service makes the M4A
   with ffmpeg, as an unprivileged user and with nothing of the service's
   environment, then measures it with ffprobe: one with no sound is
   refused, and so is one longer than five minutes and a second. It
   takes the waveform, seals the file with the chat's key and stores it
   under `assets/v1/message-service/voice-notes/{chat}/`.
   A row in `message_voice_notes` keeps its chat, its sender, its length
   and its waveform.
2. **Sending:** the message names it, `voice_note: {id}`; it is the
   sender's, in that chat, and not sent yet, or the message is refused.
3. **Reading:** a message's `voice_note` has its `id`, its `duration` in
   seconds, its `peaks` and its `url`,
   `GET /messages/chats/{id}/voice-notes/{voice_note_id}`, which opens
   it for whoever may read its message.
4. **Sweeping:** one never sent is removed after a day, and one whose
   message or chat is gone within ten minutes, by the photos' sweep.
5. **Downloads** hold it, opened, as `media/messages/{chat}/{message}.m4a`,
   with its length in `data/messages.ndjson` and a player on the page, by
   the rules a message's words keep. **A report** keeps a whole copy of a
   picked message's voice note, sealed with the report's own key, beside
   its photos, for administrators to hear on the case page; that of a
   message around it is only said to be there, with its length. **A chat
   that becomes a group** does not carry voice notes into the group: a
   reply cannot hold a sound, and a message that was only a voice note
   has no words to carry, so it is left out.

## The web app

1. **Recording:** a microphone button at the end of the message box, while
   it is empty; pressed, the box shows the time and a way to cancel, and
   Enter or the send button sends. At five minutes it stops by itself.
2. **Playing:** a bubble with play and pause, the waveform, drawn as it is
   heard, and the length.
3. **Bluesky chats:** no microphone button.

## Order

1. Items 1 and 2 in services, with tests.
2. Item 3, then item 4 in anahita-web, looked at in headless Chrome.
3. Item 5, then item 6, then a services release and the web release.
