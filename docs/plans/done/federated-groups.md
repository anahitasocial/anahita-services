# Groups on the fediverse (roadmap row 73)

anahita-web roadmap row 73, taken back by the user on 2026-11-29 and
planned on 2026-12-06, after Pixelfed and Lemmy began federating groups
and the user cloned Friendica and NodeBB to compare: "Devise your cleanest
architecture that fits within the existing Anahita graph architecture and
existing groups and events implementations." Events are a plan of their
own, [federated-events.md](../federated-events.md) (row 200).

People here follow groups on other servers and post in them, and a group
here is followed and posted in from other servers. A post in a group is
always its author's own, and the group repeats it to its followers.

We speak ActivityPub and FEP-1b12, the group FEP, as written, and no
project's dialect of it (the user, 2026-12-06). What the others do is read
only to check that what we send is understood. Pixelfed matters most: its
communities are the ones Anahita is likeliest to share a social graph with.

## Status

**Done 2026-12-11**, released in anahita-services v1.15.0: every phase
built, tried in the lab against four other servers, and real groups
followed from banu.io.

| # | What | Status |
| --- | --- | --- |
| 1 | Following a group on another server, and its posts kept here | ✅ |
| 2 | Posting and replying in a group on another server | ✅ |
| 3 | A group here on the fediverse, its followers' posts repeated by it | ✅ |
| 4 | Posts from elsewhere in a group here, and looking after them | ✅ |
| 5 | The web app | ✅ |
| 6 | Tried against Pixelfed first, then Lemmy, Friendica and NodeBB; the docs | ✅ |

**Phase 1 is built** (2026-12-11, rebuilt after the first attempt was rolled back): the API, with its tests. A group is read
as a `Group` (`remote/actor.go`), kept as `node.actor.activitypub-service.group.v1`,
found by `!name@server`, followed by the same `Follow`, and what it repeats is kept on
it, written by its author (`cmd/api/handlers/groups_in.go`; the graph's
`validateRemote` and `checkRemoteAuthor`). Its outbox is read when first followed.
[Following a group on another server](../../federation.md#following-a-group-on-another-server)
says what is kept.

**Different from the plan, in phase 1:**

1. A post a group repeats must name the group as its audience, `to` or `cc`:
   the plan said a post names its group by `audience`, and nothing checked it.
   Without it a group could repeat somebody's post that is not in it.
2. A post is fetched from its own server, whichever server the group is on,
   and must be public and not a reply. A group's `Announce` of a `Delete` takes
   the post away through the graph's rule that only its owner may.
3. Replies in a group's thread are not kept yet; they are phase 2's, with
   posting.
4. A post is kept once, on whichever profile first kept it: the graph does
   not move a post from its author to its group or back, and the inbox takes
   that refusal as done rather than asking the sender to try again.
5. Its author's own `Update` or `Delete` of a post a group repeated changes
   it or takes it away there, since a group's server may not repeat either.
   Naming the group puts nothing in it; only its repeat does.
6. A remote group is among the kinds of profile that feeds, the sweep, the
   known-profiles list and refused profiles take, as a remote person is.

**Phase 2 is built** (2026-12-11): the API, with its tests. A follower here
posts in a group of another server (`canPostToRemoteGroup` in
`anahita-libs/permissions/capabilities.go`); the post goes out with the
group as its `audience` and to its inbox (`groupOf` and `InGroup`, in
activitypub-service's `notes.go` and `ap/note.go`), and so does a reply in
its thread. Comments from elsewhere in a followed group's thread are kept.
[Posting in a group on another server](../../federation.md#posting-in-a-group-on-another-server)
says the rules. Not yet: phases 3 to 6.

**Different from the plan, in phase 2:**

1. What may be made in a group of another server is what goes to other
   servers: a note, a photo post, a video post, an audio post or an article.
   A topic, a collection and a timeline stay here, so they are not made
   there. Public alone, and nothing on a server that allows no public
   posts.
2. The graph's change is a guard: a post made here may be owned by a
   profile of another server only when it is a group (`refuseRemoteOwner`).
   A group that goes from here keeps its node while posts made here are in
   it, so they keep their group.
3. A reply in a group's thread goes to the group's inbox, not to its
   author's: a post keeps one inbox besides its author's followers', and the
   group is the one that repeats it. The author hears of it from the
   group's repeat.
4. Comments from elsewhere in a group's thread (phase 1's note 3) are kept
   when the group repeats them or their writer's server sends them, under
   what they answer and their writer's own; the group's repeated `Delete`
   takes one away, as its moderators remove a comment.
5. Reading a group of another server as a profile, with its composers and
   audiences, is the web app's, in phase 5: the person endpoints read
   people alone.

**Phase 3 is built** (2026-12-11): a group's admins put it on the
fediverse; it is a `Group` with its moderators and `postingRestrictedToMods`,
found by WebFinger, and followed from elsewhere, as a request when it has
rules, answered with `Accept` or `Reject` when its admins decide
(`groups_here.go`, `groupAnswered`).
[A group here on the fediverse](../../federation.md#a-group-here-on-the-fediverse)
says how. A post in it by somebody on the fediverse goes out as their
`Create`, and the group repeats it to its followers as an `Announce` of
that `Create`; its `Update` and `Delete` the same way (`groupHereRepeats`).
Phase 4, posts from elsewhere in it, is next.

**Different from the plan, in phase 3:**

1. A request from elsewhere to follow a group with rules is taken by the
   graph without the rules agreed: nobody elsewhere can agree to them here,
   and the admins read them for whoever asks (`socialgraph_follow.go`).
   Following outright, and asking from here, still need them agreed.
2. The settled rule 3's "never `manuallyApprovesFollowers`" holds even for
   a group with rules: its follows from elsewhere are requests here all the
   same, and Pixelfed would read the flag as a private group.
3. A change or a deletion is repeated as the group's `Announce` of the
   author's `Update` or `Delete`, not as an `Undo` of its first `Announce`:
   that is how Lemmy and Pixelfed's branch read a group taking a post back,
   and what they send themselves. Which group repeated a post is kept in
   `activitypub_group_announces`, for a deletion heard of after the post
   is gone.
4. A topic in a group here stays here for now; settled rule 6's `Page` is
   for when somebody asks. A collection or a timeline in it stays here too.
5. A reply in a group's thread is repeated when it is by somebody here;
   one from elsewhere is phase 4's, with posts from elsewhere.

**Phase 4 is built** (2026-12-11): a post from elsewhere that names
a group here, by one of its followers, is kept as the group's, written by
them, and the group repeats it as they sent it; so are their changes, their
deletion and their replies in its threads (`receivedInGroupHere`,
`repliedInGroupHere`, in `groups_here.go`). The graph keeps a post from
elsewhere in a group here (`validateRemote`). Its admins' removal of a post
or a reply from elsewhere goes as a moderator's `Delete`, and their block of
somebody elsewhere as a `Block` with the group as its `target`, both
repeated by the group (`removedFromGroup`, `groupBlocked`). Phase 5, the web
app, is next.

**Different from the plan, in phase 4:**

1. Who may post in it from elsewhere is its followers, whatever its posting
   level says beyond "admins only": somebody elsewhere is never a member
   here, and following is what joining is on the fediverse.
2. A post from somebody who may not post in it is not dropped: it is what
   it would have been without the group, kept on their own profile when
   somebody here follows them, as any post of theirs is. Nothing tells
   their server, as settled rule 9 says.
3. The group repeats what was sent, whole, not an activity of its own made
   of it: Lemmy and Pixelfed check the author's own activity inside.
4. Settled rule 10's "the group's `Delete`" is the admin's, repeated by the
   group, as Pixelfed and Lemmy send it: Lemmy takes a moderator's action
   only from a person. The group is named instead when the admin is not on
   the fediverse, which Pixelfed takes and Lemmy drops. A post made here
   goes as its author's `Delete`, whoever deleted it.
5. A block is the admin's `Block` with the group as its `target`, not the
   group's own, for the same reason. `removeData` is not sent: a group's
   block here hides what was left in it, and removes nothing.
6. What the address of a removed post from elsewhere was is kept with
   which group repeated it (`activitypub_group_announces.uri`, migration
   20261211000002), since the post is gone here by the time its removal is
   heard of.

**Phase 5 is built** (2026-12-11): a group's settings have a Federated
tab, for its admins, with the card a person's has in the group's own words:
what goes out (the posts in it by people on the fediverse, which the group
shares) and what stays (the posts of people who are not, its topics,
collections and timelines). A group of another server has a group's page,
at `/@name@server`, its posts under their authors, and its followers post in
it from there with the +, as in a group here. Phase 6, trying it against
the others, is next, after deployment.

**Different from the plan, in phase 5:**

1. A group of another server is read by the group endpoints, not the
   person ones (phase 2's note 5): `GET /actors/:alias` answers `groups`
   for `name@server` when it is one, and `GET /groups/:id` reads it, with
   nothing for anybody here to change, run, invite to or add followers to,
   and no admins listed (actor-service `handle.go`, `group.go`).
2. An event has no Federated tab: events are row 200's.
3. The web app's Admins card is left out when a profile names no admins,
   as a group of another server names none here.

**Phase 6 is done** (2026-12-11): tried in the federation lab against
Pixelfed's groups (its `newui` branch), which the lab now runs
([Pixelfed and its groups](../../federation-lab.md#pixelfed-and-its-groups)).
Following a group there, its posts kept here, posting and replying both
ways and an author's own deletion work; so do a group here followed from
Pixelfed, its posts repeated, its admins' removal and their block. Then
against Lemmy 0.19.21, the version real servers run
([Lemmy and its communities](../../federation-lab.md#lemmy-and-its-communities)):
the same, both ways, and a moderator's removal of a post made here takes
it away here (note 2). Then against Friendica 2026.05, the version real
servers run
([Friendica and its groups](../../federation-lab.md#friendica-and-its-groups)):
the same, both ways, once an author's deletion and a removal were read from
the group's taken-back repeat (notes 6 and 7). Then against NodeBB 4.16.9
([NodeBB and its categories](../../federation-lab.md#nodebb-and-its-categories)):
the same, both ways, once its topics, which are `Article`s, were kept
(note 8); its admin's deletion of a topic made here takes it away here, by
its taken-back repeat. What the lab left on the development stack was
cleared and the lab emptied (note 9). Then from banu.io, on v1.15.0:
real groups on Pixelfed and others followed and their posts kept (the
user, 2026-12-11). Nothing was posted in them, so as not to trouble their
people with tests; the lab tried that both ways.

**Found, and put right, in phase 6:**

1. A reply here to a post from elsewhere in a group here answered the group
   instead of the post's author, and was not sent (`answers`, in
   `notes.go`).
2. A group elsewhere whose moderators removed a post made here repeated the
   `Delete`, and the post stayed here, by the graph's rule that nothing
   sent from elsewhere removes what was made here. Now it is removed here
   too, in the group's name, when it is in the group or one of its threads
   (`removedByGroupThere`, in `groups_in.go`; the user, 2026-12-11): the
   group reads the same on both servers, as FEP-1b12 has it.
3. The web app's host answered `/.well-known/webfinger` with a redirect to
   the API, which RFC 7033 allows and Pixelfed's groups do not follow, so a
   group here was not found by its handle there. The web shell now gives
   the API's answer itself, with a 200 (`wellKnown`, in
   `web-shell/shell/server.go`).
4. Pixelfed names a group here and its followers by the host of their
   actor's address, `api.example.org`, not the handle's. Left as it is: it
   is where the actors are, and WebFinger answers for both.
5. A group elsewhere repeating a post made here in it was kept as a repost
   by the group, as anybody's repost of a post here is: Lemmy sends its
   repeat to the post's own server too. It is not one now
   (`repeatedInItsGroup`, in `reposts.go`).
6. Friendica sends an author's deletion of a post in a group to the group
   alone, which then takes back its repeat (`Undo{Announce}`), and the post
   stayed here. A group's taken-back repeat now takes the post away, as its
   repeated `Delete` does (`groupTookBack`, in `reposts.go`).
7. Friendica's group takes back its repeat when its moderators remove a
   post, too, and a post made here stayed. It is removed here now, as in
   note 2, in the group's name and only when it is in the group or one of
   its threads (the user, 2026-12-11).
8. NodeBB sends a topic as an `Article`, always with a title, and a post in
   a group was kept only as a `Note` or a `Page`: nothing NodeBB posted in a
   group arrived, either way. An `Article` is kept as a `Page` is, as a post
   in a group alone, its title its first line (`groupPost`, in
   `groups_in.go`).
9. Somebody of another server removed here, their account closed or
   refused, left their posts in groups behind, here or on another server,
   owned by the group and written by nobody: only what they owned went.
   What they wrote goes with them now (`deleteRemoteActorPosts`, in
   graph-grpc's `nodes_remote.go`). Found while cleaning up after the lab.
10. What somebody of another server posted that somebody here answered was
    removed with them, the answers left with no thread. It is emptied and
    kept now, as `DeleteRemoteActor` does for one post, and the node kept
    for them stays while such a post, or a post made here in their group,
    is left. The hourly round removes it once nothing hangs from it
    (`federation.LeftBehind`), and the sweeper no longer takes an emptied
    post from elsewhere for an account in its grace (the user, 2026-12-11).

**What Lemmy does that is left as it is, in phase 6:**

1. It takes nothing of its own back from another server, so a group here
   repeating a post or a comment made on Lemmy leaves a failed delivery
   (400). Pixelfed leaves the sender's server out; a group here does not,
   since Mastodon, which reads the repeat as a boost, shows it to the
   group's followers on the author's server that way.
2. It ends the follows of whoever is banned, and takes nothing in a group
   of another server that nobody on it follows. An unban of the last
   follower on a Lemmy server does not reach it, sent repeated or as it
   is; Lemmy's own servers have the same between them.
3. It keeps what it was sent for a week. A group's ban has the same
   address for the same person each time, so a second ban within a week is
   taken as one it had. Rare; an address of its own for each ban would
   need it kept, for its Undo to quote.
4. It answers 400 for anything it will not take, which a server reading
   RFC 9421 alone answers too; so each refusal is sent once more, signed
   that way, and refused again. Harmless.

**What NodeBB does that is left as it is, in phase 6:**

1. It answers 424 to a group's repeat of one of its own posts sent back to
   it, which it cannot read back (its `resolveActivity` passes on the
   post's number, not its address). Sent again for two days, as anything
   else not taken; harmless.
2. It sends nothing when its admin deletes a post from another server, so
   a reply made here and deleted there stays here.
3. It does not take a group's removal of a post by one of its own people:
   it answers `Reject`, and leaves the request unanswered until it times
   out. Nor does it read a group's `Block`.
4. It names a group here by the host of its address,
   `name@api.example.org`, as Pixelfed does (note 4 above); a person by
   their handle.
5. It repeats a reply made here, in a group here, back to the group, in its
   own server's name and with a key that is not that one's; refused, and
   sent again for as long as it tries.

## Contents

1. [What there is](#what-there-is)
2. [What the others do](#what-the-others-do)
3. [Settled](#settled)
4. [The graph](#the-graph)
5. [Phases](#phases)
6. [Not in this plan](#not-in-this-plan)
7. [Documentation](#documentation)

## What there is

1. **A group stays here.** activitypub-service serves only a person and a
   channel (`isFederatingType` in `cmd/api/handlers/handlers.go`), and
   sends a post only when it is on its author's own profile
   (`note.OwnerID != note.CreatedBy` in `goesOutAsPost`, `notes.go`).
2. **A group elsewhere cannot be followed.** A profile from another server
   is kept only when its `type` is a person's, an organisation's, a
   service's or an application's (`personLike` in `remote/actor.go`), and
   only the first type in a list is read (`firstString`).
3. **A post from elsewhere is its author's, on their own profile.** The
   graph keeps a post from another server only when it is owned by a
   profile from another server, and makes its owner its author
   (`nodes_remote.go`: `ErrRemoteOwner`, `created_by` set to `owner_id`).
4. **What a group is here fits FEP-1b12 already.** A post in a group is
   owned by the group and written by its author (`owner_id`,
   `created_by`); a group is followed, looked after by its admins
   (`edge.actor.admin.v1`), and has rules each follower agrees to; who may
   post on it is a level of its own (`followers` by default, or admins
   only). A channel is on the fediverse once one of its admins turns it on
   (Settings, Federated), and the same can be true of a group.
5. **Row 102 settled** that a group's follow from another server becomes a
   request, since its rules are agreed to one by one here.

## What the others do

Read in the projects' own code on 2026-12-06 (Pixelfed's `newui` branch,
where its groups were rewritten that day, Lemmy, Friendica, NodeBB). They
agree, and what they agree on is FEP-1b12.

| | Lemmy | Pixelfed (branch `newui`) | Friendica | NodeBB |
| --- | --- | --- | --- | --- |
| A group is | a `Group` | a `Group` | a `Group` (a community account) | a `Group` (a category) |
| A post names its group by | `audience` | `audience` | `audience` | `audience`, read with `target` |
| The group repeats it with | `Announce` | `Announce` | `Announce` | `Announce` |
| A first post is sent as | `Page`, with a title | `Page`, with a title, `Photo` when it has none | `Note` or `Article`, `Page` for a link | `Note` or `Article`, `name` when it has a title |
| Joining, leaving | `Follow`, `Undo` | `Follow` or `Join`, `Undo` or `Leave` | `Follow`, `Undo` | `Follow`, `Undo` |
| Only moderators post | `postingRestrictedToMods` | `postingRestrictedToMods` | | `postingRestrictedToMods` |
| Moderators listed | `attributedTo`, a collection | `moderators`, and `attributedTo` naming the same collection | | |

1. **A post with no title is taken.** Lemmy makes its title of the first
   line of its words (`crates/apub/objects/src/objects/post.rs`), so a
   note goes as a `Note`, with nothing made up for it.
2. **A type is one word.** Lemmy refuses to send `Group` among others
   (issue 6769, open), and NodeBB takes only `Group`
   (`acceptableGroupTypes`). Ours are sent as `Group` alone.
3. **NodeBB names the group in the post** as a `Mention`, so that Mastodon
   delivers it there too.
4. **Pixelfed chooses how to speak to a server by its software** (its
   NodeInfo name, `GroupDialectService`): FEP-1b12 to Lemmy, PieFed and any
   server it does not know, which is ours; a repeat of the post to Mastodon
   and the like; Smithereen's wall to Smithereen. So FEP-1b12 as written is
   what Pixelfed speaks to us.
5. **What else Pixelfed's code asks of us:**
   1. `manuallyApprovesFollowers` makes a group private to Pixelfed
      (`GroupRemoteService`), whose posts it then keeps from everybody else.
      A public group here does not send it, even when a follow waits for
      its admins: Pixelfed waits for the `Accept` of a follow anyway, as
      Lemmy and Mastodon do.
   2. It reads the moderators from `moderators`, Lemmy from `attributedTo`;
      both are sent, naming one collection.
   3. A group post's pictures are taken (`Image`), and its video is not:
      a video post in a group on Pixelfed arrives as its words.
   4. A group repeats a post as `Announce` of the `Create`, or of the post
      itself; both are read.
   5. Its private groups share with the servers it names alone (PieFed
      today), so joining one from here waits for Pixelfed to name Anahita.
6. **Nobody puts a group on Bluesky.** Friendica's Bluesky addon leaves
   group posts out. Bluesky's own Communities, announced in June 2026,
   have no lexicon yet.

## Settled

Proposed here, for the user to read.

1. **A group is on the fediverse when its admins turn it on,** in its
   settings (Federated), as a channel's do, and only while it is open to
   everybody (`public`), enabled and not on its way to being deleted, on a
   server that federates: `isFederatingType` takes a group, and
   `mayFederate` is unchanged. Turned off, its addresses answer `404`, as a
   person's do.
2. **It is a `Group`, at the address every profile has,**
   `/ap/users/<uuid>`, with its inbox, outbox, followers and following
   there. WebFinger finds it by its handle, as a person; `!name@server`,
   as Lemmy writes a group, is read as `name@server`. A group's handle
   changes when it is renamed, so other servers keep its address, which
   does not.
3. **What it says of itself:** its name, description, profile photo and
   cover photo, as a person's; `postingRestrictedToMods` when only its admins may post;
   `moderators`, and `attributedTo` naming the same collection: its admins
   who are on the fediverse themselves, and nobody who is not. Never
   `manuallyApprovesFollowers` (What the others do, 5.1).
4. **A post in a group is its author's.** It goes out when its author is on
   the fediverse, and the group is, and it is open to everybody: the same
   rule as for a post on one's own profile, with "on a group on the
   fediverse" beside "on one's own profile". The rest of the group's posts
   stay here, read only by people here, and the group's settings say so.
5. **It goes out twice, once by each of the two who sent it:** the author's
   `Create`, with `audience` the group, to their own followers' servers,
   and the group's `Announce` of that `Create` to the group's followers'
   servers, each server once. The `Create` names the group in `to` and as
   a `Mention`, so Mastodon shows where it was posted.
6. **As what:** a note, a photo post, a video post and an audio post as
   they go now; an article as an `Article`. A topic, which stays here on a
   person's profile (the user, 2026-10-17), goes from a group as a `Page`
   with its title as `name`, the post Lemmy and the forums are made of.
7. **A reply in a group's thread** goes as replies go
   ([Replies](../../federation.md#replies)), with `audience`, and the group
   repeats it too, whoever wrote it. That is how Lemmy's comments reach
   its followers.
8. **Following a group here from elsewhere** is a request when the group
   has rules (row 102), or approves its followers, which its admins accept or decline as any request;
   their server is sent an `Accept` or a `Reject` then. A group with no
   rules is followed at once, as a person is.
9. **Posting in a group here from elsewhere.** A `Create` naming the group
   (in `audience`, `to` or `cc`), from somebody whom the group's posting
   level lets post, is kept as a post on the group, written by them, and
   repeated by the group. From anybody else it is not kept, and their
   server is told nothing.
10. **Looking after it.** An admin's deletion of a post in the group is the
    group's `Delete`, which it repeats; blocking somebody elsewhere from the
    group is the group's `Block`, with the group as `target`, as Lemmy's
    ban. A `Delete` repeated by a group elsewhere removes the post here
    (the graph removes a post from elsewhere in its owner's name, and the
    group is its owner), and so it does a post or a reply made here in the
    group or one of its threads, in the group's name (phase 6's note 2).
11. **A group elsewhere is a profile from elsewhere of a type of its own,**
    `node.actor.activitypub-service.group.v1`. `type` is read as a list,
    and `Group` anywhere in it is a group. It is followed with the same
    button and the same `Follow`. What it repeats (`Announce` of a
    `Create`) is kept as a post on it, written by its author, fetched as
    any profile from elsewhere is. A `Page`, or an `Article` (NodeBB's
    topic), keeps its `name` as its first
    line, unless its words begin with it already, or it is Pixelfed's
    `Photo` or `Photos`, said of pictures with no words. It is then in its followers' feeds with
    nothing changed in the feeds, which show what the profiles they follow
    own.
12. **Posting in a group elsewhere** is for somebody on the fediverse who
    follows it, unless it says only moderators post. Their post is owned by
    the group and written by them, and goes as a `Create` with `audience`,
    to the group's inbox and to their own followers' servers.
13. **Only what is public.** A private group, here or elsewhere, waits for
    Pixelfed's pending joins to settle, and Bluesky waits for Communities
    (below).
14. **Who follows a group is not said,** only how many, as for a person.

## The graph

Two changes, both in `graph-grpc-service/data/repositories/nodes_remote.go`
and the rules beside it.

| What | Today | With this plan |
| --- | --- | --- |
| A profile from elsewhere | a person, from the fediverse or Bluesky | also a group from the fediverse, `node.actor.activitypub-service.group.v1`, in `IsRemoteActorType` |
| A post from elsewhere | owned by its author, a profile from elsewhere | also owned by a group, elsewhere or here, and written by its author, a person from elsewhere (`created_by`) |
| A post here | owned by a profile here | also owned by a group elsewhere, written by somebody here |

Everything else is what there is: follows and requests
(`edge.actor.follow.v1`, `edge.actor.follow-request.v1`), the posting
level (`CanPostTo`), admins (`edge.actor.admin.v1`), blocks. A group
elsewhere has no admins here; its moderators are read from it and kept in
its `meta`, for `postingRestrictedToMods` and for showing them.

## Phases

1. **Following a group elsewhere.** The node type; `type` read as a list;
   `!name@server` in a lookup; following by `Follow`; an `Announce` of a
   `Create`, `Update` or `Delete` from a group that somebody here follows,
   kept, changed or removed, with its author fetched; the group's recent
   posts read once when it is first followed, as a person's are
   (`backfill.go`). activitypub-service.
2. **Posting in a group elsewhere.** The graph's third change; the
   composer's check (`CanPostTo`) for a group elsewhere; the `Create`
   with `audience`; replies under its posts. text-service,
   photo-service, video-service, activitypub-service.
3. **A group here on the fediverse.** Turning it on; the `Group` actor and
   WebFinger; follows from elsewhere, as requests when there are rules; a
   post in it by somebody on the fediverse sent as its `Create` and the
   group's `Announce`; `Update` and `Delete` the same way; `attributedTo`
   and `postingRestrictedToMods`. activitypub-service, actor-service.
4. **Posts from elsewhere in a group here.** Kept, checked against the
   posting level and blocks, repeated by the group; deleting and blocking
   by its admins sent as the group's.
5. **The web app.** A group's Federated tab (rule 15 of anahita-web's
   AGENTS.md), with what goes out and what stays said beside it; a group
   from elsewhere shown as a group, its posts by their authors; posting in
   it from its page.
6. **Tried and written down.** The federation lab against Pixelfed's
   groups first (its `newui` branch until they are released), then Lemmy
   and, as far as they can be run, Friendica and NodeBB;
   then [federation.md](../../federation.md), [groups.md](../../groups.md) and
   the web app's docs.

## Not in this plan

1. **Bluesky.** Bluesky announced Communities in June 2026, with their own
   handles and feeds, and has published no lexicon for them. AT Protocol's
   spaces (`com.atproto.space`, merged into atproto on 2026-11-30) share
   records with members alone and are likely what they will be made of.
   Groups go to Bluesky when Communities have a lexicon to match.
2. **Private groups,** on either network, after public ones work.
3. **`Join` and `Leave`,** which only Pixelfed's branch sends; read as
   `Follow` and `Undo` if it ships them.
4. **Locking a thread and pinning** (`Lock`, `featured`), which Lemmy has,
   until somebody asks.

## Documentation

1. [federation.md](../../federation.md): who is on the fediverse, what other
   servers are told, posts going out and coming in, a section of its own
   for groups, and "Groups and events are not on the fediverse yet" taken
   out.
2. [groups.md](../../groups.md), [permissions.md](../../permissions.md#posting)
   and [the-graph.md](../../the-graph.md) (the new type, and what a post from
   elsewhere may be owned by).
3. anahita-web: the roadmap, `docs/README.md` and the CHANGELOGs.
