# Photo posts

[Documentation](README.md) › Photo posts

On the fediverse and Bluesky.

A photo post holds up to twenty images, or fewer where the installation
says so. This page covers how they are uploaded,
stored, changed and removed.

Its routes are in the API reference: [photo-service](api/index.html#photo-service).

## Contents

1. [One post, several images](#one-post-several-images)
2. [Posting](#posting)
3. [What is stored](#what-is-stored)
4. [Reading](#reading)
5. [Describing a post's images](#describing-a-posts-images)
6. [Camera details](#camera-details)
7. [Focal points](#focal-points)
8. [Downloading](#downloading)
9. [Removal](#removal)
10. [Limits](#limits)
11. [Where the code is](#where-the-code-is)
12. [What is not built](#what-is-not-built)

## One post, several images

A post with several images is one post: one caption, one audience, one set of
likes and comments. It is not an album of separate posts. That is also how
Mastodon and Bluesky send them, as one post with attachments.

Twenty is the limit, as on Instagram and Pixelfed (decided 2026-10-19). An
installation may hold fewer with `PHOTO_MAX_FILES` (see
[Configuration](configuration.md#photos)), never more. It is published in
NodeInfo as `metadata.photoMaxFiles`, so that a client does not have to carry
the number (`constants.PhotoMaxFiles()`).

A stock Mastodon server shows four pictures of a post, and Bluesky takes four.
So a post of more than four goes out with every picture to the fediverse and
the first four to Bluesky, and its words end with the address of the post
here, where they all are. Pixelfed and Misskey show them all. The composer
says so before it is posted.

Each image can have a description of what it shows, up to 2,000 characters,
for people who cannot see it. One that comes with a post from another server
is kept up to 10,000, Mastodon's own limit.

## Posting

In two steps, so that no request carries more than one image however many the
post has. A **reply with pictures** is posted the same way, its images
uploaded for the person replying (their own id as `owner_id`), then
`POST /photos/:id/replies` with `{ body, language, uploads }`, where `:id` is
what it answers. Words are optional. It is a photo post in the thread: owned
by its author, with what it is open to, who may answer it and quoting all the
thread's; its language, unless given, is that of what it answers.

**1. Upload each image.** `POST /photos/:owner_id/uploads`, a form with the
image in `file`. `owner_id` is the profile the post will be on. Whoever may
not post there may not upload there. The answer:

```json
{ "upload_id": 31, "width": 2048, "height": 1365, "urls": { "small": { "url": "…" }, "…": {} } }
```

**2. Make the post from the uploads.** `POST /photos/:owner_id/` as JSON:

```json
{
  "title": "Herons",
  "content": "At the lagoon this morning.",
  "access": "followers",
  "language": "en",
  "uploads": [
    { "upload_id": 31, "alt_text": "A heron standing in shallow water" },
    { "upload_id": 30 }
  ]
}
```

The order of `uploads` is the order of the images. The first is the cover.

An upload can be used only by whoever uploaded it, and only on the profile it
was uploaded for: that profile is part of where the image is stored.

**One image in one request still works.** `POST /photos/:owner_id/` as a form
with the image in `file` (and optionally `alt_text`) makes a post with that
one image, as it did before a post could hold more.

When the images are refused the answer says why, and how many a post holds:

| Status | `error` | |
| --- | --- | --- |
| 422 | `files_required` | No image |
| 422 | `too_many_files` | More than a post may hold (`max` says how many) |
| 422 | `file_repeated` | The same image twice |
| 422 | `alt_text_too_long` | A description over 2,000 characters |
| 404 | `file_not_found` | An upload that is gone, or an image the post does not have |
| 403 | `upload_not_yours` | Somebody else's upload, or one made for another profile |
| 415 | `file_unsupported` | Not a JPEG, a PNG, a WebP, a HEIC or an AVIF |
| 413 | `file_too_large` | Over 10 MB, or over 50 megapixels; or one of its stored sizes over 4 MB less 64 KB, the most the file service takes in one message |
| 400 | `file_unreadable` | It could not be read as an image |

**An upload nobody uses is removed after a day,** with everything stored for
it, by the sweeper (`graph-grpc-service/sweeper/uploads.go`).

## What is stored

What arrives is never stored as it is. Each image is turned the right way up
and written out again at each size, so nothing a file carries besides its
picture and its colour profile reaches storage: not where it was taken,
nor anything else of its EXIF. How it was taken, the details of
[Camera details](#camera-details), is read before and kept beside it, never
in it. The colour profile is carried to every size
as the file had it (`anahita-libs/images/icc.go`), so that a photo taken in
Display P3, as an iPhone takes one, keeps its colours; Go's encoders wrote
none, and such a photo was shown as sRGB, duller (2026-11-29).
Profile photos, cover photos and pictures from other servers are written
the same way. What a file is, is decided from its bytes, not its name.

Each size is measured by the picture's longest side, its height when it
stands up and its width when it lies down, as Bluesky and Pixelfed measure
them:

| Size | |
| --- | --- |
| `original` | The picture at its own size, up to 2,048 pixels on its longest side |
| `xxlarge`, `xlarge`, `large`, `medium`, `small` | 2,048, 1,920, 1,440, 1,080 and 640 pixels on the longest side |
| `square` | The middle of the picture, 640 pixels square |

An image is never enlarged: one smaller than a size is stored at its own
size under that size's name. A JPEG is written at quality 85. A PNG with
nothing see-through in it, a screenshot as often as not, is kept as a JPEG;
one that is see-through somewhere stays a PNG. Pictures copied from posts
on other servers are kept the same way.

**A WebP, a HEIC or an AVIF** (roadmap row 135), as an iPhone takes its
photos and websites more and more serve theirs, is made a PNG as it
arrives, and then a JPEG where nothing in it is see-through, and kept as
that from then on (`anahita-libs/images/formats.go`). WebP is read by Go.
HEIC and AVIF are read by `heif-convert`, from Alpine's `libheif-tools`,
which is in the images of photo-service, identity-image-service,
activitypub-service, atproto-service and message-service (a chat's photo); their size is read from the file
before it is opened, and it is given 60 seconds. A service without it
refuses them as `file_unsupported`, as before. Photos kept before 2026-10-16 were
measured by their width, up to 2,560, and their files are as they were.

Images are stored under the profile the post is on, not under the post:
`assets/v1/photo-service/photo/<owner id>/<name>_<size>.<ext>`. That is what
lets an image be stored before its post exists.

Two tables, both owned by `graph-grpc-service`:

- **`photo_files`**: the images of each post, in order, with their
  descriptions, dimensions, focal points and camera details.
- **`photo_uploads`**: images uploaded and not in a post yet, with their
  camera details.

`nodes.filename` and `nodes.mimetype` stay, as a copy of the first image, so
everything that shows one image for a photo (search, notifications, hashtag
and location pages) goes on working without knowing about the list.

## Reading

A photo post carries its images as `files`, in order:

```json
"files": [
  { "id": "9f2c….jpg", "position": 0, "alt_text": "A heron standing in shallow water",
    "width": 2048, "height": 1365,
    "urls": { "medium": { "url": "…", "focal_point": [0.4, 0.2] }, "…": {} },
    "camera": { "make": "Fujifilm", "model": "X-T5", "aperture": 2.8, "…": "…" } }
]
```

Each `url` is a signed address that works for a while only: two hours for
a public post on a public profile, 15 minutes for anything else
([Storage](configuration.md#storage)). The web app asks again for what it
shows later.

`camera` is there only where its author shares it; see
[Camera details](#camera-details). `focal_point`, in each size, is where
the picture's subject is; see [Focal points](#focal-points).

`portrait_urls` is still there and is the first image's sizes.

`files` is sent by `photo-service` (a photo and a profile's photo list) and by
`feed-service` (feeds, including a photo that was reposted). The other
services that list posts send `portrait_urls` only, so a post found through
search shows its first image until it is opened.

A photo posted before this existed has one entry, with no description and no
dimensions.

**In preview mode** (`SITE_READ_ACCESS=preview`) a visitor is sent the first
image only, at its smallest size, and `files_held_back` says how many more
there are. See [Privacy](privacy.md).

## Describing a post's images

A published post's images are final (2026-12-07): the same ones,
in the same order, as other servers were sent them. To have others, the post
is deleted and posted again, as many times as there are batches of twenty.
What may change is what each shows, for people who cannot see it, and where
its subject is: sent as `files` with the post's words, `PATCH /photos/:id`,
by whoever may edit the post.

```json
{ "title": "", "content": "Ops at shift change", "files": [
  { "id": "b41e….jpg", "alt_text": "Ops from the upper level" },
  { "id": "9f2c….jpg", "focal_point": [-0.5, 0.3] }
] }
```

`files` names every image the post has, by its `id`, in its order, and no
upload; anything else is refused with `files_fixed` (422). A description
left out is cleared; a focal point left out is kept. Left out altogether,
the images stay as they are. Saved, the post is edited, so that other servers
on the fediverse are sent an `Update` with the new descriptions; Bluesky is
sent them too when the post went there less than five minutes before and
was not changed there yet, as Bluesky allows a change, and otherwise keeps
what it was sent ([Federation](federation.md#answering-on-bluesky)). The rule is
`photos.DescribeFiles` (`anahita-libs/photos/plan.go`).

## Camera details

How each photo was taken (roadmap row 192 of anahita-web): the camera and
lens, the focal length and its 35 mm equivalent, aperture, shutter and ISO,
whether the flash fired, and when. Shared by a person who chooses to, off until they do, shown on a
photo's own page and sent with it to other servers, as Flickr shows them and
Pixelfed sends them. Pixelfed's camera details were our inspiration,
and we thank it for them.

**What is read, and what never is.** These, and nothing else:

| Detail | Kept as | Example |
| --- | --- | --- |
| `make` | Who made the camera, as people write it | `Fujifilm`, from `FUJIFILM` |
| `model` | The camera, without its maker's name | `X-T5` |
| `lens` | The lens, as the camera names it | `XF23mmF2 R WR` |
| `focal_length` | Millimetres | `23` |
| `focal_length_35mm` | Whole millimetres: what a full-frame camera would need for the same view, as the camera worked it out | `35` |
| `aperture` | The f-number | `2.8` |
| `shutter` | Seconds, as photographers write them | `1/250`, `2` |
| `iso` | | `200` |
| `flash` | Whether it fired | `false` |
| `taken_at` | The camera's own clock, with its offset when it wrote one | `2026-11-28T16:42:10-08:00` |

Where it was taken, a serial number, the owner's name, the software it was
edited with and everything else a file carries are never read: not from a
file, not from a browser, not from another server. A detail no camera could
have written (an aperture of 400, a date in 1970, a name of more than 64
letters) is left out. One function holds all three sources to these rules:
`anahita-libs/camera` (`FromTags`).

**Where they come from.**

1. **The file**, as photo-service reads it before writing it out again
   (`camera.FromFile`): a JPEG's EXIF, or the EXIF block of a HEIC, a PNG or
   a WebP.
2. **The browser**, for a photo it draws again before sending it, smaller or
   as a JPEG, which loses its EXIF: the web app reads them from the
   original (`src/utils/photoCamera.js`, with exifr) and sends them as
   `camera`, JSON, beside the file (`POST /photos/:owner_id/uploads`). Taken
   only when the file has none of its own.
3. **Another server**, as `exifData` on a picture of a post (below). Only
   what that server sent; a picture from elsewhere is never read for them.

**Kept, shown, sent.** They are read from every photo uploaded and kept in
`photo_uploads.camera`, then `photo_files.camera`, JSON, `NULL` when a photo
says nothing, whether or not the person shares them, so that turning the
setting on shows them on what they posted before too, and an edit of a
post's images keeps them. They are shown and sent only while it is on:

| | Shown here (`camera` on each of `files`) | Sent to other servers |
| --- | --- | --- |
| A photo posted here | While its author shares them | While its author shares them, with each post they make or edit |
| A photo from another server | When its server sent them | Never: it is that server's post |

The setting is `camera_details` on the person (`nodes.camera_details`, off),
changed with `PATCH /people/:id/camera-details` `{ "camera_details": true }`
and shown in Settings › Privacy, "Show camera details". The graph decides
as it reads a post's images whether they may be shown (`CameraShown`, in
`graph-grpc-service/data/repositories/photo_files.go`), so that every
service answers the same.

**Between servers.** ActivityPub only: Bluesky has nowhere to put them. Each
picture carries `exifData`, a list of `PropertyValue`s named after EXIF's own
tags, as Pixelfed sends them and Vernissage reads them (FEP-ee3a); Mastodon reads none of it and passes
over it:

```json
"attachment": [{
  "type": "Document", "mediaType": "image/jpeg", "url": "…",
  "exifData": [
    { "@type": "PropertyValue", "name": "Make", "value": "Fujifilm" },
    { "@type": "PropertyValue", "name": "Model", "value": "X-T5" },
    { "@type": "PropertyValue", "name": "LensModel", "value": "XF23mmF2 R WR" },
    { "@type": "PropertyValue", "name": "FocalLength", "value": "23 mm" },
    { "@type": "PropertyValue", "name": "FocalLengthIn35mmFilm", "value": "35" },
    { "@type": "PropertyValue", "name": "FNumber", "value": "f/2.8" },
    { "@type": "PropertyValue", "name": "ExposureTime", "value": "1/250" },
    { "@type": "PropertyValue", "name": "PhotographicSensitivity", "value": "200" },
    { "@type": "PropertyValue", "name": "Flash", "value": "Flash did not fire" },
    { "@type": "PropertyValue", "name": "DateTime", "value": "2026:11:28 16:42:10" },
    { "@type": "PropertyValue", "name": "OffsetTime", "value": "-08:00" }
  ]
}]
```

The post's `@context` says what `exifData`, `PropertyValue` and `value` are,
as Pixelfed does. Read from other servers by those names and the older
ones (`DateTimeOriginal`, `ISOSpeedRatings`, `OffsetTimeOriginal`), at most
64 of them, each at most 128 letters, the number taken from each value
(`23 mm` is 23, `f/2.8` is 2.8). `FocalLengthIn35mmFilm` goes as EXIF
writes it, whole millimetres with no unit, as Vernissage sends it; Pixelfed
writes `35 mm`, read the same. Vernissage writes `DateTime` in UTC and
sends no `OffsetTime`, so its photos show the time in UTC, and reads ours,
the camera's own clock, as UTC. An edit there, which comes as an Update,
replaces what was kept when the post has the same number of pictures
(`federation.Keeper.redetailed`). Turning the setting on or off sends
nothing by itself, and other servers keep what they were sent.

**In the web app**, on a photo's own page alone: one line under the picture
in view, the camera and its settings ("Fujifilm X-T5 · 23 mm · ƒ/2.8 ·
1/250 s · ISO 200"), which opens a small dialog naming each, and "Taken on"
beside "Posted on" (`src/components/CameraDetails.jsx`). Nothing in the
composer, and nothing on cards in a feed.

## Focal points

Where a picture's subject is (roadmap row 136 of anahita-web), so that
whatever cuts the picture to a shape of its own keeps the subject in view:
a photo in a feed's frame, a cover in its band, a profile photo in its
circle. Set on each photo of a post, on a cover (a profile's or a post's)
and on a profile photo; the middle until it is set.

A point is two numbers, across and up, each from −1 to 1, the middle being
`[0, 0]`: `[-1, 1]` is the top left corner. It is Mastodon's `focalPoint`,
which Pixelfed reads and sends too, kept to two decimals
(`anahita-libs/focal`). The web app places a picture with CSS
`object-position` from it, `(x + 1) / 2` across and `(1 − y) / 2` down, as
Mastodon's web app does.

| Picture | Kept in | Set |
| --- | --- | --- |
| A photo of a post | `photo_files.focal_point` | `focal_point` on each of `uploads` as it is posted, or of `files` as they are described ([Describing a post's images](#describing-a-posts-images)) |
| A profile photo | `nodes.avatar_focal_point` | `focal_point`, `"x,y"`, in the form that uploads it (`POST /avatars/:node_id/`); moved later by `PATCH /avatars/:node_id/` with `{"focal_point": [x, y]}` |
| A cover | `nodes.cover_focal_point` | The same, at `/covers/:node_id/` |

Each is kept as text, `"x,y"`, `''` for the middle, and sent in every
size of the picture as `focal_point: [x, y]`, left out for the middle. A
point beyond the edges is refused as `focal_point_invalid`. Moving one
changes nothing stored: the picture is as it was, and nothing is uploaded
again. A new profile photo or cover has the point its form names, or the
middle; removing one clears its point. The web app lets a cover be
dragged up or down into place over its band, at once after its upload,
and works its point out from where it is left: the same
`object-position`, read backwards.

Every size of a profile photo is the whole picture, only narrower, but
`square`, which is its middle; the web app shows `small`, `medium` and
`large` in their circle, cut around the point. A profile's link card cuts
its photo and its cover around theirs ([A profile's link card](web-shell.md#a-profiles-link-card)).
A photo's own `square` is still its middle; nothing in the web app shows
it in a feed.

**To and from other servers:** each photo goes with its `focalPoint`, and a
picture from elsewhere keeps the one its server sent, moved again by an
edit there ([Federation](federation.md)). A profile photo's and a cover's
stay here: neither Mastodon nor Pixelfed sends or reads one for a profile.
Bluesky has no field for one, and crops as it does.

## Downloading

Anybody who can see a photo can save what their browser was shown. The
download is something else: a proper file, at the largest size kept, with a
sensible name, **where whoever posted it has said so**.

The switch is about this server's own download. A post that goes to the
fediverse is a copy there, shown by that server its own way: Mastodon, for
one, offers a download of every picture, video and sound, and ActivityPub
has nothing to ask it not to (2026-11-29: keep sending them, and
say so). The setting's help says so too.

1. **The switch.** `allow_download` on a photo post, off unless turned on.
   Sent when the post is made, and changed with
   `PATCH /photos/:id/download` `{ "allow": true }` by whoever may edit the
   post: its author, and the admins of the group it is on. Every photo
   posted before this existed is off: nobody is taken to have agreed.
2. **What a new post starts with**, when its author does not say, is what
   the profile it is posted on says: a person's own choice for their
   profile, a group's for what is posted in the group
   (`PATCH /people/:id/download-default`, `PATCH /groups/:id/download-default`).
   That is where a post starts and no more. Changing it changes nothing
   already posted.
3. **The download.** `GET /photos/:id/download?file=<position>` answers with
   a redirect to a signed address that makes a browser save the file. The
   first image when no position is given, and one image at a time. The file
   is the largest copy kept, which was encoded here from what was uploaded;
   it is named for the post's title, or `photo-<id>`.
4. **Who may.** Somebody who can see the post, when the switch is on; and
   its author always, whatever the switch says. Somebody who cannot see the
   post is told it is not there (`404`), as for the post itself; somebody
   who can and may not download is told so (`403`). A visitor on a server in
   `preview` mode downloads nothing. 60 a minute for each person.
5. **What a client is told.** A post that holds a file says
   `authorized.download` for the viewer, wherever it is sent: its own page,
   a profile's lists, the feeds, search, a hashtag's and a location's
   lists, the saved posts and Cited by (`SetDownloadFlags`, anahita-libs,
   for the lists that read no owners; since v1.13.2). The web app offers
   Download in the post's menu wherever it shows it. The post's own page
   also says `allow_download`, and a profile says its default.

Nothing is counted and nobody is told who downloaded what.

Videos work the same way, with `/videos/` in place of `/photos/`; see
[Videos](videos.md#downloading).

## Removal

- **Deleting a post** deletes every stored size of every one of its images.
- **Purging an account** does the same for every photo the account owned or
  posted. See [Account lifecycle](account-lifecycle.md).
- **Unused uploads** go after a day, as above.

## Limits

| | |
| --- | --- |
| Images in a post | 20, or fewer with `PHOTO_MAX_FILES` |
| One uploaded file | 10 MB, which is what the gateway lets one request carry (`client_max_body_size` in `nginx.conf`). The services that take images, photo-service, identity-image-service and message-service (a chat's photo, and the photos in messages), allow a request of 11M for it (`constants.ImageRequestBodyMaxSizeLimit`); until 2026-10-10 they used the general 2M, which refused anything larger before this limit was reached |
| Pixels in one image | 50 million |
| Formats | JPEG, PNG, WebP, HEIC and AVIF, each kept as JPEG, or PNG where something is see-through ([What is stored](#what-is-stored)). An animated PNG is kept still, as its first picture; a GIF or an animated PNG that is to move is posted as a video, which loops (see [Videos](videos.md#gifs-and-animated-pngs)) |
| A description | 2,000 characters written here (what Bluesky's own app takes); 10,000 kept from another server (Mastodon's) |

Bluesky takes images of up to 2 MB (1 MB until 2025). A picture sent there is
made small enough before it goes. Every length people write is listed in
[The API](api.md#lengths).

## Where the code is

| What | Where |
| --- | --- |
| Posting, uploads and describing a post's images | `photo-service/cmd/api/handlers/photo.go` (`Add`, `Edit`), `photo_files.go` (`Upload`) |
| Checking the images of a post, and the refusals | `photo-service/cmd/api/handlers/photo_plan.go` (`planFiles`), tested in `photo_plan_test.go` |
| Turning an image the right way up and writing it out again | `anahita-libs/images/images.go` (`Accept`, `CorrectOrientation`, `FitLongest`, `AsPhoto`, `SquareImage`) |
| The sizes | `anahita-libs/data/entities/node_portrait.go` |
| Limits | `photo-service/constants/constants.go` (`MaxFileSize`, `MaxPixels`, `OriginalMaxSide`); `anahita-libs/constants/photo.go` (`PhotoMaxFiles`), `limits.go` (`AltTextMax`, `AltTextKeptMax`) |
| The images of each post, and uploads not in a post yet | `graph-grpc-service/data/repositories/photo_files.go`, tables `photo_files` and `photo_uploads` |
| Removing unused uploads | `graph-grpc-service/sweeper/uploads.go` |
| Camera details: read, judged and kept | `anahita-libs/camera` (`FromFile`, `FromTags`, `FromSent`), read in `photo-service/cmd/api/handlers/photo_files.go` (`storeImage`) |
| Camera details: whether shown | `graph-grpc-service/data/repositories/photo_files.go` (`selectPhotoFiles`), `anahita-libs/responses/photo_file.go` |
| Camera details: between servers | `activitypub-service/ap/exif.go` (`ExifDataOf`, `CameraOf`), `anahita-libs/federation/pictures.go` |
| Camera details: the setting | `actor-service/cmd/api/handlers/camera_details.go` |
| Downloading | `photo-service/cmd/api/handlers/photo_download.go` (`EditDownload`, `Download`), over `anahita-libs/permissions/download.go` (`CanDownload`) |
| In preview mode | `anahita-libs/middleware/preview.go` |
| `photoMaxFiles` in NodeInfo | `auth-service/cmd/api/handlers/node_info.go` |

## What is not built

1. **Drag to reorder** in the web app. Images are moved with arrow buttons,
   which also work from the keyboard.
2. **Images in the lists of search, hashtags, locations and likes.** They show
   the first image.
3. **Albums, and collections of other people's posts.** Decided against; see
   [the plan](plans/done/photo-albums.md).
4. **Photos and video in one post.** For the video service.
