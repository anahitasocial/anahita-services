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
4. [Covers](#covers)
5. [The listening card](#the-listening-card)
6. [Elsewhere](#elsewhere)
7. [Downloading and removing](#downloading-and-removing)
8. [Endpoints](#endpoints)
9. [Settings](#settings)
10. [What is not built](#what-is-not-built)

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

1. **AAC at 128 kbit/s in an M4A** (`audio.m4a`), made to start at once,
   with nothing else of the file.
2. **At an even loudness,** the loudness podcasts are made at (-16 LUFS,
   peaks under -1.5 dB, ffmpeg's `loudnorm`), so that a quiet voice note is
   heard as easily as any sound (the user, 2026-11-29).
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
| `POST /videos/:owner_id/uploads` | signed in, may post there | Begin one, the file a sound |
| `POST /videos/uploads/:id/cover` | the uploader | Its cover, before it is complete |
| `GET /videos/:owner_id/?type=audio` | anybody | A profile's audio posts |
| `GET /videos/:id/files/:name` | whoever may see it | `audio.m4a`, `cover.jpg`, `picture.jpg` or `card.jpg` |
| `POST`, `PUT`, `DELETE /covers/:id/` | whoever may edit it | A cover of its author's, later |

## Settings

| Setting | What it does |
| --- | --- |
| `AUDIO_UPLOADS` | `off` lets no sound be posted, chosen or recorded, where videos may be; on unless said. Read by `graph-grpc-service`, `video-service` and `auth-service` |
| `AUDIO_RECORDING` | `on` offers a microphone in the composer; off unless said, and never where audio posts are off. Read by `auth-service`, which tells the web app |
| `AUDIO_MAX_BYTES`, `AUDIO_MAX_SECONDS` | The largest file taken, and the longest sound: 500 MB and an hour unless said. Read by `video-service` and `video-worker` |

In full: [Configuration](configuration.md).

## What is not built

1. **Sound from other networks played here:** phase 3 of
   [Audio and video from everywhere](plans/audio-and-video.md); a sound from
   Mastodon leads to its page until then.
2. **Sounds posted before row 188 as videos on Bluesky:** they were made
   no `audio.mp4`, and went, as they still would, as their card.
