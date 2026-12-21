# Anahita as an AT Protocol server (item 51)

*Roadmap row 72 of anahita-web. Recorded on 2026-10-14 at the user's
asking; planned again on 2026-12-21, **for Q2 2027, once the mobile app
(row 138) and the command-line client (row 67) are out**.*

## The question

Asked by the user on 2026-10-14: how much work would it be for Anahita to be
an atproto server, the way it is an ActivityPub one, and can it be both?
Asked again on 2026-12-21: what it takes to be a PDS rather than a Bluesky
app, whether somebody can bring their Bluesky account with them, and where
atproto's spaces fit.

## Where things stand

- **On the fediverse Anahita is a server.** Anybody who turns federation on
  is `@name@your-server.example`, with a signing key Anahita keeps; other
  servers deliver to its inbox and it delivers to theirs.
- **On Bluesky Anahita is an app.** A person connects the Bluesky account
  they already have (a handle and an app password), and Anahita writes to
  their own data server (PDS) as them and listens for what comes back
  ([Federation](../federation.md)). It hosts nobody's repository and gives
  nobody a Bluesky identity. Somebody with no Bluesky account is not on
  Bluesky at all.

## What it would be

**Both, not one in place of the other.** A person would have two
identities, `@ana@your-server.example` on the fediverse and
`ana.your-server.example` on Bluesky; somebody whose account is elsewhere
still connects it as now.

| | A Bluesky app (now) | With a PDS beside it |
| --- | --- | --- |
| Somebody with no Bluesky account | Not on Bluesky | Gets `name.your-server.example`, with nothing to do |
| Signing in to Bluesky | An app password, made and pasted | None: the account is the server's |
| Where their Bluesky posts are kept | Their own PDS, Bluesky's for most | This server, in its operator's care |
| For the operator | Nothing more to run | A program of its own, with its databases, upgrades, backups and email |
| Who answers for it | Bluesky | The operator holds the identity keys, and answers for what it hosts |

Anahita would not write its own atproto server. It would run Bluesky's own
PDS beside the services, and `atproto-service` would look after it:

1. **The PDS** at `pds.your-server.example`: its pictures in the server's
   S3-compatible storage; its databases on a volume that is backed up.
2. **Handles under the server's domain:** `name.your-server.example`,
   proven by `/.well-known/atproto-did` on each subdomain, with wildcard DNS
   and a wildcard certificate; names the server uses itself (`api`,
   `auth`, `pds` and the like) kept back.
3. **Accounts made on request:** turning Bluesky on creates the person's
   account on the server's PDS, with a DID, its credentials kept encrypted
   as connected accounts' are now.
4. **Writing and reading: mostly built.** Posts, pictures, replies, likes,
   reposts and follows are written to a PDS already, and what comes back is
   listened for; hosted accounts would be written to the server's own.
5. **Joining the network:** asked for in Bluesky's channel for PDS
   administrators; Bluesky's relay then crawls it.
6. **Leaving with one's identity.** By default the PDS, which is to say the
   operator, holds each person's identity keys. A person can add a
   recovery key of their own and move their account, identity and all, to
   another server.

## Bringing a Bluesky account here

Asked by the user on 2026-12-21. AT Protocol is made for it, and Bluesky
lets an account move back to its own PDS too.

1. **The account keeps its DID,** its lasting identity. Its followers stay
   with it: their follows name the DID, not a server.
2. **What it follows, its posts, likes and pictures** are records in its
   repository, copied whole: the repository, its pictures, its preferences.
3. **Its handle** becomes `name.your-server.example`, or stays its own
   domain.
4. **The steps:** a code the old PDS emails, then the directory of
   identities (PLC) told that the account now lives here, as
   `goat account migrate` does. In Anahita, **Move your Bluesky account
   here**, under Federated.
5. **Nothing left half-done:** a move that stops midway can leave the
   account broken until it ends, so each step is checked and a move can be
   taken up again where it stopped; the page says to keep a copy first.

## Spaces, later

Spaces (public beta since 2026-12-01, enabled across the network) hold data
that is not public: a space has one account as its authority, which says who
is in it; each member's records stay on their own PDS; nothing goes through
the relays. They are access control, not encryption.

1. **Where they fit Anahita:** a private group's posts in a space whose
   authority is the group; an event's for the people invited; perhaps
   followers-only posts, though a space does not follow the social graph by
   itself.
2. **Why later:** only apps that read a space's type show it, and no shared
   format for groups exists yet (Atmosphere Groups is building one); the
   specification is still a proposal. A group or an event needs an account
   of its own to be an authority, which this plan's PDS gives.
3. **Looked at again in mid-2027,** once the specification is settled and a
   format for groups has taken hold.

## Before it

**Signing in to Bluesky with OAuth,** in place of app passwords, for
connected accounts: nobody makes and pastes a password, and spaces' access
is asked for in OAuth's scopes. Worth doing on its own; about 1½–2 days, a
row of its own when this is taken up.

## Bluesky's limits

As found on 2026-12-21:

1. A new PDS joins by asking in Bluesky's channel for PDS administrators.
2. Bluesky's relay holds a new PDS to 50 events a second, 1,500 an hour and
   10,000 a day: plenty for a server of banu.io's size. Bluesky says these
   will change.
3. Bluesky moved to new relays in January 2026, and some PDSes have since
   waited to be picked up: allow a few days for it.

The worry of 2026-10-14, that Bluesky caps how many accounts a new PDS may
host, is now a limit on how fast it may write, not on its size.

## Size

About **7–9½ days**, and a few days of waiting for the relay:

| Part | Days |
| --- | --- |
| The PDS in compose and Kubernetes, pictures in S3, its databases backed up, TLS, its email | 1½–2 |
| Handles under the server's domain: wildcard DNS and certificate, `/.well-known/atproto-did`, names kept back | ½–1 |
| Accounts on request, hosted or connected, deleting and purging, leaving with one's identity | 1½–2 |
| The existing writer and listener for hosted accounts | 1 |
| Moving a Bluesky account here | 1½–2 |
| banu.io: deploying it, asking the relay, trying it on the real network, the docs | 1–1½ |

## To keep in mind

1. **Perhaps a repository of its own,** an optional part an operator adds,
   rather than inside anahita-services: the PDS is a separate program
   (Node.js, with its own databases) with its own upgrades and backups,
   and most servers, small ones above all, would leave it off.
2. **A hostname kept for good.** Identities made in the PLC directory are as
   good as permanent, so a hostname used for trying it must never be
   reused.
3. **Public only.** atproto repositories are public: a members-only server
   leaves it off, as it does ActivityPub, and only public posts go to it.

## Depends on

Row 26 (AT Protocol, done) and row 35 (Bluesky leftovers, done); OAuth for
Bluesky before it, above.
