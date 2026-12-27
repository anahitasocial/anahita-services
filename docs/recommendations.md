# Recommendations

Stays on this server.

recommendation-service suggests people, groups, events and channels to follow, and finds the posts related to a post and the profiles similar to a profile. It uses no model: each is worked out from the graph as it stands, by rules written down here, and is sent with the reasons for it.

Its routes are in the API reference: [recommendation-service](api/index.html#recommendation-service).

It is optional. An installation that does not want suggestions leaves the service out, and the web app shows none. An installation that wants them chosen another way runs another service that answers the same paths.

## Contents

1. [The contract](#the-contract)
2. [Why somebody is suggested](#why-somebody-is-suggested)
3. [Who is never suggested](#who-is-never-suggested)
4. [What each person chooses](#what-each-person-chooses)
5. [Each person's own weights](#each-persons-own-weights)
6. [Not interested](#not-interested)
7. [Related posts and similar profiles](#related-posts-and-similar-profiles)
8. [Running it, and not running it](#running-it-and-not-running-it)
9. [Where the code is](#where-the-code-is)
10. [What is not built](#what-is-not-built)

## The contract

A suggestion needs somebody signed in: it is made to a person, about that person. Related posts and similar profiles are the same for everybody, and are for whoever may read the server; a preview leaves them out ([below](#related-posts-and-similar-profiles)).

| Endpoint | What |
| --- | --- |
| `GET /recommendations/actors?kind=&context=&limit=` | Who the viewer might follow, best first |
| `GET /recommendations/interests?limit=` | Hashtags to offer somebody who has just joined, the most used first (see below). `limit` up to 40, 20 by default |
| `GET /recommendations/related/posts/:id` | The posts related to a post, of any kind, a page at a time, each with why |
| `GET /recommendations/similar/profiles/:id` | Profiles similar to a profile, of its own kind, each with why: three unless `limit` says otherwise, from `start`, with their `total` |
| `GET /recommendations/preferences` | What the viewer has chosen about suggestions |
| `PUT /recommendations/preferences` | Changes any of those choices. One not sent is left as it was |
| `GET /recommendations/dismissals` | The profiles the viewer said they were not interested in |
| `POST /recommendations/dismissals` `{ actor_id }` | Not interested in this one: never suggested to the viewer again, on Recommendations or as a similar profile |
| `DELETE /recommendations/dismissals/<actor_id>` | Takes that back |

`GET /recommendations/actors` takes:

| Parameter | Values |
| --- | --- |
| `kind` | `person` (the default), `group`, `event` or `channel` |
| `context` | `home` (the default), or `onboarding` for somebody who has just joined and follows nobody: nothing worked out from who they follow is used |
| `limit` | Up to 50. 10 when left out |

and answers:

```json
{
  "items": [
    {
      "actor_id": 4,
      "score": 9,
      "reasons": [
        { "type": "followed_by_leaders", "count": 3, "ids": [2, 3, 9] }
      ],
      "actor": { "id": 4, "type": "node.actor.person-service.person.v1", "name": "…" }
    }
  ],
  "related": [
    { "id": 2, "type": "node.actor.person-service.person.v1", "name": "…" }
  ]
}
```

- `actor` is the profile as the viewer is sent it anywhere else.
- `reasons` is why, the one that counted most first. `count` is how strongly, and `ids` up to three of what it was found through.
- `related` is what the reasons name, to say them in words: the people who follow somebody suggested, the hashtags shared. Only the ones the viewer may see, and of the people named for whom they follow, only those who let the viewer see whom they follow ([Permissions](permissions.md#who-sees-a-profiles-followers-and-whom-it-follows)); the reason's `count` counts them all.

## Why somebody is suggested

Each reason adds to a score, up to a most. The score is then kept in full for a profile that was visited or posted on in the last 90 days, halved for one quiet for up to a year, and cut to a tenth for one quiet longer, so that the dormant come last.

**A person quiet for longer than the reader chose is not suggested at all,** whatever else speaks for them: somebody who has gone will not see that they were followed, and has nothing new to show. The choice is `active_within_days` in the preferences, one of 30, 90, 180, 365, 730, 1825 or 0 for no limit (`active_within_choices` in the answer lists them); it is a year for somebody who has not chosen, and `reset_weights` puts it back there. It is kept beside their weights, in the same column. A group that quiet is only put last, since it is still there to be joined and woken. On an installation brought over from an older one, where few people have been back, a year leaves few people to suggest: the reader slides it further back, to any time if need be.

| Reason | Found when | Each | Most |
| --- | --- | --- | --- |
| `follows_you` | They follow the viewer, who does not follow them. People only | 4 | 4 |
| `pictured_with_you` | They and the viewer are in the same public photo or video, tagged, or one posted it and the other is tagged in it. Approved tags only. People only | 3 | 6 |
| `followed_by_leaders` | People the viewer follows, follow them. `ids` are those people | 3 | 15 |
| `pictured_with_leaders` | They are in public photos or videos with people the viewer follows, or in ones those people posted. Approved tags only. `ids` are those people, and are never named under the suggestion. People only | 2 | 8 |
| `cited_by_leaders` | People the viewer follows cited a public post of theirs or on their profile, in a published public article or topic of the last year. `ids` are those people | 3 | 9 |
| `inviter` | They invited the viewer, or the viewer invited them. People only | 3 | 3 |
| `hosted_by_leader` | A group the viewer follows is hosting it. Events only. `ids` are those groups | 3 | 3 |
| `you_engaged` | The viewer liked what is posted on their profile, in the last 90 days | 2 | 8 |
| `shared_interest` | Their public posts of the last year carry hashtags the viewer has used or liked, or follows. `ids` are those hashtags | 2 | 8 |
| `cited` | Anybody cited them, as above, but never themselves and never the viewer. `ids` are those people | 1 | 4 |
| `featured` | The installation's administrators featured them | 0.5 | 0.5 |
| `popular` | Many people followed them in the last 30 days, counted in tens: 1 to 10 people are one, 11 to 20 two (`PopularStep`), so that thirty is more than three, and still less than one person the viewer follows | 0.5 | 2 |

**A chat counts, and is never said.** Somebody in a chat with the viewer, both in it (not a request waiting, asking to join, turned down, left or taken out), adds 3 for each chat, at most 6, as an invitation does (`shares_a_chat`, a weight of its own in `UnsaidWeights`). It is never one of the `reasons` sent: a suggestion found through a chat alone comes with none, and the app says nothing under it. Nor is it among the weights somebody adjusts. People only; read from message-service's `chat_followers`, which is empty on a server with messages off ([Messages](messages.md); decision 16 of the [plan](plans/done/direct-messages.md)).

Two profiles that score the same are in the order of their ids, so an answer is the same each time it is asked for.

`shared_interest` looks only at public posts. The hashtags come back as the reason, and a reason must not say what is in a post the viewer could not read.

**Hashtags somebody follows** count toward `shared_interest` as well. Following a hashtag makes a custom feed of it, the viewer's own; the service reads the hashtags of the feeds the viewer owns. That is what the Interests step of signing up gives it: somebody who has just joined has written and liked nothing, and what they picked is the one thing to go by besides who invited them, what is popular and what is featured. Since following is a choice they made, it counts even when they turned `use_activity` off, and in `context=onboarding`.

### Hashtags to offer

`GET /recommendations/interests` lists the hashtags on the most public posts, for the Interests step of signing up. Only public posts of profiles anybody may see are counted, so a hashtag offered says nothing about what is kept from view; spellings that differ only in case count as one, under the spelling used most. A hashtag on fewer than two posts is not offered. It looks at the last three months first, then the last year, then all time, until it has found eight, so that a server that has been quiet lately still has something to offer. The web app leaves the step out when fewer than three come back, as on a server that has just been set up.

The numbers are constants in `recommendation-service/constants`. They are the service's own judgement of what makes a good suggestion, and each person can set their own in its place: see [Each person's own weights](#each-persons-own-weights).

### Events

An event is suggested while it is still to come or on, and has not been called off. For an event, `followed_by_leaders` is people the viewer follows who have answered it, and following already is having answered it. An event is not asked to have a picture or a description, and is not marked down for when it was last visited: one that is still to come is as alive as anything is. It is sent with its `event` block, as it is in search results.

### Channels

A channel, a profile its admins post on as it ([Channels](channels.md)), is
suggested for the reasons that fit one: people the viewer follows follow it
(`followed_by_leaders`), the viewer liked its posts (`you_engaged`), its
public posts carry hashtags the viewer uses or follows (`shared_interest`),
it is cited, by people the viewer follows or anybody (`cited_by_leaders`,
`cited`), and it is `featured` or `popular`. The reasons only a person has,
following back, inviting and being in photos, are not looked for. It is
asked, as a group is, to have a picture or to say something of itself, and
how lately it was alive is when it last posted: a quiet one is put last,
never left out, whatever the reader's `active_within_days`, since its next
post may come tomorrow. Websites were suggested from 2026-10-28 (anahita-web
roadmap row 111), and channels are as they were.

### Profiles on other servers

Somebody on Bluesky or on a server of the fediverse who is kept here is a
person like any other to whoever is asking who to follow, and is suggested
for the same reasons: people the viewer follows follow them, they follow
the viewer, they post about what the viewer does. They are among the
people, with their whole handle (`alice.bsky.social`,
`@bob@social.example`) to say where they are.

1. **Only the ones kept here.** This installation knows of nobody on those
   networks but whoever somebody here looked up or follows, whoever they
   reposted, and whoever did something to a post that went out from here.
   It cannot suggest a good account that nobody here has met.
2. **Somebody on Bluesky is suggested to anybody.** Anybody here can follow
   them.
3. **Somebody on the fediverse is suggested only to a person who is on the
   fediverse themselves.** Anybody else's follow of them would be taken
   away again, since the other server could not find out who was asking.
4. **How lately they were active** is what was kept of them here: the last
   post of theirs that arrived.

A group or an event on a server of the fediverse is suggested the same
way, among the groups or the events, with its whole handle: only the ones
kept here, since somebody here follows the group or the event's
organiser, and only to a person who is on the fediverse themselves, who
alone can follow or answer it (the user, 2026-12-12).

## Who is never suggested

Whatever the reason, a profile is left out when it is:

1. the viewer, or somebody they follow already, or have asked to follow;
2. on either side of a block with the viewer, or muted by the viewer while
   the mute lasts;
3. one the viewer said they were not interested in;
4. somebody who asked not to be suggested;
5. disabled, archived or deleted;
6. an event that is over or was called off;
7. a person who has not confirmed their email address;
8. a person or group without a picture and with nothing said about itself;
9. one the viewer may not see.

All but the last are one clause every signal's query ends with (`eligibleCandidate`). The last is the graph's rule and is asked of the graph: the best hundred of what was found are put to `FilterVisible`, and only what it returns is sent. So is everything in `related`.

What the signals found for a viewer, and when each was last active, is kept for ten minutes (`SuggestionsKeptFor`), for Home asks on every visit and working it out takes a second or more on a server of some size (banu.io, 2026-12-13): one copy for each viewer, kind, Home or onboarding, and whether what they do is used. It is ranked again on each asking, by the viewer's weights as they are and the days they chose, so a change to either counts at once. So that nothing the viewer does waits for it, whom they followed or asked to follow since (the social graph's `Browse`), and what they muted, blocked, turned down or whose server they refused (the same check as related posts'), is taken out on each asking too. Related posts and similar profiles are kept as well ([below](#related-posts-and-similar-profiles)).

## What each person chooses

`GET` and `PUT /recommendations/preferences`:

| Choice | Means |
| --- | --- |
| `suggest_people` | To be suggested people |
| `suggest_groups` | To be suggested groups |
| `suggest_events` | To be suggested events |
| `suggest_channels` | To be suggested channels. Kept in `recommendation_preferences.suggest_channels` (migration `20261122000008_suggest_channels`) |
| `use_activity` | That what they liked and wrote, and the photos they are in, may be used to choose for them. Off, `you_engaged`, `shared_interest`, `pictured_with_you`, `pictured_with_leaders` and the chats they are in are not looked for. Who they follow is still used |
| `discoverable` | That they may be suggested to other people |

Every choice is yes until its owner says otherwise. They are theirs to read and change and nobody else's.

### Each person's own weights

Somebody can set how much each reason counts for when choosing for them. It changes the order they are suggested things in, and nothing about what anybody else is suggested.

1. `GET /recommendations/preferences` sends `weights` (what each reason counts for, for them), `default_weights` (the service's own), `max_weight` (10) and `reasons` (the order to list them in).
2. `PUT` takes `weights`, by the reason's name. The ones sent are set and the others left. A weight is from 0 to 10; a reason there is not, or a number out of range, is answered `422` with `invalid_weight` and nothing is changed.
3. A reason set to 0 is not used for them at all.
4. What a reason may count for at most keeps its proportion: `followed_by_leaders` counts for up to five times what it counts for once, whatever that is set to.
5. `reset_weights: true` goes back to the service's own.

Kept as JSON in `recommendation_preferences.weights`, empty until set (migration `20261021000001_recommendation_weights`).

Related posts have weights of their own, for their own reasons, kept apart from these (anahita-web roadmap row 216):

1. `GET /recommendations/preferences` also sends `related_weights`, `default_related_weights` and `related_reasons`: five of a related post's reasons, `collected_together`, `cited_together`, `cites_the_same`, `shares_hashtags` and `same_location`. The same author is not weighed: it only fills.
2. `PUT` takes `related_weights` as it takes `weights`, from 0 to 10, 0 leaving the reason out; `same_author`, a suggestion's reason or a number out of range is answered `422` with `invalid_weight`.
3. `reset_related_weights: true` goes back to the service's own for related posts, and leaves the suggestions' weights as they are; `reset_weights` leaves these.
4. They change only the order of the viewer's own related posts. What is found for a post is still kept once for everybody and ranked on each request (migration `20261213000003_related_weights`, `recommendation_preferences.related_weights`).

## Not interested

A profile somebody turns down is not suggested to them again. It is theirs alone: whoever was turned down is not told, and nobody else can read the list. It can be taken back from the list.

## Related posts and similar profiles

Two nodes go together when the same edges lead to both (anahita-web roadmap row 215). A post's are **related posts**, of any kind: an article and a photo can belong together without looking alike. A profile's are **similar** people, groups, events or channels, of its own kind only.

What people did on purpose counts most: putting posts in one collection, citing them in one article. Then tagging alike, and being in the same place. There is no penalty for age: a post from 2019 that five people collected relates better than yesterday's.

| Reason | For | Found when | Each | Most |
| --- | --- | --- | --- | --- |
| `collected_together` | posts | both are in the same collections or timelines; `ids` are those | 4 | 12 |
| `cited_together` | posts | both are cited by the same articles; `ids` are those | 4 | 12 |
| `cites_the_same` | posts | both cite the same posts | 2 | 8 |
| `shares_hashtags` | posts | they carry the same hashtags, a rare one (on 20 posts or fewer) twice, one on more than 500 not at all; `ids`, the rarest first | 1 | 6 |
| `same_location` | posts | they are at the same locations; `ids` are those | 2 | 4 |
| `same_author` | posts | the same writer: only to fill, after what is related for a reason, and never alone | 0.5 | 0.5 |
| `collected_with` | profiles | posts of both are in the same collections or timelines, made by somebody else; `ids` are those | 3 | 12 |
| `cited_alongside` | profiles | posts of both are cited by the same articles; `ids` are those | 3 | 12 |
| `posts_about_the_same` | profiles | they post with the same hashtags, counted as above; `ids` are those | 1 | 8 |
| `same_admins` | groups, events, channels | they have admins, or an event hosts, in common | 3 | 6 |
| `same_area` | profiles | they, or their posts, are at the same locations; `ids` are those | 1 | 3 |

Related posts come a page at a time, best first: nine unless `limit` says otherwise (50 at most), from `start`, of a hundred at most, with the `total` the viewer may see, of every kind. `kind=photo` sends the photo posts alone, for the web app's grid of pictures beside a post, and `kind=other` every other kind, for the few rows under it; the order stays how related they are. Each comes with whether the viewer likes and reposted it, for the buttons under it in the web app. Similar profiles come a page at a time too, best first: three unless `limit` says otherwise (50 at most), from `start`, of a hundred at most, with the `total` the viewer may see; each with whether the viewer follows it and it follows the viewer (`is_leading_viewer`, `is_following_viewer`), for its Follow button: + Follow, or + Follow back. None that scored under 2 is sent: nothing rather than weak ones. The answer is shaped as suggestions are, with `related` naming what the reasons were found through, the ones the viewer may see. A related photo post comes with its pictures, signed, so that it can be shown as one.

1. **The same for everybody.** What is found for a node is worked out when it is first asked for and kept, an hour for a post and a day for a profile, by each copy of the service for itself. So only what anybody may read, or anybody signed in, is ever found: posts open to them, published, not replies, not unlisted ([Federation](federation.md#posts-coming-in)), where neither the writer nor the profile they are on is a person who chose not to be discovered; profiles open to them, there and in use, a person among them only when they chose to be discovered, have not asked to be left out of suggestions and confirmed their email, an event only while it is to come. From here and from other servers alike.
2. **Then for each viewer.** A post's related posts are ranked by the viewer's own weights for them, where they set some, and by the service's otherwise, a visitor's too ([Each person's own weights](#each-persons-own-weights)); a profile's similar profiles are kept ranked, the same for everybody. What the graph keeps from them is taken out (FilterVisible), and what they kept from themselves: a mute while it lasts, a block either way, a server they refused, on the node or on whoever it belongs to. Never the viewer themselves, nor a profile they turned down (`recommendation_dismissals`), from a similar profile's ✕ or Remove on Recommendations; and a profile's similar profiles leave out the ones the viewer follows or asked to follow, found already (the social graph's `Browse`; all kept, should it not answer).
3. **For a post or a profile kept to a few,** nothing: what it goes with would say something about it. One the viewer may not see is answered 404.
4. **Nothing tracked:** only edges that are there already. No views, and no history of who looked at what.

Liked or followed by the same people, counted only when several did, is to come once these have been tried ([plan](plans/done/related.md)).

## Running it, and not running it

1. It reads the installation's database for its signals and writes two tables of its own, `recommendation_preferences` and `recommendation_dismissals` (migration `20261020000001_recommendations`).
2. It takes the settings every service does (`DSN`, `GRAPH_SERVICE_ADDR`, `FILE_SERVICE_ADDR`, `AMQP_ADDR`, the OAuth settings) and has none of its own.
3. nginx sends `/recommendations/` to it. `make recommendation` builds and starts it on the development stack.
4. When an actor is removed for good, what it chose and what was chosen about it are removed with it (`node.actor.*.*.purged.v1`).
5. **Without it:** the gateway answers `/recommendations/` with an error, which the web app takes as there being no suggestions and shows nothing of them. On Kubernetes, leave `services/recommendation.yml` out of the kustomization.
6. **In its place:** another service answering the paths above. It should ask the graph which profiles the viewer may see, as this one does.

## Where the code is

1. `recommendation-service/data/repositories/signals.go`: the queries, one a reason, and the clause that keeps each to profiles that may be suggested. Tested against a real database in `signals_integration_test.go`.
2. `recommendation-service/data/repositories/similar.go`: related posts and similar profiles, and what a viewer kept from themselves. Tested against a real database in `similar_integration_test.go`.
3. `recommendation-service/constants/similar.go`: their reasons, weights and limits, and how long what is found is kept.
4. `recommendation-service/scoring`: the ranking. It reads nothing, so the same finds give the same answer.
5. `recommendation-service/cmd/api/handlers`: the endpoints.

## What is not built

1. **Locations somebody picks.** Only hashtags are offered in signing up and read from followed feeds; locations followed as feeds are not used yet.
2. **Nearby.** Nothing uses where people are.
3. **Suggested posts.** The same contract would take a second path for them.
