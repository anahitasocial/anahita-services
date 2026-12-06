# Verified domains (roadmap row 63)

Planned on 2026-10-02 as item 26, taken out of M9 on 2026-10-13, and
planned again on 2026-11-23, at the user's word: "I prefer the domain
verification approach, it's the most solid for profile verification." A
profile proves it holds a domain by a DNS record, and shows it with a mark:
a school's, a newsroom's or a person's own site, said by the one place
nobody else can write.

## Status

| # | What | Status |
| --- | --- | --- |
| 1 | `verified_domains`, the DNS check, its routes; `verified` set by the check alone | ✅ |
| 2 | Checked again every day, as a channel's is; lapsed when gone a week, its owner told | ✅ |
| 3 | Settings: the record to add, Check now, its state; the badge beside the name, the domain in its tooltip and the About card | ✅ |
| 4 | The fediverse: the domain sent as a profile link Mastodon can tick | ✅ |
| 5 | The docs; tried with a real domain's record; changelogs | ✅ |

1. Phase 1 (2026-12-05): the routes in syndication-service
   (`cmd/api/handlers/domain.go`), the gateway's
   `/(people|groups|channels)/:id/domain`, `nodes.verified_domain` set
   through graph-grpc-service's `SetVerifiedDomain` and no longer by an
   edit, the mark on every profile answer, a channel verified by its feed
   when it is connected, and migration `20261205000006_verified_domains`,
   which also takes off the marks kept from the PHP application. Tried on
   the development stack, all but a record really found: no domain of ours
   has one yet.
2. Phase 2 (2026-12-05): syndication-worker looks at a profile's proof
   by the record alone, a channel's feed's by either; a lapse takes the
   mark off through graph-grpc-service, which says so
   (`domain.lapsed.v1`), and notification-service tells the owner
   (`domain_lapsed`); a proof found again puts the mark back on a profile
   with none. The app shows the notification in phase 3.
3. Phase 3 (2026-12-05), in anahita-web: the Domain card in a person's
   Account section and on a group's or a channel's Info tab
   (`actors/Settings/Domain.jsx`), the mark after the name wherever a
   name is drawn (`components/VerifiedMark.jsx`), the domain in the About
   card, and the `domain_lapsed` notification. A post's `author` now
   carries `verified` and `verified_domain`. Tried on the development
   stack at desktop and mobile sizes, a lapse included.
4. Phase 4 (2026-12-05): the profile link in the actor's `attachment`
   (`activitypub-service/ap/actor.go`, `domainLink`), sent again to
   followers' servers when the mark changes (graph-grpc-service's
   `announceMarked`, and `updated_at`), and in the Domain card the link to
   paste on the site, for a person or a channel. Tried on the development
   stack: the actor's document, and a lapse sent on as an edit.
5. The `_atproto` record as a second proof is left out (the user,
   2026-12-05): checking it needs the DID only atproto-service keeps, and
   the `_anahita` record proves a domain for everybody (Settled, 8).
6. Phase 5 (2026-12-05): tried with a real domain, rastinmehr.com, on the
   development stack: the token added as a second TXT value beside a
   channel's, found by the first Check, the mark and the About card shown,
   then removed. The docs and both changelogs were written with each
   phase. Mastodon's `rel="me"` tick is tried on a server that federates,
   after the next release.

## Contents

1. [The proof](#the-proof)
2. [What a verified domain does](#what-a-verified-domain-does)
3. [What exists](#what-exists)
4. [Out of scope](#out-of-scope)
5. [Settled](#settled)
6. [Documentation](#documentation)

## The proof

1. **One domain for each profile**, a person's, a group's or a channel's,
   by whoever may edit it. `example.org`, or a name under it,
   `news.example.org`. Stored in punycode; shown in Unicode only when each
   of its labels is in one script, the usual defence against look-alikes.
2. **A TXT record,** `_anahita.<domain>`, holding the token, `anahita-`
   and 32 hexadecimal characters, made for that profile and that domain:
   the record a channel proves its website's domain with already
   ([Channels](../../channels.md#proving-a-domain)), through the same
   `anahita-libs/domains`, built to be shared. A channel may also prove it
   by a file on its site; a profile by the record alone, the most solid
   (the user, 2026-11-23). Bluesky's `_atproto` record is not a second
   proof (Settled, 8).
3. **Looked up as a channel's is** (`domains.Checker`), and rate-limited,
   as lookups are.
4. **One profile for each domain:** a domain verified by one is refused to
   another (`domain_taken`).
5. **Checked again every day**, as a channel's domain is, by
   syndication-worker. Gone a week (`failing_since`), as a channel's proof
   lapses, it lapses: the mark goes, its owner is told by a notification,
   and it can be checked again at any time.
6. **`nodes.verified`**, kept since 2026-10-02 for this, is set by the
   check alone; an edit of the profile no longer sets it.

**Routes** (syndication-service, which keeps `verified_domains`, the
checker and the daily look; the same for each kind of profile, as
`graph-access` is; nginx sends `/people/`, `/groups/` and `/channels/`
`:id/domain` there):

| Route | What |
| --- | --- |
| `GET /:kind/:id/domain` | The domain, its state and the records that prove it |
| `PUT /:kind/:id/domain` `{ "domain": "example.org" }` | Starts, or changes, the domain: a new token; after step-up |
| `POST /:kind/:id/domain/check` | Checks now |
| `DELETE /:kind/:id/domain` | Takes it off; after step-up |

## What a verified domain does

1. **Here: a badge beside the name** wherever the name is shown, the
   profile's header, cards and posts, saying the profile is verified; the
   domain in its tooltip and in the About card (the user, 2026-11-23). The
   handle stays as it is: a domain in its place would read as a Bluesky
   handle, which a server of the fediverse cannot look up, and would hide
   the handle people elsewhere follow by. The profile's answer carries
   `verified_domain`.
2. **On the fediverse:** the profile is sent with the domain as a profile
   link (a `PropertyValue`), as Mastodon shows profile links. Mastodon ticks
   it itself when the site links back to the profile with `rel="me"`; the
   settings say so in a line, with the link to paste.
3. **On Bluesky:** nothing is changed from here.

## What exists

1. `nodes.verified`, returned on profiles; set by nobody before phase 1,
   which added `nodes.verified_domain` beside it.
2. `website_url`, one link a profile gives: unchanged, and not proof.
3. `anahita-libs/domains`: the token, the record's name, the check, as a
   channel's website uses them.
4. In syndication-service, `verified_domains`: a domain being proved or
   proved, its token, how and when, failing since; `profile_id` is "a
   channel, and later a person or a group". syndication-worker looks at
   every proof again once a day. Row 63 adds people's and groups' to the
   same table and the same daily look, not a second of each.
5. The notifications, step-up and the shared rate limiter.

## Out of scope

1. Proving a domain by a link on the site (`rel="me"`): Mastodon does that
   itself, and DNS is what the user chose.
2. Setting a Bluesky handle from here: whether an app password may is not
   settled, and Bluesky's own app does it.
3. Marks for accounts from elsewhere, and a WebFinger file for one's own
   domain.
4. Bluesky's `_atproto` record as a proof, and a line in settings on
   using the domain as a Bluesky handle (Settled, 8).

## Settled

1. **A badge beside the name, everywhere the name is** (the user,
   2026-11-23), not the domain as a handle.
2. **People, groups and channels** (the user, 2026-11-23), by whoever may
   edit the profile.
3. **A channel with a feed is verified by it** (the user, 2026-11-23: "it
   is fair to count the channel's Atom or RSS feed as an automatic proof").
   A feed is connected only once its site's domain is proved, by the record
   or the file, and looked at again each day (`not_proved`,
   [Channels](../../channels.md#proving-a-domain)): that proof is the
   channel's, with nothing more to do. A channel with no feed proves its
   domain as a person or a group does.
4. **A verified channel that adds a feed** (the user, 2026-11-23): a feed
   on its domain or under it (`domains.Site.Covers`) connects on the proof
   it has, with no second token; a feed on another domain is proved first,
   as now, and the channel keeps the domain it is verified for. Taking a
   feed off takes nothing else: the proof stands, looked at each day.
5. **The routes in syndication-service** (the user, 2026-12-05), where the
   table, the checker and the daily look are already, not in actor-service
   by a servicecall. It sets `nodes.verified` through graph-grpc-service.
6. **One lapse for every profile** (the user, 2026-12-05): gone a week, as
   a channel's proof, not three failures in a row.
7. **The mark is kept on the node** (2026-12-05): `nodes.verified_domain`
   beside `verified`, so that every profile answer, and the fediverse's
   (phase 4), carries the domain with no call to syndication-service.
8. **No `_atproto` proof** (the user, 2026-12-05): it needs the person's
   DID, which only atproto-service keeps, and no service asks another for
   it; the `_anahita` record proves a domain for Bluesky's people too.

## Documentation

1. anahita-services: `docs/profiles.md` (the domain and its routes),
   `docs/federation.md` (the profile link), `docs/channels.md` (the proof,
   shared), `docs/features.md` ("Verified profile links": yes), the API
   reference, `CHANGELOG.md`.
2. anahita-web: `docs/architecture.md` (Settings, the mark), `CHANGELOG.md`.
