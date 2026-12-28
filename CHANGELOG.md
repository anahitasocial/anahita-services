# Changelog

What each release of Anahita Services adds, changes, fixes and removes, and
what to do when upgrading to it. The newest first. **Embryo** is `main`, what
the next Birth release will have; when that release is made, its heading
becomes the version and the date, and this is what its notes on GitHub say
([Releases](docs/releases.md)). Each change adds its line here when it is
made.

Releases before v1.0.17 are described on GitHub, under
[Releases](https://github.com/anahitasocial/anahita-services/releases).

## v1.27.2 Birth, 2026-12-27

### Added

- Deleting one's old posts: each person may choose to have posts older
  than a month, three months, six months, a year or two years deleted,
  keeping pinned posts, posts they saved, articles and posts with at
  least 10 likes and reposts, as they choose. Off for everybody; it starts
  a day after it is turned on or changed, and the sweeper deletes each
  post as its author's Delete would, on the fediverse and Bluesky too
  (`GET` and `PATCH /people/:id/old-posts`;
  [Deleting old posts](docs/account-lifecycle.md#deleting-old-posts)).

- Vanishing messages: a chat may have a timer, off, a day, a week or four
  weeks, set by either of two in a chat of two or by an admin in a larger
  one. A message sent while it is set is shown to nobody once its time
  has come, and deleted within ten minutes, on the fediverse too when it
  was written here. Never in Bluesky chats (`PUT
  /messages/chats/{id}/vanish`;
  [Vanishing messages](docs/messages.md#vanishing-messages)).

### Upgrading

- A migration adds the table `old_posts`; the migration job runs it.
- A migration adds `chats.vanish_after` and `messages.vanish_at`, with
  an index; the migration job runs it.

## v1.27.1 Birth, 2026-12-27

### Added

- Voice notes in messages, in message-service's API: one recording in a
  message, up to five minutes, recorded in the app and never chosen from
  a file. Every recording is made into one format, AAC in an M4A at
  32 kbit/s, a conversation's quality, with its waveform, then sealed
  with the chat's key and read only through message-service
  ([Messages](docs/messages.md#what-a-message-holds)). Not in chats on
  Bluesky.
- A report of messages keeps a copy of the voice note of a message
  picked, for administrators to hear on the case's page
  ([Reports](docs/messages.md#reports)).
- Download your data holds the voice notes of your messages, as M4A
  files, by the rules a message's words keep
  ([Download your data](docs/data-export.md)).
- Voice notes go to and come from the fediverse: each goes as a sound at
  an address only its token opens, and the first sound that comes with a
  message from another server is made into a voice note. One that cannot
  be made leaves the 📎 line with the note's address. Tried with
  GoToSocial both ways, deletions too
  ([Messages](docs/messages.md#the-fediverse)).

### Upgrading

- A new table, `message_voice_notes`, which migration-job makes by
  itself. message-service's image now holds ffmpeg, which makes the
  voice notes. file-grpc-service and message-service go together: voice
  notes are stored only by a file-grpc-service of this release. So do
  activitypub-service and message-service, for voice notes with the
  fediverse, and moderation-service and message-service, for a report's
  copies, and the import-export worker and message-service, for
  downloads.

## v1.27.0 Birth, 2026-12-27

### Added

- Photos in messages, in message-service's API: up to four in a message,
  checked and made as a post's photos are, each size sealed with the
  chat's key before it is stored and read only through message-service
  ([Messages](docs/messages.md#what-a-message-holds)). Not in chats on
  Bluesky, whose chats have no room for them. Tried with GoToSocial both
  ways, deletions too.
- A report of messages keeps a copy of the photos of the messages picked,
  at their medium size, for administrators to see, as long as the report
  is kept ([Reports](docs/messages.md#reports)).
- Download your data holds the photos of your messages, opened, at the
  largest size kept, and of other people's where they let their messages
  go in downloads ([Download your data](docs/data-export.md)).
- A chat that becomes a group keeps its photos: a kept message with photos
  is its author's reply with pictures, no longer encrypted
  ([Becoming a group](docs/messages.md#becoming-a-group)).
- Photos in messages go to and come from the fediverse: each goes as a
  picture at an address only its token opens, answered while the message
  is there; up to four that come with a message from another server are
  kept as its photos, sealed, and the 📎 line stays for the rest
  ([Messages](docs/messages.md#the-fediverse)).

### Fixed

- A chat's photo of more than 2 MB is taken, up to the 10 MB its docs
  say.

### Upgrading

- A new table, `message_photos`, which migration-job makes by itself.
  file-grpc-service and message-service go together: message-service's
  photos are stored only by a file-grpc-service of this release. So do
  graph-grpc-service and message-service: a chat with photos becomes a
  group only with a graph of this release; and activitypub-service and
  message-service, for photos with the fediverse.
- moderation-service reads `DOMAIN_NAME` and `PUBLIC_API_URL`, for the
  addresses of a report's photos. The Kubernetes base and Docker Compose
  give them; a deployment of your own adds them, or administrators are
  sent addresses on `localhost`.

## v1.26.1 Birth, 2026-12-27

### Fixed

- A post that goes to other servers says how many like it and how many
  have reposted it, as its `likes` and `shares`, counts only, never who.
  Other servers can now show the likes and reposts made here, and not only
  their own. Each is also at `/ap/notes/{uuid}/likes` and `/shares`.
- Other servers read these counts when they are sent a post or a change to
  it. A post sent before this release shows them there once it is edited.

## v1.26.0 Birth, 2026-12-26

### Added

- A message is translated for somebody in its chat,
  `POST /messages/chats/{id}/messages/{message_id}/translation`, by a
  translator the server runs itself, never DeepL, and nothing of it is
  kept. message-service asks translation-service on port 8443, and sends
  the language of the others' messages with them (`language`), as
  translation-service detects it. `GET /translations/languages` says what
  a translator run here has, under `private`.

### Upgrading

- translation-service has a certificate of its own,
  `anahita-grpc-translation`, which cert-manager makes on `make apply`, and
  answers on port 8443. In development, `make up` makes the development
  certificate again, with translation-service on it: restart every service
  after it.

## v1.25.0 Birth, 2026-12-26

### Added

- translation-service translates a profile's About text,
  `POST /translations/profiles`, as it does a post.
- translation-service detects the language of a profile's About text, and
  of a post that says none, with lingua-go, among the languages it
  translates from and only when sure; `GET /translations/detections` gives
  the language of up to 50 posts and profiles at once. What is detected is
  kept apart from the post, and only decides whether Translate is offered.

### Fixed

- Bergamot takes Mozilla's desktop models where the catalogue keeps one
  set for desktops and one for Android, so Japanese, Korean and Chinese
  translate into English, and English into Korean and Russian.

## v1.24.1 Birth, 2026-12-26

### Fixed

- translation-service takes nothing from Mozilla's catalogue on trust:
  Bergamot's files are fetched only over HTTPS from under the attachments'
  address, every path stays under `BERGAMOT_DIR`, a file is streamed to
  disk and refused past 256 MB packed or 512 MB unpacked, and what is kept
  is readable by the service alone.
- Every image is built with Go 1.27.5, for seven advisories in Go's own
  `net/http`, `mime/multipart` and `encoding/json`; every module takes
  `golang.org/x/net` v0.64.0 for two of them.
- translation-service takes `klauspost/compress` v1.21.0: a crafted zstd
  file could stop the service (GHSA-fpmh-frq8-7rj8).

## v1.24.0 Birth, 2026-12-26

### Upgrading

- translation-service is a new image. It is in the Kubernetes base, the
  overlays and Docker Compose, and the gateway sends `/translations` to
  it. A server whose own overlay names each image and its version, as the
  recipes do, adds it there: `anahita/translation-service` as
  `ghcr.io/anahitasocial/translation-service` at this version.
- It translates nothing until a provider is named: add
  `TRANSLATION_PROVIDERS=bergamot` to `config.env` for Bergamot, with no
  key, and give the machine about 700 MB more memory; add `deepl` and
  `DEEPL_API_KEY` in `secrets.env` for DeepL
  ([Translating posts](docs/translation.md#settings)).

### Added

- translation-service: a post, a title and a photo's descriptions
  translated into the reader's language with `POST /translations`, by
  Bergamot, Mozilla's engine run by the server with no key, and by DeepL
  with one (`TRANSLATION_PROVIDERS`, `DEEPL_API_KEY`). DeepL is given only
  what anybody may read; a translation is kept 30 days. With no provider
  it answers 404 ([Translating posts](docs/translation.md)).

## v1.23.0 Birth, 2026-12-26

### Upgrading

- Every Ingress that leads to the gateway names its port `https`, not
  `http`: change your own `ingress.yml`, and the sign-up limit's Ingress
  if you have one, before applying. cert-manager issues two new
  certificates, `anahita-grpc-gateway` and `anahita-grpc-ingress`, by
  itself. A site with `GRPC_TLS=off` keeps `http`
  ([Internal calls](docs/configuration.md#internal-calls)).
- abuse-report-service is now moderation-service, and its image
  `anahita/moderation-service`. On Kubernetes, apply, then delete the old
  deployment, service, certificate and secret: `kubectl -n anahita delete
  deployment/abuse-report-service service/abuse-report-service
  certificate/anahita-grpc-abuse-report secret/anahita-grpc-abuse-report`.
  With Docker Compose, run `docker compose up -d --remove-orphans`. A
  site that set `ABUSE_REPORT_INTERNAL_HOST` sets
  `MODERATION_INTERNAL_HOST` in its place.

### Changed

- The moderation log is read from moderation-service, at the same
  addresses (`GET /moderation-log`, `/moderation-log/actors`): an
  installation that does not run it has no log to read, though every
  service still writes it. auth-service keeps reading a person's
  standing at sign-in, for an appeal.
- A scope a release adds to Anahita's own apps reaches people at their
  next refresh, within 15 minutes, with no signing in again: anahita-web
  and anahita-mobile, which skip the consent screen, are given their
  scopes as they are now each time a token is renewed, less what the
  person may not hold. Any other app keeps the scopes the person agreed
  to. Somebody who is no longer an administrator loses the
  administrators' scopes at the same renewal.
- Every request is encrypted inside the cluster too: the ingress
  controller reaches the gateway over mutual TLS, Traefik and
  ingress-nginx alike, and the gateway reaches message-service so. A
  message crosses no network in the clear, from the app to the database.
  message-service answers its API to the gateway alone, on port 443; port
  80 answers `/ping`. `GATEWAY_TLS` turns off the first hop, for a
  service mesh.

### Added

- People in the same chat may be suggested to each other as people to
  follow. The chat counts towards the suggestion and is never given as
  its reason; with "Use what I like and post to choose" off, chats are
  not used.

## v1.22.1 Birth, 2026-12-26

### Upgrading

- Migration `20261226000008_messages_reactions_fediverse`, run by the
  migration job, adds `activitypub_message_reactions`.

### Added

- Reactions to messages reach other servers. On the fediverse a reaction
  goes as a `Like` with its emoji, and an `Undo` takes it back; a `Like`
  or an `EmojiReact` from there is a reaction here, and a favourite is
  ❤️. In a chat on Bluesky a reaction is Bluesky's own, both ways.
  Reactions are not likes: they stay out of the graph.
- Mark all as read: `POST /messages/chats/read` marks every chat the
  viewer accepted read at once, on Bluesky too; requests stay as they are.

## v1.22.0 Birth, 2026-12-26

### Added

- Chats on Bluesky are answered from Messages: a message written in one
  goes to Bluesky at once, as the writer's own account, and is kept only
  once it is there; one that does not go is refused, saying why (409
  `bluesky_account`, 403 `cannot_message`, 422 `length`, 502
  `not_sent`). Removing a message, reading, accepting, declining and
  leaving a chat on Bluesky are done on Bluesky too.
- A chat with somebody on Bluesky begins in Messages, as the writer's own
  account, if Bluesky lets it: a chat of two, in their chat on Bluesky.
  `GET /messages/people/{id}` asks Bluesky too, for a profile's Message,
  and `GET /messages/chats?with={id}` finds the chat with them.
  Somebody on Bluesky with anybody else is refused (422 `bluesky_alone`).

### Changed

- In a chat on Bluesky, any message, one's own too, is removed from one's
  own view, as Bluesky does; Delete is refused there, as are a group's
  people, its name and links, and reactions, which Bluesky's app manages
  (409 `bluesky`).

## v1.21.2 Birth, 2026-12-26

### Upgrading

- Migration `20261226000005_atproto_accounts_messages`, run by the
  migration job, adds `messages` to `atproto_accounts`.
- Migration `20261226000007_atproto_chats`, run by the migration job,
  adds `atproto_chats`, `atproto_chat_messages` and `atproto_chat_logs`.
- Migration `20261226000006_search_alias_index_again` makes the
  full-text index on handles again, with no stopwords.
- MySQL starts with `innodb_ft_enable_stopword=OFF`, in the `mysql`
  component and the development stack. A MySQL of your own, RDS
  included, needs it too (`docs/deploying.md`, MySQL's own settings).

### Added

- Whether a connected Bluesky account's app password allows its direct
  messages, read from its token when it is connected and renewed, and
  said in `GET /atproto/settings` (`messages`): the first part of
  messages with Bluesky (roadmap row 123, phase 5).
- Chats on Bluesky come into Messages for each person whose connected
  account allows messages: each with its last 50 messages, then what
  changes in either app, every 10 minutes, or every 15 seconds while they
  have Anahita open. Answering them from here comes next: until then a
  chat on Bluesky is read only here, and writing, reacting, deleting or
  changing anything in it is refused (409 `bluesky`). atproto-service
  finds message-service at `MESSAGE_INTERNAL_HOST`, and message-service
  finds atproto-service at `ATPROTO_INTERNAL_HOST`.

### Fixed

- Search found profiles by handles that did not hold what was typed:
  "alice" found every handle with "ce" in it. Adding a column to `nodes`
  had rebuilt the index on handles with stopwords on, which left out
  every piece with an "a" or an "i". A handle the index finds is now
  checked with `LIKE` too.

## v1.21.1 Birth, 2026-12-26

### Added

- `GET /messages/people/{id}`: whether the viewer may write to a person,
  in a chat or as a request, never which choice they made; for a profile
  to offer Message only where it may be written.

## v1.21.0 Birth, 2026-12-26

### Upgrading

- Migration `20261226000003_messages_fediverse`, run by the migration
  job, adds `remote` to `chat_followers`, and the tables
  `activitypub_messages` and `activitypub_chats`.
- Migration `20261226000004_activitypub_servers`, run by the migration
  job, adds the table `activitypub_servers`.

### Added

- Messages with the fediverse (roadmap row 123, phase 2): a chat may have
  people from other ActivityPub servers in it, other Anahita servers
  among them. What is written there goes to them as a private mention, to
  them alone, threaded, and its deletion after it; a private mention from
  there to somebody here is a message, in the chat it answers or with the
  same people, or in a new one, by each person's own choice of who may
  write to them, and always a request from a limited server. Everybody
  here in such a chat must have the fediverse on. Words from elsewhere
  are kept as plain text, up to 5,000 characters; pictures and files are
  not kept, a line leads to them. activitypub-service finds
  message-service at `MESSAGE_INTERNAL_HOST`, and message-service it at
  `ACTIVITYPUB_INTERNAL_HOST`, each by its own name unless set.
- NodeInfo says `"messages": { "encryptedAtRest": true }` in `metadata`
  on a server with messages; activitypub-service reads it of other
  servers, once a week, and a chat's people from such a server are marked
  `sealed`, for their messages to be drawn as this server's.

## v1.20.0 Birth, 2026-12-25

### Added

- Messages, between people on this server (roadmap row 123, phase 1): a
  new service, `message-service`, at `/messages/`. Chats of two and of up
  to 10 people, text and links and shared posts, requests from people one
  does not follow, and who may message each person, by their own setting
  (people they follow, by default). A chat of three or more has admins,
  who name it, give it a photo its followers alone see, add and take out
  its followers, and make an invite link whose askers they accept. A
  chat may become a private group, when nobody stops it within a day; its
  messages, if its admins chose to keep them, become a topic there that
  only the group's followers see, a shared post kept as its address. Each chat has a key of its own, sealed under
  `CRYPT_LOCAL_KEY` or the KMS key. A server
  can switch it off in `instance.json`; NodeInfo says so in
  `metadata.offers.messages`.
- Finding a chat before writing: `GET /messages/chats?with=` a person's
  id answers the viewer's chat of two with them, if there is one, even
  one they left; `GET /people/?filter=following&oid=` the viewer's own
  id lists only the people they follow, as groups and channels already
  could.
- One chat between two people, always: leaving a chat of two takes it
  off one's list, its history kept, and writing in it brings it back.
- Each chat says how far the viewer has read (`read_message_id`), theirs
  alone, for a line above what is new.
- Somebody added to a chat of several reads only what is written after
  they join, in their download and in a report too; what came before is
  the others' alone.
- Removing somebody else's message from one's own view of a chat
  (`POST /messages/chats/{id}/messages/{message_id}/remove`); the others
  still see it, and its author is not told. **Upgrading:** one migration
  adds `message_removals`.
- Mentions in a chat of several: `@alias` of somebody in it tells them,
  `chat_mention` under the bell, who and in which chat, never the words;
  read once they read the chat, gone once they leave it. A new topic,
  `chats`, turns it off. Deleting a post no longer takes the notification
  of a group's removal, or of a chat, with the same number.
- Reactions and replies in messages: one emoji from each person on a
  message, sealed with the chat's key (`PUT` and `DELETE
  /messages/chats/{id}/messages/{message_id}/reaction`), and `reply_to`,
  a message of the chat quoted above a new one, as each reader may still
  read it. Nobody is told of a reaction. **Upgrading:** one migration
  adds `message_reactions`.
- Exactly who could read the messages, in docs/messages.md, and the
  backups a deleted chat's key leaves readable: those taken before.
- The OAuth scopes `messages:read` and `messages:write`, added to Anahita
  Web and Anahita Mobile by a migration. **Upgrading:** people sign in
  once more before they see Messages, for their tokens keep the scopes
  they were given. Run `make migration` (or the migration job), and give
  message-service the same `CRYPT_LOCAL_KEY` as auth-service.
- Reporting messages: a report of a person carries the messages picked,
  the five before them and those between, copied into the report, sealed
  under the server's key, and read by the administrators alone.
  **Upgrading:** one migration adds `abuse_reports.messages`; give
  moderation-service the same `CRYPT_LOCAL_KEY` too. On Kubernetes
  message-service has a certificate of its own, `anahita-grpc-message`,
  issued by cert-manager when `k8s/base/grpc-tls.yml` is applied; in
  docker-compose, `make up` makes the development certificate again to
  name it.
- Messages in a person's download: each chat they took part in,
  their own messages always, and somebody else's only where that person
  allows it with `in_downloads`, a new setting of theirs, off by default;
  where they are left out, the download says so in their place. Purging
  an account deletes its messages and its settings for messages.
  **Upgrading:** one migration adds `message_settings.in_downloads`.

### Changed

- The services' handlers, repositories and gRPC calls follow one set of
  names: Browse, Read, Edit, Add and Delete. Sixteen gRPC calls of
  graph-grpc-service and file-grpc-service are renamed, with their
  messages: `SetEnabled` is `EditEnabled`, `UpsertRemote` is `AddRemote`,
  and so on (see `anahita-libs/proto`). The API's addresses and answers
  stay the same. **Upgrading:** every service is upgraded together; a
  service of one's own that calls these over gRPC takes the new names.

### Fixed

- Making or renaming a group with a name whose address another profile
  has answers 409 `name_taken`, not 500; an edit that keeps the name keeps
  the address.
- `APPEAL_DAYS` reaches auth-service, so the sign-in page gives the same
  last day to appeal as the rest of the server; before, it said 20 days
  whatever the setting was.
- Settings the docs describe but the deployment files never passed now
  reach the services that read them, in `docker-compose.yml` and the
  Kubernetes base: `VALKEY_DB`, `ANIMATION_MAX_BYTES`,
  `ANIMATION_MAX_SECONDS`, `REMOTE_MEDIA_MAX_BYTES`,
  `REMOTE_MEDIA_MAX_SECONDS`, `REMOTE_VIDEO_DAYS`,
  `EXPLORE_PROFILES_MIN_FOLLOWERS`, `EXPLORE_POSTS_MIN_REACTIONS`,
  `ATPROTO_FOLLOWERS_MOST` and `ACTIVITYPUB_HTTP_SIGNATURES`. Left unset,
  nothing changes.

## v1.19.0 Birth, 2026-12-24

### Added

- Deleting a post, giving a content warning, and turning off, deleting or
  archiving a profile take an administrator's reason and the rule it
  breaks, `reason` and `rule` in the body, when what they act on is not
  theirs. Both are kept in the moderation log's details, for appealing
  (roadmap row 158).
- The person a decision is about is told, with the reason: a `moderated`
  notification for a post deleted or given a warning, or a profile turned
  off, deleted or archived, to a group's admins for a group's. A person
  whose account was turned off is sent an email, and the deletion emails
  say why when the administrators deleted the account or the group
  (roadmap row 158).

- A post or a reply an administrator deletes, when it is not theirs, is
  held instead: turned off with its thread, gone from every list and sent
  as a Delete to other servers at once, its files kept, until the time to
  appeal ends, `APPEAL_DAYS` (20 unless said), when the sweeper deletes it
  (roadmap row 158).
- Appeals: the person a decision is about, or a group's admins for the
  group's, list the decisions (`GET /abuse-reports/decisions`) and appeal
  one, once, within `APPEAL_DAYS`. Administrators list and read appeals and
  reject them, never one of their own decision while another administrator
  could; the answer is logged, told by an `appeal_answered` notification,
  and emailed to an account turned off or deleted. A held post waits for
  its appeal, and the cases summary counts open appeals (roadmap row 158).
- Accepting an appeal undoes the decision, then records it: a post an
  administrator deleted is shown again here, a warning taken off, a profile
  turned on, restored or brought back from archiving. Nobody answers their
  own appeal; an account turned off or deleted is emailed that it is back
  (roadmap row 158).
- Signing in to an account an administrator turned off, deleted or archived
  shows the decision and its reason, once the password, the code or the
  passkey is right, and offers an appeal there: auth-service hands it to
  moderation-service on its internal port. The sweeper keeps a deleted
  account whose appeal is open until it is answered (roadmap row 158).
- A person whose post or reply a group's admins removed, here or on
  another server, is told: `removed_by_group`, naming the group, with the
  reason a group elsewhere gave in its `Delete`'s `summary`. It is a
  ninth choice, `removals`. A group here sends its admins' removal with
  the `summary` "Removed by the group's admins", which Lemmy gives its
  author (roadmap row 158).
- NodeInfo says the server's numbers under `metadata.stats`: people,
  groups and events here and on other servers, events coming up, people
  active this month, nodes and edges, and the last 30 days' items and what
  was sent, counted every hour by graph-grpc-service (`ReadServerStats`).
  `usage` stays this server's own. A server closed to anybody not signed
  in says none (roadmap row 233).

### Changed

- A group, an event or a channel the server's administrators deleted is
  no longer its admins' to restore: restoring answers 403
  `deleted_by_administrators`, and they appeal instead. An administrator,
  or an accepted appeal, restores it (roadmap row 158).

- An account an administrator deleted is no longer restored by signing in:
  its owner is offered an appeal instead, and the password reset pages say
  so (roadmap row 158).

- A content warning an administrator gives is told as `moderated`, with
  the reason, in place of `medium_warned`, still sent when the warning is
  not logged (roadmap row 158).

### Fixed

- A passkey no longer signs in an archived account; it checked only
  whether the account was turned off.
- Signing in with a code to an account being deleted offers to restore it,
  as the password does; no code was sent to one before.
- A text box on the sign-in pages is outlined as a one-line field is, so
  its label no longer sits over what is typed.

## v1.18.4 Birth, 2026-12-24

### Upgrading

- Migration `20261223000001_video_uploads_captions`, run by the migration
  job, adds `captions` to `video_uploads`.
- Migration `20261223000002_unlisted`, run by the migration job, adds
  `unlisted` to `nodes`. MySQL rebuilds the table to add it, while it is
  written to; on a large server this takes some minutes.
- Migration `20261224000001_moderation_log`, run by the migration job,
  adds `moderation_log`, and copies into it what administrators did that
  is known already: profiles deleted, restored, archived, turned off and
  on, purged or removed as spam, account types changed, the server made
  for members only, report cases and sign-up requests decided.

### Added

- A video uploaded with captions or subtitles in it (SubRip, MP4 text,
  ASS or WebVTT) keeps up to 20 of them, as WebVTT, with their languages;
  the video's `captions` lists them, and `GET
  /videos/:id/files/captions-<n>.vtt` answers with each to those who may
  see the post.
- A caption file, `.vtt` or `.srt`, may be added to a video while it is
  sent, with its language (`POST /videos/uploads/:id/captions`), in place
  of the file's own track in that language. It may be as large as 1 MB,
  or 20,000 bytes in a post that goes to Bluesky; atproto-service's
  `/internal/post-limits` says `caption_max_bytes`.
- A posted video's caption files may be changed by whoever may edit it:
  `PUT /videos/:id/captions`, the tracks kept and files added, in one go.
- A video goes to Bluesky with its captions or subtitles: each track with
  a language and no larger than 20,000 bytes, up to 20.
- A video from Bluesky plays here with its captions or subtitles, fetched
  with it when it is first played and kept as long as its copy.
- A post from the fediverse addressed to everybody only in `cc`, which
  the fediverse calls unlisted, is kept as such: left out of custom feeds,
  Explore, a hashtag's and a location's posts, and search for anybody who
  does not follow its author or the profile it is on, and out of trending
  and related posts.
- A timeline gathers neither an unlisted post from another server nor a
  post by somebody there who did not choose to be discovered, whoever its
  maker follows. Posts put in by hand are as they were.
- A video goes to the fediverse with its captions or subtitles, as
  PeerTube sends them (`subtitleLanguage`, each track at
  `/ap/notes/<uuid>/captions/<n>.vtt`), and a video from the fediverse
  plays here with those it came with.
- What an administrator does to a profile or a post not theirs goes in
  the moderation log, `moderation_log`: a profile deleted, restored,
  archived, turned off or on, purged, removed as spam, featured or no
  longer, its rules set, one of its admins removed, an account type
  changed; a post deleted, or given a content warning or its warning
  taken off; a hashtag or a location deleted. Nothing is recorded of a
  profile's own, or of a group's admins in their own group.
- The moderation log also has sign-up requests approved and declined,
  sign-up rules set and removed, invitations an administrator sent or
  withdrew, OAuth clients added, edited, deleted or given a new secret,
  signing keys turned on or off, a sign-in ended by an administrator,
  everything public made for members only, and report cases decided and
  reopened. Reopening a case keeps the decision it undid there.
- The moderation log also has servers refused, limited, let back,
  allowed and taken off the allowed, the switch for chosen servers only,
  a list of servers imported (one entry, with how many), and accounts
  from other servers refused and let back.
- `GET /moderation-log` lists the moderation log for administrators,
  newest first, narrowed by who did it (`actor_id`), a kind of action
  (`kind`) or who it was about (`subject_id`); `GET
  /moderation-log/actors` lists who appears in it. nginx sends
  `/moderation-log` to auth-service.

### Changed

- A caption track's address names the file it is kept in,
  `captions-<n>.vtt`, not its place in the list.
- The API reference, `docs/api`, is under the Apache License 2.0, as the
  gRPC definitions are, so that a client made from it may be under any
  licence; the documentation is under Creative Commons Attribution 4.0
  (`LICENSE-DOCS`). The services stay under the AGPL.

### Fixed

- A post in a group, here or on another server, ends with the group's
  handle when it goes out, unless its words name the group already, so
  that Mastodon, which knows no groups, shows where it was posted. Replies
  are sent as before.

## v1.18.3 Birth, 2026-12-19

### Upgrading

- Migration `20261220000001_federation_allows_and_limits`, run by the
  migration job, adds `severity` to `federation_domain_blocks` (every
  server on it stays refused) and the tables `federation_domain_allows`
  and `federation_settings`.

### Added

- Limited servers: a super administrator may limit a server rather than
  refuse it. Its posts and profiles reach only those who follow its
  profiles, left out of search, hashtags, locations, threads, Explore,
  suggestions, trending and What is on for everybody else; a follow from
  it waits for approval; and it makes no notifications for somebody who
  does not follow whoever acted (anahita-web roadmap row 210).
- Only chosen servers: a switch, off unless turned on, by which this
  server federates only with the servers on a list, `GET`, `POST` and
  `DELETE /activitypub/allows` and `PUT /activitypub/allows/only`. It
  cannot be turned on with the list empty, nor the last server taken off
  while it is on (anahita-web roadmap row 209).

### Changed

- Refusing servers from a file takes Mastodon's `silence` as a limit,
  and the download writes a limited server as `silence`.
- The images are built on Docker's official images from Amazon's copy
  (`public.ecr.aws/docker/library`), not Docker Hub, which refuses
  unsigned pulls from shared build machines. Every image is rebuilt once
  for it.

## v1.18.2 Birth, 2026-12-19

### Upgrading

- Migration `20261219000001_video_uploads_album`, run by the migration
  job, adds an audio album's columns to `video_uploads`, and
  `20261219000002_video_uploads_progress` its `progress`.
- `AUDIO_MAX_FILES`, optional, read by video-service and auth-service: how
  many recordings an audio album may hold, 20 unless said.

### Added

- Audio albums, in the services: an audio post of up to 20 recordings,
  each uploaded and made as a sound is, posted together once the last is
  made, one that fails left out; each named by its uploader, its file's
  title or its file's name, renamed in Edit; answered as `audio.name` and
  `audio.recordings` (anahita-web roadmap row 205).
- Each recording of an audio album keeps the picture its file carried,
  answered as `audio.recordings[].cover`; only the first is made a
  listening card and a video for Bluesky, so an album is made about twice
  as fast (anahita-web roadmap row 226).
- A link to a hashtag, a location, a shared feed or a directory page
  (Explore, Recommendations, People, Groups, Events, Channels, Hashtags,
  Locations, Feeds) is shown with a card of its own, drawn by the web
  shell: the page's icon, its name, and what it is, in Material UI's greys.
- RSS feeds list every picture of a photo post and every recording of an
  audio album as Media RSS, each with what it shows or its name; a photo
  post's pictures after its first at `/_shell/image/post-<id>-<n>`.
- Sound is made for music: AAC at 256 kbit/s, at its own sample rate up
  to 48 kHz, brought toward -16 LUFS by one gain measured first, never
  compressed. Sounds posted before stay as they were. A sound's file is
  about twice as large: some 1.9 MB a minute.
- An upload says how far the worker has got: `progress`, 0 to 100, from
  ffmpeg's own report; `waiting` before a worker takes it; `stalled` when
  nothing has moved for three minutes.
- An audio album on other servers: the fediverse gets its first four
  recordings, each named; Bluesky its first, as a video; with more, the
  words end with the album's address here.

## v1.18.1 Birth, 2026-12-16

### Upgrading

- Migration `20261216000006_atproto_sent_parts_dropped`, run by the
  migration job, takes `part` out of `atproto_sent` and of its unique key,
  and forgets the parts of long notes sent to Bluesky as threads by
  v1.18.0. Those parts stay on Bluesky; deleting or changing the note here
  no longer reaches them.

### Changed

- A note, a reply, a thread's notes and the words of a photo, video or
  audio post are held to 300 characters on a profile with a Bluesky
  account connected, a person's or a channel's, whoever the post is for:
  longer words are refused with 422 and `post_too_long`, with
  `max_length`, and nothing is saved. The composer counts the same, and a
  thread is the writer's to split. text-, photo- and video-service ask
  atproto-service, over the installation's own calls, only for words over
  300; without it, or while it is down, they hold posts to 500 as before.

### Removed

- A long note is no longer sent to Bluesky as a thread of its own, split
  by the server (v1.18.0): its writer splits it, in the composer.

## v1.18.0 Birth, 2026-12-16

### Upgrading

- Migration `20261216000003_atproto_sent_edited_at`, run by the migration
  job, adds `edited_at` to `atproto_sent`: when a post written to Bluesky
  from here was changed there.
- Migration `20261216000004_curation_recordings`, run by the migration
  job, adds `curation_recordings`: the recorded timelines.
- Migration `20261216000005_atproto_sent_parts`, run by the migration
  job, adds `part` to `atproto_sent` and to its unique key: the parts of a
  long note written to Bluesky as a thread of its own.
- curation-service now has a database: give it `DSN`, and `MYSQL_TLS` and
  `MYSQL_TLS_CA` where the others have them. The base Kubernetes manifest
  and the Docker Compose file do. It does not start without `DSN`.
- Two optional settings say what a recorded timeline may ask for:
  `CURATION_RECORDING_EVERY` (`hourly,daily` unless said) and
  `CURATION_RECORDING_DAYS` (10 unless said), in `k8s/base/config.env`
  ([Recording timelines](docs/configuration.md#recording-timelines)).

### Added

- Recorded timelines: a timeline made with terms and a start, now or in
  the past, and an end if it has one, gathers what its window holds at
  once, then again every hour while it records, for the days its maker
  chose. Record and Stop (`POST` and `DELETE /timelines/:id/recording`)
  run and stop it as often as its maker likes; Record reads its whole
  window again, so posts that reached this server late get in. Made with
  `publish_when_done`, its draft is published when a run ends by itself.
  `GET /timelines/recordings?ids=` says which of a list's timelines
  record, once for a page.
- Record with terms: `POST /timelines/:id/recording` with `generate`
  records a timeline made by hand, a draft or published, or changes what
  a recorded one gathers. What is in it stays; what was taken out stays
  out.
- A custom feed's `filters.authors`: only posts written by these
  profiles, up to 100. It always narrows, so a feed or a timeline can be
  "#coffee, written by me".
- A post changed here in its first five minutes on Bluesky is changed
  there too, once, as Bluesky now allows: its words, their languages, its
  pictures' alt text, or a warning given. Later, or anything else, and it
  stays there as it was.
- A person's own post, made on Bluesky and brought here, changed there as
  Bluesky allows, is changed here, and the fediverse is sent the change.

### Changed

- A post from Bluesky is changed here only as Bluesky allows a change:
  once, in its first five minutes, its words, languages, labels added and
  alt text. A change Bluesky would not show, or to a post kept before this
  release, leaves it here as Bluesky still shows it.
- A timeline made with `generate` needs no end any more, and its start
  may be years back.
- A timeline's terms gather, of what its maker may see, any post on the
  timeline's own profile, and others' only when the post and its profile
  are both public: a private group's timeline holds its own private posts,
  and nobody else's private post goes in by terms.
- A note, photo post or video post too long for one post on Bluesky goes
  there as a thread of its own, in parts of 300 split at a paragraph, a
  sentence or a space, each answering the one before: never cut with a
  link back. Deleting it here deletes every part there; a change in its
  first five minutes has as many parts as its words then need.

## v1.17.4 Birth, 2026-12-15

### Upgrading

- Migration `20261216000002_nodes_type_alias`, run by the migration job,
  adds the `nodes` index `type_alias`, on a node's type and alias.

### Changed

- A hashtag is found by its name, and a profile by its handle, from an
  index, where every hashtag, or every profile of its kind, was read to
  find one: 20 ms for a hashtag on banu.io, which has 5,087, and more
  with every one from another server.

## v1.17.3 Birth, 2026-12-15

### Upgrading

- Migration `20261216000001_nodes_owner_pinned_created`, run by the
  migration job, replaces the `nodes` index `owner_pinned` with
  `owner_pinned_created`, on a profile's id, whether a post is pinned,
  when, and when it was made.

### Added

- A hashtag's posts are asked for by its name too:
  `GET /hashtags/<name>/inbounds?by=alias`, so that its page asks for the
  hashtag and its posts at once. Marked, because a hashtag may be all
  digits. The web app does from its next release.

### Changed

- A profile's posts are faster for somebody signed in, its owner above
  all: its page is read from an index in the order it shows them, pinned
  first, and stops at the page, where it read and sorted every post the
  profile has (up to 0.51 s on banu.io). A migration replaces the `nodes`
  index `owner_pinned` with `owner_pinned_created`.
- A hashtag's and a location's posts say how long each of their steps
  took, as a profile's feed does, in a `Server-Timing` header, and log
  them as `slow tagged posts` when they took 0.2 s or longer.

## v1.17.2 Birth, 2026-12-15

### Changed

- A profile's feed is no longer counted: counting read every post the
  profile has a second time, about 40 ms on banu.io, for a total nothing
  showed. Like the home feed, it answers `pagination.has_more`, and a
  `total` of 0.
- Lists read by a visitor no longer look for blocks: nobody can block a
  visitor or be blocked by one, and the check took about half the time of
  a profile's feed query for a visitor on banu.io.

## v1.17.1 Birth, 2026-12-15

### Changed

- Lists of photos, videos, posts and collections are faster for somebody
  signed in: who they are to each owner and author is asked once a list,
  not once a post.
- A page's pictures are signed together, in one call to file-grpc-service
  for those anybody may see and one for the rest, where a profile's feed
  made about nine, one after another.
- A profile's feed says how long each of its steps took, in a
  `Server-Timing` header, and logs them when it took 0.2 s or longer.

### Fixed

- The profile photos of whoever last edited a post (`editor`), and the
  pictures of the next note of a thread a feed shows (`thread_next`), are
  sent as addresses that load, not as bare paths.

## v1.17.0 Birth, 2026-12-15

### Upgrading

- Deploy graph-grpc-service with activitypub-service and atproto-service:
  a repost read when somebody is first followed is dated by the graph,
  and an older graph dates it now.
- Posts and bios kept from other servers before this release keep a
  backslash before the underscore in a name written after an at sign
  (`naomi\_nagata`). Unguard them, after a backup,
  running the `UPDATE` until the count is 0, one underscore a name a pass:

  ```sql
  SELECT COUNT(*) FROM nodes WHERE origin_domain <> '' AND body REGEXP '(^|[[:space:]])@[A-Za-z0-9_-]*\\\\_';
  UPDATE nodes SET body = REGEXP_REPLACE(body, '(^|[[:space:]])(@[A-Za-z0-9_-]*)\\\\_', '$1$2_') WHERE origin_domain <> '' AND body REGEXP '(^|[[:space:]])@[A-Za-z0-9_-]*\\\\_';
  ```

- Profiles from other servers that copying their photo took off Explore
  come back as they are read again: on the fediverse when the profile is
  opened and what was kept is an hour old, on Bluesky when it is looked
  up.

### Added

- A thread that began on another server is read whole when somebody
  opens it: its public replies, everybody's, are read from where it
  began, on the fediverse and on Bluesky, with whoever wrote them, at most
  once every fifteen minutes and 200 replies a thread. A post that came
  through a repost came alone before, without its author's other parts
  or the replies of people nobody here follows
  (`POST /activitypub/threads/:id/refresh`,
  `POST /atproto/threads/:id/refresh`).
- Opening the profile of somebody on another server whom nobody here
  follows reads their three latest posts, on the fediverse and on
  Bluesky, so that they can be judged before they are followed: their
  own, no reply and no repost, once a day for a profile
  (`POST /activitypub/people/:id/refresh` answers `kept` and `done` too;
  `POST /atproto/people/:id/refresh` is new).
- What somebody on another server reposted is read with their recent
  posts when they are first followed, up to ten, dated when they
  reposted it, so that it takes its place in their followers' feeds.

### Changed

- A word filter's places are Feeds, Notifications, Replies and Profiles:
  Feeds is every feed, Following, custom feeds, Explore, hashtags,
  locations and search, which were two places, `home` and `public`. A
  filter saved before is read as applying to Feeds wherever it named
  either, so one made for Home now covers Explore and search too.

### Fixed

- A profile from another server stays on Explore's Remote tab after its
  profile photo or cover photo is copied here: copying one wrote it back
  as not wanting to be discovered, and an event's dates as none.
- A name with an underscore in a post from another server, written as
  text after an at sign (`naomi_nagata`), is kept whole, and so linked
  whole: it was kept as `naomi\_nagata`, and only its first part,
  `naomi`, was linked. Posts kept before
  keep it until they are unguarded by hand (see the release's steps).

## v1.16.8 Birth, 2026-12-13

### Fixed

- A public picture's address is the same for the whole hour also when the
  server's credentials run out within the two hours, as a role's on AWS
  mostly do: it still counts from the hour's start, and ends with the
  credentials. In v1.16.7 it was signed from the moment it was asked for,
  a new address each time, as before.

## v1.16.7 Birth, 2026-12-13

### Changed

- Answers from the API, and the web app's scripts and styles, are sent
  compressed (gzip) to a browser that takes it: by the gateway's nginx, and
  by web-shell for the files of the build. A profile's nine photos were
  555 KB of JSON and its scripts 2.5 MB, each sent as it was.
- Pictures anybody may see, of a public profile or a public post on one,
  here or from another server, are signed from the start of the hour, for
  two hours: every request in the hour gets the same address, so a browser
  keeps the picture and the next page does not download it again. The rest
  keep a 15-minute address, as before
  ([Storage](docs/configuration.md#storage)).

## v1.16.6 Birth, 2026-12-13

### Upgrading

- MySQL starts with `optimizer_switch=index_merge_intersection=off`, in
  the `mysql` component. A MySQL of your own, RDS included, needs it too,
  in its configuration or parameter group, as it needs
  `group_concat_max_len` ([MySQL's own settings](docs/deploying.md#mysqls-own-settings)).
- Migration `20261213000004_edges_type_created_at`, run by the migration
  job, adds an index on the edges' type and date.

### Fixed

- Explore's Posts tab no longer reads every post to show twenty: a feed
  of the whole server reads the posts newest first (0.93 s to 23 ms on
  banu.io), and the count Explore asks for from 0.82 s to 6 ms.
- Trending hashtags and locations read only the window's tags, not every
  public post (0.31 s to 0.08 s on banu.io, before the new index).
- A profile's feed and its count are about twice as fast, with MySQL
  reading one index in place of three joined.

## v1.16.5 Birth, 2026-12-12

### Changed

- Similar profiles leave out the ones the viewer follows, or asked to
  follow.
- Who to follow is kept for each person for ten minutes, ranked again
  on each visit: Home no longer works it out every time, which took a
  second or more on banu.io. A follow, a mute, a block or a Remove since
  counts at once.

### Fixed

- Who to follow's shared hashtags gather the viewer's hashtags once, not
  again for every post looked at (0.85 s to 0.54 s on banu.io).

## v1.16.4 Birth, 2026-12-12

### Added

- Similar profiles say whether the viewer follows each and is followed
  by it (`is_leading_viewer`, `is_following_viewer`), for a Follow
  button beside each.
- Similar profiles come a page at a time, three unless `limit` says
  otherwise, from `start`, of a hundred at most, with their `total`.
- A profile the viewer turned down is never a similar profile to them
  either.

### Changed

- Similar profiles are three by default, not six.

## v1.16.3 Birth, 2026-12-12

### Fixed

- Related posts no longer time out on a server with many posts: the
  check that a post's writer and its profile chose to be discovered is
  two lookups of one row each, not a scan planned again for every post
  (seconds on banu.io, now milliseconds).

## v1.16.2 Birth, 2026-12-12

### Added

- Related posts and similar profiles, worked out from the graph with no
  model: `GET /recommendations/related/posts/:id`, posts of any kind
  found with a post, a page at a time (nine unless `limit` says, a
  hundred in all, with their `total`; `kind=photo` or `kind=other` for
  one side alone), with whether the viewer likes and reposted each, in
  the same collections, cited by the same
  articles, citing the same posts, with the same rare hashtags or at the
  same location; and `GET /recommendations/similar/profiles/:id`, up to
  six of a profile's own kind, through their posts collected or cited
  together, the hashtags they post with, admins in common or the same
  locations. Each with its reasons, only what anybody may read, and of
  that what the viewer may see and has not muted or blocked. For visitors
  too; kept an hour for a post and a day for a profile
  ([Related posts and similar profiles](docs/recommendations.md#related-posts-and-similar-profiles)).
- Each person's own weights for related posts: `related_weights`,
  `default_related_weights` and `related_reasons` on
  `GET /recommendations/preferences`, and `related_weights` and
  `reset_related_weights` on `PUT`, for five of a related post's reasons.
  A post's related posts are kept as found, once for everybody, and ranked
  for each viewer by their weights, the service's own for a visitor.
  Migration `20261213000003_related_weights`, run by the migration job
  ([Each person's own weights](docs/recommendations.md#each-persons-own-weights)).
- Word filters, each person's own: words and phrases that fold, blur or
  leave out the posts they read, in the places they choose (home and
  custom feeds, notifications, Explore and search, replies, profiles),
  until they end; and single posts, whatever they say. Twenty filters of
  ten words at most. `GET` and `POST /people/:id/word-filters`, `PATCH`
  and `DELETE /people/:id/word-filters/:filter_id`, and its `posts`; every
  post a filter matches is sent with `filtered`, and one a Hide filter
  matches is left out ([Word filters](docs/word-filters.md)). A new table,
  `word_filters`, made by the migration job.
- `GET /groups/` and `GET /channels/` take `oid` and `filter=administering`:
  only the groups or channels that person is an admin of. The web app's
  Administering tab asked for this and got every one; Add to collection
  uses it to offer the channels and groups somebody looks after.
- `GET /people/` and `GET /groups/` take `from=all`: those here and those
  from other servers in one list, those here first. For groups, those
  from elsewhere are the ones somebody here follows; `from=remote` lists
  only those. `GET /groups/` takes `filter=following` with the viewer's
  own `oid`: the groups they follow, here and elsewhere. The web app's
  Following tab asked for this and got every group.
- Recommendations suggest groups and events on the fediverse that are
  kept here, as they suggest people there: only to a person who is on the
  fediverse themselves.
- Your followers on Bluesky, brought here: `GET` and `POST
  /atproto/settings/import-followers`, for a person's connected account or
  a channel's. Each becomes a follower here, as they are there, checked
  against Bluesky with the rest; nobody is told of each one. At most the
  1,000 who followed most lately, or `ATPROTO_FOLLOWERS_MOST`. The
  numbers are Bluesky's list, the active followers (`followers`), with its
  own count beside them (`counted`), which takes in deactivated, deleted
  and suspended accounts and can be twice as many.
- How far an import from Bluesky has got: `GET
  /atproto/settings/import-progress`, kept in Valkey a day, and a
  notification for whoever asked when it ends (`bluesky_followers_imported`,
  `bluesky_follows_imported`). A second import of the same kind is refused
  while one runs (`409 import_running`). A follow
  through the graph can be `quiet`, which notification-service leaves
  untold.

## v1.16.1 Birth, 2026-12-12

### Fixed

- A draft made on a channel by one of its admins, a timeline, a collection,
  an article or a topic, could be seen by nobody, the admin who had just made
  it included: it was the channel's from the start, and a draft is seen by
  its author alone. It is now the admin's until it is published, then the
  channel's, written by them.

## v1.16.0 Birth, 2026-12-12

### Added

- An event anybody may see goes to the fediverse with its host, the group
  or the channel that hosts it or else the person who made it, when the
  host is on the fediverse: an `Event` at `/ap/events/<uuid>` saying when
  it is in its own zone, made, changed, called off and deleted. Who is
  going, where it is held and where to join it online stay here
  ([Events going out](docs/federation.md#events-going-out)). A migration
  adds `told_print` to `activitypub_objects`.
- People on other servers answer an event here going or maybe, as Friendica
  sends it (`Accept`, `TentativeAccept`, `Reject`, `Undo`), through the same
  rules as an answer here: its places, whether it is over or called off,
  and blocks. Its hosts are told as of anybody going.
- Events from the fediverse: one sent by somebody followed here is kept,
  listed with the events here and answered from here, the answer sent to
  its organiser; moved or called off there, whoever answered here is told
  ([Events from other servers](docs/federation.md#events-from-other-servers)).
- Events on Bluesky: an event anybody may see is written to its host's
  connected Bluesky account as a calendar record, with a post leading to
  its page; an answer here by somebody with an account connected is written
  in theirs ([Events on Bluesky](docs/federation.md#events-on-bluesky)).
- People on Bluesky answer an event written there from here, going or
  maybe, from apps that write calendar records, through the same rules as
  an answer here; heard on a second Jetstream connection, made once an
  event has been written there
  ([Answers from Bluesky](docs/federation.md#answers-from-bluesky)). A
  migration adds `atproto_answers`.
- web-shell asks search engines not to index the page here of an event
  from another server, as for any profile from elsewhere: its own
  server's page is the one to be found.
- An event from the fediverse goes with its organiser when they are
  removed here (refused, or gone from their server), with the answers to
  it.

### Upgrading

- Two migrations, run by the migration job as any are:
  `activitypub_objects.told_print` and the table `atproto_answers`.
  Nothing to set.
- Deploy every service together, as `make apply` does: graph-grpc-service
  says `event.actor.saved.v1` and `event.actor.rsvp.v1` on the bus, which
  activitypub-service and atproto-service listen for, and actor-service
  reads events from the fediverse at the address of an event here.
- atproto-service opens a second connection to Jetstream, for answers to
  events, once an event has been written to Bluesky from the server. It
  is told one kind of record alone, so it carries little.
- An app that lists or reads events meets a profile of a new kind,
  `node.actor.activitypub-service.event.v1`, in `/events/`, the viewer's
  own lists and `/events/:id`: an event of the fediverse, which takes no
  posts and has its organiser as its host (`event.host`). Anahita Web
  v1.8.0 shows it.

## v1.15.1 Birth, 2026-12-11

### Added

- Each part of the API reference says where what its routes make goes:
  `x-federated` on every tag, `["fediverse", "bluesky"]`, one of them, or
  `[]` for what stays on this server, and the reference's page says it
  under each heading. Each page of the docs about a feature opens by saying
  the same ([The API](docs/api.md)).
- A profile on another server that says no to a follow or a request from
  here, before it ever said yes, is a notification to whoever followed
  (`actor_follow_request_decline`). Until now the follow went without a
  word, and the page still said Following until it was reloaded
  ([Federation](docs/federation.md#following-somebody-on-another-server)).

## v1.15.0 Birth, 2026-12-11

### Added

- A group on another server, whatever its server calls it (a community,
  a group, a category), looked up by `!name@server` and followed as a
  person is.
  What it repeats is kept on it, written by its author, and its recent posts
  are read when it is first followed; what it takes back goes. Its handle, `name@server`, leads to it as a group, read at
  `GET /groups/:id` with nothing for anybody here to change or run.
- Posting and replying in a group on another server, for somebody who
  follows it: public notes, photo posts, video and audio posts and
  articles, sent to the group to repeat, unless only its moderators post
  there. Comments from elsewhere in its threads are kept too.
- A group's admins may put it on the fediverse, while it is public: a
  `Group` with its moderators, followed from other servers, and asked to be
  followed when it has rules, its admins answering for it.
- In a group on the fediverse, a post by somebody who is on it goes to
  their followers elsewhere, and the group repeats it, its changes and its
  deletion to its own.
- Its followers on other servers post in it too, and reply in its threads:
  the group keeps what they post and repeats it to its followers. What
  they posted goes with them when their account is closed or refused,
  except a post somebody here answered, which is emptied and kept with
  its answers; they are removed within two hours of the last such
  post going.
- What its admins remove from it, and whom they block, is sent to other
  servers as the group's moderators' removals and bans.
- A post made here in a group on another server, or a reply here in one of
  its threads, that the group's moderators remove there is removed here
  too, so that the group reads the same on both servers, whether its
  server says so by repeating a deletion or by taking a repeat back.
- The federation lab runs Pixelfed, with its groups, at `pixelfed.test`
  (`make fedi_lab_pixelfed`), Lemmy 0.19, with its communities, at
  `lemmy.test` (`make fedi_lab_lemmy`), Friendica 2026.05, with its
  groups, at `friendica.test` (`make fedi_lab_friendica`), and NodeBB
  4.16, with its categories, at `nodebb.test` (`make fedi_lab_nodebb`), and
  takes another port than 443 with `FEDI_LAB_PORT`.
- `GET /search/counts`: how many each tab of the search page finds, all
  five in one request.
- `GET /feeds/discover?oid=`: one person's feeds, the web app's Feeds tab
  on their profile; all of them for the person themselves
  ([Custom feeds](docs/feeds.md#discover)).

### Changed

- The web app's host answers what other servers ask it under
  `/.well-known` (WebFinger, host-meta and NodeInfo) with the API's answer
  and a 200, not a redirect to the API, which not every server follows:
  other servers now find a group here by its handle. A static host in front of
  the web app does the same ([Federation](docs/federation.md), step 5).
- A search written as a handle, an at sign and no space, a name alone or
  a name and its server, looks among handles alone, through their
  full-text index, and no longer reads every post: a post that names
  somebody is found by their name without the at sign
  ([Search](docs/search.md#what-is-found-at-all)).
- The graph's check of who may see what, made for nearly every list, takes
  about a third of the MySQL time it took: the same rules, asked in 36
  subqueries rather than seventy.
- graph-grpc-service runs two copies, and the calls to the three gRPC
  services are spread over every copy of each: their Services are headless,
  and each closes a connection after five minutes so that a copy started
  since is found
  ([Running more than one copy of a service](docs/deploying.md#running-more-than-one-copy-of-a-service)).
  Upgrading needs a step by hand, below.

### Fixed

- A search, of words or of a handle, failed now and then on a server with
  many posts, and asked to be tried again: each one read every post more
  than once, within three seconds, and the web app made six at once. It
  reads them faster, is given ten seconds, and the web app makes two.
  Handles are found through a full-text index, added when upgrading; the
  first one on the nodes table rebuilds it, for a few seconds.

### Upgrading

- A Service's cluster address cannot be changed, so the three gRPC
  Services are deleted before the manifests are applied, and made again
  headless by applying them. Calls to the three fail for the few seconds
  between:

  ```sh
  kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita delete service \
    graph-grpc-service file-grpc-service mail-grpc-service
  ```

  Then apply as always. Applied without it, the rest is applied and the
  three are refused (`spec.clusterIPs[0]: Invalid value: ["None"]: may not
  change once set`), and stay as they were: delete them, and apply again.

## v1.14.0 Birth, 2026-12-09

### Added

- Collections and timelines received from other servers, of somebody
  followed from here, kept as they are there and current as they change,
  their posts in their order, read again from their own server each time.
  A timeline keeps each post's date and caption. Read-only here; at most
  100 posts each and 100 collections a profile. Those a server does not
  send are read when somebody there is first followed, and at most once a
  day when their profile is opened.

- Auto-generated timelines: a timeline made with `generate`, a custom
  feed's definition and a start and an end, gathers as it is made the
  posts those terms find between the two, as its maker may see them, each
  at the minute it was posted, into a draft (`POST /timelines/:owner_id/`).
  The terms are a feed's, read by the feeds' own code under the same rules,
  so the two never differ. At most 100 posts, counted first with `POST
  /timelines/generate/preview`; 60 an hour for each person.

- Timelines, a kind of collection of their own
  (`node.medium.curation-service.timeline.v1`, at `/timelines/`): each
  post in one carries a date, as precise as it is known (a year, a month,
  a day, or a day and a time), and a caption of the curator's, as a
  gallery's wall card, up to 500 letters, and they are read in
  the order of their dates, oldest first unless the timeline is set to
  newest first. Everything a collection has, a timeline has: drafts,
  Publish, pins of its own, suggestions. A public one goes to the
  fediverse as a collection does, an `OrderedCollection` whose items each
  carry the post, its caption (`summary`) and its date (`startTime`, with
  `datePrecision`), and to Bluesky as a post with a card
  ([Timelines](docs/collections.md#timelines)).

### Changed

- Nothing goes in a profile's collections and timelines without its
  consent. They are made and filled by the profile and its admins alone;
  its `collection` and `timeline` settings are now `admins`, the default,
  or `approve`, where a follower's post waits for approval
  (`edge.medium.item-request.v1`, `202`) and the profile or an admin is
  told (`collection_item_request`) and approves or declines it (`GET
  /collections/:id/requests`, `POST .../requests/:post_id/approve`,
  `DELETE .../requests/:post_id`). `followers`, saved before, is read as
  `approve`. An approved post carries `added_by`, and whoever asked may
  take it out.

### Upgrading

- Nothing to do: no migration, and no setting changes. The gateway image
  sends `/timelines/` to curation-service; deploy every service together,
  as `make apply` does.
- A client that adds a post to somebody else's collection is answered
  `202`, not `200`, where the profile approves what its followers ask
  for, and the post is not in it until it is approved.

## v1.13.4 Birth, 2026-12-08

### Added

- A collection's posts carry their tags when asked for:
  `GET /collections/:id/items?include=tags` gives each its hashtags,
  locations (with where they are) and the profiles it names, here or on
  other servers, all read in one go for the page, so that a collection can
  be narrowed by them. Without `include`, the list is as it was
  ([Collections](docs/collections.md#narrowing-by-tags)).

### Changed

- Every list of posts is finished in one step, which says whether the
  viewer liked, reposted and saved each
  ([Architecture](docs/architecture.md#finishing-a-list-of-posts)). A
  post's quotes now say whether the viewer liked and reposted each, as
  other lists do; and a list no longer fails when one of these marks
  cannot be read: the marks are left off.

## v1.13.3 Birth, 2026-12-08

### Fixed

- A reply to a collection goes to the fediverse. It stayed here, since
  only a reply to a note, a photo, a video, a sound or an article went
  out; now it answers the collection's announcement, the post every
  server was sent of it, so that Mastodon shows it under that post. A
  reply from the fediverse to that post, or to the collection itself, is
  kept under the collection; it was dropped
  ([Replies](docs/federation.md#replies)). Replies to a collection on
  Bluesky went there already.

## v1.13.2 Birth, 2026-12-08

### Fixed

- A photo, video or sound post says whether the viewer may download it
  (`authorized.download`) in every list it is in: search, a hashtag's
  and a location's lists, the saved posts and Cited by said nothing, as
  a feed and a profile's lists did, so a client could offer Download
  only on the post's own page
  ([Photos](docs/photos.md#downloading)).

## v1.13.1 Birth, 2026-12-08

### Fixed

- A post found by search, or listed under a hashtag or a location, says
  whether the viewer liked it, reposted it and saved it, as a feed's
  posts do: `is_liked_by_viewer`, `is_reposted_by_viewer` and
  `is_saved_by_viewer` on `GET /search/` and
  `GET /{hashtags,locations}/:id/inbounds`. They were always false, so
  a post liked already showed as not
  ([Search](docs/search.md#what-is-found-at-all)).

## v1.13.0 Birth, 2026-12-08

### Added

- Collections: posts gathered and put in order by somebody, a post of
  its own with a title, a description and a cover, on any kind of
  profile. Up to 100 posts of any kind but replies, put in by whoever
  may change it, and on a group by whoever it lets post collections,
  from what they can see, at most 200 an hour, and each shown only to
  somebody who could see it anyway; a post in one lists it under Cited
  by, and its author is told, and can always take it out. Served by a
  new service, curation-service, at `/collections/`
  ([Collections](docs/collections.md)), which also says which of a
  profile's collections hold a post, and how many posts in each the
  viewer may see (`item_count`). A profile pins up to six of its
  collections to the top of its Collections tab, in its order. A public
  one goes to the fediverse as an `OrderedCollection`, with an `Add` or
  a `Remove` for each post put in or taken out
  ([Posts going out](docs/federation.md#posts-going-out)), and to
  Bluesky as a post with a card that leads to it. A person's data export
  has each of their collections with its posts, in order.
- Draft collections: made with `draft`, a collection is seen by whoever
  made it alone and listed in their drafts (`?drafts=1`); posts go in and
  out, and nobody is told and nothing is sent until
  `POST /collections/<id>/publish`. Then the authors of the posts in it
  are told, one line for each collection ("Worf added 3 of your posts to
  …"), and a public one goes to other servers
  ([Drafts](docs/collections.md#drafts)).
- A collection's announcement: with a public collection's `Create`
  goes, once, a post of its title, description, cover and page, for the
  servers that show no `OrderedCollection`, Mastodon among them, with
  the collection named in it as an object link (FEP-e232); it is deleted
  with the collection. At `/ap/collections/<uuid>/announcement`.
- Suggested collections: `GET /collections/suggested/<post_id>` names
  at most three of a profile's collections that suit a post, those
  holding posts with its hashtags first, then those holding its author's
  posts, worked out from the collections and the post alone. On the
  graph's gRPC service, `SuggestCollections`.

### Changed

- A published photo post's images are final: the same ones, in the same
  order. `PATCH /photos/<id>` takes `files`, every image the post has by
  its `id` and in its order, to change what each shows and where its
  subject is; anything else is refused with `files_fixed`
  ([Describing a post's images](docs/photos.md#describing-a-posts-images)).

### Fixed

- A public draft article or topic of somebody on the fediverse could be
  sent to their followers' servers by the sweep that sends what was
  missed, within two days of being begun, before it was published. Drafts
  go nowhere until they are.

### Removed

- `PATCH /photos/<id>/files`, which added, removed and reordered a
  published post's images. For others, the post is deleted and posted
  again.

### Upgrading

- A client that changed a post's images through
  `PATCH /photos/<id>/files` is answered 404; its descriptions and focal
  points go with `PATCH /photos/<id>` now.
- curation-service is a new image. It is in the Kubernetes base, the
  overlays and Docker Compose, and the gateway sends `/collections/` to
  it; it uses the configuration and secrets the other services use. A
  server whose own overlay names each image and its version, as the
  recipes do, adds it there:
  `anahita/curation-service` as `ghcr.io/anahitasocial/curation-service`
  at this version. A server that does not want collections turns them
  off in its `instance.json`,
  `{ "service": "curation-service", "enabled": false }`.

## v1.12.3 Birth, 2026-12-06

### Added

- A profile's link, pasted elsewhere, shows a card of its own, wide: its
  cover photo across the top, its profile photo in a circle, and its
  handle, on the charcoal of the app's dark mode. Drawn once and kept, and
  drawn again when the photo, the cover or the handle changes. A profile
  from another server keeps its profile photo.
- Focal points: where a picture's subject is, kept on each photo of a
  post, on a cover and on a profile photo, so that every shape the picture
  is cut to keeps it in view. Set as a picture is posted or uploaded, and
  moved later without uploading it again (`PATCH /avatars/:node_id/`,
  `PATCH /covers/:node_id/`). Sent with each photo to other servers as
  Mastodon's `focalPoint`, and read from theirs. A profile's link card is
  cut around them too.

### Changed

- A post's link, pasted elsewhere, shows a picture of the post's own far
  more often. An article or a topic with no cover shows the first photo or
  video it shows that anybody may see, or the picture of a page it shows by
  its card; a post with no picture at all shows its author's profile photo,
  small, beside its words. The server's own picture is left for a post whose
  author has no photo either, and for one with a content warning.

### Upgrading

- Nothing to do: one migration, `focal_points`, adds three columns
  (`nodes.avatar_focal_point`, `nodes.cover_focal_point`,
  `photo_files.focal_point`) and runs with the release.

## v1.12.2 Birth, 2026-12-06

### Added

- Posts written to Bluesky carry their mentions: a Bluesky handle as a
  mention of that account; somebody here as a mention of their own
  Bluesky account, when their posts go there and they let the author
  mention them; somebody on the fediverse as a link to this server's page
  for them. Until now every name went as plain words.
- A channel, a group or an event named in a post tells its admins, or an
  event's hosts, "mentioned it in a post" (`profile_mention`,
  `profile_mention_reply`), each when they may see the post. Until now
  only a person named was told.

### Fixed

- A Bluesky handle in a post, one ending in `.bsky.social` for example,
  names that profile on Bluesky. It was read as the name before its first
  dot, whoever here has that handle, who was told they were mentioned. A
  name followed by a full stop, at the end of a sentence, is still read
  as the name alone.
- Somebody on another server named in a post is linked to their profile's
  page in what other servers are sent, as Mastodon links them, so its app
  opens them as a profile rather than in a new tab. The `Mention` tag
  still names them by their address, and somebody here is linked as
  before.

### Upgrading

- Nothing to do: no migration, and no setting changes. Deploy
  activitypub-service, atproto-service, notification-service and
  actor-service together, as `make apply` does.

## v1.12.1 Birth, 2026-12-05

### Fixed

- The migrations run again: v1.12.0's own, which keeps one signing key of
  each kind for a profile, had a version another migration had already, and
  the migration job stopped on it before applying anything. It is
  20261205000007 now, and `make test` refuses two migrations with one
  version. Profiles publish their ML-DSA-44 key once it has run.

### Upgrading

- Nothing to do: the migration that did not run in v1.12.0 runs now.

## v1.12.0 Birth, 2026-12-05

### Added

- HTTP Message Signatures, RFC 9421 (row 196). A request to an inbox
  signed with RFC 9421 is read, with RSA, ECDSA P-256, Ed25519 or
  ML-DSA-44 keys, post-quantum, from the sender's `publicKey` or their
  Multikeys (FEP-521a). What is sent is signed with draft-cavage first, as
  before, and again with RFC 9421 after a 400 or 401;
  `ACTIVITYPUB_HTTP_SIGNATURES=rfc9421` signs with RFC 9421 alone
  ([Signing keys and signed requests](docs/federation.md#signing-keys-and-signed-requests)).
- Each profile publishes an ML-DSA-44 key beside its RSA key, in
  `assertionMethod` as a Multikey, made the first time its description is
  read. Nothing is signed with it yet.

### Changed

- `actor_keys` keeps one key in use of each kind for a profile (migration
  20261205000007).

### Upgrading

- Nothing to do: the migration runs with the release.

## v1.11.0 Birth, 2026-12-05

### Added

- The services reach Valkey over TLS, the server's certificate checked
  (row 195): `VALKEY_TLS`, now on unless set otherwise, except in
  development, and `VALKEY_TLS_CA`. The `valkey` component has its
  certificate from the installation's own authority, listens over TLS
  alone, still on 6379, and reloads a renewed certificate itself; keys are
  agreed with `X25519MLKEM768`, post-quantum. A managed Valkey, as
  ElastiCache, is checked against the public authorities, with nothing to
  set ([TLS to Valkey](docs/configuration.md#tls-to-valkey)).

### Changed

- `VALKEY_TLS` reads `on` and `off` as well as `true` and `false`, as
  `MYSQL_TLS` and `AMQP_TLS` do.

### Upgrading

1. **Valkey over TLS** (row 195). On Kubernetes with the `valkey`
   component, apply as usual: Valkey restarts with its certificate and its
   data, so nobody is signed out, and the services follow. In the minute
   between, a request from a service of the release before may fail: do it
   at a quiet hour. With a Valkey of your own without TLS, set
   `VALKEY_TLS=false` in `config.env` first, or the services cannot reach
   it; with one whose certificate is from a private authority, set
   `VALKEY_TLS_CA` ([TLS to Valkey](docs/configuration.md#tls-to-valkey)).

## v1.10.0 Birth, 2026-12-05

### Added

- The load test (row 190): two k6 scripts in `scripts/loadtest`, many
  sign-ups through the real form, then the first quarter of an hour of the
  people they made, for the development stack, with what they found
  ([The load test](docs/load-test.md)).
- A report of a post or a profile from another server on the fediverse can
  be sent to that server as well, when the reporter ticks it (row 177): a
  `Flag` from this server, with the reason and the words, never the
  reporter's name. The case shows where it was sent
  ([Abuse reports](docs/abuse-reports.md#telling-its-own-server)).
- A report from another server on the fediverse, a `Flag`, opens a case
  here as anybody's report does, with the server as the reporter and its
  words (row 177): the posts here it names, or else the profile; at most
  20 an hour from one server
  ([Abuse reports](docs/abuse-reports.md#reports-from-other-servers)).
- A report of a post or a profile from Bluesky can be sent to Bluesky's
  moderators as well (row 177), from the reporter's own connected account,
  as Bluesky has reports made: they see who made it, and the dialog says
  so. The reason goes in Bluesky's words, from the reasons' `atproto_reason`.

- A person, a group or a channel can prove it holds a domain by a TXT
  record at `_anahita.<domain>`, and is then sent with `verified` and
  `verified_domain` (row 63, phase 1): `GET`, `PUT`, `DELETE
  /:kind/:id/domain` and `POST /:kind/:id/domain/check`, served by
  syndication-service. A channel with a feed is verified by its feed's
  domain ([Profiles](docs/profiles.md#its-domain)).
- A verified domain is looked at again every day; gone a week, the mark
  comes off and the person, or the admins, are told (`domain_lapsed`), and
  found again it comes back (row 63, phase 2).
- A post's `author` is sent with `verified` and `verified_domain` too, so
  that the mark is shown beside the name on a post (row 63, phase 3).
- A verified domain goes to the fediverse as a profile link, which
  Mastodon ticks once the site links back with `rel="me"`; when the mark
  changes, the profile is sent again to its followers' servers (row 63,
  phase 4; [Federation](docs/federation.md#what-other-servers-are-told)).
- The services reach MySQL over TLS, the server's certificate checked
  (row 194, phase 1): `MYSQL_TLS`, on except in development, and
  `MYSQL_TLS_CA`. The `mysql` component has its certificate from the
  installation's own authority, refuses plain text, and reads a renewed
  certificate each day (`mysql-tls-reload`); the migration and backup jobs
  connect the same way. On AWS, RDS is checked against AWS's bundle
  ([TLS to MySQL](docs/configuration.md#tls-to-mysql)).
- The services reach RabbitMQ over TLS, the broker's certificate checked
  (row 194, phase 2): `AMQP_TLS`, on except in development, and
  `AMQP_TLS_CA`. The `rabbitmq` component is RabbitMQ 4.4, has its
  certificate from the installation's own authority, and listens on 5671
  alone; keys are agreed with `X25519MLKEM768`, post-quantum
  ([TLS to RabbitMQ](docs/configuration.md#tls-to-rabbitmq)).

### Changed

- `verified` on a profile is set by the proof of a domain alone, never by
  an edit, and a mark kept from the PHP application with no domain behind
  it comes off (row 63).
- The built-in reason Spam has an `atproto_reason`, Bluesky's
  `reasonSpam`. An installation with its own reasons file may add one to
  each of its reasons, for reports sent to Bluesky.
- A profile from another server shows its boosts among its posts, as its
  own server does (row 182): one that mostly boosts looked empty. Only the
  boosts this server has received, since somebody here followed it.

### Fixed

- Following somebody already followed, by a second tap or from a second
  device, answered 500; it is now answered as the first follow was, with
  nothing told again. Found by the load test.

### Upgrading

1. **One migration,** `report_forwarding`: three columns on
   `abuse_reports`, for where a report was sent and the server a report
   came from, run by the migration job as any upgrade's are
   ([Upgrading](docs/deploying.md#upgrading)).
2. **moderation-service answers the other services on port 8443,** with
   a certificate of its own: on Kubernetes, `anahita-grpc-moderation`,
   issued by cert-manager from `k8s/base/grpc-tls.yml` when it is applied;
   in docker-compose, `make up` makes the development certificate again to
   name it. Deploy activitypub-service and moderation-service together.
3. **One more migration,** `verified_domains`: a column on `nodes`, the
   domain a profile proved; a channel with a feed is marked verified by it,
   and every mark kept from the PHP application comes off. Deploy
   graph-grpc-service, actor-service, syndication-service and the gateway
   (nginx) together, with syndication-worker and notification-service:
   the gateway sends `/:kind/:id/domain` to syndication-service.
4. **MySQL over TLS** (row 194). On Kubernetes, apply everything at once:
   the `mysql` component restarts with its certificate and refuses plain
   text, and the services and jobs, from this release, reach it over TLS.
   With a MySQL of your own, give its authority first
   (`anahita-mysql-ca` and `MYSQL_TLS_CA`, or for RDS the bundle in
   `k8s/overlays/aws/rds-global-bundle.pem`), or set `MYSQL_TLS=off`
   until it is ready: with neither, the services do not start
   ([TLS to MySQL](docs/configuration.md#tls-to-mysql)).
5. **RabbitMQ 4.4, over TLS** (row 194). RabbitMQ 4 cannot read 3.12's
   volume, so the broker starts again, empty. That loses nothing kept: the
   queues are the services' own, made as each starts and gone when it
   stops. Remove the old broker and its volume, change `AMQP_ADDR` in
   `secrets.env` to `amqps://user:password@rabbitmq:5671`, and apply:

   ~~~sh
   kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita delete statefulset/rabbitmq pvc/data-rabbitmq-0
   ~~~

   Events sent in the minute it takes are lost, as in any restart of the
   broker: do it at a quiet hour. With a broker of your own, give it TLS
   first, or set `AMQP_TLS=off`
   ([TLS to RabbitMQ](docs/configuration.md#tls-to-rabbitmq)).

## v1.9.10 Birth, 2026-12-05

### Added

- Camera details (row 192): the camera, lens, focal length and its 35 mm
  equivalent, aperture, shutter, ISO, flash and when a photo was taken,
  read at upload and never where it was taken. Shown (`camera` on each of a
  post's `files`) and sent to other servers as `exifData`, which Pixelfed
  and Vernissage read, only while its author turns on `camera_details`
  (`PATCH /people/:id/camera-details`), and read from theirs. Inspired by
  projects such as Flickr, whose photo pages say how each photo was taken.
  Upgrading runs the migration `20261205000001_camera_details`: three
  columns, nothing rewritten. Deploy every service together, since
  an older one that edits a person would not carry the setting.
- Refusing servers from a file (row 108): `POST /activitypub/blocks/import`
  reads Mastodon's CSV or one name a line, says what it would do, and with
  `apply=true` refuses the new ones; `silence` and `noop` are left out.
  `GET /activitypub/blocks/export` is the list as the same CSV. Super
  administrators only.
- Who may sign up (row 190, phase 1): a sign-up is refused when its email
  is at a throwaway service (the open disposable-email-domains list,
  shipped, refreshed by `make disposable_domains`), at a domain that
  cannot receive mail, or at one whose mail goes to such a service's
  servers; and refused or sent to approval by the administrators' rules
  for email domains and for addresses or ranges (`/signup-rules`). Sent to
  approval, a sign-up on an open server waits in the approval queue.
  Invitations are not screened. Upgrading runs the migration
  `20261205000003_signup_rules`: two new tables. The gateway routes
  `/signup-rules` to auth-service, so nginx is rebuilt too.
- When many come at once (row 190, phase 2): an open server sends sign-ups
  to the approval queue once the open form has made `SIGNUP_DAILY_MAX`
  accounts in a day (200 unless set, `0` for no limit), and while no
  administrator has been about for a week. Administrators are emailed when
  the queue stops being empty and then once a day while it is not, never
  once for each request; and once on the day the limit is reached. The
  queue gives each request's email domain, network, how many came from that
  network that day and why it waits, narrows to a network or a domain, and
  answers many at once (`POST /signup-requests/approve`, `/reject`). In
  approval mode the form asks "Why do you want to join?", optional unless
  `SIGNUP_REASON=required`; the answer no longer becomes the profile's bio.
  Upgrading runs the migration `20261205000004_signup_floods`: two columns
  on `signup_requests`, IPv4 networks filled in for the requests already
  there, and two small tables.

### Fixed

- An undone repost tells other servers what it reposted, so Pixelfed lets
  it go; a profile sent to other servers always says its name and summary,
  empty or not. Upgrading runs the migration
  `20261205000002_reposted_object`: one column, nothing rewritten.

## v1.9.9 Birth, 2026-12-05

### Changed

1. **"Server", not "site":** what the services say to people calls one
   Anahita this server: refusals ("this server does not offer…", "this
   server is not open for registration"), the members-only answer, the
   OAuth scope that reads people and groups, and the default rule
   "Moderators decide" in its five languages. A server keeps the rules it
   has; only a new one starts with the new wording.

### Fixed

1. **Posts from other servers go again when they are due:** the hourly
   search for them, in the ActivityPub and AT Protocol services, took
   longer than its 20 seconds once there were tens of thousands of posts,
   so nothing went and the log said "context deadline exceeded" each hour.
   It now takes under a second. On a server where it timed out, what was
   due goes after the upgrade, at most 200 posts an hour in each service,
   by the rules in [Configuration](docs/configuration.md) (`REMOTE_*`).

## v1.9.8 Birth, 2026-11-30

### Added

1. **An RSS feed's pictures and sounds as Media RSS too:** each item's
   enclosure is also a `<media:content>`, with its `medium`, as Mastodon's
   feeds have it, for readers that read only that
   ([Web shell](docs/web-shell.md#rss-feeds)).

## v1.9.7 Birth, 2026-11-30

### Changed

1. **Explore's posts take in other servers too:** what people who chose to
   be discovered wrote here and elsewhere, in one list, as every feed holds
   them, once others have answered it as far as this server knows; a
   custom feed of `discoverable_only` needs nothing else to match
   ([Custom feeds](docs/feeds.md#explore)).

## v1.9.6 Birth, 2026-11-30

### Added

1. **A sound goes to Bluesky as a video:** its picture, the cover or its
   author's profile photo, still and square for the length of the sound,
   made by the worker beside the M4A (`audio.mp4`), up to ten minutes; one
   longer, with no picture, posted before, or that Bluesky does not take
   goes as its listening card, as before ([Audio posts](docs/audio.md#elsewhere)).
2. **Videos up to ten minutes and 300 MB to Bluesky,** through its video
   service, a part at a time, as Bluesky's own app sends them, where they
   were three minutes and 50 MB; a video it does not take, over the
   account's daily limit or not ready in five minutes, goes as a card, as
   before ([Federation](docs/federation.md#answering-on-bluesky)).
3. **RSS feeds:** a profile's newest 20 public posts at its address with
   `.rss`, and a
   hashtag's, a location's and a shared custom feed's at their address and
   `.rss`, served by web-shell and named in each page's head, for reading
   in any feed reader; nothing counted ([Web shell](docs/web-shell.md#rss-feeds)).
   A location's page is given its name where its link is shared.
4. **Explore's posts:** `GET /feeds/explore/items`, what was written on
   this server by people who chose to be discovered, once others have
   answered it, newest first and never ranked; somebody signed in is not
   shown their own posts nor what they follow. How many likes, replies
   and reposts from others a post needs is `EXPLORE_POSTS_MIN_REACTIONS`,
   1 unless set ([Custom feeds](docs/feeds.md#explore)).
5. **Three keys for custom feeds:** `min_reactions` and
   `discoverable_only` among a definition's filters, and `following`
   among what it excludes, so that anybody can make a feed like Explore's
   ([The definition](docs/feeds.md#the-definition)).
6. **Only profiles filled in, for Explore:** `explore=1` on `GET /people/`,
   `/groups/` and `/channels/` keeps those with a profile photo, and a bio
   or a cover photo, and for one here at least
   `EXPLORE_PROFILES_MIN_FOLLOWERS` followers, 3 unless set; one from
   another server is asked for no count. `explore=true` on `GET /events/`
   keeps those with a picture and a description
   ([People](docs/people.md#the-api), [Events](docs/events.md)).

## v1.9.5 Birth, 2026-11-30

### Changed

1. **Explore leaves out the muted and blocked servers too:** `unfollowed=1`
   also leaves out whoever the viewer muted, and every profile on a server
   they blocked for themselves. Other lists of profiles keep them, to be
   found again ([People](docs/people.md#the-api)).

## v1.9.4 Birth, 2026-11-30

### Added

1. **Lists of profiles without the ones you follow:** `unfollowed=1` on
   `GET /people/`, `/groups/` and `/channels/` leaves out the viewer and
   whoever they follow or asked to follow, for a server's Explore page,
   which shows somebody signed in what they have not found yet
   ([People](docs/people.md#the-api)). Nothing changes for a visitor.

### Fixed

1. **An administrator's blocks hold in lists of profiles:** People,
   Explore and followers left in, for an administrator, a profile they had
   blocked or that had blocked them, every gate being passed for them. They
   still see every other profile, and can open a blocked one by itself
   ([Permissions](docs/permissions.md#seeing-posts)).

## v1.9.3 Birth, 2026-11-30

### Changed

1. **Public Bluesky profiles are listed too:** `GET /people/?from=remote`
   takes in profiles from Bluesky, as well as those from the fediverse
   that chose to be discovered, unless their owner asked Bluesky not to
   show them to people who are not signed in (the `!no-unauthenticated`
   label). Bluesky has no choice of being discovered; this is the nearest
   ([Federation](docs/federation.md#listed-and-found)). Profiles kept before
   count as not listed until they are read again.

## v1.9.2 Birth, 2026-11-30

### Added

1. **A sound's cover, sent while it is uploaded:**
   `POST /videos/uploads/:id/cover`, before the upload is complete. The
   worker makes it the post's cover, in place of a picture the file
   carries, so that Bluesky's card and the fediverse have it from the
   moment the post is made ([Videos](docs/videos.md#audio-posts)).
2. **Who chose to be discovered, kept on each profile:**
   `nodes.discoverable` (migration `20261129000001`), a person's own Federated
   setting, on unless they turned it off, and what another server says of a
   profile from there; `GET /people/?from=local|remote` lists only those, for
   a site's Explore and People pages
   ([Federation](docs/federation.md#listed-and-found)). Nobody from Bluesky,
   which has no such choice.

### Changed

1. **A sound is brought to an even loudness** as the worker makes it, the
   loudness podcasts are made at (-16 LUFS), so that a quiet voice note is
   heard as easily as any sound. For what is posted from now on.

### Fixed

1. **An audio post's picture on Mastodon:** the fediverse is sent its
   square picture (`/videos/:id/files/picture.jpg`), the cover or the
   author's photo; Mastodon cut the wide listening card to its grey middle.
2. **A photo keeps its colours:** every size written of a picture carries
   its colour profile, so a photo taken in Display P3, as an iPhone takes
   one, is no longer shown duller, as if it were sRGB. Photos, profile and
   cover photos, and pictures from other servers; for what is uploaded from
   now on ([Photos](docs/photos.md#what-is-stored)).

### Upgrading

1. **One migration,** `discoverable`: a column on `nodes`, on for every
   person here unless they had turned it off in their Federated settings,
   run by the migration job as any upgrade's are
   ([Upgrading](docs/deploying.md#upgrading)). A profile from the fediverse
   already kept here counts as not discoverable until it is read again from
   its server, so a site's Remote list starts short and fills.

## v1.9.1 Birth, 2026-11-29

### Fixed

1. **Who could be invited lists only people with an account here:**
   `GET /socialgraph/:actor_id/invites/candidates/` left in followers from
   the fediverse and Bluesky, whom an invitation cannot reach; they were
   answered "unavailable" when ticked. A `node_type` filter on the graph's
   neighbour queries leaves them out
   ([Permissions](docs/permissions.md#invitations)).

## v1.9.0 Birth, 2026-11-29

### Added

1. **Who could be invited to a group or an event:**
   `GET /socialgraph/:actor_id/invites/candidates/` lists the inviter's
   followers who neither follow it nor have asked to, found by name with
   `?q=`. Whoever has an invitation waiting, or declined lately, is listed
   with that as `standing`, so that a client can show them and not offer
   them ([Permissions](docs/permissions.md#invitations)).
2. **An audio post's waveform:** the worker measures each sound as it
   makes it, and the API sends `audio.peaks`, 100 numbers from 0 to 255,
   for a player to draw ([Videos](docs/videos.md)). A sound posted before
   has none.
3. **A video or audio post is sent with its cover:** video-service signs
   `cover_urls`, as text-service does, so that a cover its author gave an
   audio post (`POST /covers/:id/`) is shown with it.
4. **An audio post's listening card:** one picture, 1200 × 630, its
   cover or its author's profile photo with a play button and its length,
   sent to Bluesky as its card's picture (titled "Listen on <site> ·
   0:20"), to the fediverse as the sound's picture, and given as the page's
   picture everywhere else; `audio.card` in the API
   ([Videos](docs/videos.md#audio-posts)). The video-service image now
   carries ffmpeg and DejaVu Sans to draw it.

### Fixed

1. **An audio post plays on Mastodon:** its file is labelled an M4A in its
   first bytes, where it was labelled as a generic MP4, which Mastodon took
   for a video with no picture and showed as a file of no known kind. For
   what is posted from now on ([Videos](docs/videos.md)).

## v1.8.1 Birth, 2026-11-23

### Added

1. **Search engines, each profile's choice.** A profile that says no has
   its pages, and its posts' pages, sent with `noindex` (a `robots` tag and
   the header `X-Robots-Tag`), which asks search engines not to index them;
   it hides nothing. Off for people who sign up from now on, on for every
   profile already there and for a new group, event or channel:
   `PATCH /people|groups|events|channels/:id/search-engines`. A profile or
   a post from another server is always sent with `noindex`, since its own
   server's page is the one to be found ([Web shell](docs/web-shell.md#search-engines)).
2. **A site's own timeline, as a custom feed:** a feed of everyone may be
   made with `origin` `here` and nothing else to match, everything written
   on the site, newest first. A feed of everything from elsewhere is still
   refused (`too_broad`).
3. **Feeds at readable addresses:** a feed is sent with its `slug`, its
   name as its address reads it, and web-shell describes a public feed of a
   public profile at `/feeds/12-arts-design`, its canonical link, for link
   previews and search engines.
4. **Following and answering from another server's page,** both ways
   (roadmap row 134). WebFinger lists, for everybody on the fediverse here,
   OStatus's `subscribe` and FEP-3b86's `Object` and `Follow`, all at the
   web app's `/authorize_interaction?uri=`; the lookup takes a post's
   address too; and `GET /activitypub/intent` tells a visitor from another
   server where their own server lets them follow or answer something here.

### Changed

1. **A list of photos or videos says which are in their author's media
   library only** (`library_only`), as a single post did already.

### Upgrading

1. **One migration,** `search_engines`: a column on `nodes`, on for every
   profile already there, run by the migration job as any upgrade's are
   ([Upgrading](docs/deploying.md#upgrading)).

## v1.8.0 Birth, 2026-11-22

### Fixed

1. **Reading how the viewer and the profiles on a page stand to each other
   holds one database connection, not up to nine.** Each of the nine
   relations it reads (following either way, blocks, blocked servers,
   mutes, admins, requests, invitations, events open to a host's
   followers) kept its answer open until the last was read, so a busy site
   could run out of connections sooner than it needed to.
2. **A list sends 100 at most, however many are asked for.** Most lists
   read as many as a request said: search, a profile's posts, the Following
   feed, the posts of a hashtag or a location among them, so one request
   could ask the database for every row. Each now holds 100 at most, and
   says so in its `limit`; 20 when none is asked.

### Changed

1. **A service stops gracefully.** Every API service, and the graph, file
   and mail services, told to stop, as Kubernetes tells a pod it moves or
   replaces (`SIGTERM`), takes no new requests and finishes those it is
   answering, for up to 20 seconds, within the 30 Kubernetes gives (Docker
   Compose gives 10 unless `stop_grace_period` says more). They used to end
   at once and drop them. web-shell, which sends the web app's pages, stops
   as it did.

### Upgrading

1. **An app that asks a list for more than 100 gets 100,** and pages for
   the rest with `start`, as `limit` and `pagination.limit` say. Anahita
   Web asks for 100 at most, and needs nothing.

## v1.7.0 Birth, 2026-11-22

### Fixed

1. **Joining by invitation signs in with a session that can be ended.**
   Somebody who accepted an invitation was signed in with a session that was
   never recorded against them, so a password reset or their account's
   deletion left it working until it expired. It is now the same session a
   sign-in makes.
2. **An empty secure-cookie key is reported once,** as missing, not also as
   the wrong size.
3. **A reply shows on the page of a hashtag or a location it carries,** to
   whoever can see the post at the top of its thread, as the docs say. The
   page judged a reply by its own audience, which a reply does not have, and
   left every one out.
4. **An audio post shown in an article or a topic is cited,** as every other
   kind of post is: the address of one on a line of its own was shown by
   the web app and not counted as a citation.
5. **A post sent to the fediverse always leads to the page of its kind.**
   A video or audio post whose file was not ready, or a photo post whose
   pictures could not be read, could lead to `/notes/12`.

### Changed

1. **graph-grpc-service no longer logs every request it is sent, nor the SQL
   of every list.** Each request was written out whole, a new post's words
   among them; errors are still logged where they happen.
2. **Quicker feeds, posts and likes:** a feed's quoted posts read in one call,
   an event list's hosts in one, a post's page asking for the viewer's
   relations once, a like reading its post again alone, a feed's defaults
   read once, a post's hashtags found without compiling their pattern each
   time, notifications nobody may read removed in one go, and email
   templates parsed once.
3. **The Following feed is not counted.** Counting it read the whole feed
   on every page, every access rule on every post: half a second a page on
   a copy of banu.io, against a fiftieth of a second for the page itself.
   `GET /feeds/leaders/` now answers with `pagination.has_more`, and a
   `total` of 0; the web app reads `has_more`
   ([API](docs/api.md#lists)).
4. **Seven indexes that were twins of others are dropped** from `nodes` and
   `edges` (migration `20261122000025`): each was on the same column as the
   primary key or another index. Nothing read slower without them on
   a copy of banu.io, and every post written has fewer indexes to update.
5. **A post goes out to the fediverse quicker.** It is made once and
   queued for every server in one go, not once for each (a thousand
   servers: 0.09 seconds, against 2.6); whoever it is sent for is read
   once a minute, not for each server; and the people it names and those
   tagged in it are read together.
6. **A post from the fediverse is answered at once, and given its link's
   card after,** as its pictures are: reading the page could keep the
   server that sent it waiting up to six seconds.
7. **A post's settings are answered alike for every kind of post:** who
   may see it, reply to it and quote it, its content warning and its pin,
   by the one handler that text, photo and video posts each kept a copy
   of. A content warning asked of a reply somebody may not change is
   answered as its thread decides, as a note's was, and a deleted reply's
   with `410`.

### Removed

1. **The `entity.auth-service.user.signup.v1` event,** published when
   somebody joined by invitation and heard by nothing. The administrators
   are still emailed.

### Upgrading

1. **An app that reads the Following feed's total** (`GET /feeds/leaders/`)
   reads `pagination.has_more` instead: the total is 0 now. Anahita Web
   reads `has_more` from its next release, and before it takes a full page
   to mean there is more, so it pages as before.
2. Migration `20261122000025` drops seven indexes from `nodes` and
   `edges`, run by the migration job as any other; on a large site it
   takes a moment, and nothing is locked for long.

## v1.6.1 Birth, 2026-11-21

### Fixed

1. **Events kept being sent after RabbitMQ restarts.** A service that sends
   events (graph-grpc-service, feed-service, like-service, actor-service and
   auth-service) connected once and never again: when RabbitMQ restarted
   after it, as it can when a site is upgraded, every event it sent was lost
   without a word, and new posts did not reach Bluesky, notifications or
   search. It now connects again on the next event, and logs any event it
   could not send.
2. **A post the bus lost still reaches Bluesky.** A post written to
   Bluesky when its making is heard is now also found, within a few
   minutes, when the word of it never came, as the fediverse has done.
3. **A long post from a channel's feed keeps its link's card on Bluesky.**
   Cut to fit, it carried a card of itself on this site; it now carries the
   card of the item it links to, with its picture.

## v1.6.0 Birth, 2026-11-21

### Removed

1. **`CORNER_RADIUS`,** with NodeInfo's `cornerRadius`. How round the
   corners are is the web app's to say, not the server's: anahita-web's
   `REACT_APP_CORNER_RADIUS` and `REACT_APP_CORNER_RADIUS_MOBILE` set it
   when the app is built.

### Upgrading

1. A site that set `CORNER_RADIUS` sets `REACT_APP_CORNER_RADIUS` in its
   web app's build instead (anahita-web's `docs/configuration.md`), and
   may take `CORNER_RADIUS` out of `config.env`: nothing reads it now.

## v1.5.0 Birth, 2026-11-21

### Added

1. **Rounder or squarer corners.** `CORNER_RADIUS` sets how round the web
   app's corners are, for everybody who has not chosen their own, by
   Material UI's names: `none`, `sm` (4 pixels), `md` (8), `lg` (16) or `xl`
   (24). Unset, it is `sm`, as before. It is published through NodeInfo, in
   pixels, so a change is a restart.

### Changed

1. **Valkey in place of Redis,** for sessions and rate limits: the `valkey`
   component (`valkey/valkey:9.2-alpine`) in place of `redis`, and in
   docker-compose. Redis 8 is no longer open source alone; Valkey is BSD.
   The settings are `VALKEY_ADDR`, `VALKEY_PASSWORD`, `VALKEY_DB` and
   `VALKEY_TLS`; the old `REDIS_*` names are read for this release, with a
   line in the log. A managed Redis still works.

### Upgrading

1. **Everybody signs in once:** sessions are in the new Valkey, which starts
   empty.
2. In `secrets.env`, rename `REDIS_PASSWORD` to `VALKEY_PASSWORD`, and in
   `config.env` any `REDIS_ADDR` or `REDIS_TLS` to `VALKEY_ADDR` or
   `VALKEY_TLS`. An overlay of your own that names `components/redis` names
   `components/valkey` now.
3. After applying, remove the old Redis, which `kubectl apply` leaves:
   `kubectl -n anahita delete statefulset/redis service/redis pvc/data-redis-0`
   ([Database, Valkey and RabbitMQ](docs/deploying.md#database-valkey-and-rabbitmq)).
   With docker-compose, `docker compose up -d --remove-orphans`; `db-data/redis`
   may then be deleted.

### Fixed

1. **A new profile or cover photo reaches the fediverse.** Mastodon kept
   showing the old one: it downloads a picture again only when its address
   changes, and the address was the same every time. The address now names
   the picture. A connected Bluesky account's profile stays the person's own,
   as before.

## v1.4.1 Birth, 2026-11-19

### Changed

1. **A quote stays on the network of the post it quotes.** Consent to be
   quoted on Mastodon is not consent to be carried to Bluesky, nor the other
   way round. A quote of a post from the fediverse goes to the fediverse
   alone, and one of a post from Bluesky to Bluesky alone; a quote of a post
   here goes to the networks that post is on. A quote is always shown here.
   No line or card of a quoted post goes anywhere else.
2. **On the fediverse, a quote waits for its author's yes.** Quoting a post
   from Mastodon asks its author first, and the quote goes out only when they
   say yes. When they say no, nothing goes out, and their post is taken out
   of the quote here, which keeps your words.
3. **Quote is offered only where its author lets you.** A post from the
   fediverse says who may quote it (`canQuote`), and a post from Bluesky
   whether it may be quoted at all (its postgate); both are read and followed
   when they change. A post from the fediverse that says nothing cannot be
   quoted, as on Mastodon: posts kept before this release say nothing until
   they are changed there.

## v1.4.0 Birth, 2026-11-18

### Added

1. **What you liked.** `GET /feeds/actor/<your id>/?filter=liked` lists the
   posts you liked, the latest liked first, for you alone: nobody else is
   sent it, the site's administrators included. It is the Likes tab on your
   own profile in Anahita Web.
2. **An example of a site on EKS,** with RDS, ElastiCache, S3 and SES:
   [Deploying on EKS](docs/deploying-eks.md), and `k8s/eks/` for eksctl,
   the default disk and Traefik. An example to adapt, not run on EKS; no
   Helm.

### Changed

1. **Your own reposts are no longer in your Following feed.** A repost is
   for others to see; yours are on your profile, under Reposts. Your own
   posts, and what the profiles you follow repost, stay in it.
2. **The `aws` overlay goes through Traefik,** as the `k3s` one does, in
   place of ingress-nginx, retired in March 2026. A site on it installs
   Traefik (`k8s/eks/traefik.yml`) and applies again.

### Upgrading

1. **A site built on the `aws` overlay** is reached through Traefik now,
   not ingress-nginx, and its certificates come through Traefik's Ingress
   class. Before applying the new release:
   1. Install Traefik once: `kubectl apply -f k8s/eks/traefik.yml`, from
      this release's checkout ([Deploying on EKS](docs/deploying-eks.md#traefik-and-cert-manager)).
   2. Point `api.` and `auth.` of your domain at the new load balancer
      Traefik's Service makes.
   3. Apply your overlay; then remove ingress-nginx and its load balancer.

   A site on the `k3s` overlay, or on the `traefik` component, as the
   recipes are, has nothing to do.
2. **No migrations.**

## v1.3.8 Birth, 2026-11-17

### Fixed

1. **A thread's first part on its author's Bluesky profile.** Every part
   said it was written in the same second, and Bluesky lists only one post
   of the same moment, the last: the first part was in neither the Posts
   tab nor the Replies tab. Each post now carries its own millisecond.

## v1.3.7 Birth, 2026-11-17

### Fixed

1. **Deleting a thread takes back every part of it,** on Bluesky and the
   fediverse, not its first note alone: the later parts stayed there as
   replies to a post that was gone. Each note of a deleted thread is now
   said to be gone, one event for each, and the fediverse's sweep takes
   back a note deleted with its thread, which it failed to read before.

## v1.3.6 Birth, 2026-11-16

### Fixed

1. **The card of a quoted post on Bluesky** (roadmap row 156), when the
   quoted post is not on Bluesky: its title in plain words, not its
   Markdown; whose it is, by name and handle, not the host alone; and its
   first picture, a post from the fediverse's too. A link whose words are
   only its address is shown short in what goes to Bluesky, as an address
   alone is.

## v1.3.5 Birth, 2026-11-16

### Fixed

1. **A browser that opens a profile's or a post's ActivityPub address
   lands on its page,** as on Mastodon, not on its JSON: `/ap/users/<uuid>`
   and `/ap/notes/<uuid>` send a request for `text/html` on to the page in
   the web app, the actor's or the note's `url`. Software that links to a
   profile by its address, as Bonfire does, leads to the profile. Servers
   asking for ActivityPub get the JSON as before
   ([Federation](docs/federation.md#what-other-servers-are-told)).

## v1.3.4 Birth, 2026-11-16

### Added

1. **Each reader chooses what they see of content warnings** (roadmap row
   122, phase 2): Show, Warn or Hide for each kind, read and changed at
   `GET` and `PATCH /people/:id/content-preferences`, the person's own
   alone. Every kind starts at Warn
   ([Content warnings](docs/content-warnings.md#what-each-reader-chooses)).
2. **The administrators can give a post a content warning** (roadmap row
   122, phase 4): a report can ask for one ("Should have a content
   warning", `needs_warning`); from the case, which is closed as `warned`,
   or from any post's or reply's menu, through `PATCH /…/:id/warning` by a
   site administrator who did not write it. Its author is told
   (`medium_warned`) and may not take it off
   ([Content warnings](docs/content-warnings.md#a-warning-the-administrators-gave)).
3. **Made with AI, a sixth kind of warning** (roadmap row 122, phase 5):
   `ai`, which readers start at Show; sent to neither network, and hiding
   nothing where a link is pasted. A report can ask for it ("Made with AI,
   not marked", `needs_ai_label`)
   ([Made with AI](docs/content-warnings.md#made-with-ai)).

### Upgrading

1. **One migration,** `content_preferences`: a table for each reader's
   choices, run by the migration job as any upgrade's are
   ([Upgrading](docs/deploying.md#upgrading)).

## v1.3.3 Birth, 2026-11-15

### Added

1. **Quotes on Mastodon are quotes** (roadmap row 156, FEP-044f): a quote
   names the post it quotes, with the stamp that its author let it, and
   Mastodon shows it inside. For a post here, the stamp is this
   installation's, served at `/ap/quotes/:uuid`; for a post elsewhere, its
   author is asked with a `QuoteRequest`, and the quote is sent again with
   their stamp when they accept, or without the quote when they refuse.
   Every post says who may quote it (`interactionPolicy.canQuote`), by its
   quote policy, and somebody elsewhere who asks to quote a post here is
   answered by it.
2. **Quotes from Mastodon are kept as quotes** (roadmap row 156): approved
   by a stamp, or of their own author's post, they show the quoted post
   inside, read and kept here if it was not.

### Upgrading

1. **One migration,** `activitypub_quotes`: two tables, for the quotes
   asked of other servers and the stamps given here, run by the migration
   job as any upgrade's are ([Upgrading](docs/deploying.md#upgrading)).

## v1.3.2 Birth, 2026-11-15

### Fixed

1. **A quote of a post that is on Bluesky is a quote there** (roadmap row
   156): one from Bluesky, or one of ours written there, is embedded as a
   record, Bluesky's own quote, beside the post's own pictures, video or
   card; the "↪" line and card are for a quoted post that is not on
   Bluesky.
2. **A quote's card on Bluesky has the quoted post's picture** (roadmap
   row 156): a photo post's first picture, an article's cover, a video's
   poster, a sound's cover, or the picture of a note's link card. It had
   its words alone.

## v1.3.1 Birth, 2026-11-15

### Fixed

1. **A quote reaches Mastodon and Bluesky as one** (roadmap row 156,
   part 1): a post that quotes ends with "↪" and the quoted post's
   address, its page here when it is public, its own address when it came
   from elsewhere, and no line when nobody signed out may see it. Mastodon
   makes a card of it; on Bluesky the post carries a card of it when it
   carries nothing else. It went out as the note around it alone.

## v1.3.0 Birth, 2026-11-15

### Added

1. **Custom feeds that match any, or all** (roadmap row 149): `match` in a
   feed's definition, `any` or `all`. With `any`, a post from its sources,
   or with one of its hashtags, keywords or locations, or in its area, is
   in; kinds of post and profile, language and origin still narrow, and
   what is excluded is still left out. A definition without it is `all`,
   as every feed was, and `all` is stored as nothing.
2. **Events hosted by a channel** (roadmap row 147, phase 5): `POST
   /events/` takes a channel's id in `host_group_id`, from one of its
   admins, whose admins are carried onto the event as a group's are; `GET
   /channels/:id/events/` lists the events a channel hosts.
3. **A channel's feed, connected in its settings** (roadmap row 147,
   phase 4): `GET`, `PUT` and `DELETE /channels/_connect/feeds/:channel_id`,
   for its admins. A site's domain is proved as before (`POST
   /channels/_connect`, `…/:id/check`), then its feed connected to a
   channel already made: one feed a channel (`has_feed`). Disconnecting
   keeps the notes it brought, and connecting the same feed again posts
   none of them twice.
4. **A channel's admins post as it** (roadmap row 147, phase 3): notes,
   photos, videos and sounds made on a channel are the channel's own, its
   author shown and sent; the admin who wrote each is kept as
   `written_by`, sent only to its admins and the site's administrators,
   as `written_by` on a post or a reply. Articles and topics are offered
   off, for its admins to turn on in its features. Only its admins write
   on it, whatever its features say. A post's `editor` is no longer sent
   for a channel's posts. The notes a feed makes are marked `from_feed` in
   their meta (migration `20261122000022`), and only those keep their
   site's words; what its admins write is theirs to change.
5. **Making a channel without a feed** (roadmap row 147, phase 2): `POST
   /channels/`, by whoever `CHANNELS_FROM` allows, now read by actor-service
   too; a channel has a group's privacy (`/access`, follow requests), who
   sees its follows (`/graph-access`), features, archiving and spam removal.
   A channel that lets people ask is asked to follow.
6. **Whose notifications** (roadmap row 146): what is yours, or a website's
   you look after, tells you of everyone; what you take part in tells you
   of the people you follow. Replying and reposting subscribe you to the
   post; a post's subscribers are told of likes, reposts and replies by
   people they follow; a website's admins are told as its author. Post
   notifications carry `notify_off` while the reader is told of the
   profile; profiles say `is_subscribed_by_viewer` to whoever follows them.
7. **Blocking a server yourself** (roadmap row 152): `GET`, `POST
   /socialgraph/:actor_id/blocked-servers`, `DELETE …/:domain`. Nothing
   from the server, or one under it, is shown to the person; no
   notifications; follows with people there end both ways, their server
   told as for any follow that ends, and new ones are refused. Bluesky is
   refused (`server_on_bluesky`). In the download as `domain_blocks.csv`.
   Migration `20261122000020_person_domain_blocks`.
8. **Who sees a profile's followers and whom it follows** (roadmap row
   151): `PATCH /people|groups|events/:id/graph-access`, an access level or
   none, never wider than the profile; the lists answer 403 to anybody
   else, the counts stay, and recommendations name only those who let the
   viewer see whom they follow. Migration `20261122000019_graph_access`.
9. **Mailpit in the development stack:** every message is caught and read
   at http://localhost:8025, nothing sent anywhere. Point `.env` at it
   (`SMTP_HOST="mailpit"`, `SMTP_PORT="1025"`, no user or password); see
   Getting started, Mail in development.
10. **Removing a follower who is on another server tells their server**
   (roadmap row 150), with a `Reject` of their follow, so that it stops
   delivering one's posts to them. It is not a block, and they may follow
   again.

### Changed

1. **A channel is made first, its feed connected after** (roadmap row 147,
   phase 4): `POST /channels/_connect/:id`, which made a channel of a
   proved feed, is gone, and `suggested_name` and `suggested_alias` with
   it. Make the channel with `POST /channels/`, then connect its feed.
2. **Websites are channels** (roadmap row 147, phase 1: the rename alone;
   nothing else about them changes yet). Migration
   `20261122000021_channels` renames the type to
   `node.actor.actor-service.channel.v1` everywhere it is stored, the
   tables to `channel_feeds` and `channel_feed_items`, and
   `suggest_websites` to `suggest_channels`, and rewrites custom feeds that
   name the kind. What an operator renames:
   - `WEBSITES_FROM` → `CHANNELS_FROM`, `WEBSITE_HOURLY_CAP` →
     `CHANNEL_FEED_HOURLY_CAP`, `WEBSITE_READ_EVERY` →
     `CHANNEL_FEED_READ_EVERY`; the old names are still read for this
     release, and say so in the log (on Kubernetes, rename the ConfigMap's
     keys);
   - `website` → `channel` among actor-service's kinds in `instance.json`,
     still read as channel for this release;
   - a site's own `website.json` beside the defaults → `channel.json`.

   The API's `/websites/…` addresses are `/channels/…`, connecting one
   included (`/channels/_connect`, and WebSub's callbacks at
   `/channels/_websub/…`: a hub given the old address before the upgrade
   is asked again when its lease runs out); NodeInfo's `websitesFrom` is
   `channelsFrom`; the kind is `channel` in custom feeds, recommendations
   and the accounts list. A web app from before this release does not work
   with it.

### Fixed

1. **A channel's post sent to the fediverse once** (roadmap row 147,
   phase 6): one its admins wrote was found twice by the sweep for what
   did not go out, as a channel's note and as a profile's own post.
2. **A new sound posted (`audio_add`)** can be turned off with the other
   posts, under `posts`.
3. **A sensitive post from another server keeps its pictures** (roadmap
   row 122): its warning is read, a Note's `summary` in its author's words
   or "Sensitive", or a Bluesky self-label as its kind, and its pictures,
   video or sound are kept behind it, as a post written here is. They were
   left out before.
4. **Search finds a photo post by the alt text of any of its pictures,**
   the second, third or fourth as well as the first; a whole word there
   counts as one in the post's words.
5. **A photo post with several pictures** found by search, on a hashtag's
   or a location's page, or among liked posts, is answered with all of
   them, as in a feed, not its first picture alone.

### Upgrading

1. **Websites are channels,** and three settings have new names:
   `WEBSITES_FROM` is `CHANNELS_FROM`, `WEBSITE_HOURLY_CAP` is
   `CHANNEL_FEED_HOURLY_CAP` and `WEBSITE_READ_EVERY` is
   `CHANNEL_FEED_READ_EVERY`. With Docker Compose the old names are still
   read for this release. On Kubernetes, rename the keys in your
   `config.env`: the manifests pass only the new ones, and a site that set
   `WEBSITES_FROM` would otherwise fall back to administrators.
   `CHANNELS_FROM` is now read by actor-service too, which makes channels.
2. **In `instance.json`,** `website` among actor-service's kinds becomes
   `channel` (still read for this release), and a site's own
   `website.json` beside the defaults becomes `channel.json`.
3. **The API's `/websites/…` addresses are `/channels/…`,** NodeInfo's
   `websitesFrom` is `channelsFrom`, and the kind is `channel` in custom
   feeds, recommendations and the accounts list. `POST
   /channels/_connect/:id` is gone: a channel is made with `POST
   /channels/`, and its feed connected with `PUT
   /channels/_connect/feeds/:channel_id`. A web app from before this
   release does not work with it: run Anahita Web's next release with it.
4. **Four migrations** run by the migration job, as any upgrade's do
   ([Upgrading](docs/deploying.md#upgrading)): who sees one's follows
   (`graph_access`), servers a person blocked (`person_domain_blocks`), the
   rename to channels (`channels`, which rewrites stored types, two tables
   and custom feeds that name the kind), and a channel's feed notes marked
   as such (`channel_feed_marks`). Take a backup first, as before any
   upgrade.

## v1.2.9 Birth, 2026-11-15

### Fixed

1. **Signed out after a renewal that was cut short:** a request renewing a
   session that was cancelled half way (a client giving up, a proxy's
   timeout) left the old refresh token spent and no new one, and the
   retries were taken for a stolen copy, signing the person out of that
   app on every device. Once begun, a renewal is finished.
2. **"New sign-in" emails for no sign-in:** a browser given new tokens
   because its sign-in session was still alive was emailed as a sign-in
   once half an hour had passed, or its address or browser had changed.
   The email is sent after a sign-in with a password, a code or a passkey,
   and only then.
3. **A token forwarded in its last second:** auth-service took an access
   token as valid through its whole last second, which the services
   refuse. Its expiry is compared to the instant, and `/oauth/validate`
   renews a session's token when it has under a minute left.

## v1.2.8 Birth, 2026-11-15

### Added

1. **Replies without notes:** `reply` is a kind of post in
   `instance.json`, offered where it is listed or where `note` is. A site
   of photos alone lists `{"service": "text-service", "node_types":
   ["reply"]}`: replies under its photos, and no notes of their own
   ([What a site offers](docs/instance-features.md)). Files that list
   `note` keep their replies; nothing to change.

### Fixed

1. **A thread of notes where notes are off** was refused with a 500; it is
   refused with 403 `{"error": "off"}`, as a note is.

## v1.2.7 Birth, 2026-11-09

### Fixed

1. **A profile elsewhere that approves its followers showed + Follow:**
   saving its profile and cover photos wrote its profile again without
   that, so it was kept as open, and following it seemed not to ask. Its
   lock is kept now; a profile already kept is set right the next time it
   is opened, once what was kept is an hour old.

## v1.2.6 Birth, 2026-11-09

### Added

1. **What a site offers** (roadmap row 139, its first part): an optional
   `instance.json` beside the actor feature files says which kinds of
   profile (`group`, `event`, `website`) and of post (`note`, `article`,
   `topic`, `photo`, `video`, `audio`) the site offers. Every profile has
   only those; the services refuse the rest with 403 `{"error": "off"}`,
   and graph-grpc-service will not save one; NodeInfo says what is offered
   in `metadata.offers`; the graph's gRPC service answers `ReadInstance`.
   No file is everything, as before ([What a site offers](docs/instance-features.md)).

## v1.2.5 Birth, 2026-11-09

### Added

1. **Content warnings go out with posts** (roadmap row 122, phase 3, its
   first half): to the fediverse as `sensitive: true`, which blurs a
   post's pictures and shows its words, with the warning as its `summary`
   too for a post of words alone; to Bluesky as the self-label of its kind
   (`porn`, `sexual`, `graphic-media`, `nudity`; Other has none). A
   warning changed later reaches the fediverse as an `Update`. Posts went
   without one before: a warned photo showed plainly on Bluesky and
   Mastodon ([Content warnings](docs/content-warnings.md#on-the-fediverse-and-bluesky)).

## v1.2.4 Birth, 2026-11-09

### Added

1. **Content warnings** (roadmap row 122, phase 1): any post can carry one,
   of five kinds, `adult`, `suggestive`, `graphic`, `nudity` or `other` in
   its author's words; taken as `warning` and `warning_text` when a post or
   a reply is made, changed with `PATCH /…/:id/warning`, and sent with every
   post as `warning`. A link pasted elsewhere shows nothing of such a post,
   and a person's download keeps it ([Content warnings](docs/content-warnings.md)).
   Migration `20261122000017_content_warnings`.
2. **A GIF, a video or a sound in a thread's notes** (roadmap row 143):
   `POST /videos/:owner_id/uploads` takes `thread_after`, the notes after
   it, and `after_upload`, the upload before it in the same thread; the
   worker makes the notes once the file is ready, and a file that fails
   stops the thread there (`thread_stopped`, `thread_notes`). Migration
   `20261122000018_thread_media`.

3. **WebP, HEIC and AVIF photos** (roadmap row 135): taken in everywhere a
   picture is, uploads, profile and cover photos and pictures from other
   servers, and kept as JPEG, or PNG where see-through. HEIC and AVIF are
   read by `heif-convert` (`libheif-tools`), now in the images of
   photo-service, identity-image-service, activitypub-service and
   atproto-service.

### Fixed

1. **A thread's chain in a list** is counted through photo, video and audio
   posts too: a photo in a thread's note ended it.

## v1.2.3 Birth, 2026-11-09

A maintenance release of the services alone, for Anahita Web v1.2.2.

### Added

1. **Two switches for sound:** `AUDIO_UPLOADS`, `off` for no audio posts
   at all, chosen or recorded (on unless said, where videos may be), and
   `AUDIO_RECORDING`, `on` for the web app to offer recording a sound with
   the microphone (off unless said). NodeInfo says both, `audioUploads` and
   `audioRecording`. Recording people, and posting what one has no right
   to, are a site's to allow.

### Fixed

1. **`AUDIO_MAX_BYTES` and `AUDIO_MAX_SECONDS` reach the services,** in
   Kubernetes and docker-compose: they were documented and never passed,
   so the defaults always held.

## v1.2.0 Birth, 2026-11-08

### Added

1. **Videos from other networks played here** (roadmap row 120): a post
   from Bluesky or the fediverse with a video says where it is
   (`media_elsewhere`), and the first time somebody presses play
   (`POST /videos/elsewhere/:id`), video-service's worker copies it here as
   one file, at 720 or smaller, kept as it is when it already plays
   everywhere, and it plays from this site's storage, never from its own
   server. A copy is removed `REMOTE_VIDEO_DAYS` (7) after it was last
   played; `REMOTE_MEDIA_MAX_BYTES` (100 MB) and `REMOTE_MEDIA_MAX_SECONDS`
   (an hour) hold what is copied. A new table, `media_elsewhere`.
2. **Audio posts** (roadmap row 137): a sound is a post of its own kind,
   `node.medium.video-service.audio.v1`, sent through the video uploads and
   made by video-service's worker into one M4A with the cover its file
   carried; up to an hour and 500 MB (`AUDIO_MAX_SECONDS`,
   `AUDIO_MAX_BYTES`), posted where videos may be. `audio` on a post;
   `GET /videos/:owner_id/?type=audio`; an Audio tab on profiles. To the
   fediverse as Mastodon's `Audio`, to Bluesky as a card leading here. A new
   column, `video_uploads.kind`.

3. **Pictures in a thread's notes** (roadmap row 143, phase 1): each part
   of `POST /notes/:owner_id/thread` and `POST /notes/:id/replies/thread`
   may have `uploads`, as a photo post's, and is then a photo post in the
   thread, its pictures checked by the same rules (`anahita-libs/photos`,
   moved from photo-service) and set in the thread's own transaction, so a
   thread is still all or none. The first part's are uploaded for the
   profile it is on and take `allow_download`; the rest are the writer's.

### Changed

1. **Short posts of 500 characters** (roadmap row 144): a note, a reply, a
   thread's note, and a photo's, video's or sound's words hold 500, as on
   Mastodon and Threads, when written and when edited (`post_length`, from
   `anahita-libs/posts`); a link counts as 23 however long, a Markdown link
   as its words. Articles, topics and an event's details keep 8,000.
   NodeInfo says it: `postMaxLength`, `postLinkLength`. To Bluesky, a link
   standing alone is shown short, at most 23 characters, with the whole
   address beside it. Posts already longer stay as they are; an edit is
   held to 500.

### Fixed

1. **The nightly file sweep keeps the copies of videos from other
   networks** (row 120): it read only video posts' files, and would have
   taken the copies for files nothing names.

2. **A post from Bluesky with more than four pictures keeps them.**
   Bluesky sends them as a gallery (`app.bsky.embed.gallery`), which was
   not read, so such a post was kept as words alone. Posts kept before
   this stay so.

### Upgrading

1. **A short post holds 500 characters** (roadmap row 144). A note, a
   reply, a thread's note, or a photo's, video's or sound's words longer
   than that, a link counted as 23, is refused with `400`, when written and
   when edited; it was 8,000. An app or a service of your own that posts
   longer ones has to split them into a thread, or post an article.
   NodeInfo says the limit, `postMaxLength`. Posts already longer stay as
   they are.
2. **Two migrations,** `media_elsewhere` and the `kind` of a video upload,
   run by the migration job as any upgrade's do
   ([Upgrading](docs/deploying.md#upgrading)).
3. **Audio is posted as videos are,** straight to the bucket, so it needs
   the bucket's CORS rule that lets the web app `PUT` there
   ([Videos](docs/videos.md#storage)); a site that takes videos has it
   already.

## v1.1.0 Birth, 2026-11-08

### Added

1. **The cluster's own MySQL, RabbitMQ and Garage accounts** are in
   `docs/configuration.md`: `MYSQL_*`, `RABBITMQ_*`, `GARAGE_RPC_SECRET` and
   `GARAGE_ADMIN_TOKEN`, who reads each and how to make it.

2. **Mutes, their API** (anahita-web row 133):
   `GET /socialgraph/:actor_id/mutes/`, and `POST` and
   `DELETE /socialgraph/:target_id/mutes/:source_id`, with
   `hide_notifications` and `for` (`day`, `week`, `month`, or until
   unmuted). A person's own alone; nobody is told. Profiles say
   `is_muted_by_viewer`, `mute_ends_at` and `mute_hides_notifications`.
   While a mute lasts, what the muted person wrote, reposted or had
   reposted, and what is on their profile, is left out of the muter's
   Following feed, custom feeds, a hashtag's and a location's posts and
   search, and their replies and what is under them out of threads; they
   are not suggested. Their own profile, opened, is whole. With
   `hide_notifications`, what they do tells the muter nothing while the
   mute lasts. The download has `data/muted.json` and a Muted section; the
   sweeper deletes mutes that have ended.
3. **A download says where to find each one again** (roadmap row 124):
   every person and post in `following.json`, `blocked.json`,
   `muted.json` and `saved.json` has its `address` (`ana@example.org`) and
   its ActivityPub `uri`, and a mute how it was made; `profile.json` says
   `format: 2`. A new folder, `mastodon/`, holds Mastodon's own four files,
   which Mastodon, Misskey, GoToSocial and others import.
   `import-export-worker` reads `DOMAIN_NAME`, `PUBLIC_DOMAIN` and
   `PUBLIC_API_URL`, as activitypub-service does.
4. **activitypub-service and atproto-service answer the other services**
   on port 8443, which the gateway never routes, guarded by the gRPC
   certificates: find somebody, or a post, on another server and keep it,
   for imports to come (roadmap row 124; `anahita-libs/servicecalls`).
5. **Imports** (roadmap row 124): `POST /imports` reads another Anahita's
   download or a CSV of Mastodon's or Misskey's, and keeps who to follow,
   block and mute and what to save; `POST /imports/:id/start` sets it going
   with the kinds chosen, and `import-export-worker` does each line as the
   person would, a line a second; `GET /imports/:id/failed` lists what
   could not be done, and why. At most 20,000 lines and 20 MB; the gateway
   takes 21 MB on `/imports`. Two tables, `data_imports` and
   `data_import_lines` ([Bring your lists in](docs/imports.md)).

6. **Following somebody who moved** (roadmap row 124, part 2): a `Move`
   from somebody on another server, to an account that names them in its
   `alsoKnownAs`, has whoever follows them here follow the new account (or
   ask to), and stop following the old; blocks and mutes carry over too.
   Each follower is told (`actor_moved`, `actor_moved_asked`); the old
   profile points to the new (`edge.actor.moved.v1`, `moved_to` on the
   profile). The sweep moves any follow left behind.

7. **Moving one's own account** (roadmap row 124, part 3), in and out, as
   Mastodon's people do. In: `PUT /activitypub/aliases` names the old
   accounts this one also is (`alsoKnownAs`), and their `Move` here is
   heeded. Out: `POST /activitypub/move`, after step-up, to an account that
   names this one; its description says `movedTo`, its followers' servers
   are sent a `Move`, its followers here follow the new account, and its
   tokens are minted without `media:write`, `likes:write`,
   `socialgraph:write` and `taxonomy:write`. `DELETE /activitypub/move`
   comes back. Three columns in `activitypub_accounts`: `also_known_as`,
   `moved_to`, `moved_at`.
8. **A video from Bluesky shows its poster:** the still picture Bluesky
   makes of it is kept as the post's picture, with the video's alt text,
   so the post says what it is, and the web app leads from it to the
   video there. Posts kept before keep their line alone.

### Changed

1. **The overlays pull Anahita's images from GitHub's registry,**
   `ghcr.io/anahitasocial/<image>`, the gateway as `gateway`, in `k3s`,
   `aws` and `generic`; before, they named `anahita/<image>`, which no
   public registry serves. A site that already sets `newName` changes
   nothing.
2. **export-service is import-export-service,** and export-worker
   import-export-worker, for imports to come (roadmap row 124): the module,
   the images, the Kubernetes names and the gateway's upstream. `/exports`,
   the tables and `EXPORT_*` settings are as they were, and archives are
   still stored under `assets/v1/export-service/`.

### Fixed

1. **A person's own list of whom they blocked showed nobody:**
   `GET /socialgraph/:actor_id/blocks/` answered with nobody, as the gate
   that hides people blocked either way was applied to the list of them.
   The list is now gated only by who may read it (anahita-web row 133).
2. **An empty list of profiles is `[]`, not `null`,** in every answer that
   lists them.

### Upgrading

1. **Two images have new names.** In your overlay's `images:`, the lines
   for `anahita/export-service` and `anahita/export-worker` become
   `anahita/import-export-service`, `newName:
   ghcr.io/anahitasocial/import-export-service`, and
   `anahita/import-export-worker`, `newName:
   ghcr.io/anahitasocial/import-export-worker`, in the same change that
   moves `ref=` to this release. The old Deployments and Service,
   `export-service` and `export-worker`, are left behind by
   `kubectl apply`; delete them once the new ones run.
2. **Two certificates are new,** `anahita-grpc-activitypub` and
   `anahita-grpc-atproto`, in `k8s/base/grpc-tls.yml`; cert-manager makes
   them when the release is applied, and the two services wait for them.
   In docker-compose, `make up` makes the development certificate again,
   as it now names both.

## v1.0.19 Birth, 2026-11-07

### Added

1. **Asking to follow somebody elsewhere who approves their followers**
   (anahita-web row 130): their `manuallyApprovesFollowers` is kept on their
   profile as `allow_follow_request`; following them is a request, sent as
   a `Follow`, made a follow by their `Accept` through the graph's own
   accept, and taken away by their `Reject`; taking it back sends an
   `Undo`; the sweep asks again about a request whose news the bus lost.
   `POST /activitypub/people/:id/refresh` reads somebody elsewhere again
   when what was kept of them is more than an hour old, asked by the web app
   when their profile is opened.
   Profiles say `is_follow_requested_by_viewer`
   ([Federation](docs/federation.md#following-somebody-on-another-server)).

### Changed

1. **Following somebody elsewhere who approves their followers is refused;**
   they are asked instead.
2. **Migration `20261122000012`:** each profile from the fediverse takes
   `allow_follow_request` from what its server last said, and a follow sent
   to one that approves its followers, still waiting for an answer, becomes
   a request; their counts are made again.

## v1.0.18 Birth, 2026-11-07

### Added

1. **Whose feeds, in `GET /feeds/discover`** (anahita-web row 125):
   `whose=everyone`, `following` or `mine`, for somebody signed in, the web
   app's Feeds page's list ([Discover](docs/feeds.md#discover)); without
   it, as before.
2. **`owned_by_followed` in the graph's node list:** only what is owned by
   somebody the viewer follows.
3. **A thread in a list** (anahita-web row 126): in the home feed, a
   profile's and a custom feed, a note that opens a chain of its writer's
   replies carries `thread`, how many notes it has, and `thread_next`, the
   second note.

### Removed

1. **The gRPC methods' names before v1.0.17:** `ListQuotes`, `ListSaved`,
   `ListCitedBy`, `ListAuthored` and the event service's `List`, served
   beside their BREAD names for v1.0.17. A service of one's own calls
   `Browse…`.

## v1.0.17 Birth, 2026-11-07

### Upgrading

1. **Everybody signed in signs in once more.** What a session holds is now
   sealed with AES-GCM; a session sealed before is no longer read, and is
   taken as none, not an error.
2. **The file sweep starts as a dry run.** The new `file-sweeper` CronJob
   counts, each night, the stored files no row names any more, and removes
   nothing until `FILE_SWEEP=on` is in `anahita-config`. Read its log first.
3. **A service of your own calling graph-grpc-service** should call the new
   names: `BrowseQuotes`, `BrowseSaved`, `BrowseCitedBy`, `BrowseAuthored`,
   and the event service's `Browse`. The old names, `List…` and `List`, are
   served in this release and removed in the next.

### Added

1. **The file sweep** (roadmap row 106): `sweeper -files-only`, once a night
   as the `file-sweeper` CronJob, removes stored avatars, covers, photos and
   video files that no row names, a day old, kept unless it is sure; a dry
   run until `FILE_SWEEP=on`, at most 5,000 a night, counted by folder in
   its log ([The file sweep](docs/account-lifecycle.md#the-file-sweep)).
2. **`Browse` in file-grpc-service:** what is stored under a folder of
   `assets/v1/`, a page at a time, and nothing outside it.

### Changed

1. **Sessions sealed with AES-GCM** (row 119), in a cookie and in Redis, where
   AES-CFB hid them and noticed nothing: one that was changed is refused and
   taken as no session.
2. **A token must say when it runs out:** one without `exp` is refused by
   the gateway and by auth-service. Every token auth-service makes has one.
3. **BREAD names** in the code (row 127): thirty functions named `List`,
   `Remove` or `Update` are `Browse`, `Delete` and `Edit`, five of them gRPC
   methods, served under both names for this release.
4. **The API reference** has a section for what every profile has, and one
   for each kind: people, groups, events and websites.

### Docs

New: [Features](docs/features.md), by FediDB's 128 questions; profiles,
people, groups and events, and what each node is. Planned: content
warnings, direct messages, moving, threads that read as threads.
