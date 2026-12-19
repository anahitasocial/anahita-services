# Audio albums (roadmap row 205 of anahita-web)

An audio post of many recordings, as a photo post is of many photos: up
to 20, uploaded at once, with a cover image, shown as a list of its
recordings with one player that plays them in order or shuffled, as music
players do. Not only music: birdsong or a telescope's recordings too, so
it is an **audio album**, not a music album (the user, 2026-12-12;
[collections.md](collections.md), decisions 42 and 61). No video
album: videos are gathered in a collection.

## What exists

1. **An audio post** (`node.medium.video-service.audio.v1`) holds one
   sound, in its meta as `audio`: the file's key, how long it plays, its
   waveform, its cover and its still for Bluesky (`anahita-libs/videos/audio.go`,
   [Audio posts](../../audio.md)).
2. **It is made by the worker.** The browser sends the file to storage
   (`video_uploads`, `kind` `audio`), the worker makes it an M4A, and the
   post is made only once it is ready.
3. **A photo post of many** keeps its images in `photo_files`, in order,
   the first copied to the node as its cover (`PHOTO_MAX_FILES`, 20 at
   most); past four, Bluesky gets the first four and the post's address.
4. **A thread's notes wait for their uploads** (row 143): an upload names
   the one before it (`after_upload_id`), and the post after it is made
   when it is ready.

## Decided

Settled with the user on 2026-12-19.

1. **One kind:** an album is an audio post of more than one recording,
   not a new node type. A post of one is as today. The first recording
   stays in `audio`, so that everything that shows one sound needs to know
   nothing of albums; the rest are in a list beside it, as a photo post's
   images are.
2. **Up to 20 recordings,** `AUDIO_MAX_FILES`, 20 unless the operator says
   fewer; each held to `AUDIO_MAX_SECONDS` and `AUDIO_MAX_BYTES` as one
   sound is.
3. **Uploaded at once,** each an upload of its own, grouped as one post.
   The worker encodes them one by one; the post is made when the last is
   done.
4. **A recording that fails** is left out, and the post is made with the
   rest; the composer says which failed and why. With none ready, there
   is no post.
5. **Each recording has a name,** read from the file's own title tag, or
   its file name without the extension; changed in the composer before
   posting, and in Edit after. The recordings themselves, and their
   order, are final once posted, as a photo post's pictures are
   (decision 43).
6. **The cover** is an image picked in the composer; with none, the art
   in the first recording that carries any; with neither, none.
7. **Other servers:** the fediverse gets the first four as `Audio`
   attachments, Bluesky the first as its video, and with more than four
   the words end with the album's address here, as a photo post's do.
8. **Shown** as its cover, then its recordings listed, each with its name
   and length, and one player under them: play, the next, the one before,
   in order or shuffled. The same on a card, a post's page and the light
   box.

## Phases

1. **The services:** the grouped upload, the worker making the post from
   the recordings ready, the list in the meta and the API, names edited,
   the cover chosen, the docs and the API reference. About 1½ sessions.
2. **Federation:** the first four to the fediverse, the first to Bluesky,
   the address after; an album from another server, when one comes, read
   as its attachments. About ½.
3. **The web:** the composer picking many and naming them, waiting with
   one progress for all, the album's list and player, shuffle, Edit's
   names. About 1½.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. The services | ✅ | 2026-12-19: uploads grouped (`album_size`, `album`, `position`), each recording `made` until the last, the post made of those made in one worker's hands, a failed one left out, an album short of recordings posted after an hour; names from the uploader, the file's title tag or its name, renamed in Edit; `AUDIO_MAX_FILES`, told to the web app; `audio.name` and `audio.recordings`, served as `audio-N.m4a`. Tested with stand-ins and against MySQL; `make schema_test` and a run on the development stack wait for phase 3 |
| 2. Federation | ✅ | 2026-12-19: the first four to the fediverse as `Audio`, each named, at `/ap/notes/<uuid>/video` and `/recordings/<n>`; the first to Bluesky as a sound alone goes; the album's address after the words with more than four on the fediverse, more than one on Bluesky. An album from elsewhere waits with every sound from elsewhere (phase 3 of audio-and-video.md) |
| 3. The web | ✅ | 2026-12-19: several sounds picked with Audio, each named, ✕ to take one out; sent with one progress, the post followed until any upload is ready, those left out named; the player's list, tapped, in order or shuffled; Edit's names. Tried on the development stack in headless Chrome at both sizes: two albums posted, played, one renamed, both deleted; `make schema_test` passed |

Planned and done 2026-12-19.
