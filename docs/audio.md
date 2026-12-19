# Audio posts

On the fediverse and Bluesky, where an audio post plays as a video.

A sound is a post of its own kind, `node.medium.video-service.audio.v1`: a
voice note, a song, a talk, a podcast episode. It has an audience, replies,
likes and a place in feeds like any post, and a player of its own in the
web app, at `/audio/<id>`. It is made and kept by video-service, which has
the worker and ffmpeg, and is sent as a video is (roadmap rows 137 and 184,
[Audio and video from everywhere](plans/audio-and-video.md)).

Its routes are in the API reference: [Audio posts](api/index.html#audio),
and, shared with videos, [video-service](api/index.html#video-service).

## Contents

1. [Posting one](#posting-one)
2. [What the worker does](#what-the-worker-does)
3. [The post](#the-post)
4. [Audio albums](#audio-albums)
5. [Covers](#covers)
6. [The listening card](#the-listening-card)
7. [Elsewhere](#elsewhere)
8. [Downloading and removing](#downloading-and-removing)
9. [Endpoints](#endpoints)
10. [Settings](#settings)
11. [What is not built](#what-is-not-built)

## Posting one

It is posted where videos may be (`VIDEO_UPLOADS`), unless `AUDIO_UPLOADS`
is `off`, and recorded in the composer only where `AUDIO_RECORDING` is
`on`.

1. **Chosen as a file, or recorded** in the web app's composer, which
   records M4A or WebM as the browser does, in stereo.
2. **Sent as a video is,** in parts straight to storage, through the same
   routes ([Sending a video](videos.md#sending-a-video)). What the browser
   says the file is decides: MP3, M4A and AAC, Ogg and Opus, WAV, FLAC and
   WebM sound make an audio post; the upload keeps its kind
   (`video_uploads.kind`).
3. **Held to** `AUDIO_MAX_BYTES` and `AUDIO_MAX_SECONDS` (500 MB and an hour
   unless said), and to `VIDEO_DAILY_UPLOADS` with videos.

## What the worker does

It reads the file by its first bytes, as it reads a video, wants a sound in
it, and keeps **one file** to play:

1. **AAC at 256 kbit/s in an M4A** (`audio.m4a`), stereo, at the sound's
   own sample rate up to 48 kHz, made to start at once, with nothing else
   of the file: good enough for music (the user, 2026-12-19, anahita-web
   roadmap row 226).
2. **Toward an even loudness,** the loudness podcasts are made at (-16
   LUFS), by one gain for the whole sound: measured first (ffmpeg's
   `loudnorm`, measuring only), then brought down if it is loud, or up if
   it is quiet as far as its peaks stay under -1.5 dB. A quiet voice note
   is heard as easily as any sound (the user, 2026-11-29), and music keeps
   its range as it was mastered: nothing presses it, as the one-pass
   levelling before 2026-12-19 did. Sounds made before stay as they were:
   their uploads are not kept.
3. **Labelled an M4A in its first bytes** (`ftyp M4A `, ffmpeg's `ipod`
   muxer): Mastodon goes by them, and took the generic MP4 label for a
   video with no picture, a file of no known kind.
4. **Its waveform** measured: 100 numbers from 0 to 255, each the loudest
   moment of its share of the sound (`encode.Peaks`).
5. **Its cover and listening card** made, below.
6. **The sound as a video, for Bluesky** (`audio.mp4`, roadmap row 188 of
   anahita-web): its picture, the cover or its author's profile photo,
   still, fitted in a square 720 on a side on the listening card's dark
   grey, H.264 at two frames a second, with the M4A's sound copied as it
   is. A few kilobytes more than the sound, made in a moment. None for a
   sound longer than ten minutes, the longest Bluesky takes, or with no
   picture; one that cannot be made leaves the post as it is.

## The post

It has a title, words and the rest as a video post has; its meta holds
`audio`, sent by the API as `audio: { duration, url, type, cover, peaks,
card }`, its files at `/videos/:id/files/<name>`, answered as a video's
are. A sound from before the waveform was measured has no `peaks`. A
profile's audio posts are `GET /videos/:owner_id/?type=audio`, under an
Audio tab.

## Audio albums

An audio post of many recordings, as a photo post is of many photos: up to
20 (`AUDIO_MAX_FILES`), not only music, birdsong or a telescope's
recordings too (roadmap row 205 of anahita-web,
[Audio albums](plans/done/audio-albums.md)). One kind of post: a post of one
recording is as it always was.

1. **Begun as many uploads,** one a recording, each sent and made as a
   sound is. The first carries the post, its title, words, audience and
   chosen cover, and says how many recordings there are (`album_size`);
   each after names it (`album`, the first's upload id) and its place
   (`position`, from 1). Each has its name (`recording_name`) and its
   file's (`file_name`). The album counts once toward `VIDEO_DAILY_UPLOADS`.
2. **Made one by one:** the worker makes each a sound, and keeps it
   (`made`, its state) until the rest are. The worker that finishes the
   last makes the post of all that were made, in order, holding the
   album's rows while it does, so that no two make it.
3. **A recording that fails is left out,** and the album is posted
   without it; with none made, nothing is. Recordings never sent, a
   browser closed halfway, are waited for an hour (`AlbumWaitMinutes`),
   then the album is posted with what there is.
4. **Named** as its uploader named it, else by its file's title tag, else
   by its file's name without its ending. Names change in Edit
   (`recordings`, one for each, in order); the recordings themselves and
   their order are final, as a photo post's pictures are.
5. **Its cover image** is the picture chosen for it, else the first
   recording's own that carries one. Each recording keeps the picture its
   file carried, beside a chosen cover too (`art.jpg` then), answered as
   `audio.recordings[].cover` at `cover-1.jpg` to `cover-20.jpg` under
   the post's files (anahita-web roadmap row 226). Only the first
   recording is made a listening card and a video for Bluesky: the rest
   would never be used.
6. **Kept** in the post's meta as a sound alone is, its first recording
   in `audio`, with every recording, in order, in `audio.album`. The API
   answers `audio.name` and `audio.recordings`, each with its name,
   length, waveform and address, `audio-1.m4a` to `audio-20.m4a` under the
   post's files; `audio.m4a` is the first.
7. **Given up** with its first upload: cancelling that one cancels every
   recording of the album, made ones too.
8. **On other servers:** the fediverse gets its first four recordings,
   each named; Bluesky its first, as a sound alone goes there. With more
   than Bluesky's one or the fediverse's four, the words end with the
   album's address here ([Federation](federation.md)). An album from
   another server is not played here yet, as no sound from elsewhere is.

## Covers

In order, the first there is:

1. **A cover its author gave it later,** kept by identity-image-service as
   any post's cover is (`POST /covers/:id/`), sent with it as `cover_urls`.
2. **A cover chosen while it was sent:** `POST /videos/uploads/:id/cover`,
   before the upload is complete (JPEG, PNG, WebP or GIF, at most 15 MB).
   It is kept beside the upload as `cover-given`, and made by the worker
   its cover in place of a picture the file carries, so that it is there
   when the post first goes out. The web app makes a photo ready first, a
   camera's HEIC made a JPEG and its longest side 2048 pixels.
3. **The picture the file carries,** an album's cover (`cover.jpg`, a JPEG
   no wider than 1600 pixels).
4. **Its author's profile photo,** where it has none of these.

## The listening card

`card.jpg`, 1200 × 630: one picture for wherever a link to it goes and the
sound cannot. Its cover, the file's picture or its author's photo, square,
on flat dark grey, with a round play button over it and how long it plays
in large type (DejaVu Sans, the one font the images that draw it carry).

The worker draws it before the post is made. It is named by the picture it
was drawn from (`videos.CardKey`), so a new cover makes a new one, which
the API draws when it is first asked for. Older ones stay beside the sound
until the post goes.

## Elsewhere

1. **To the fediverse:** a note with Mastodon's `Audio` attachment, its
   title first, and its square picture as the attachment's `icon`
   (`picture.jpg`: its cover, the file's picture or its author's photo).
   Mastodon shows it beside its own player, cut to a square from its
   middle, so a wide picture is not sent.
2. **To Bluesky,** which takes no sound: as a video, `audio.mp4`, its
   title above its words, sent as a video post's is
   ([Federation](federation.md#answering-on-bluesky)). One with no such video,
   or one Bluesky would not take, goes as its words with a card that leads
   to it here, "Listen on <server> · 0:20", its title under that and its
   listening card the card's picture.
3. **Anywhere else a link goes,** its listening card is the page's picture
   ([Web shell](web-shell.md#pictures)).

See [Federation](federation.md#posts-going-out).

## Downloading and removing

1. **Downloaded** as a video is, its M4A, where downloading is allowed
   ([Downloading](videos.md#downloading)).
2. **Kept and removed** as a video's files are: named for the nightly file
   sweep, removed with the post and with its profile. The download is its
   M4A alone, not its video for Bluesky.

## Endpoints

Most are a video's ([Endpoints](videos.md#endpoints)). What is a sound's:

| Endpoint | Who | What |
| --- | --- | --- |
| `POST /videos/:owner_id/uploads` | signed in, may post there | Begin one, the file a sound; or a recording of an audio album |
| `POST /videos/uploads/:id/cover` | the uploader | Its cover, before it is complete |
| `GET /videos/:owner_id/?type=audio` | anybody | A profile's audio posts |
| `GET /videos/:id/files/:name` | whoever may see it | `audio.m4a`, `cover.jpg`, `picture.jpg` or `card.jpg`; an album's `audio-1.m4a` to `audio-20.m4a` and their pictures, `cover-1.jpg` to `cover-20.jpg` |
| `PATCH /videos/:id` | whoever may edit it | Its words, and an album's recordings' names (`recordings`) |
| `POST`, `PUT`, `DELETE /covers/:id/` | whoever may edit it | A cover of its author's, later |

## Settings

| Setting | What it does |
| --- | --- |
| `AUDIO_UPLOADS` | `off` lets no sound be posted, chosen or recorded, where videos may be; on unless said. Read by `graph-grpc-service`, `video-service` and `auth-service` |
| `AUDIO_RECORDING` | `on` offers a microphone in the composer; off unless said, and never where audio posts are off. Read by `auth-service`, which tells the web app |
| `AUDIO_MAX_BYTES`, `AUDIO_MAX_SECONDS` | The largest file taken, and the longest sound: 500 MB and an hour unless said. Read by `video-service` and `video-worker` |
| `AUDIO_MAX_FILES` | How many recordings an audio album may hold: 20 unless said, and never more. Read by `video-service` and `auth-service`, which tells the web app |

In full: [Configuration](configuration.md).

## What is not built

1. **Sound from other networks played here:** phase 3 of
   [Audio and video from everywhere](plans/audio-and-video.md); a sound from
   Mastodon leads to its page until then.
2. **Sounds posted before row 188 as videos on Bluesky:** they were made
   no `audio.mp4`, and went, as they still would, as their card.
