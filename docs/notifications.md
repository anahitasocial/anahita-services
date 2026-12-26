# Notifications

Stays on this server.

What people are told, in the app, about what others do: who is told what,
who never is, how a notification goes when what it tells of goes, and how
they are delivered. The plan they follow is
[plans/done/notifications.md](plans/done/notifications.md) (roadmap rows 96 and 97).

## No email

**Notifications are never emailed.** They are in the app only, under the
bell. The only emails Anahita sends are auth-service's, each about one thing
that happened: codes, password resets and security alerts; invitations;
signup requests and answers; a group or an account scheduled for deletion.

A test keeps it so: `anahita-libs/data/services/mail_senders_test.go` fails
if any service but auth-service and mail-grpc-service uses the mail client.

## What a notification is

A row in `notifications`, one for each person told, written by
notification-service when it hears an event on the bus (`anahita_events`).

| Column | Holds |
| --- | --- |
| `type` | What it tells of: the kinds below |
| `recipient_id` | Who is told |
| `subject_id` | Who did it |
| `object_id` | What it was done to or with: a post, for most kinds |
| `target_id` | Where: the profile it belongs to |
| `comment_id` | What holds what was done, when that is not the object: a reply, or a repost |
| `read_at` | When the recipient read it: NULL while it is unread |

Nothing is copied into a row: the list fills the nodes in when it is read,
so a notification always shows a post as it is now.

**One row for one thing.** The unique key `one_of_each` (recipient, type,
subject, object, target and `comment_id`) keeps a repeated event from
making a second row. Telling somebody the same thing again moves the row to
the top of their list, unread: an event moved twice says so once.

## Who tells you what

**What is yours, or your channel's, tells you of everyone. What you take
part in tells you of the people you follow, and of whoever answers you**
(roadmap row 146).

| The post | You are told of | Unless |
| --- | --- | --- |
| Yours, a post or a reply | Everyone who likes, reposts, quotes or answers it | You turn that kind off in Settings › Notifications |
| A channel's you look after | Everyone, as if it were yours | You turn that kind off |
| Somebody else's that you replied to, reposted, or chose Follow post on | The people you follow who like, repost or reply to it, and whoever answers you | You choose Unfollow post, or turn the kind off |
| A new post from a profile you follow | Each one, from the day you follow it | You choose Turn off on its notification, or Turn off notifications in Following's menu on the profile |

Liking a post subscribes you to nothing: people like a lot, and would be
told of a lot. Replying and reposting subscribe you to the post at the top
of the thread; deleting the reply or the repost does not unsubscribe you,
Unfollow post does.

## The kinds

| `type` | Told when | Who is told |
| --- | --- | --- |
| `note_add`, `article_add`, `photo_add`, `topic_add`, `video_add`, `audio_add`, `collection_add`, `timeline_add` | A profile posts | Its subscribers who may see the post |
| `reply_add` | A reply is made | The author of the post at the top of the thread and of what it answers, whoever answered; the post's subscribers who follow whoever answered; each when they may see the thread and the reply |
| `quote_add` | A note quotes a post | The quoted post's author, when they may see the note |
| `collection_item_add` | A post is put in a collection or a timeline, by curation-service's `edge.item.curation.added.v1`; taken back when it is taken out | The post's author, or a channel's admins, when they may see the collection; not whoever put it in |
| `collection_item_request` | A follower asks to put a post in a collection or a timeline, and it waits for approval, by curation-service's `edge.item-request.curation.added.v1` | The person the collection is on, or the admins of its group, event or channel ([Collections](collections.md)) |
| `repost_add` | A post is reposted | Its author, and its subscribers who follow whoever reposted |
| `voteup` | A post is liked | Its author, and its subscribers who follow whoever liked |

For a channel's post or reply, its author is each of its admins, who
write as it. Somebody whose post came from another server is told by
their own server, never here.
| `actor_mention`, `actor_mention_reply` | A post or a reply names a person | The person, when they may see it ([Permissions](permissions.md)) |
| `profile_mention`, `profile_mention_reply` | A post or a reply names a channel, a group or an event (roadmap row 199) | Its admins, an event's hosts, each when they may see it; never the author |
| `actor_tag_request` | A person is tagged in a photo or a video, and the tag waits for them | The person, when they may see the post ([Permissions](permissions.md#people-in-pictures-and-videos)) |
| `actor_tag` | A person is tagged at once, as they chose | The person, likewise |
| `actor_tag_accept` | A person approves being tagged; its subject is them | The post's author |
| `actor_follow` | A profile is followed; not a follow marked `quiet`, one of the followers brought in at once from Bluesky (`import-followers`, [Federation](federation.md)) | The person, or a group's or an event's administrators |
| `actor_follow_request`, `actor_follow_request_accept` | Somebody asks to follow, and is let | The person or the administrators; then the one who asked |
| `actor_follow_request_decline` | A profile on another server says no to a follow or a request from here, before it ever said yes ([Federation](federation.md#following-somebody-on-another-server)); its subject is the profile | The one who followed or asked |
| `actor_moved`, `actor_moved_asked` | Somebody followed from here, on another server, moved their account, and the follower follows the new one now, or has asked to; its subject is the old profile, its target the new ([Federation](federation.md#somebody-who-moved)) | Each follower |
| `actor_invite`, `actor_invite_accept` | Somebody is invited to follow, and accepts | The one invited; then the one who invited |
| `admin_add` | Somebody becomes an administrator of a profile | Its other administrators |
| `event_rsvp` | Somebody answers an event | Its administrators |
| `event_changed`, `event_cancelled`, `event_reminder` | An event moves, is called off, or is near | Each person who answered it |
| `moderated` | The server's administrators decided something that can be appealed: a post deleted or given a content warning, a profile turned off, deleted or archived, by graph-grpc-service's `moderation.decided.v1` ([Moderation log](moderation-log.md#who-is-told)). Its object is the entry in the log, of type `moderation-log`, and the list adds `decision`: its `action`, `target_type`, `target_id`, `target_name`, `reason`, `rule` and `created_at`, and once it is appealed `appeal`, `open`, `accepted` or `rejected`, with the administrator's `appeal_note`. Subject and target are the profile it is about; the administrator is not named | The person, or a group's, an event's or a channel's admins, here; not the administrator who decided |
| `appeal_answered` | An administrator answered an appeal of a decision, by abuse-report-service's `moderation.appeal.answered.v1` ([Appeals](appeals.md)). Its object and `decision` are those of `moderated`, the decision's, with the answer in `appeal` and `appeal_note`. Subject and target are the profile the decision is about; the administrator is not named | Whoever appealed, here; not the administrator who answered |
| `removed_by_group` | A group's admins, or an event's hosts, removed a post or a reply its reader wrote in it, by graph-grpc-service's `moderation.group.removed.v1`; or a group on another server did, its moderator's reason read from the `Delete`'s `summary`. Not the server's decision, so neither logged nor appealed ([Moderation log](moderation-log.md)). Its object is the removal, of type `group-removal`, kept in `group_removals`, and the list adds `removal`: the post's opening words (`target_name`), the `reason` when a group elsewhere gave one, and `created_at`. Subject and target are the group or the event | The post's author, a person here; not the admin who removed it |
| `medium_warned` | The server's administrators gave a post a content warning ([Content warnings](content-warnings.md#a-warning-the-administrators-gave)), when it was not logged: given by one who is an admin of the group the post is in. Logged, it is `moderated`. Its subject is the author, not the administrator | The post's author, a person here |
| `domain_lapsed` | A profile's verified domain lapsed, its record gone a week ([Profiles](profiles.md#its-domain)); its subject is the profile | The person, or a group's or channel's admins |
| `chat_mention` | Somebody mentioned its reader with @ in a chat of several, by message-service's `message.chat.mentioned.v1` ([Messages](messages.md#mentions)). Who, and in which chat, never the words, which stay sealed. Its object is the chat, of type `chat`, kept in message-service; its subject who wrote. Read once the reader reads the chat further (`message.chat.read.v1`); gone when they leave it or are taken out (`message.chat.left.v1`) | The person mentioned, in the chat; not who wrote |
| `bluesky_followers_imported`, `bluesky_follows_imported` | An import from Bluesky ended: the account's followers there follow here, or the accounts it follows there are followed here, by atproto-service's `bluesky.followers.imported.v1` and `bluesky.follows.imported.v1` ([Federation](federation.md)); subject and target are the profile | Whoever asked for it: the person, or the channel's admin who did |

**Subscribers.** Following a profile, or becoming one of its
administrators, subscribes to it; each is a reason to stay subscribed, and
the subscription ends with the last of them. Following somebody on another
server, or being followed from one, makes none. The subscription to a
profile can be ended while the follow stays (Turn off), and made again
(`DELETE` and `POST /notifications/subscriptions`); following it again
makes it again. A post is subscribed to by replying to it, reposting it,
or Follow post in its menu, and its subscribers are told of what the
people they follow do there. What people read says follow; the code says
subscription.

## Only what its reader may see

Nobody is told of a post they may not see, and nobody is shown one:

1. **When a notification is made,** each recipient is asked about, as a
   registered member, with `permissions.CanReadEach`: the post, and the
   reply that holds what was done. A post for a profile's followers is told
   to its followers, not to everybody subscribed; one for its
   administrators, to its administrators. Asked as a member, an
   administrator is told what they would be as one.
2. **When the list is read,** the viewer is asked about every post and
   reply in it at once. A notification about one they may no longer see (it
   was made private, they left its audience, or it is gone) is left out and
   deleted, so that the unread count says what the list does. When the
   question cannot be answered, the list is empty rather than unchecked.
3. **A block** ends the follows and the subscriptions between the two,
   both ways, and what each was told of the other goes, with what a group's
   or an event's administrators were told of the one it blocked.

The rule is the same one every post is read by, `permissions.CanRead`, asked
by id through the graph's `FilterVisible`. A test keeps the two in step:
`graph-grpc-service/data/repositories/visibility_agreement_integration_test.go`.

## Who is never told

1. **Anybody, of an edit.** Changing a post tells nobody (the user,
   2026-10-19); a name an edit adds is a mention, and told as one.
2. **Whoever did it**, of their own doing.
3. **A profile on another server,** of a like, a repost, a reply, a quote, a
   mention or a follow: its own server is told, by federation.
4. **Of a draft.** Nothing is said of a post until it is published.
5. **Somebody who muted whoever did it,** with "Hide their notifications"
   ticked, while the mute lasts ([Permissions](permissions.md#mutes)).
   Nothing is kept to be told when the mute ends.
6. **Of the notes after the first of a thread written in one go**
   (`POST /notes/…/thread`): whoever is told of the thread is told of its
   first note, once (`part` in the event; roadmap row 101). A name mentioned
   in any of its notes is still told, as a mention.

## When what it tells of goes

A notification that leads nowhere is noise, so it goes with what it tells
of, for everybody who was told, whoever's hand removed it:

| What goes | What goes with it |
| --- | --- |
| A post or a reply | Every notification naming it as object, `comment_id` or target: its likes, reposts, quotes, mentions, and the replies under it |
| A repost, taken back | Its `repost_add`, found by the repost's id in `comment_id` |
| A like, taken back | Its `voteup` |
| A name, taken out of a post in an edit | Its `actor_mention` or `profile_mention`, from everybody told (actor-service says so, `edge.mention.*.deleted.v1`) |
| A tag, taken off by the person or the author | Its `actor_tag_request`, `actor_tag` and `actor_tag_accept` (`edge.tag.*.deleted.v1`) |
| A post, taken out of a collection by anybody | Its `collection_item_add` (`edge.item.curation.deleted.v1`); deleting the collection takes it as any post's does |
| A post waiting to go in a collection, approved, declined or withdrawn | Its `collection_item_request`, from everybody it went to (`edge.item-request.curation.deleted.v1`) |
| A follow | Its `actor_follow`, and the subscription unless they administer the profile |
| An administrator | Their `admin_add`, and the subscription unless they follow the profile |
| A note from another server, taken back there | Everything about it |
| An account, purged | Everything to, by or about it (graph-grpc-service's purge) |
| A block | What the two were told of each other |

Taking one of these back tells nobody.

## Choosing what one is told about

Everybody is told about everything to begin with. A person turns kinds of
thing off, and on again, in the Notifications section of their settings
(`GET` and `PATCH /notifications/settings`); a notification of a kind turned
off is not made at all. Each off is a row in `notifications_off`; on is
none. `moderated`, `appeal_answered`, `medium_warned`, `domain_lapsed`, `bluesky_followers_imported` and `bluesky_follows_imported` are in no kind of thing: they cannot be turned off. A purge takes them with the person.

| Kind of thing (`topic`) | Notifications |
| --- | --- |
| `likes` | `voteup` |
| `reposts` | `repost_add`, `quote_add`, `collection_item_add`, `collection_item_request` |
| `replies` | `reply_add` |
| `mentions` | `actor_mention`, `actor_mention_reply`, `profile_mention`, `profile_mention_reply`, `actor_tag_request`, `actor_tag`, `actor_tag_accept` |
| `follows` | `actor_follow`, `actor_follow_request`, `actor_follow_request_accept`, `actor_follow_request_decline`, `actor_moved`, `actor_moved_asked` |
| `posts` | `note_add`, `article_add`, `photo_add`, `topic_add`, `video_add`, `audio_add`, `collection_add`, `timeline_add` |
| `events` | `event_rsvp`, `event_changed`, `event_cancelled`, `event_reminder` |
| `invitations` | `actor_invite`, `actor_invite_accept`, `admin_add` |
| `removals` | `removed_by_group` |
| `chats` | `chat_mention` |

## Several as one

Likes of one post, reposts of one post, follows of one profile, one's
posts put in one collection, and mentions in one chat are one line of the
list: "Worf and 2 others liked your post", "Worf added 3 of your posts to
Mornings aboard"
(`notification-service/cmd/api/handlers/group.go`). They are grouped on each
page of the list, at the place of the newest; each row stays as it was
stored. The line carries every row's id (`ids`), whoever else did the same,
newest first (`others`, at most two), and how many more (`others_count`).
It is unread while any of its rows is, and reading or deleting it reads or
deletes them all. A line of several follows offers no **+ Follow**.

## What can be done from one

The list says, for each notification, what its reader can still do from it
(`actions`, worked out as it is read, from the graph as it is now; never
stored: `notification-service/cmd/api/handlers/actions.go`):

| `actions` | On | When |
| --- | --- | --- |
| `answer_request` | `actor_follow_request` | The request is still waiting: accept or decline it |
| `answer_tag` | `actor_tag_request` | The tag is still waiting: accept (`PUT /people/:id/tags/:post_id`) or decline (`DELETE`) |
| `answer_item` | `collection_item_request` | The post is still waiting: approve (`POST /collections/:id/requests/:post_id/approve`, or `/timelines/`) or decline (`DELETE /collections/:id/requests/:post_id`) |
| `follow` | `actor_follow` | The reader does not follow whoever followed |
| `notify_off` | `note_add`, `article_add`, `photo_add`, `topic_add`, `video_add`, `audio_add`, `collection_add`, `timeline_add` | The reader is still told of the profile's new posts: Turn off ends the subscription to it, with Undo |
| `reply` | `reply_add`, `actor_mention`, `actor_mention_reply`, `profile_mention`, `profile_mention_reply`, `quote_add` | Always: the web app leads to the post, to be read and answered there |

An event's notifications have none: whoever is told has answered the event
already, and changes the answer on its page. An invitation is answered
from its notification by the web app, without an action from here. Using
an action reads the notification.

## Read, and how long they are kept

A notification is read when its reader opens it, by following one of its
links, or uses one of its actions; or with Mark all read. Seeing it in the
list does not make it read.

### How long they are kept

A read notification is removed `NOTIFICATIONS_KEEP_DAYS` days after it was
read: 90 unless the installation sets another number, and never with `0`
([Configuration](configuration.md#notifications)). An unread one stays until
it is read. notification-service looks for them when it starts and every six
hours after, and removes them a thousand at a time
(`notification-service/cmd/api/keeping.go`).

A group's removal (`group_removals`) goes a day after it was made once no
notification tells of it: its notification removed, or never made, the
author having turned `removals` off. This is done with `0` too.

## Delivery

Events are acknowledged as they arrive and never delivered twice, so
nothing is written or sent twice; a handler that fails says so in the log,
and an event published while notification-service is down is not heard
([Deploying](deploying.md#running-more-than-one-copy-of-a-service)). Keep
notification-service at one copy: each copy hears every event.

## The API

| Route | What it does |
| --- | --- |
| `GET /notifications/?start=&limit=` | The viewer's notifications, newest first |
| `GET /notifications/unread-count` | How many they have not read (`count`), and when the newest was told (`newest_at`) |
| `GET /notifications/settings` | What the viewer is told about: every kind of thing, on or off |
| `PATCH /notifications/settings` | Turns one kind of thing on or off (`topic`, `on`) |
| `PATCH /notifications/read-all` | Marks all of them read (Mark all read), and answers how many were unread |
| `PATCH /notifications/:id` | Marks one read |
| `DELETE /notifications/:id` | Deletes one |
| `POST /notifications/subscriptions` | Subscribes to a profile or a post |
| `DELETE /notifications/subscriptions/:target_id` | Ends that subscription |

Every route is the viewer's own: nobody reads, marks or deletes another's
notifications. The reference is [api/notification-service.json](api/notification-service.json).
