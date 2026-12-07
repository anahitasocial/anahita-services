# Focal points (roadmap row 136)

anahita-web roadmap row 136, planned on 2026-11-07 from FediDB's
comparison with Mastodon and Pixelfed, its plan to be written when it was
reached; asked about again by the user on 2026-12-06 ("Would we benefit
from setting focal points in our images and avatars?"), written then, and
put second in the order settled that day.

Whoever posts a picture marks where its subject is, and every place that
cuts the picture to a shape of its own keeps that point in view.

## Status

| # | What | Status |
| --- | --- | --- |
| 1 | The point kept on photos, covers and profile photos, and in the API | ✅ |
| 2 | Sent with photos to other servers, and read from theirs | ✅ |
| 3 | Setting it in the web app, and every crop keeping it | ✅ |
| 4 | The docs and the changelogs | ✅ |

Notes, 2026-12-06:

1. **Kept as text,** `"x,y"`, `''` for the middle, in one column a
   picture (`photo_files.focal_point`, `nodes.avatar_focal_point`,
   `nodes.cover_focal_point`), so that it travels through the graph as a
   file's name does; `anahita-libs/focal` reads and writes it.
2. **In the API in each size,** `focal_point` beside `url` and `size`
   (`responses.Image`), for photos, covers and profile photos alike, so a
   client finds it wherever it finds a picture.
3. **A profile photo was not cropped at upload already,** but for its
   `square` size, which the web app does not show: item 4 of
   [Settled](#settled) needed no change. `square` stays the middle.
4. **The profile's link card** (row 172) cuts its photo and its cover
   around their points as well.
5. **The tool is one dialog** (anahita-web's
   `components/FocalPointDialog.jsx`): the whole picture with a ring at
   the point, and under it each shape the picture is cut to. A photo's
   point is saved with its post; a cover's and a profile photo's at once,
   with `PATCH /covers/:node_id/` and `PATCH /avatars/:node_id/`. A cover
   is dragged into place over its band instead, at the user's word the
   same day: its point is worked out from where it is dragged
   (anahita-web's `components/CoverReposition.jsx`).
6. **Done 2026-12-06,** looked at in headless Chrome at both sizes with a
   red square near the edge of a blue picture, for all three kinds.

## Contents

1. [What there is](#what-there-is)
2. [What the others do](#what-the-others-do)
3. [Settled](#settled)
4. [Phases](#phases)
5. [Documentation](#documentation)

## What there is

Every crop is about the middle of the picture, so a face near an edge can
be cut off:

| Where | Shape | In the web app |
| --- | --- | --- |
| A photo post's slides in feeds and lists | the frame's, the photo filling it (the user, 2026-10-28) | `components/PhotoSlides.jsx` |
| A profile's cover, on its card and its page | 3 to 1 | `components/ActorCard.jsx`, `containers/actors/Read/ActorHeader.jsx` |
| An article's cover in a summary | 16 to 9 | `components/LongSummary.jsx` |
| A profile photo | a square, seen round | `containers/actors/Forms/Avatar.jsx` and wherever one is shown |
| Embeds, quotes and link cards | their own | `components/EmbedParts.jsx`, `QuoteEmbed.jsx`, `LinkPreviewCard.jsx` |

A collection's cover (row 66) will be cut to 1.91 to 1 as well. Nothing
in the services keeps a focal point.

## What the others do

Read in their code on 2026-12-06.

1. **Mastodon** sends and reads `focalPoint` on each picture it attaches
   (`note_serializer.rb`, `media_attachment_parser.rb`): two numbers from
   −1 to 1, across and up, the middle being `[0, 0]`, in its own
   vocabulary (`toot:focalPoint`).
2. **Pixelfed** reads and sends the same, since 2026-12-06 (`newui`,
   `Services/Media/FocalPoint.php`).
3. **Bluesky** keeps a picture's shape and no point.

It is not in ActivityPub's core vocabulary: an addition Anahita makes, as
it may (the user, 2026-12-06), which changes nothing for a server that
does not read it.

## Settled

Proposed here, for the user to read.

1. **One point a picture,** two numbers as Mastodon's, the middle unless
   set. Kept beside the picture's size and its description: on each photo
   of a photo post, on a cover (a profile's, an article's, a collection's)
   and on a profile photo.
2. **Set by tapping where the subject is,** with the shapes it will be cut
   to shown beside it as one moves it: in the photo post's editor, where
   each photo's description is written (`components/PhotoFilesEditor.jsx`),
   and in the cover and profile photo forms. Changing it later is an edit,
   and nothing is uploaded again.
3. **Every crop keeps it in view** (`object-position` from the point), and
   the light box, which shows the whole picture, ignores it.
4. **A profile photo is not cropped at upload.** The whole of it is kept
   and its point chosen, as for any picture, so larger views can show more
   of it later. One tool for every picture.
5. **To and from the fediverse:** each photo goes out with its
   `focalPoint`, and a picture from elsewhere keeps the one its server
   sent. A profile photo's and a cover's stay here: neither Mastodon nor
   Pixelfed sends or reads one for a profile.
6. **Bluesky:** nothing sent; Bluesky crops as it does.

## Phases

1. **Kept, and in the API:** the point on photo-service's files, on
   covers and on profile photos; read and changed with the rest of a
   picture; one migration. photo-service, actor-service, text-service.
2. **Other servers:** `focalPoint` out with each photo, and kept from
   pictures that come in. activitypub-service.
3. **The web app:** the tool in the three places; `object-position` in
   every crop listed above; looked at in headless Chrome at a desktop's
   and a mobile's size with a picture whose subject is near an edge.
4. **The docs:** [photos.md](../../photos.md),
   [profiles.md](../../profiles.md), [federation.md](../../federation.md),
   the API reference, and the changelogs of both repositories.

About a session and a half: half for the services, the rest for the web
app.

## Documentation

1. anahita-services: `docs/photos.md` (a photo's point), `docs/profiles.md`
   (a cover's and a profile photo's), `docs/federation.md` (`focalPoint`
   both ways), the API reference, `CHANGELOG.md`.
2. anahita-web: `docs/architecture.md` (the tool, and where crops are),
   `CHANGELOG.md`.
