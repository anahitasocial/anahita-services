# Mentions, finished (roadmap row 199)

anahita-web roadmap row 199, asked for by the user on 2026-12-06 after a
post naming `@rastin@mastodon.world` and `@anahita`: "let's not leave the
mentions unfinished. Let's polish them further." What row 81 began (a post
naming a profile is a mention, [permissions.md](../../permissions.md#mentions))
and row 198 offered while writing, made whole on every network a post goes
to.

## Status

| # | What | Status |
| --- | --- | --- |
| 1 | A Bluesky handle, `@ana.bsky.social`, names that profile, never a person here | ✅ |
| 2 | Links to the profiles a post names elsewhere, as other servers are sent them, lead to their pages | ✅ |
| 3 | Mentions on Bluesky: a mention for whoever has a Bluesky account, a link for the rest | ✅ |
| 4 | A channel, a group or an event named tells its admins or hosts | ✅ |
| 5 | The docs, the changelogs and banu.io | ✅ |

1. Built 2026-12-06, all four rows, and tried on the development stack:
   Worf's note naming a group, Dax and `@apiclientcheck.bsky.social` told
   the group's admin (`profile_mention`) and Dax (`actor_mention`), and
   nobody for the Bluesky handle; an edit taking the group out took its
   notice back; the web app showed "Worf Mogh mentioned Rocinante crew
   (test) in a post", linked the Bluesky handle whole, and offered the
   group after `@rocin`, at a desktop's and a mobile's size. Test note and
   group deleted. Not tried against Bluesky or a real fediverse server.
2. Row 5: released in services v1.12.2, and on banu.io; done 2026-12-06,
   at the user's word. Looking a profile up there is slow, which a larger
   server is to answer (banu.io's own plan), not this row.

## Contents

1. [What there is](#what-there-is)
2. [Settled](#settled)
3. [Phases](#phases)
4. [Documentation](#documentation)

## What there is

1. **A Bluesky handle is read as somebody here.** The pattern a mention is
   read with (`entities.MentionRegexPattern`, `(?:^|\s)@([\w-]+)`, and the
   web app's `utils/contentfilter/mention.js`) stops at the first dot, so
   `@worf.bsky.social` names `worf`, whoever has that handle here: they are
   told they were mentioned, and the web app links them. The same mistake
   the second `@` once made of `@alice@mastodon.social` (`ParseMentions`).
   And a Bluesky profile cannot be mentioned at all, which is why row 198
   offers none.
2. **Links lead to a profile's address for servers, not to its page.** In
   the HTML a post goes out with (`federation.ToHTML`), the link of
   `@ana` is the profile's ActivityPub `id` (`/ap/users/<uuid>`), and of
   `@rastin@mastodon.world` the `id` kept for them
   (`https://mastodon.world/users/rastin`). Mastodon's web app opens a link
   as the profile it names only when it is the profile's page (`url`,
   `https://mastodon.world/@rastin`, `hrefToMention` in its
   `components/status/hooks.ts`); others it opens in a new tab. Mastodon
   writes the page in the link and the `id` in the `Mention` tag. The tag
   (`ap.NewNote`) is right as it is.
3. **Bluesky is sent every handle as words** (`atproto-service/bsky/
   outgoing.go`): links and hashtags are marked (`facet#link`,
   `facet#tag`), mentions not.
4. **A channel, a group or an event named tells nobody.** actor-service
   keeps the mention (`edge.tag.mention.v1`, every kind of
   `constants.ProfileTypes`), but notification-service tells a person here
   alone (`event_edge_mention.go`, `target.IsPerson()`).

## Settled

The user, 2026-12-06:

1. **A channel's and a group's admins, and an event's hosts, are told** of
   a mention of it, each when they may see the post, never the one who
   wrote it. The hosts are the event's admins (`edge.actor.admin.v1`), so
   `ActorAdmins.Browse` reads all three.
2. **A person here with a Bluesky account of their own** is mentioned on
   Bluesky by that account (its DID) only when their own posts go there
   already: the link says nothing they have not made public.
3. **Somebody on the fediverse, on Bluesky**, which has no mention for
   them: the handle as written, a link to their profile's page.

Proposed, and taken unless the user says otherwise:

4. A Bluesky handle is `@` and a domain: letters, digits and hyphens in
   parts joined by dots, at least two, with no second `@`. A full stop
   after a name ends the sentence (`@worf.` is worf). A handle here has no
   dot (`aliasHere`), so the two never meet.
5. A Bluesky handle not known here is offered while writing after a longer
   pause, once per handle, through `GET /atproto/lookup` (as `@name@server`
   is through the ActivityPub lookup, row 198). Sent to Bluesky, one known
   here is marked with the DID kept for it; one not known is resolved then
   (`com.atproto.identity.resolveHandle`), and left as words if it cannot
   be.
6. A profile elsewhere has its page kept already, in its node's
   `website_url` (`lookup.go` puts `remote.Actor.Page` there), so no
   migration. Found while building it (2026-12-06): **our own profiles keep
   their address in the link.** Mastodon keeps a profile's page only on the
   host of its address (`mismatching_origin?` in its
   `process_account_service.rb`); ours are on the API's host
   (`api.banu.io`) and their pages on the web's (`banu.io`), so Mastodon
   keeps our address as the page (mastodon.world has
   `https://api.banu.io/ap/users/…` as `url` for @rastin and @anahita).
   A link to `https://banu.io/@anahita` would no longer be opened as the
   profile there.
7. On Bluesky, somebody on the fediverse is a link to this server's page
   for them (`/@rastin@mastodon.world`), which every reader can open and
   which leads on to their own. atproto-service does not read what
   activitypub-service keeps of them (federation stays in its two
   services).

## Phases

1. **Bluesky handles** (services + web).
   1. `entities.Mention` reads `@ana.bsky.social` whole, with no host:
      `IsBluesky()`; `IsLocal` false for it, so `GetMentions`, the reply
      rule "people mentioned" and actor-service's mentions leave it out.
   2. The ActivityPub lookups (`lookup.go`, `intent.go`) refuse it as they
      do a handle with no host; `linksFor` leaves it as words.
   3. The web app: `contentfilter/mention.js` links it to its profile
      (`/@ana.bsky.social`); `hashtagTyping.js` reads it as typed; row
      198's suggestions offer Bluesky profiles, and look up a whole handle.
2. **Links to pages** (services): `federation.Links.MentionPage` gives
   the link in the HTML a page, the tag keeping the `id`. Somebody
   elsewhere: their node's `website_url`, or the `id` when none was kept;
   somebody here: the `id` (Settled 6).
   1. Built 2026-12-06: `anahita-libs/federation/content.go`,
      `linksFor` in activitypub-service's `notes.go`; tested by
      `TestAMentionLinksToAPageAndIsNamedByItsAddress` and
      `TestTheTextLinksSomebodyElsewhereToTheirPage`.
3. **Mentions on Bluesky** (services): `bsky/outgoing.go` marks
   `facet#mention` with the DID for a Bluesky handle, and for a person
   here whose posts go to Bluesky; `facet#link` to this server's page for
   somebody on the fediverse. The rest stays words.
   1. Built 2026-12-06: `bsky.OutPost.WithMentions`, atproto-service's
      `out_mentions.go`, called in `out_write.go`. A person here is also
      held to `permissions.CanMention`, read with the social graph, so that
      somebody who lets nobody mention them is not mentioned on Bluesky
      either. Tested by `TestNamesAreMarkedAsWhoTheyAreOnBluesky` and
      `TestANoteNamesPeopleOnBluesky`.
4. **Admins and hosts told** (services + web): `event_edge_mention.go`
   tells the admins of a channel, a group or an event, as a follow request
   does (`event_edge_follow_request.go`), and takes it back the same way.
   The web app says "mentioned @anahita in a post".
   1. Built 2026-12-06: `profile_mention` and `profile_mention_reply` in
      notification-service (`event_edge_mention.go`, under Mentions in
      `constants/topics.go`, answerable in `actions.go`), taken back from
      everybody told; the web app's words in its five languages. Tested by
      `TestAMentionOfWhatSomebodyLooksAfterTellsThem`.
5. **Docs** (both): `permissions.md` Mentions, `federation.md`,
   `notifications.md`, the web's `architecture.md`; changelogs; banu.io
   once released.

## Documentation

Pages that say how mentions work, to change with each phase:
`docs/permissions.md` (Mentions), `docs/notifications.md`,
`docs/federation.md` and `docs/federation-mastodon.md`, the Bluesky pages
(`docs/plans/bluesky-posting-only.md` names facets), and anahita-web's
`docs/architecture.md` ("Hashtags and profiles while writing").
