# Registration and agreements

[Documentation](README.md) › Registration and agreements

Stays on this server.

How people join an installation, how invitations and the approval queue work,
how the Terms of Service and Privacy Policy are accepted, and how a new member
is walked through filling in their profile.

Its routes are in the API reference: [auth-service](api/index.html#auth-service), from [`/signup`](api/index.html#postSignup) and [`/invites`](api/index.html#postInvites) on.

## Contents

1. [Where it happens](#where-it-happens)
2. [Registration modes](#registration-modes)
3. [What signup asks for](#what-signup-asks-for)
4. [Email verification](#email-verification)
5. [Invitations](#invitations)
6. [The approval queue](#the-approval-queue)
7. [Protection against bots](#protection-against-bots)
8. [Who may sign up](#who-may-sign-up)
9. [When many come at once](#when-many-come-at-once)
10. [Terms of Service and Privacy Policy](#terms-of-service-and-privacy-policy)
11. [Onboarding](#onboarding)
12. [NodeInfo](#nodeinfo)
13. [The first super administrator](#the-first-super-administrator)
14. [Where the code is](#where-the-code-is)

## Where it happens

Signing in, signing up, accepting an invitation and confirming an email address
are all server-rendered pages on auth-service. The web app only links to them.
Passwords never pass through the web app.

| Page | Path |
| --- | --- |
| Sign up | `/signup` |
| Confirm an email address, with the emailed code | `/signup/confirm` |
| Ask for a new confirmation code | `/signup/confirm/resend` |
| Accept an invitation | `/invites/accept` |

## Registration modes

`REGISTRATION_MODE` decides how open the installation is.

| Mode | Self-serve signup | Invitations |
| --- | --- | --- |
| `open` | Anybody, once their email is confirmed | Work |
| `approval` | Anybody may apply; an administrator decides | Work |
| `invite` | None | Work |
| `closed` | None | **Do not work**, including ones already sent |

**Unset means `closed`.** An installation nobody has configured should not be
open to the internet. The production overlays (`k3s`, `generic` and `aws`) start
`closed`, and [Anahita Recipes](https://github.com/anahitasocial/anahita-recipes)
start `invite`: the first super administrator invites the next people, and
opens the door, to `approval` or `open`, when there are rules and somebody
to look after them.

`invite` is the normal state for a private community. `closed` is a kill
switch — for an abuse incident or an archived community — which is why it also
suspends invitations already sent.

## What signup asks for

| | `open` | `invite` | `approval` |
| --- | --- | --- | --- |
| Username | required | required | required |
| Email | required | from the invitation | required |
| Password | required | required | required |
| Display name | — | optional | required |
| Why do you want to join? | — | — | optional, or required with `SIGNUP_REASON=required`; at most 500 letters |
| Website | — | — | optional |

1. Passwords are at least 15 characters.
2. Usernames are 3–30 letters, numbers, `_` or `-` (Mastodon's 30), and
   share one namespace with every other profile, groups included.
3. In `approval` mode the extra fields are the request: an administrator
   cannot decide on an email address alone. The answer to "Why do you want
   to join?" is for the administrators, and does not become the profile's
   bio.
4. A display name is optional everywhere. An empty one displays as the username.
5. Avatar, bio and pronouns are for onboarding, after signing in.

## Email verification

A self-serve account cannot sign in until its email address is confirmed.
Signing up leads straight to a page waiting for a 6-digit code, which is
emailed to the address. The code is valid for 15 minutes and allows five
tries. A new one can be sent from that page, or later from
`/signup/confirm/resend`, at most three times an hour for one address.

It is a code and not a link so that it can be read on any device and typed
where the signup started, and because a link is confirmed by any mail scanner
that follows it. Signing in with an emailed code
([Signing in](signing-in.md#signing-in-with-a-code)) confirms the address too.

A request to join, in approval mode, is confirmed the same way, and only then
goes to the administrators.

Accepting an invitation confirms the address, because the invitation was
delivered to it.

An account carried over from the PHP application by its upgrade
(`migration-job/legacy/upgrade.sql`) is confirmed as of the day it joined,
since that application activated each account through a link sent to the
address.

## Invitations

| Variable | Effect |
| --- | --- |
| `INVITES_FROM` | `registered`, `administrators` (default) or `super-administrators` — the minimum role that may send invitations |
| `INVITE_PENDING_MAX` | Outstanding invitations one person may have at once. Default `5` |
| `INVITE_PENDING_MAX_ADMIN` | The same for administrators. Default `100` |

- The cap counts **outstanding** invitations only. A slot frees when one is
  accepted, expires or is revoked.
- Anybody may revoke an invitation they sent. Browsing all invitations is for
  administrators.
- Rate limits: 30 invitations an hour per sender, and 3 a day to any one
  address.

An administrator's invitations, the requests they decide and the sign-up
rules they set are in the [moderation log](moderation-log.md).

## The approval queue

In `approval` mode somebody signing up confirms their email first, and only
then joins the queue. No account exists until the request is approved. An
open server sends sign-ups here too, when a rule says to
([Who may sign up](#who-may-sign-up)) or when many come at once
([When many come at once](#when-many-come-at-once)).

Rows live in `signup_requests`. The name is deliberate: a follow request is a
request to follow, a signup request is a request to sign up. "Application" is
avoided because everywhere else in this product it means an OAuth client.

| Endpoint | Does |
| --- | --- |
| `GET /signup-requests` | Lists pending requests, oldest first; `network` or `domain` narrows it to one |
| `POST /signup-requests/:id/approve` | Creates the account |
| `POST /signup-requests/:id/reject` | Rejects the request |
| `POST /signup-requests/approve` | Approves many, `ids`, 200 at most, one after another |
| `POST /signup-requests/reject` | Rejects many, `ids`, 200 at most |

All five are for administrators. Approval checks again that the username is
still free, since somebody else may have taken it while the request waited.
Answering many goes on past those that cannot be answered and lists them
with why (`username_taken`, `already_decided`, `not_verified`, `not_found`).

Each request comes with what a flood shares: the domain of its email
address, the network it came from (`/24`, or `/64` for IPv6, as the rate
limits count them), and how many requests came from that network the same
day (UTC); and, on an open server, why it was sent here (`queued_because`:
`cap`, `away`, `domain` or `address`).

Every administrator and super administrator is emailed when the queue
stops being empty, about the request that joined it, and then once a day
while it is not, with how many wait: never once for each request. Each
mail links to `/admin/signup-requests` in the web app, a tab of its
administration area. `signup_notices` keeps when they were last told, so
that each mail goes once however many copies of auth-service run; an hourly
check sends the day's summary when nobody joins the queue that day.

`approve` and `reject` are named in the path rather than being a bare `POST`
and `DELETE` the way follow requests are answered. Ignoring a follow request is
a silent dismissal; rejecting a signup request records a decision note, stamps
the deciding administrator and sends mail.

**Invitations and the queue.** An invitation from an administrator is already a
decision, so it skips the queue. An invitation from someone who is not one
(`INVITES_FROM=registered`) is a recommendation, so in `approval` mode it joins
the queue like any other request.

Administrators work through the queue in the web app's administration area,
under Sign-up requests: they tick requests, one or many, and approve or
reject them together, and tap a request's domain or network to see only
the requests from it.

## Protection against bots

There is no CAPTCHA. The signup form uses:

1. **A honeypot field**, hidden from people. A submission that fills it in is
   shown a success page and nothing is created.
2. **A minimum fill time.** A form submitted less than 2 seconds after it was
   rendered is refused.
3. **A CSRF token** bound to the session, used once per submission.
4. **Rate limits** per source: 3 accounts an hour from one IP address, 10 an
   hour from one network (`/24` for IPv4, `/64` for IPv6), and 3 confirmation
   emails an hour to one address.

## Who may sign up

After the rules are ticked, and before anything is made, a sign-up is
screened by its email address and by the address it comes from. Four
things are asked, and the strictest answer wins:

| What | Answer |
| --- | --- |
| The administrators' email domains | Refused, or sent to approval, as each rule says |
| Throwaway email services: the open [disposable-email-domains](https://github.com/disposable-email-domains/disposable-email-domains) list, public domain, shipped with auth-service | Refused |
| A domain that cannot receive mail: no mail server (MX), a null MX, and no address of its own | Refused |
| The administrators' addresses and ranges, until each one's end | Refused, or sent to approval, as each rule says |

1. A domain covers every name under it: `example.com` covers
   `mail.example.com`.
2. A domain whose mail goes to the mail servers of a refused domain, or of
   one sent to approval, is treated as that domain: a throwaway service
   under a new name still has its old mail servers.
3. When the domain's mail servers cannot be asked (a DNS server away, or no
   answer within 4 seconds), the sign-up is not held against it.
4. **Refused** shows the form again with a plain line, and sends no mail:
   "Sign-ups with that email address are not accepted here", "That email
   address cannot receive mail", or "Sign-ups from your network are not
   accepted here right now". Which rule refused it is not said.
5. **Sent to approval** makes an open server (`REGISTRATION_MODE=open`)
   treat the sign-up as `approval` mode would: the email is confirmed, then
   it waits in [the approval queue](#the-approval-queue), with the rule's
   kind as `queued_because`. A server in `approval` mode queues everybody
   anyway.
6. Invitations are not screened: somebody vouched for the person.

The rules are kept in `signup_email_domains` and `signup_address_rules`.
An address rule is one address or a range (CIDR), stored masked
(`203.0.113.77/24` is kept as `203.0.113.0/24`); a range wider than `/8`
(`/16` for IPv6) is refused. It lasts for good, or for 1 to 1095 days.
Each rule has a note for the other administrators. A change is read at
once by the copy of auth-service that made it, and by the others within
30 seconds.

| Endpoint | Does |
| --- | --- |
| `GET /signup-rules/domains` | Lists the email domains, by name; `q` searches names and notes |
| `POST /signup-rules/domains` | Adds a domain, or changes its rule: `domain`, `action` (`refuse` or `approval`), `note` |
| `DELETE /signup-rules/domains/:domain` | Removes a domain's rule |
| `GET /signup-rules/addresses` | Lists the address rules that have not ended, newest first |
| `POST /signup-rules/addresses` | Adds an address or range, or changes its rule: `address`, `action`, `note`, `days` (0 for good) |
| `DELETE /signup-rules/addresses/:id` | Removes an address rule |

Administrators and super administrators read and change them, as they
answer the queue: in the web app, the Sign-up rules tab of the
administration area (`/admin/signup-rules`). The throwaway domains are not
listed there. `make disposable_domains` refreshes them from the open list
before a release.

## When many come at once

An open server (`REGISTRATION_MODE=open`) sends whoever signs up to the
approval queue, in place of making the account, while either is so:

| When | `queued_because` |
| --- | --- |
| The open form made `SIGNUP_DAILY_MAX` accounts today (UTC), 200 unless set; `0` for no limit | `cap` |
| No administrator or super administrator has signed in or used a session for 7 days, as Mastodon does | `away` |

1. They are told that their request waits for an answer, and confirm
   their email address as any request does.
2. The administrators are emailed once on the day the limit is reached.
   The accounts are counted in `signup_days`, one row a day.
3. "Used a session" is a refresh token made for an administrator, at a
   sign-in or a session's refresh; an administrator who stays signed in is
   about. It is read again every ten minutes.
4. Invitations are neither counted nor held back.
5. A flood that gets past is a queue, then: the administrators turn a
   network or a domain down at once ([The approval queue](#the-approval-queue)),
   and a rule keeps it out ([Who may sign up](#who-may-sign-up)).
6. Tried with 2,000 sign-ups in an hour, each from its own address: 200
   accounts, the rest in the queue, and two emails to the administrators
   ([The load test](load-test.md#results)).

## Terms of Service and Privacy Policy

Agreements are not collected at signup. They are checked **every time somebody
uses the web app**, so a revised document asks everyone again, new members and
existing ones alike.

1. **The text** lives in the web app, in `src/statics/legal/`.
2. **The versions** live beside it, in `src/statics/legal/index.js`. Raising a
   version is how a revision is published.
3. When either version is ahead of what a signed-in person accepted, the web app
   sends them to `/agreements` before anything else. The legal pages and
   support stay reachable.
4. Accepting calls `PATCH /agreements/tos` or `PATCH /agreements/privacy` for the
   signed-in person. auth-service records the version together with the time,
   IP address, user agent and operating system, which it takes from the request.
5. `TOS_URL` and `PRIVACY_URL` tell auth-service where the documents can be read,
   for links on its own pages. They default to `/legal/tos` and `/legal/privacy`
   on the web app.

This is enforced by the web app's interface, not the API.

### The server's rules

Everybody ticks the server's rules before their account is made, on the page
auth-service shows for it, and again in the web app when their version is
raised (roadmap row 102):

1. **Where an account is made:** open sign-up and a sign-up request
   (`/signup`) and an invitation's acceptance (`/invites/accept`). A
   plain checklist, a box for each rule, numbered when there are more than
   three, and the form refused (`Tick each of
   our rules to agree to it.`) unless every box is ticked at the version the
   server has now. The account is made with the agreement recorded; a request
   keeps the version it agreed to (`signup_requests.rules_accepted_version`)
   until it is approved, and the account gets it then, with where the request
   came from.
2. **Whoever installs Anahita**, its first super administrator, makes a
   promise instead, on the set-password page the boot log's link opens,
   whatever the server's rules and `SITE_RULES` say: "Anahita is built to create
   safe online spaces…", then "I won't use Anahita to:" and six things, each
   ticked. A promise to the people who will trust them, not a licence: it
   binds nobody in law, and Anahita's licences are unchanged. Its words are
   Anahita's creator's, written in the code (`auth-service/about/pledge.go`),
   not in `site.json`, so no configuration changes them. The boot log prints
   it beside the link, and auth-service logs who made it, when and from where.
   The server's own rules come to them afterwards in the web app, as to anybody.
3. **After that,** a raised version sends people to `/rules` in the web app,
   after the Terms and the Privacy Policy, ticked one at a time.

4. **The rules and their version** are the server's, in `site.json`
   ([Rules and promises](configuration.md#rules-and-promises)), served on
   `GET /site`.
5. Agreeing calls `PATCH /agreements/rules` with the version `GET /site` has
   now; any other is refused (409, `version_not_current`). It is recorded as the
   Terms are, in `auth_accounts.rules_accepted_*`, and the version agreed to is
   the `rules_agreement` claim of `/oauth/userinfo`.
6. **`SITE_RULES=off`** asks nobody but a super administrator who has never
   agreed, once: a reminder of what Anahita is not for. NodeInfo says which as
   `metadata.siteRules`.

## Onboarding

Signup asks only for a username, an email address and a password. After the
agreements, the web app walks a signed-in person with an incomplete profile
through adding an avatar, a display name, a bio and pronouns. Existing members
with an empty profile get the same walk-through on their next sign-in.

1. **Whether they have been through it** is `auth_accounts.onboarded_at`. It is
   set when the person reaches the dashboard through the flow, whether they
   completed the steps or skipped them, and only once: a profile that later
   becomes incomplete does not send them back.
2. **Whether the profile is incomplete** is read from `/oauth/userinfo`, under
   the `profile` scope: `avatar_urls` is absent when there is no avatar, and
   `has_bio` is false when the bio is empty or only whitespace.
3. **`onboarded_at`** is also on userinfo — the timestamp, or `null`.
4. Finishing calls `PATCH /onboarding` for the signed-in person, with no body.
   It answers `200` with `{ "onboarded_at": "<timestamp>" }`, and a second call
   keeps the first date.

**Who invited them** is `auth_accounts.invited_by`. It is written when an
invitation is accepted, from the invitation, and when a signup request a member
vouched for is approved. A self-serve signup has none. Onboarding shows the
inviter first among the accounts it offers to follow, and never follows anybody
on the person's behalf.

`GET /onboarding` returns it for the signed-in person, by alias:
`{ "invited_by": "<alias>" }`. It is `null` when nobody invited them, and when
the inviter's account is gone, disabled or being deleted.

**Featured accounts** are the ones onboarding offers to follow. A super
administrator features a person, a group, a website or an event from its
profile:

| Endpoint | Does |
| --- | --- |
| `PATCH /people/:id/featured` | `{ "featured": true }` or `false` |
| `PATCH /groups/:id/featured` | The same, for a group |
| `PATCH /channels/:id/featured` | The same, for a website |
| `PATCH /events/:id/featured` | The same, for an event |

Super administrators only; anybody else gets `403`. The answer is `200` when
something changed and `204` when it was already so. A disabled, archived or
deleted account cannot be featured (`409`). Featured profiles carry
`featured_at` in their JSON.

`GET /people/?featured=1`, `GET /groups/?featured=1`,
`GET /channels/?featured=1` and `GET /events/featured` list them (events
have no list of every one, so theirs has an address of its own), most
recently featured first unless `ordering` is given, through the ordinary
browse:
the viewer's relationship to each is filled in and blocked accounts are left
out. A featured account that is later disabled, archived or deleted drops out
of the list without being unfeatured.

Like the agreements, this is enforced by the web app's interface, not the API.

## NodeInfo

auth-service publishes [NodeInfo 2.1](https://nodeinfo.diaspora.software/) at
`/.well-known/nodeinfo` and `/nodeinfo/2.1`. It is the standard other fediverse
servers read, and the web app reads it too.

1. `protocols` — what the installation speaks to other servers: `activitypub`
   when its operator says that service is running (`FEDERATION_PROTOCOLS`),
   and nothing on a server that is not open to read. See
   [Federation](federation.md#setting-it-up).
2. `metadata.networks` — the networks the server takes part in, from the same
   setting: `activitypub`, `atproto`, or both. The web app's front page says
   from it that the server is part of the fediverse, of Bluesky, or both.
3. `openRegistrations` — true in `open` and `approval`. The web app shows its
   "Create account" button from this.
4. `metadata` — what the web app reads of the server, in the table below.
5. `metadata.stats` — what the server holds and handles, below.

| `metadata` | Says |
| --- | --- |
| `nodeName`, `nodeDescription`, `logoUrl` | The server's name, its description and its logo |
| `registrationMode`, `approvalRequired`, `invitationsAccepted` | How people join ([The approval queue](#the-approval-queue), [Invitations](#invitations)) |
| `invitesFrom`, `groupsFrom`, `eventsFrom`, `channelsFrom`, `locationsFrom` | The least account type that may invite, or make a group, an event, a channel or a location |
| `readAccess`, `minContentAccess` | What somebody not signed in may read, `public`, `preview` or `registered`, and the widest audience anything new may have ([Privacy](privacy.md#what-the-installation-allows)) |
| `networks` | `activitypub`, `atproto`, or both |
| `offers` | The kinds of profile and of post the server offers, `profiles` and `posts`, and `messages`, whether message-service is on ([What a server offers](instance-features.md)) |
| `photoMaxFiles`, `postMaxLength`, `postLinkLength` | The most pictures in one post; a post's longest text, and what a link counts for in it |
| `videoUploads`, `videoMaxBytes`, `videoMaxSeconds`, `animationMaxBytes`, `animationMaxSeconds` | Whether videos may be posted, and how big and long a video and an animation may be |
| `audioUploads`, `audioRecording`, `audioMaxBytes`, `audioMaxSeconds`, `audioMaxFiles` | Whether sound may be posted and recorded, how big and long, and the most recordings in an album |
| `siteRules`, `spamRemovalMaxDays`, `accountGraceDays` | Whether people agree to the server's rules; how far back removal as spam reaches; how long a deleted profile can be restored |
| `termsOfServiceUrl`, `privacyPolicyUrl`, `supportEmail`, `supportPhone`, `supportWebsite` | The server's terms and policy, and how to reach it |

### Its numbers

`usage` says this server's own people and posts, as the standard has it and
FediDB reads it. A server with few people of its own may be busy with many
elsewhere, so `metadata.stats` says the rest (roadmap row 233):

| `metadata.stats` | Counted |
| --- | --- |
| `people`, `groups`, `events` | Here (`local`), live, and kept from other servers (`fediverse`, and `bluesky` for people), not deleted |
| `eventsComingUp` | The same events, not cancelled, whose start is still to come |
| `activeMonth` | People here who visited in the last 30 days (`local`), and people of other servers whose posts reached this server in them (`elsewhere`) |
| `nodes`, `edges` | Everything kept |
| `lastMonth` | Nodes and edges made in the last 30 days (`items`), posts sent to the fediverse, and things written to Bluesky |
| `countedAt` | When it was counted |

graph-grpc-service counts them when it starts and every hour after, never
on a request, and auth-service asks for the last count
(`ReadServerStats`). Counts alone: nothing names or picks out anybody, and
every live profile counts, whoever may see it. What is still here is what
is counted: what was sent is counted by what is kept of it. Left out on a
server closed to anybody not signed in (`readAccess` `registered`), and
until the first count. The web app shows five of them on its default Home.

## The first super administrator

Nothing in signup can create a super administrator. On a fresh database, set
`SUPER_ADMIN_EMAIL` (and optionally `SUPER_ADMIN_USERNAME` and
`SUPER_ADMIN_NAME`) and start auth-service:

1. If no active super administrator exists, it creates the account with an
   unusable password and a confirmed email address.
2. It prints a set-password link, valid for 48 hours, to its log, and also
   emails it. The log works before SMTP is configured:

   ~~~sh
   docker compose logs auth-service | grep "super admin seed"
   ~~~

3. On an installation that already has a super administrator it does nothing,
   so the variable can stay set.

## Where the code is

| What | Where |
| --- | --- |
| Registration modes, invitation settings, agreement links | `auth-service/config/bootstrap.go` (`GetRegistrationMode`, `AllowsSelfServeRegistration`, `MayInvite`, `GetInvitePendingMax`); settings `REGISTRATION_MODE`, `INVITES_FROM`, `INVITE_PENDING_MAX`, `INVITE_PENDING_MAX_ADMIN`, `TOS_URL`, `PRIVACY_URL`. Checked by `auth-service/config/registration_test.go` |
| Signup and protection against bots | `auth-service/cmd/api/handlers/signup.go` (`looksAutomated`), `auth-service/requests/signup.go`, `auth-service/cmd/api/handlers/rate_limit.go` |
| Email verification | `auth-service/cmd/api/handlers/signup_confirm.go`, `signup_confirm_test.go` |
| Invitations | `auth-service/cmd/api/handlers/invite.go`, `invite_accept.go`, `auth-service/cmd/api/permissions/invite.go`, table `tokens` (type `invite`) |
| The approval queue | `auth-service/cmd/api/handlers/signup_requests.go`, `auth-service/data/repositories/signup_requests.go`, table `signup_requests` |
| Who may sign up | `auth-service/screening/` (`Screen`, `disposable_email_domains.txt`), `auth-service/cmd/api/handlers/signup_rules.go`, `auth-service/data/repositories/signup_rules.go`, tables `signup_email_domains` and `signup_address_rules` |
| When many come at once | `auth-service/cmd/api/handlers/signup_floods.go` (`floodGate`, `queueJoined`, `WatchSignupQueue`), `auth-service/data/repositories/signup_floods.go`, tables `signup_days` and `signup_notices`; settings `SIGNUP_DAILY_MAX`, `SIGNUP_REASON` |
| Terms of Service and Privacy Policy | `auth-service/cmd/api/handlers/agreements.go`, the `tos_accepted_*` and `pp_accepted_*` columns of table `auth_accounts` |
| Onboarding | `auth-service/cmd/api/handlers/onboarding.go`, `onboarding_test.go`; `onboarded_at` and `invited_by` in table `auth_accounts` |
| Featured profiles | `actor-service/cmd/api/handlers/person.go` and `group.go` (`EditFeatured`, which `channel.go` and `event.go` share), `featured_at` in table `nodes` |
| NodeInfo | `auth-service/cmd/api/handlers/node_info.go` (`federationProtocols`); setting `FEDERATION_PROTOCOLS` |
| The first super administrator | `auth-service/data/services/super_admin_seed.go` (`SeedSuperAdmin`); settings `SUPER_ADMIN_EMAIL`, `SUPER_ADMIN_USERNAME`, `SUPER_ADMIN_NAME` |
