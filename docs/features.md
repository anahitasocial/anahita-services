# Features

What Anahita does, set out by the 128 questions FediDB compares fediverse
software by (https://fedidb.com/software/features), answered from the code on
2026-11-03 and kept up to date as the roadmap's rows are done. It is what an
operator choosing software reads, and what FediDB's answers for Anahita are
taken from. The same answers are on Anahita's page there, but for one:
FediDB is told only what is built, so **planned** is No there until it is
released, and then Yes with its version (2026-12-08: plans change,
and features ship faster than a listing is reviewed).

**Yes** is built; **partly** is done in Anahita's own way, said beside it;
**planned** has a plan; **no** is not built and not planned. What is not built
is gathered at the end, [for planning](#not-built).

## Contents

1. [Accounts and profiles](#accounts-and-profiles)
2. [Posting](#posting)
3. [Media](#media)
4. [Video and audio](#video-and-audio)
5. [Interactions](#interactions)
6. [Privacy and safety](#privacy-and-safety)
7. [Moderation](#moderation)
8. [Discovery](#discovery)
9. [Federation and protocols](#federation-and-protocols)
10. [Apps and API](#apps-and-api)
11. [Running a server](#running-a-server)
12. [Not built](#not-built)

## Accounts and profiles

| Feature | Anahita | |
| --- | --- | --- |
| Move to another server with followers | yes | After step-up; the old profile is a signpost and posts nothing more ([Federation](federation.md#moving-ones-own-account)) |
| Accept followers moving in | yes | By naming the old account in Settings › Federated ([Federation](federation.md#moving-ones-own-account)) |
| Follow somebody who moved | yes | Who follows them here follows their new account; blocks and mutes carry over too ([Federation](federation.md#somebody-who-moved)) |
| Export your data | yes | [Download your data](data-export.md) |
| Import follows, blocks and mutes | yes | And saved posts: from another Anahita's download, or Mastodon's or Misskey's files ([Bring your lists in](imports.md)); follows from one's own Bluesky account too ([Federation](federation.md)) |
| Delete your own account | yes | Thirty days to undo ([Account lifecycle](account-lifecycle.md)) |
| Two-factor authentication | yes | Codes from an authenticator app ([Signing in](signing-in.md)) |
| Passkeys and security keys | yes | [Signing in](signing-in.md) |
| Sign in with an organisation's accounts | planned | OpenID Connect, CAS and LDAP in the first quarter of 2027; SAML built when an organisation asks for it, and reached through Keycloak until then: [Signing in with an organisation's own accounts](plans/organisation-sign-in.md) (row 159) |
| Profile metadata fields | no | One website link, and pronouns |
| Verified profile links | yes | A domain proved by a DNS record, the mark beside the name, and a link the fediverse marks as verified ([Profiles](profiles.md#its-domain)) |
| Profile header image | yes | A cover photo |
| Bot accounts | no | |
| Several identities under one login | partly | A channel's admins post and reply as it ([Channels](channels.md)) |

## Posting

| Feature | Anahita | |
| --- | --- | --- |
| Edit published posts | yes | |
| Content warnings | yes | An author's or the administrators', on any post, shown behind the warning, sent with it to both networks and read from them; each reader chooses Show, Warn or Hide for each kind; Made with AI as a sixth kind ([Content warnings](content-warnings.md)) |
| Formatted text in posts | yes | |
| Write in Markdown | yes | Posts are kept as Markdown |
| Posts over 500 characters | yes | Articles and topics up to 8,000 characters; notes up to 500, as on most of the fediverse, a link counted as 23 (roadmap row 144) |
| Admin-configurable post length | no | |
| Polls | no | |
| Scheduled posts | no | |
| Drafts | yes | Articles and topics |
| Quote posts | yes | [Permissions](permissions.md#quotes) |
| Control who can quote you | yes | [Permissions](permissions.md#quotes) |
| Control who can reply | yes | [Permissions](permissions.md#replies) |
| Custom emoji | no | |
| Post language | yes | [The language of a post](post-language.md) |
| Pin posts to a profile | yes | |
| Local-only posts | yes | Anything not public stays on the server |
| Automatically delete old posts | yes | Each person's own choice under Settings › Your data, off until they turn it on ([Deleting old posts](account-lifecycle.md#deleting-old-posts)) |
| Long-form articles | yes | Articles, and topics |
| Hashtags | yes | [Hashtags and locations](hashtags.md) |
| Link previews | yes | [Link previews](link-previews.md) |
| Translate posts | yes | Translate under a post, a reply or a feed's card in another language, by Bergamot, run by the server, and DeepL with a key for public posts ([Translation](translation.md)) |
| Translate profiles | yes | Translate under a profile's About text, on its page and its card, its language detected ([Translation](translation.md)) |

## Media

| Feature | Anahita | |
| --- | --- | --- |
| Upload JPEG images | yes | |
| Upload PNG images | yes | |
| Upload animated GIFs | yes | Played as video |
| Upload WebP images | yes | Kept as JPEG, or PNG where see-through ([Photo posts](photos.md#what-is-stored)) |
| Upload HEIC images | yes | As an iPhone takes them, kept as JPEG ([Photo posts](photos.md#what-is-stored)) |
| Upload AVIF images | yes | Kept as JPEG, or PNG where see-through ([Photo posts](photos.md#what-is-stored)) |
| Upload MP4 video | yes | [Videos](videos.md) |
| Upload WebM video | yes | [Videos](videos.md) |
| Upload audio | yes | Audio posts, up to an hour, with a cover, a waveform and a listening card for wherever a link goes ([Audio posts](audio.md)) |
| Several attachments per post | yes | [Photo posts](photos.md) |
| More than four attachments per post | yes | Up to 20, set by the operator |
| Image descriptions (alt text) | yes | |
| Image focal point | yes | On photos, covers and profile photos, set by tapping where the subject is, and sent to and read from the fediverse: [Focal points](photos.md#focal-points) |
| Sensitive media | yes | Pictures blurred behind a post's warning, here, as sent to both networks, and as received from them and each reader's choice of Show, Warn or Hide for each kind ([Content warnings](content-warnings.md#what-each-reader-chooses)) |
| Removes location data from photos | yes | Every image is written out again without its metadata, keeping only its colour profile |
| Camera details (EXIF) | yes | Camera, lens and settings on a photo's page, shared and sent to other servers as Pixelfed sends them when its author chooses, never where it was taken: [Camera details](photos.md#camera-details) |
| Albums or collections | yes | A photo post of up to twenty photos is an album; a collection gathers posts of any kind, in the order its curator chooses, a draft until published, and goes to the fediverse as an `OrderedCollection` and to Bluesky as a post ([Collections](collections.md)). A timeline gathers posts down a line of dates, each as precise as it is known, a year to a minute, with a caption, oldest or newest first ([Timelines](collections.md#timelines)) |
| Photo filters | no | |

## Video and audio

| Feature | Anahita | |
| --- | --- | --- |
| Video transcoding | yes | [Videos](videos.md) |
| Play videos from other servers | yes | Copied here when first played, never streamed from their server ([Videos](videos.md#videos-from-other-servers)) |
| Adaptive streaming (HLS) | no | |
| Live streaming | no | |
| Subtitles and captions | yes | Kept from the video's file or added in the composer, each with its language, and sent with it to the fediverse and Bluesky: [Captions](videos.md#captions) |
| Automatic captions | no | |
| Peer-to-peer video delivery | no | |
| Video chapters | no | |
| Playlists | yes | A collection's audio and video posts, played one after the other in the web app's light box, with Up next: [Playing a collection](collections.md#playing-a-collection) |
| Podcast feeds | planned | Its feed every episode, with the tags Apple Podcasts and Spotify read; a channel or a kind of profile of its own, to be decided: [Podcasts](plans/podcasts.md) (row 191). A profile's sounds can be followed in a podcast app by its RSS feed already |

## Interactions

| Feature | Anahita | |
| --- | --- | --- |
| Likes | yes | |
| Boosts | yes | Reposts |
| Emoji reactions | no | |
| Downvotes | no | |
| Direct messages | yes | Between people on this server, with the fediverse, as private mentions, and with Bluesky, through each person's own connected account, in chats of up to ten begun here ([Messages](messages.md)) |
| Vanishing messages | yes | Each chat's own timer, Off, 1 day, 1 week or 4 weeks, for the messages sent after it; not in Bluesky chats ([Vanishing messages](messages.md#vanishing-messages)) |
| Approve followers manually | yes | Follow requests |
| Follow hashtags | yes | And locations |
| Lists | planned | Kept for later: [Lists of profiles](plans/lists.md), shared across Anahita servers and Bluesky (row 189). Custom feeds hold up to 100 chosen profiles until then ([Custom feeds](feeds.md)) |
| Bookmarks | yes | Saved posts |
| Join fediverse groups | yes | Following a group on another server, its posts and comments kept here, and posting and replying in it from its page ([Federation](federation.md#following-a-group-on-another-server)); tried against Pixelfed, Lemmy, Friendica and NodeBB ([Groups on the fediverse](plans/done/federated-groups.md)) |
| Host groups or communities | yes | [Groups](groups.md) |
| Interact from another server | yes | Both ways: `/authorize_interaction` for people here, and + Follow and answering from one's own server for visitors ([Federation](federation.md#from-a-page-on-another-server)) |
| Events | yes | [Events](events.md); one anybody may see goes to the fediverse with its host, and is answered there ([Federation](federation.md#events-going-out)); events of the fediverse are kept and answered from here ([Events from other servers](federation.md#events-from-other-servers)); on Bluesky as its host's calendar record, and answered there ([Events on Bluesky](federation.md#events-on-bluesky)) |

## Privacy and safety

| Feature | Anahita | |
| --- | --- | --- |
| Followers-only posts | yes | [Privacy](privacy.md) |
| Unlisted posts | respected | One from another server is kept as unlisted, out of where posts are found for whoever does not follow its author ([Federation](federation.md#posts-coming-in)); not offered in the composer (2026-11-22) |
| Block accounts | yes | |
| Mute accounts | yes | For a day, a week, a month or until lifted, with their notifications or without ([Permissions](permissions.md#mutes)) |
| Block whole servers (personal) | yes | Nothing from the server, or one under it, is shown; follows with people there end both ways ([Permissions](permissions.md#blocking-a-server)) |
| Word filters | yes | Each person's own, as on Mastodon and Pixelfed: words, where they apply, Warn, Blur or Hide, an end, and single posts ([Word filters](word-filters.md)) |
| Hide follower and following lists | yes | Who may see them, never wider than the profile; the counts stay ([Permissions](permissions.md#who-sees-a-profiles-followers-and-whom-it-follows)) |
| Choose whether posts are searchable | yes | Whether other servers may find them ([Federation](federation.md)) |
| Hide from search engines | yes | Each profile's choice, off for people who sign up: its pages ask search engines not to index them ([Web shell](web-shell.md#search-engines)) |
| Signed fetches required (secure mode) | planned | Row 157 |

## Moderation

| Feature | Anahita | |
| --- | --- | --- |
| Report content | yes | [Abuse reports](abuse-reports.md) |
| Forward reports to other servers | yes | When the reporter ticks it: to the fediverse from this server, to Bluesky from the reporter's own account ([Abuse reports](abuse-reports.md#telling-its-own-server)) |
| Reports from other servers | yes | A `Flag` opens a case ([Abuse reports](abuse-reports.md#reports-from-other-servers)) |
| Block servers (admin) | yes | [Federation](federation.md) |
| Limit servers | yes | Posts reach only followers, a follow waits for approval: [Servers that are limited](federation.md#servers-that-are-limited) |
| Allowlist federation | yes | A switch, off unless turned on: [Only chosen servers](federation.md#only-chosen-servers) |
| Import server blocklists | yes | Mastodon's CSV or one name a line, `silence` taken as a limit, looked at before it is applied; the list downloaded as the same CSV: [Servers that are refused](federation.md#servers-that-are-refused) |
| Approve sign-ups | yes | [Registration](registration.md#the-approval-queue) |
| Invite links | yes | [Registration](registration.md#invitations) |
| CAPTCHA on sign up | no | A hidden field and a timing check instead ([Registration](registration.md#protection-against-bots)) |
| Moderation audit log | yes | What administrators do to profiles, posts, reports, sign-ups and servers, kept for good and read by every administrator: [Moderation log](moderation-log.md) |
| Appeal moderation decisions | yes | Once for each decision, within `APPEAL_DAYS`, from Settings › Decisions or the sign-in page; answered by an administrator other than the one who decided, an accepted appeal undoing the decision: [Appeals](appeals.md) |
| Custom content rules | yes | The server's, a group's and an event's rules |

## Discovery

| Feature | Anahita | |
| --- | --- | --- |
| Full-text search | yes | [Search](search.md) |
| Trending content | yes | [Hashtags and locations](hashtags.md#trending) |
| Profile directory | yes | |
| Local timeline | yes | A custom feed of Everyone, Posted: On this server, shared with whoever the server wants to show it to ([Custom feeds](feeds.md)) |
| Federated timeline | yes | Explore › Posts: public posts by people who chose to be discovered, from this server and the others it knows, newest first, with at least `EXPLORE_POSTS_MIN_REACTIONS` reactions from people here, `1` unless set, `0` for all ([Feeds, Explore](feeds.md#explore)) |
| RSS feeds | yes | Profiles, hashtags, locations and shared custom feeds, the newest 20 public posts ([Web shell](web-shell.md#rss-feeds)) |
| Relay support | no | |

## Federation and protocols

| Feature | Anahita | |
| --- | --- | --- |
| NodeInfo | yes | [Registration](registration.md#nodeinfo) |
| RFC 9421 HTTP signatures | yes | Read with RSA, ECDSA, Ed25519 and ML-DSA-44 keys; sent after a draft signature is refused ([Federation](federation.md#signing-keys-and-signed-requests)) |
| Post-quantum keys (FEP-521a) | yes | Each profile publishes an ML-DSA-44 Multikey; others' are read |
| Object integrity proofs | no | |
| Group federation (FEP-1b12) | yes | [Groups on the fediverse](plans/done/federated-groups.md) (row 73): groups on other servers are followed, their posts kept and posted in; a group here is on the fediverse when its admins turn it on, followed from elsewhere and repeating what its followers post, here and elsewhere, and what its admins remove and block, turned on under its settings' Federated tab; tried against Pixelfed, Lemmy, Friendica and NodeBB |
| Fetches missing replies | yes | A thread that began on another server is read whole from where it began when somebody here opens it, on the fediverse and on Bluesky ([A thread from elsewhere](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/done/thread-replies.md), row 217) |
| Diaspora protocol | no | |
| Nomadic identity | no | |
| Webmentions | no | |
| ActivityPub client-to-server API | no | |

## Apps and API

| Feature | Anahita | |
| --- | --- | --- |
| Mastodon-compatible API | no | Decided against on 2026-10-12: Anahita's apps are built for all of Anahita ([CLI client](plans/cli-client.md)) |
| Official mobile app | planned | Anahita Mobile, once the web app has settled |
| Installable web app | yes | |
| Push notifications | no | |
| Webhooks | no | |
| Documented API | yes | [The API](api.md) |
| Supports OAuth for the API | yes | [OAuth](oauth.md) |

## Running a server

| Feature | Anahita | |
| --- | --- | --- |
| Official Docker image | yes | [Deploying](deploying.md) |
| S3-compatible object storage | yes | |
| PostgreSQL | no | |
| MySQL or MariaDB | yes | |
| SQLite | no | |
| Single-user mode | yes | A server of one person, with registration closed ([Registration](registration.md#registration-modes)) |
| Handles on a different domain | yes | `PUBLIC_DOMAIN` ([Configuration](configuration.md)) |
| Custom themes or CSS | yes | [Customising](customising.md) |
| Cleans up cached remote media | yes | `REMOTE_MEDIA_DAYS` ([Federation](federation.md)) |
| Plugins or extensions | partly | Extended by services: optional ones left out or replaced, and one's own calling the others over gRPC ([Services over gRPC](grpc.md)) |

## Not built

Every **no** and **planned** above, gathered for planning.

**Planned,** each with its plan:

1. An official mobile app, Anahita Mobile
2. Lists of profiles: [Lists](plans/lists.md)
3. Podcast feeds: [Podcasts](plans/podcasts.md)
4. Signing in with an organisation's accounts:
   [Signing in with an organisation's accounts](plans/organisation-sign-in.md)

**Decided against, or put off, with why:**

1. Mastodon's client API: Anahita's apps show all of Anahita, which
   Mastodon's do not have a place for (2026-10-12).
2. Offering unlisted posts: Anahita has no public timeline to leave a post
   out of; a server's timeline is a feed somebody makes (2026-11-22).
   Those from other servers are respected.

**Not built, and open to plan:**

1. **Accounts:** profile fields; bot accounts.
2. **Posting:** polls; scheduled posts; a post length the operator sets;
   custom emoji.
3. **Media:** photo filters.
4. **Video:** adaptive streaming (HLS); automatic captions; live
   streaming; chapters; peer-to-peer delivery.
5. **Interactions:** emoji reactions; downvotes.
6. **Privacy and safety:** requiring signed fetches (row 157, kept for
   later).
7. **Discovery:** relays.
8. **Federation:** object integrity proofs; Diaspora; nomadic identity; Webmentions; ActivityPub's
   client-to-server API.
9. **Apps:** push notifications; webhooks.
10. **Running a server:** PostgreSQL; SQLite.
