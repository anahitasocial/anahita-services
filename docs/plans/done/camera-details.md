# Camera details (roadmap row 192)

*Asked for on 2026-12-05, after Flickr's photo pages: a photo's
camera, lens and settings, shared when its author chooses and sent to other
servers as photo-sharing servers on the fediverse send them. Planned the same day
from one such server's own code (2026-12-04). Built 2026-12-05, as
[Camera details](../../photos.md#camera-details) describes it. See
anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order.*

## Contents

1. [Why](#why)
2. [What there is](#what-there-is)
3. [How a photo-sharing server does it](#how-a-photo-sharing-server-does-it)
4. [How Mastodon does it](#how-mastodon-does-it)
5. [Decided](#decided)
6. [Proposed](#proposed)
7. [Left for later](#left-for-later)
8. [Phases](#phases)
9. [Documentation](#documentation)
10. [Status](#status)

## Why

Photographers like to say how a picture was made, and others like to know:
the camera and lens, and the focal length, aperture, shutter and ISO it was
taken at. Flickr shows them under every photo. Photo-sharing servers on
the fediverse show them too and send them to other servers, reading and sending the same (FEP-ee3a), so a photo posted on
one shows its details on the others.

## What there is

1. Every photo is written out again when it is uploaded, and nothing a file
   carries besides its picture and its colour profile is kept
   (`anahita-libs/images/icc.go`, photo-service `storeImage`). Where a
   photo was taken, and the rest of its EXIF, never reach storage.
2. `github.com/rwcarlsen/goexif` is already a dependency: it turns a
   photo the right way up (`images.CorrectOrientation`).
3. A post's pictures are rows of `photo_files`, one each, with their alt
   text; an upload waits in `photo_uploads` until it is posted.
4. A picture from another server is fetched and kept as one made here is
   (`anahita-libs/federation/pictures.go`, `copyPostPicture`), and sent
   out as a `SentPicture` (`activitypub-service/ap/note.go`), with its
   type, address, size and alt text.

## How a photo-sharing server does it

1. **What is read from a photo** (`app/Services/Media/CameraDetails.php`):
   the camera (make and model, made readable: "FUJIFILM" becomes
   Fujifilm), lens, focal length and its 35 mm equivalent, aperture,
   shutter, ISO, exposure bias, flash, when it was taken, and the software
   it was edited with. Never where it was taken, serial numbers or file
   names; its settings page says so, in a list headed "Never saved".
2. **Kept apart from showing.** What was read is kept for every photo,
   with the person's own corrections beside it, and a photo's details can
   be hidden alone. Whether they are shown is the person's setting.
3. **Two switches for each person**, in their media settings: "Show camera
   details on my posts", and under it "Include date taken", off. The
   operator chooses whether the first starts on or off, or turns the whole
   thing off; it starts on. Its help says other servers keep what they
   were sent already.
4. **Sent** with each picture of a post, as `exifData`, a list of
   `PropertyValue`s named after EXIF's own tags (`ExifData::toActivityPub`):

   ```json
   {
     "@context": ["https://www.w3.org/ns/activitystreams", {
       "exifData": "http://schema.org/exifData",
       "PropertyValue": "http://schema.org/PropertyValue",
       "value": "http://schema.org/value"
     }],
     "attachment": [{
       "type": "Image",
       "mediaType": "image/jpeg",
       "url": "https://…",
       "exifData": [
         {"@type": "PropertyValue", "name": "Make", "value": "Fujifilm"},
         {"@type": "PropertyValue", "name": "Model", "value": "X-T5"},
         {"@type": "PropertyValue", "name": "LensModel", "value": "XF23mmF2 R WR"},
         {"@type": "PropertyValue", "name": "FocalLength", "value": "23 mm"},
         {"@type": "PropertyValue", "name": "FNumber", "value": "f/2.8"},
         {"@type": "PropertyValue", "name": "ExposureTime", "value": "1/250"},
         {"@type": "PropertyValue", "name": "PhotographicSensitivity", "value": "200"},
         {"@type": "PropertyValue", "name": "Flash", "value": "Flash did not fire"},
         {"@type": "PropertyValue", "name": "DateTime", "value": "2026:11:28 16:42:10"},
         {"@type": "PropertyValue", "name": "OffsetTime", "value": "-08:00"}
       ]
     }]
   }
   ```

   The commit calls it FEP-ee3a. The date goes only when its switch is on.
5. **Read** from other servers by those names, and a few others they may
   use (`DateTimeOriginal`, `ISOSpeedRatings`, `OffsetTimeOriginal`): at
   most 64 of them, each at most 128 letters, the numbers taken from the
   front of each value ("23 mm" is 23). A post's Update replaces them.
6. **Shown** as a line under a post: a camera icon, the camera, then
   "23mm ƒ/2.8", which opens to the lens, a row of aperture, shutter, ISO
   and EV, then focal length, flash, "Taken" and "Edited with". Each
   person also chooses whether to see others' and where (a line, a badge
   on the photo, the post's menu or over the photo).

## How Mastodon does it

Not at all, as of its `main` on 2026-12-04: it strips every upload of its
metadata, as Anahita does, and neither sends nor reads `exifData`. A
picture's properties it reads are its type, address, alt text, size,
`blurhash` and `focalPoint`; any other it passes over. So `exifData` sent
to Mastodon is harmless, and shows nothing there; nothing is added to a
post's text for it, which photo-sharing servers would then show twice.

## Decided

On 2026-12-05:

1. A setting for each profile, **off** until its owner turns it on, under
   Settings › Privacy. Nothing in the composer: it would crowd it.
2. Never where a photo was taken, serial numbers or the owner's name.
3. Kept: camera, lens, focal length, aperture, shutter, ISO, flash and
   when it was taken.
4. On a photo's page, one short line that opens a small dialog with the
   details.
5. Built as suits Anahita's own architecture, not as a copy of
   another server's; what must match is what crosses between servers, so that Anahita and other servers work together seamlessly. Sent and read as `exifData`, as photo-sharing servers on the fediverse send and read it; the fediverse only, nothing to Bluesky, which has nowhere to
   put them.
6. "Taken on" beside "Posted on".
7. Read from every photo uploaded, and shown and sent only while the
   setting is on, so that turning it on shows them on photos posted
   before too.
8. One switch: the date taken is part of what it shares, and its help
   says so.
9. Neither exposure bias nor the software a photo was edited with, read
   here or from other servers.

## Proposed

1. **Reading.** photo-service reads the EXIF of what was uploaded before it
   is written out again, with goexif, and keeps the eight details as a
   small JSON in `photo_uploads.camera`, then `photo_files.camera` once
   posted (`NULL` when a photo has none). The camera's make and model are
   made readable as photo-sharing servers make them. Nothing else is read.
2. **The setting.** `share_camera_details` on the person, off. Settings ›
   Privacy: "Show camera details", with "The camera, lens and settings
   your photos were taken with, and when, on your photos and on other
   servers. Never where they were taken." and, under it, that other
   servers keep what they were sent already.
3. **The API.** A photo's pictures carry `camera` only while its author
   shares them, or when another server sent them. Saved as they are, so
   turning the setting off hides them everywhere here at once.
4. **Sent.** `exifData` on each `SentPicture`, with the three terms in the
   post's `@context`, in Create, Update and the post as it is fetched;
   none while the setting is off. Turning it on or off sends nothing by
   itself: a post's next Update carries the change.
5. **Read from other servers.** `exifData` of an incoming picture, by the
   names photo-sharing servers read, held to their limits, into
   `photo_files.camera`; an Update replaces it. Shown whatever the setting
   of anybody here.
6. **Shown.** On a photo's page, under the picture in view, one line in
   `body2`: a camera icon, the camera, then "35 mm · ƒ/2.8 · 1/250 s ·
   ISO 200". It opens a dialog (full screen on a mobile) with the camera
   and lens as its title, then focal length, aperture, shutter, ISO and
   flash, each a label and its value. "Taken on 28 November 2026" beside
   "Posted on". Not on cards in a feed: a photo's page alone, as Flickr
   has it.

## Left for later

1. Correcting or hiding one photo's details, which some photo-sharing servers have.
2. A choice of where others' details are shown, or not at all.
3. Details for a photo in an article, a profile or cover photo.

## Phases

1. **Reading and the setting** (services): goexif at upload, the two
   columns, the setting, `camera` in the API. About 1 session.
2. **Federation** (services): `exifData` out and in, its context, tests
   with the form photo-sharing servers send. About ½ session.
3. **The photo page** (web): the switch, the line, the dialog, "Taken on",
   strings in five languages. About 1 session.

## Documentation

1. anahita-services: `docs/photos.md` ("What is stored" no longer says
   nothing but the picture is kept), `docs/federation.md`, the API
   reference for the photo responses and the setting.
2. anahita-web: `docs/README.md` (Settings › Privacy and the photo page),
   `CHANGELOG.md`.
3. anahita.io: the FAQ's answer on what a photo keeps, if it has one.

## Status

| Phase | | Notes |
| --- | --- | --- |
| 1. Reading and the setting | ✅ | Read from the file by the server, from the original by the browser when it draws a photo again |
| 2. Federation | ✅ | Tried with a photo-sharing server's own JSON in tests, not yet with such a server |
| 3. The photo page | ✅ | |
