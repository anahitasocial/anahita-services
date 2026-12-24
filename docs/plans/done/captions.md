# Captions and subtitles for videos (item 231)

Raised by the user on 2026-12-20 and put first of what was left the same
day: a video's words, shown on it by the browser's own controls, for
somebody who cannot hear it, is somewhere quiet, or does not speak its
language. Planned on 2026-12-23. Roadmap row 231 of anahita-web.

## Status

| Item | What | Status |
| --- | --- | --- |
| 1 | Tracks in an uploaded video kept as WebVTT | ✅ |
| 2 | A caption file added in the composer | ✅ |
| 3 | Served, and shown by the web app's player | ✅ |
| 4 | Sent to Bluesky with the video | ✅ |
| 5 | Read from Bluesky | ✅ |
| 6 | Sent to and read from the fediverse | ✅ |
| 7 | Docs, the API reference and the recipes | ✅ |

Done on 2026-12-23. The videothèque recipe's "Still to come" loses
captions with the first release that has them.

Item 2: a file's language is read from its name (`holden.fr.srt`), else
the post's. After posting, the files are changed from the post's menu
(Captions, a dialog), not from its Edit, as a sound's cover and tagged
people are; held to 1 MB, since edits never reach Bluesky. A track's
address names its file, not its place, so that a changed track has a new
one.

Item 6: each track's `url` is a list of Links, as PeerTube sends it now;
read also as a plain address, as it sent it before. A track is fetched
from any server not refused here, since a server may keep its files with
another.

What was settled with the user is at the end.

## What there is

| What | Where it stands |
| --- | --- |
| Text tracks in an upload | Dropped: every ffmpeg output has `-sn` (`video-service/encode/encode.go`, `encode/audio.go`) |
| A video's files | `assets/v1/video-service/videos/<profile>/<upload>/<height>.mp4` and `poster.jpg`; the meta key `video` lists the sizes (`anahita-libs/videos/videos.go`) |
| Serving them | `GET /videos/:id/files/:name` checks the viewer may read the post and sends them on to a signed storage address for 15 minutes (`video-service/cmd/api/handlers/video_files.go`) |
| The player | `src/components/VideoPlayer.jsx`: the browser's own controls, a cog for the sizes, no `crossOrigin`, no `<track>` |
| Bluesky | `app.bsky.embed.video` sent with `video` and `aspectRatio` only (`atproto-service/bsky/outgoing.go`); read with its picture and `alt` (`bsky/content.go`). Its lexicon takes `captions`: up to 20, each `{lang, file}`, the file a `text/vtt` blob of at most 20,000 bytes |
| The fediverse | Mastodon, GoToSocial and Pixelfed neither send nor read captions. PeerTube sends `subtitleLanguage` on its `Video`: a list of tracks, each a language and the address of its `.vtt` file |

## How it works

### 1. Tracks in an uploaded video

1. The probe (`ffprobe -show_streams`) lists the text tracks: `subrip`,
   `mov_text` (MP4's own), `ass`/`ssa` and `webvtt`. Picture tracks
   (`hdmv_pgs_subtitle`, `dvd_subtitle`, `dvb_subtitle`) and captions
   inside the picture (CEA-608) are left out.
2. After the sizes, one more ffmpeg pass for each track, `-map 0:s:N
   -c:s webvtt -f webvtt`, since the WebVTT muxer takes one stream at a
   time. ASS loses its styling, which a browser would not show anyway.
3. Stored beside the sizes as `captions-<n>.vtt`, numbered from 1, and
   listed in the meta: `captions: [{lang, label, key, bytes}]`. `lang`
   from the track's `language` tag, made BCP 47 (`eng` → `en`), or none
   when it has no tag; `label` from its `title` tag, when it has one.
4. Within [the limits](#limits). A track that fails is left out and the
   video posted without it, as a missing poster is today.
5. Remuxing (`Remux`) and audio posts keep `-sn`: an audio post has no
   picture to show words on.

### 2. A caption file added in the composer

- In the video's step, below the video: **Add captions**, which takes a
  `.vtt` or `.srt` file made elsewhere (in a video editor, a captioning
  tool or from YouTube), then its language (a select, the post's own
  language first). Several may be added, one for each language. Nothing
  here writes or edits captions: they are made elsewhere, and shown here.
- Sent with the upload's finish, as text, to `video-service`, which
  checks it (a WebVTT header, or SRT's numbered cues), makes SRT into
  WebVTT in Go (the two differ by the header and the comma in times), and
  stores it as above. A track from the file and one added for the same
  language: the one added wins. Within [the limits](#limits): a larger
  file is refused with 422 and `captions_too_large`, with `max_bytes`, and
  the composer says so before it is sent.
- A post's caption files are added or removed later from its Edit, which
  shows them with their language and a remove button beside each.

### 3. Served and shown

1. `GET /videos/:id/files/captions-<n>.vtt`, for whoever may see the post,
   answered with the file itself, not sent on to storage as the sizes are,
   and `captions` in the API's answer for a video: `{lang, label, url}`.
2. The web app reads each track with its own request (axios, with the
   session) and gives the `<video>` a `<track>` for each, whose address
   is a `blob:` address made from what it read. A `blob:` address is the
   page's own, so the `<video>` needs no `crossOrigin`; and since the API
   answers with the file, not a redirect to storage on another origin,
   storage needs no CORS rule for reading, on any server or recipe. The
   cost: a video's tracks are read when it is shown, a few kilobytes each.
3. The browser's own controls offer them (CC), as `kind="subtitles"`; none
   is on unless the viewer's browser turns one on itself. The label is the
   track's own, or its language's name in the viewer's language
   (`Intl.DisplayNames`). Captions and subtitles are not told apart: no
   player asks people to choose between them (the user, 2026-12-23).
4. The light box and every list that plays a video use `VideoPlayer.jsx`,
   so they have them too. A GIF made into a clip (`LoopingClip.jsx`) has
   none.

### Limits

Settled by the user on 2026-12-23, as a rule for every limit: a post is
held to the smallest limit of the networks it goes to, and one that goes
to none to Anahita's own, larger one. For captions, Bluesky's where the
post goes there, 1 MB where it does not.

| Where the post goes | A caption file |
| --- | --- |
| Bluesky, from a profile with a Bluesky account connected and working, in a post that goes there (public, on the profile's own page) | 20,000 bytes, Bluesky's, as atproto-service says it (`GET /internal/post-limits`, beside the 300 letters) |
| The fediverse only, or nowhere (a post for followers or for nobody but its author, on a group's or an event's page) | 1 MB, an hour of dialogue many times over |

At most 20 a video in every case, Bluesky's limit. Unlike the 300 letters,
which hold whoever a post is for, a private post's captions take the larger
limit: a private post made public later goes to Bluesky without a track
larger than Bluesky takes, and with everything else. A track inside the
uploaded file, on a profile that posts to Bluesky, is kept whatever its
size, since a video is not refused for its captions, and is left out on
Bluesky when it is larger than 20,000 bytes.

### 4. Sent to Bluesky

- Each track of 20,000 bytes or less, with a language, is uploaded to the
  account's server (`com.atproto.repo.uploadBlob`, `text/vtt`) and listed
  in the embed's `captions`. A larger track, or one with no language, is
  not sent; the docs say so.

### 5. Read from Bluesky

- A video's `captions` are kept with what is kept of it
  (`media_elsewhere`): the language and the address of each (`getBlob`).
- When the video is played here, its tracks are fetched with it, from the
  author's server (`com.atproto.sync.getBlob`), and kept beside the copy
  of the video, for as long as it is (`REMOTE_VIDEO_DAYS`).

### 6. The fediverse

- Out: PeerTube's `subtitleLanguage` on the attachment's note, each track
  `{identifier: lang, name, url}`, the address at
  `/ap/notes/<uuid>/captions/<n>.vtt`, sent on to storage as the video's
  is.
- In: a `subtitleLanguage` on a post read here, kept and fetched as for
  Bluesky.

## Settled

Settled with the user on 2026-12-23:

1. **Nothing here writes or edits captions.** They are made elsewhere, in
   a video editor, a captioning tool or by YouTube, and only shown here.
2. **Captions and subtitles are not told apart:** no player asks people to
   choose between them.
3. **Limits:** the smallest of the networks a post goes to, as a rule for
   every limit ([Limits](#limits)).
4. **Caption files may be added or removed after posting**, from the
   post's menu (Captions), as PeerTube allows. Other servers on the fediverse are
   sent the change; the copy on Bluesky keeps the captions it was posted
   with, since Bluesky changes nothing of a video after it is posted.
5. **The fediverse:** PeerTube's `subtitleLanguage`, sent and read on a
   video post (item 6), so that Anahita servers carry captions between
   them. PeerTube's own videos, which arrive as `Video` objects and are not
   shown here today, are roadmap row 244 of anahita-web, built on this.
6. **Read from Bluesky now** (item 5).
