# Documentation

Documentation for anahita-services, the Go microservices behind Anahita.

## Where to begin

Ways in, by what you are doing. Each is a short page of links, in the
order to read them.

| To | Read |
| --- | --- |
| Understand the ideas behind it | [Why Anahita](why-anahita.md) |
| Put a server on the web | [Setting up](setting-up.md) |
| Change how it looks, what it says and what it allows | [Customising](customising.md) |
| Run it from day to day: upgrades, storage, accounts, reports | [Operating](operating.md) |
| Write an app or a service against it | [Developing](developing.md) |
| Ask an AI agent about Anahita, from the docs | [Anahita MCP](ai-agents.md) |
| Call the services from your own, over gRPC | [Services over gRPC](grpc.md) |
| Know what the licences allow | [Licensing](licensing.md) |

Each page about a feature says first where what it describes goes: "On the
fediverse and Bluesky", "On the fediverse; not on Bluesky" or "Stays on this
server", and what differs within the page. So does each part of the
[API reference](api/index.html).

Changing Anahita's own code? Begin with [AGENTS.md](../AGENTS.md).

## Contents

The pages, grouped by what they are about, each group in the order to read it.

### Start here

1. [Getting started](getting-started.md) — running the stack locally
   1. [Requirements](getting-started.md#requirements)
   2. [Configure](getting-started.md#configure)
   3. [Starting](getting-started.md#starting)
   4. [First run](getting-started.md#first-run)
   5. [Developing](getting-started.md#developing)
   6. [Tests](getting-started.md#tests)
   7. [Other targets](getting-started.md#other-targets)
   8. [With an AI agent](getting-started.md#with-an-ai-agent)
2. [Setting up](setting-up.md) — putting a server on the web, step by step
3. [Configuration](configuration.md) — every environment variable
   1. [Shared](configuration.md#shared)
   2. [Client addresses](configuration.md#client-addresses)
   3. [Internal calls](configuration.md#internal-calls)
   4. [Server identity](configuration.md#server-identity)
   5. [Registration](configuration.md#registration)
   6. [Privacy of the installation](configuration.md#privacy-of-the-installation)
   7. [First super administrator](configuration.md#first-super-administrator)
   8. [OAuth signing and encryption](configuration.md#oauth-signing-and-encryption)
   9. [Storage](configuration.md#storage)
   10. [Locations](configuration.md#locations)
   11. [Notifications](configuration.md#notifications)
   12. [Trending](configuration.md#trending)
   13. [Mail](configuration.md#mail)
   14. [Abuse reports](configuration.md#abuse-reports)
   15. [Account cleanup](configuration.md#account-cleanup)
   16. [Appeals](configuration.md#appeals)
   17. [The web shell](configuration.md#the-web-shell)
   18. [Video](configuration.md#video)
   19. [Download your data](configuration.md#download-your-data)
4. [Deploying](deploying.md) — a live server on Kubernetes, on any provider
   1. [What you need](deploying.md#what-you-need)
   2. [How the manifests are laid out](deploying.md#how-the-manifests-are-laid-out)
   3. [Hostnames](deploying.md#hostnames)
   4. [First deployment](deploying.md#first-deployment)
   5. [Certificates between the services](deploying.md#certificates-between-the-services)
   6. [Object storage](deploying.md#object-storage)
   7. [Database, Valkey and RabbitMQ](deploying.md#database-valkey-and-rabbitmq)
   8. [On AWS](deploying.md#on-aws)
   9. [Joining the fediverse](deploying.md#joining-the-fediverse)
   10. [Upgrading](deploying.md#upgrading)
   11. [Running more than one copy of a service](deploying.md#running-more-than-one-copy-of-a-service)
   12. [Trying it on your own machine](deploying.md#trying-it-on-your-own-machine)
   13. [One machine without Kubernetes](deploying.md#one-machine-without-kubernetes)
5. [Deploying on EKS](deploying-eks.md) — an example of a server on Amazon EKS, with RDS, ElastiCache, S3 and SES, its costs, and deleting it all
6. [Releases](releases.md) — Embryo and Birth, what a version number says, and how Anahita Web and the other clients follow the services' releases
   1. [With Anahita Web](releases.md#with-anahita-web)
   2. [Version numbers](releases.md#version-numbers)
   3. [Making one](releases.md#making-one)
   4. [What is rebuilt](releases.md#what-is-rebuilt)
7. [Licensing](licensing.md) — what the licences allow, for running a server and for building on it

### AI agents

1. [Anahita MCP](ai-agents.md) — the docs and the API reference in Claude, Gemini, Cursor or VS Code, over MCP
   1. [Adding it](ai-agents.md#adding-it)
   2. [What it can do](ai-agents.md#what-it-can-do)
   3. [What it keeps](ai-agents.md#what-it-keeps)
   4. [Without MCP](ai-agents.md#without-mcp)
   5. [Your own copy](ai-agents.md#your-own-copy)

### Concepts

1. [Why Anahita](why-anahita.md) — the choices behind it: software for a community, the principles, what it does not do, and why two networks
2. [The graph](the-graph.md) — nodes and edges: how their types are named, every kind there is, and who may see a node
3. [How things are found](how-things-are-found.md) — the home page, custom feeds, search, suggestions and trending: what each orders by, and what is never used
4. [Features](features.md) — what Anahita does, by the 128 questions FediDB compares fediverse software by, and what is not built yet

### Run a server

1. [Operating](operating.md) — from day to day: upgrades, storage, accounts, reports
2. [Customising](customising.md) — how it looks, what it says and what it allows
3. [Registration and agreements](registration.md) — how people join
   1. [Where it happens](registration.md#where-it-happens)
   2. [Registration modes](registration.md#registration-modes)
   3. [What signup asks for](registration.md#what-signup-asks-for)
   4. [Email verification](registration.md#email-verification)
   5. [Invitations](registration.md#invitations)
   6. [The approval queue](registration.md#the-approval-queue)
   7. [Protection against bots](registration.md#protection-against-bots)
   8. [Terms of Service and Privacy Policy](registration.md#terms-of-service-and-privacy-policy)
   9. [Onboarding](registration.md#onboarding)
   10. [NodeInfo](registration.md#nodeinfo)
   11. [The first super administrator](registration.md#the-first-super-administrator)
   12. [Where the code is](registration.md#where-the-code-is)
4. [Privacy](privacy.md) — who can see a post, a profile and the server, and the settings an installation makes
   1. [The audiences](privacy.md#the-audiences)
   2. [Who can see a post](privacy.md#who-can-see-a-post)
   3. [Who can see a profile or a group](privacy.md#who-can-see-a-profile-or-a-group)
   4. [What the installation allows](privacy.md#what-the-installation-allows)
   5. [Setting them](privacy.md#setting-them)
   6. [Checking them](privacy.md#checking-them)
   7. [What the web app does](privacy.md#what-the-web-app-does)
   8. [Where it is enforced, and how it is tested](privacy.md#where-it-is-enforced-and-how-it-is-tested)
   9. [Federation](privacy.md#federation)
5. [Post-quantum encryption](post-quantum.md) — which connections are safe from a quantum computer already, which are not yet, and how to check them
   1. [Why now](post-quantum.md#why-now)
   2. [What is post-quantum today](post-quantum.md#what-is-post-quantum-today)
   3. [What is not yet](post-quantum.md#what-is-not-yet)
   4. [Signatures and certificates](post-quantum.md#signatures-and-certificates)
   5. [Checking a connection](post-quantum.md#checking-a-connection)
   6. [Turning it off](post-quantum.md#turning-it-off)
   7. [Where it is set](post-quantum.md#where-it-is-set)
6. [Abuse reports](abuse-reports.md) — reporting, the reasons list, and what administrators do
   1. [Reports and cases](abuse-reports.md#reports-and-cases)
   2. [Reporting something](abuse-reports.md#reporting-something)
   3. [The reasons list](abuse-reports.md#the-reasons-list)
   4. [Using your own reasons](abuse-reports.md#using-your-own-reasons)
   5. [Breaking a rule](abuse-reports.md#breaking-a-rule)
   6. [A group's own reports](abuse-reports.md#a-groups-own-reports)
   7. [What administrators do](abuse-reports.md#what-administrators-do)
   8. [When the reported thing is deleted](abuse-reports.md#when-the-reported-thing-is-deleted)
   9. [Who sees what](abuse-reports.md#who-sees-what)
   10. [Where the code is](abuse-reports.md#where-the-code-is)
7. [Moderation log](moderation-log.md) — what administrators do, recorded for good and read by every administrator
   1. [What is recorded](moderation-log.md#what-is-recorded)
   2. [What is not](moderation-log.md#what-is-not)
   3. [An entry](moderation-log.md#an-entry)
   4. [Reading it](moderation-log.md#reading-it)
   5. [What the web app does](moderation-log.md#what-the-web-app-does)
   6. [Before it was built](moderation-log.md#before-it-was-built)
   7. [Where the code is](moderation-log.md#where-the-code-is)
8. [Appeals](appeals.md) — asking once for an administrators' decision to be looked at again, and its answer
   1. [What can be appealed](appeals.md#what-can-be-appealed)
   2. [Being told](appeals.md#being-told)
   3. [Appealing](appeals.md#appealing)
   4. [Answering](appeals.md#answering)
   5. [Groups and other servers](appeals.md#groups-and-other-servers)
   6. [What the web app does](appeals.md#what-the-web-app-does)
   7. [Where the code is](appeals.md#where-the-code-is)
9. [Account lifecycle](account-lifecycle.md) — disabling, archiving, deleting, purging, and clearing out unused accounts
   1. [The four states](account-lifecycle.md#the-four-states)
   2. [Deleting and the 30 days](account-lifecycle.md#deleting-and-the-30-days)
   3. [What a purge removes](account-lifecycle.md#what-a-purge-removes)
   4. [What a purge leaves](account-lifecycle.md#what-a-purge-leaves)
   5. [Purging now](account-lifecycle.md#purging-now)
   6. [The accounts list](account-lifecycle.md#the-accounts-list)
   7. [The sweeper](account-lifecycle.md#the-sweeper)
   8. [Groups left without an administrator](account-lifecycle.md#groups-left-without-an-administrator)
   9. [Where the code is](account-lifecycle.md#where-the-code-is)
10. [What a server offers](instance-features.md) — instance.json: the kinds of profile and of post a server offers, and what it leaves out
   1. [The file](instance-features.md#the-file)
   2. [What follows from it](instance-features.md#what-follows-from-it)
   3. [Video and sound](instance-features.md#video-and-sound)
   4. [Giving a server its own](instance-features.md#giving-a-server-its-own)
   5. [Where the code is](instance-features.md#where-the-code-is)
11. [The load test](load-test.md) — many sign-ups at once, and the first quarter of an hour of the people they make, tried on the development stack
   1. [What it does](load-test.md#what-it-does)
   2. [Before](load-test.md#before)
   3. [Running it](load-test.md#running-it)
   4. [After](load-test.md#after)
   5. [Results](load-test.md#results)
   6. [Where the code is](load-test.md#where-the-code-is)

### Profiles

What every profile has, then each kind's own. The API reference has the same
five, under Profiles.

1. [Profiles](profiles.md) — what every person, group, event and channel has alike, and each kind's address
   1. [What every profile has](profiles.md#what-every-profile-has)
   2. [Its address](profiles.md#its-address)
   3. [Its admins](profiles.md#its-admins)
   4. [The API](profiles.md#the-api)
   5. [Where the code is](profiles.md#where-the-code-is)
2. [People](people.md) — somebody with an account: what only a person has
   1. [Their account](people.md#their-account)
   2. [What only a person has](people.md#what-only-a-person-has)
   3. [The API](people.md#the-api)
   4. [Where the code is](people.md#where-the-code-is)
3. [Groups](groups.md) — made by members, looked after by admins, followed by people
   1. [Making one](groups.md#making-one)
   2. [What only a group has](groups.md#what-only-a-group-has)
   3. [The API](groups.md#the-api)
   4. [Where the code is](groups.md#where-the-code-is)
4. [Events](events.md) — a group with a time and a place: going or maybe, what is on, reminders
   1. [Who may do what](events.md#who-may-do-what)
   2. [What is on](events.md#what-is-on)
   3. [Reminders and when it is over](events.md#reminders-and-when-it-is-over)
   4. [The API](events.md#the-api)
   5. [Where the code is](events.md#where-the-code-is)
5. [Channels](channels.md) — a profile for an organization or a project that only its admins post on, as it: what it posts, who wrote it, its privacy and events, and a website's feed it may read
   1. [Who does what](channels.md#who-does-what)
   2. [Making a channel](channels.md#making-a-channel)
   3. [What it posts](channels.md#what-it-posts)
   4. [Who wrote it](channels.md#who-wrote-it)
   5. [Replies as the channel](channels.md#replies-as-the-channel)
   6. [Privacy](channels.md#privacy)
   7. [Events](channels.md#events)
   8. [Its feed](channels.md#its-feed)
   9. [Proving a domain](channels.md#proving-a-domain)
   10. [Reading the feed](channels.md#reading-the-feed)
   11. [The feed's notes](channels.md#the-feeds-notes)
   12. [On the fediverse](channels.md#on-the-fediverse)
   13. [On Bluesky](channels.md#on-bluesky)
   14. [WebSub](channels.md#websub)
   15. [Pausing and starting again](channels.md#pausing-and-starting-again)
   16. [Settings](channels.md#settings)
   17. [The tables](channels.md#the-tables)
   18. [Endpoints](channels.md#endpoints)
   19. [What is not built](channels.md#what-is-not-built)
   20. [Where the code is](channels.md#where-the-code-is)

### Accounts and the graph

1. [Signing in](signing-in.md) — passwords, passkeys, emailed codes and their limits
   1. [The ways in](signing-in.md#the-ways-in)
   2. [Signing in with a code](signing-in.md#signing-in-with-a-code)
   3. [What a code can and cannot do](signing-in.md#what-a-code-can-and-cannot-do)
   4. [Limits](signing-in.md#limits)
   5. [How codes are kept](signing-in.md#how-codes-are-kept)
   6. [Resetting a forgotten password](signing-in.md#resetting-a-forgotten-password)
   7. [Changing an email address](signing-in.md#changing-an-email-address)
   8. [Adding text messages later](signing-in.md#adding-text-messages-later)
   9. [Where the code is](signing-in.md#where-the-code-is)
2. [Permissions](permissions.md) — who can post, reply, like and add followers
   1. [Two separate settings](permissions.md#two-separate-settings)
   2. [Access levels](permissions.md#access-levels)
   3. [A members-only installation](permissions.md#a-members-only-installation)
   4. [Who is always allowed](permissions.md#who-is-always-allowed)
   5. [Seeing posts](permissions.md#seeing-posts)
   6. [Choosing who can see a post](permissions.md#choosing-who-can-see-a-post)
   7. [Posting](permissions.md#posting)
   8. [Replies](permissions.md#replies)
   9. [Likes](permissions.md#likes)
   10. [Following](permissions.md#following)
   11. [Invitations](permissions.md#invitations)
   12. [Events](permissions.md#events)
   13. [Reposts](permissions.md#reposts)
   14. [Mentions](permissions.md#mentions)
   15. [People in pictures and videos](permissions.md#people-in-pictures-and-videos)
   16. [Quotes](permissions.md#quotes)
   17. [Saved posts](permissions.md#saved-posts)
   18. [Pinned posts](permissions.md#pinned-posts)
   19. [Downloading photos and videos](permissions.md#downloading-photos-and-videos)
   20. [Custom feeds](permissions.md#custom-feeds)
   21. [Suggestions](permissions.md#suggestions)
   22. [Reporting](permissions.md#reporting)
   23. [Removing accounts](permissions.md#removing-accounts)
   24. [The defaults](permissions.md#the-defaults)
   25. [What profile owners can change](permissions.md#what-profile-owners-can-change)
   26. [Accepted values](permissions.md#accepted-values)
   27. [Where the code is](permissions.md#where-the-code-is)
3. [Notifications](notifications.md) — what people are told in the app, never by email: the kinds, who is told and who never is, and how a notification goes with what it tells of
   1. [No email](notifications.md#no-email)
   2. [What a notification is](notifications.md#what-a-notification-is)
   3. [The kinds](notifications.md#the-kinds)
   4. [Only what its reader may see](notifications.md#only-what-its-reader-may-see)
   5. [Who is never told](notifications.md#who-is-never-told)
   6. [When what it tells of goes](notifications.md#when-what-it-tells-of-goes)
   7. [Choosing what one is told about](notifications.md#choosing-what-one-is-told-about)
   8. [Several as one](notifications.md#several-as-one)
   9. [What can be done from one](notifications.md#what-can-be-done-from-one)
   10. [Read, and how long they are kept](notifications.md#read-and-how-long-they-are-kept)
   11. [Delivery](notifications.md#delivery)
   12. [The API](notifications.md#the-api)
4. [Recommendations](recommendations.md) — suggestions of who to follow: the contract, the reasons, who is never suggested, and running without it
   1. [The contract](recommendations.md#the-contract)
   2. [Why somebody is suggested](recommendations.md#why-somebody-is-suggested)
   3. [Who is never suggested](recommendations.md#who-is-never-suggested)
   4. [What each person chooses](recommendations.md#what-each-person-chooses)
   5. [Not interested](recommendations.md#not-interested)
   6. [Related posts and similar profiles](recommendations.md#related-posts-and-similar-profiles)
   7. [Running it, and not running it](recommendations.md#running-it-and-not-running-it)
   8. [Where the code is](recommendations.md#where-the-code-is)
   9. [What is not built](recommendations.md#what-is-not-built)
5. [Download your data](data-export.md) — a person's copy of everything they put here: asking for it, what is in it, and how long it is kept
   1. [The parts](data-export.md#the-parts)
   2. [Asking for one](data-export.md#asking-for-one)
   3. [What is in an archive](data-export.md#what-is-in-an-archive)
   4. [What is not](data-export.md#what-is-not)
   5. [How it is made](data-export.md#how-it-is-made)
   6. [Keeping and deleting](data-export.md#keeping-and-deleting)
   7. [Endpoints](data-export.md#endpoints)
   8. [Settings](data-export.md#settings)
   9. [Running it, and not running it](data-export.md#running-it-and-not-running-it)
   10. [Where the code is](data-export.md#where-the-code-is)
   11. [What is not built](data-export.md#what-is-not-built)
6. [Bring your lists in](imports.md) — who somebody follows, blocks and mutes, and what they saved, from another Anahita's download or a CSV of Mastodon's or Misskey's
   1. [What a file may be](imports.md#what-a-file-may-be)
   2. [How each line is done](imports.md#how-each-line-is-done)
   3. [What could not be done](imports.md#what-could-not-be-done)
   4. [Limits](imports.md#limits)
   5. [Endpoints](imports.md#endpoints)
   6. [The parts](imports.md#the-parts)
   7. [Where the code is](imports.md#where-the-code-is)
   8. [What is not built](imports.md#what-is-not-built)
7. [Messages](messages.md) — chats between people here, on the fediverse and on Bluesky: who may message whom, requests, admins and the invite link, and how they are encrypted, at rest and on every hop
   1. [Who may message whom](messages.md#who-may-message-whom)
   2. [Chats and requests](messages.md#chats-and-requests)
   3. [Admins, and the invite link](messages.md#admins-and-the-invite-link)
   4. [Becoming a group](messages.md#becoming-a-group)
   5. [What a message holds](messages.md#what-a-message-holds)
   6. [Kept encrypted](messages.md#kept-encrypted)
   7. [Reading, leaving and deleting](messages.md#reading-leaving-and-deleting)
   8. [Mentions](messages.md#mentions)
   9. [Blocks](messages.md#blocks)
   10. [Translating](messages.md#translating)
   11. [Reports](messages.md#reports)
   12. [Downloads and purging](messages.md#downloads-and-purging)
   13. [The fediverse](messages.md#the-fediverse)
   14. [Bluesky](messages.md#bluesky)
   15. [A server without messages](messages.md#a-server-without-messages)
   16. [Limits and settings](messages.md#limits-and-settings)
   17. [Where the code is](messages.md#where-the-code-is)

### Posts

1. [Photo posts](photos.md) — several images in one post: uploading, storing, changing and removing them
   1. [One post, several images](photos.md#one-post-several-images)
   2. [Posting](photos.md#posting)
   3. [What is stored](photos.md#what-is-stored)
   4. [Reading](photos.md#reading)
   5. [Describing a post's images](photos.md#describing-a-posts-images)
   6. [Downloading](photos.md#downloading)
   7. [Removal](photos.md#removal)
   8. [Limits](photos.md#limits)
   9. [Where the code is](photos.md#where-the-code-is)
   10. [What is not built](photos.md#what-is-not-built)
2. [Videos](videos.md) — a video sent straight to storage, the worker that makes a post of it, and how it is played
   1. [The parts](videos.md#the-parts)
   2. [Sending a video](videos.md#sending-a-video)
   3. [What the worker does](videos.md#what-the-worker-does)
   4. [What a file has to be](videos.md#what-a-file-has-to-be)
   5. [The post](videos.md#the-post)
   6. [In a thread](videos.md#in-a-thread)
   7. [Playing it](videos.md#playing-it)
   8. [Sizes](videos.md#sizes)
   9. [GIFs and animated PNGs](videos.md#gifs-and-animated-pngs)
   10. [Downloading](videos.md#downloading)
   11. [Audio posts](videos.md#audio-posts), a pointer to [Audio posts](audio.md)
   12. [Videos from other servers](videos.md#videos-from-other-servers)
   13. [Endpoints](videos.md#endpoints)
   14. [Settings](videos.md#settings)
   15. [Storage](videos.md#storage)
   16. [Running it, and not running it](videos.md#running-it-and-not-running-it)
   17. [Where the code is](videos.md#where-the-code-is)
   18. [What is not built](videos.md#what-is-not-built)
3. [Audio posts](audio.md) — a sound posted or recorded: one M4A at an even loudness, its cover, its waveform, its listening card, and how it goes to other servers
   1. [Posting one](audio.md#posting-one)
   2. [What the worker does](audio.md#what-the-worker-does)
   3. [The post](audio.md#the-post)
   4. [Covers](audio.md#covers)
   5. [The listening card](audio.md#the-listening-card)
   6. [Elsewhere](audio.md#elsewhere)
   7. [Downloading and removing](audio.md#downloading-and-removing)
   8. [Endpoints](audio.md#endpoints)
   9. [Settings](audio.md#settings)
   10. [What is not built](audio.md#what-is-not-built)
4. [Collections](collections.md) — posts gathered and put in order by somebody: what is in one, who sees what, and its routes
   1. [What a collection is](collections.md#what-a-collection-is)
   2. [What is in it](collections.md#what-is-in-it)
   3. [Who sees what](collections.md#who-sees-what)
   4. [Routes](collections.md#routes)
   5. [Where the code is](collections.md#where-the-code-is)
   6. [What is not built](collections.md#what-is-not-built)
5. [Link previews](link-previews.md) — the card a note carries for a link: fetching a page safely, the picture, and how long a preview is kept
   1. [Two halves](link-previews.md#two-halves)
   2. [Fetching a page safely](link-previews.md#fetching-a-page-safely)
   3. [What is read from the page](link-previews.md#what-is-read-from-the-page)
   4. [The picture](link-previews.md#the-picture)
   5. [How long a preview is kept](link-previews.md#how-long-a-preview-is-kept)
   6. [Endpoints](link-previews.md#endpoints)
   7. [The card on a note](link-previews.md#the-card-on-a-note)
   8. [Running it, and not running it](link-previews.md#running-it-and-not-running-it)
   9. [Cards in long writing](link-previews.md#cards-in-long-writing)
   10. [Where the code is](link-previews.md#where-the-code-is)
   11. [What is not built](link-previews.md#what-is-not-built)
6. [Translation](translation.md) — a post, a profile's About text or a message in the reader's language: the providers, which may go to DeepL, a post's own words only, a language detected, and messages
   1. [Why the server translates](translation.md#why-the-server-translates)
   2. [Providers](translation.md#providers)
   3. [Which posts go where](translation.md#which-posts-go-where)
   4. [Endpoints](translation.md#endpoints)
   5. [A post's own words only](translation.md#a-posts-own-words-only)
   6. [Detecting a language](translation.md#detecting-a-language)
   7. [Messages](translation.md#messages)
   8. [Kept, and limited](translation.md#kept-and-limited)
   9. [How Bergamot runs](translation.md#how-bergamot-runs)
   10. [Settings](translation.md#settings)
   11. [Running it, and not running it](translation.md#running-it-and-not-running-it)
   12. [Where the code is](translation.md#where-the-code-is)
   13. [What is not built](translation.md#what-is-not-built)
7. [Hashtags and locations](hashtags.md) — how a post gets its hashtags, at most ten hashtags and five locations, and the hashtags offered while writing
   1. [How a post gets its hashtags](hashtags.md#how-a-post-gets-its-hashtags)
   2. [At most ten hashtags](hashtags.md#at-most-ten-hashtags)
   3. [At most five locations](hashtags.md#at-most-five-locations)
   4. [Suggestions while writing](hashtags.md#suggestions-while-writing)
   5. [A hashtag's and a location's posts](hashtags.md#a-hashtags-and-a-locations-posts)
   6. [What the web app does](hashtags.md#what-the-web-app-does)
   7. [Where the code is](hashtags.md#where-the-code-is)
8. [The language of a post](post-language.md) — what is stored, how it is chosen, and what uses it
   1. [What it is for](post-language.md#what-it-is-for)
   2. [The tags](post-language.md#the-tags)
   3. [On a post](post-language.md#on-a-post)
   4. [On a person](post-language.md#on-a-person)
   5. [What the web app does](post-language.md#what-the-web-app-does)
   6. [Where the code is](post-language.md#where-the-code-is)
   7. [What is not built](post-language.md#what-is-not-built)
9. [Content warnings](content-warnings.md) — what a post holds, said by its author: the kinds, what is stored and sent, and what the web app shows
   1. [The kinds](content-warnings.md#the-kinds)
   2. [On a post](content-warnings.md#on-a-post)
   3. [A warning the administrators gave](content-warnings.md#a-warning-the-administrators-gave)
   4. [What each reader chooses](content-warnings.md#what-each-reader-chooses)
   5. [Where it is shown](content-warnings.md#where-it-is-shown)
   6. [What the web app does](content-warnings.md#what-the-web-app-does)
   7. [Made with AI](content-warnings.md#made-with-ai)
   8. [On the fediverse and Bluesky](content-warnings.md#on-the-fediverse-and-bluesky)
   9. [Where the code is](content-warnings.md#where-the-code-is)
   10. [What is not built](content-warnings.md#what-is-not-built)
10. [Word filters](word-filters.md) — words and phrases each person keeps that fold, blur or hide the posts they read: where they apply, how a post is matched, and what the web app does
   1. [A filter](word-filters.md#a-filter)
   2. [Where a filter applies](word-filters.md#where-a-filter-applies)
   3. [How a post is matched](word-filters.md#how-a-post-is-matched)
   4. [What each action does](word-filters.md#what-each-action-does)
   5. [Stored, and read](word-filters.md#stored-and-read)
   6. [What the web app does](word-filters.md#what-the-web-app-does)
   7. [Where the code is](word-filters.md#where-the-code-is)
   8. [What is not built](word-filters.md#what-is-not-built)
11. [Custom feeds](feeds.md) — feeds people build: what one is made of, who sees it, and what they see in it
   1. [The home page](feeds.md#the-home-page)
   2. [A feed is a node](feeds.md#a-feed-is-a-node)
   3. [The definition](feeds.md#the-definition)
   4. [Limits](feeds.md#limits)
   5. [Who sees a feed, and what they see in it](feeds.md#who-sees-a-feed-and-what-they-see-in-it)
   6. [Reading a feed](feeds.md#reading-a-feed)
   7. [Keeping feeds on the home page](feeds.md#keeping-feeds-on-the-home-page)
   8. [In search](feeds.md#in-search)
   9. [Discover](feeds.md#discover)
   10. [Endpoints](feeds.md#endpoints)
   11. [Where the code is](feeds.md#where-the-code-is)
   12. [What is not built](feeds.md#what-is-not-built)
12. [Search](search.md) — the order results come in, old and useful counting as much as new, and how an operator tunes it
   1. [Two orders](search.md#two-orders)
   2. [Most relevant](search.md#most-relevant)
   3. [Old and useful counts as much as new](search.md#old-and-useful-counts-as-much-as-new)
   4. [Tuning it](search.md#tuning-it)
   5. [Each person's choices](search.md#each-persons-choices)
   6. [What is found at all](search.md#what-is-found-at-all)
   7. [Where the code is](search.md#where-the-code-is)
   8. [What is not built](search.md#what-is-not-built)

13. [Articles and topics](long-posts.md) — long writing: up to 8,000 characters, each a post of its own, with drafts
### Fediverse and Bluesky

1. [Federation](federation.md) — taking part in the fediverse and in Bluesky: turning it on, who is on the fediverse, what they are called and what is told about them, reading Bluesky and writing to it as a connected account, and who owns what
   1. [What it is](federation.md#what-it-is)
   2. [A server on one network, an app on the other](federation.md#a-server-on-one-network-an-app-on-the-other)
   3. [Setting it up](federation.md#setting-it-up)
   4. [Keeping it running](federation.md#keeping-it-running)
   5. [When something does not work](federation.md#when-something-does-not-work)
   6. [Who is on the fediverse](federation.md#who-is-on-the-fediverse)
   7. [What a person is called](federation.md#what-a-person-is-called)
   8. [What other servers are told](federation.md#what-other-servers-are-told)
   9. [Looking somebody up on another server](federation.md#looking-somebody-up-on-another-server)
   10. [Being followed from another server](federation.md#being-followed-from-another-server)
   11. [Following somebody on another server](federation.md#following-somebody-on-another-server)
   12. [Somebody who moved](federation.md#somebody-who-moved)
   13. [Moving one's own account](federation.md#moving-ones-own-account)
   14. [Posts going out](federation.md#posts-going-out)
   15. [Quotes](federation.md#quotes)
   16. [Posts coming in](federation.md#posts-coming-in)
   17. [What can be done with what came from elsewhere](federation.md#what-can-be-done-with-what-came-from-elsewhere)
   18. [The inbox](federation.md#the-inbox)
   19. [What is sent, and when it does not arrive](federation.md#what-is-sent-and-when-it-does-not-arrive)
   20. [Signing keys and signed requests](federation.md#signing-keys-and-signed-requests)
   21. [The API](federation.md#the-api)
   22. [Leaving, and what follows a person's changes](federation.md#leaving-and-what-follows-a-persons-changes)
   23. [Servers that are refused](federation.md#servers-that-are-refused)
   24. [Servers that are limited](federation.md#servers-that-are-limited)
   25. [Only chosen servers](federation.md#only-chosen-servers)
   26. [Replies](federation.md#replies)
   27. [Likes and reposts](federation.md#likes-and-reposts)
   28. [Pictures that are removed](federation.md#pictures-that-are-removed)
   29. [Posts and people that are removed](federation.md#posts-and-people-that-are-removed)
   30. [Bluesky](federation.md#bluesky)
   31. [Where the code is](federation.md#where-the-code-is)
2. [A channel's feed](channels.md#its-feed) — a website's feed read and posted as a channel's notes, on other servers as the channel's ([Channels](channels.md), under Profiles above)
3. [The federation lab](federation-lab.md) — trying federation on one machine: names, certificates, and another server to talk to
   1. [Why it is needed](federation-lab.md#why-it-is-needed)
   2. [What is in it](federation-lab.md#what-is-in-it)
   3. [Starting it](federation-lab.md#starting-it)
   4. [Opening it in a browser](federation-lab.md#opening-it-in-a-browser)
   5. [Somebody to talk to](federation-lab.md#somebody-to-talk-to)
   6. [Having GoToSocial look somebody up](federation-lab.md#having-gotosocial-look-somebody-up)
   7. [Turning the fediverse on and off for somebody](federation-lab.md#turning-the-fediverse-on-and-off-for-somebody)
   8. [Following somebody here from GoToSocial](federation-lab.md#following-somebody-here-from-gotosocial)
   9. [Following somebody on GoToSocial from here](federation-lab.md#following-somebody-on-gotosocial-from-here)
   10. [Posts, both ways](federation-lab.md#posts-both-ways)
   11. [Looking somebody on GoToSocial up from here](federation-lab.md#looking-somebody-on-gotosocial-up-from-here)
   12. [Asking as another server would](federation-lab.md#asking-as-another-server-would)
   13. [Somebody moving their account](federation-lab.md#somebody-moving-their-account)
   14. [Stopping and emptying it](federation-lab.md#stopping-and-emptying-it)
   15. [Real servers, from the lab](federation-lab.md#real-servers-from-the-lab)
   16. [What it is not](federation-lab.md#what-it-is-not)
   17. [Where the code is](federation-lab.md#where-the-code-is)
4. [Federating with Mastodon](federation-mastodon.md) — how to better communicate with our largest neighbour: what it receives from this server and how it shows it, and how this server meets it
   1. [How Mastodon shows what is sent](federation-mastodon.md#how-mastodon-shows-what-is-sent)
   2. [Signatures](federation-mastodon.md#signatures)
   3. [What Mastodon asks of this server](federation-mastodon.md#what-mastodon-asks-of-this-server)
   4. [Profiles](federation-mastodon.md#profiles)
   5. [Posts](federation-mastodon.md#posts)
   6. [Pictures, video and sound](federation-mastodon.md#pictures-video-and-sound)
   7. [Follows, likes, reposts and the rest](federation-mastodon.md#follows-likes-reposts-and-the-rest)
   8. [Collections](federation-mastodon.md#collections)
   9. [What Mastodon sends here](federation-mastodon.md#what-mastodon-sends-here)
   10. [How this server meets Mastodon](federation-mastodon.md#how-this-server-meets-mastodon)
5. [Federating with Pixelfed](federation-pixelfed.md) — the same with Pixelfed, a home for pictures and the conversations under them
   1. [How Pixelfed shows what is sent](federation-pixelfed.md#how-pixelfed-shows-what-is-sent)
   2. [Signatures](federation-pixelfed.md#signatures)
   3. [What Pixelfed asks of this server](federation-pixelfed.md#what-pixelfed-asks-of-this-server)
   4. [Profiles](federation-pixelfed.md#profiles)
   5. [Posts](federation-pixelfed.md#posts)
   6. [Pictures](federation-pixelfed.md#pictures)
   7. [Follows, likes, reposts and the rest](federation-pixelfed.md#follows-likes-reposts-and-the-rest)
   8. [What Pixelfed sends here](federation-pixelfed.md#what-pixelfed-sends-here)
   9. [How this server meets Pixelfed](federation-pixelfed.md#how-this-server-meets-pixelfed)
6. [Federating with GoToSocial](federation-gotosocial.md) — the same with GoToSocial, the neighbour in the federation lab, whose posts say who may reply, like and repost
   1. [How GoToSocial shows what is sent](federation-gotosocial.md#how-gotosocial-shows-what-is-sent)
   2. [Signatures](federation-gotosocial.md#signatures)
   3. [What GoToSocial asks of this server](federation-gotosocial.md#what-gotosocial-asks-of-this-server)
   4. [Profiles](federation-gotosocial.md#profiles)
   5. [Posts](federation-gotosocial.md#posts)
   6. [Who may reply, like and repost](federation-gotosocial.md#who-may-reply-like-and-repost)
   7. [Follows, likes, reposts and the rest](federation-gotosocial.md#follows-likes-reposts-and-the-rest)
   8. [What GoToSocial sends here](federation-gotosocial.md#what-gotosocial-sends-here)
   9. [How this server meets GoToSocial](federation-gotosocial.md#how-this-server-meets-gotosocial)

### Build on Anahita

1. [Developing](developing.md) — writing an app or a service against it
2. [The API](api.md) — what is true of every route, and the reference made from the code (in [`api/`](api/))
3. [OAuth scopes and clients](oauth.md)
   - [Scopes](oauth.md#scopes)
   - [Seeding clients](oauth.md#seeding-clients)
   - [Where the code is](oauth.md#where-the-code-is)
4. [Services over gRPC](grpc.md) — calling the services from your own, in five languages
5. [Architecture](architecture.md) — services, routing and the shared library
   1. [Components](architecture.md#components)
   2. [Services](architecture.md#services)
   3. [Routing](architecture.md#routing)
   4. [One service for every kind of actor](architecture.md#one-service-for-every-kind-of-actor)
   5. [Naming images](architecture.md#naming-images)
   6. [anahita-libs](architecture.md#anahita-libs)
   7. [What a node is called elsewhere](architecture.md#what-a-node-is-called-elsewhere)
   8. [Naming dates and times](architecture.md#naming-dates-and-times)
6. [The web shell](web-shell.md) — sending the web app with each page's own title and picture, for links shared elsewhere
   1. [What it sends](web-shell.md#what-it-sends)
   2. [Which pages are described](web-shell.md#which-pages-are-described)
   3. [What is never described](web-shell.md#what-is-never-described)
   4. [Pictures](web-shell.md#pictures)
   5. [What other servers ask this host](web-shell.md#what-other-servers-ask-this-host)
   6. [Running it](web-shell.md#running-it)
   7. [Settings](web-shell.md#settings)
   8. [Not running it](web-shell.md#not-running-it)
   9. [Where the code is](web-shell.md#where-the-code-is)
   10. [What is not built](web-shell.md#what-is-not-built)
## Plans

Design documents for work in progress and work already done, in
[`plans/`](plans/). They record why things were built the way they were, and
are not kept up to date once the work lands — the pages above are.

The order they are meant to be done in, with estimates and dependencies, is
the [roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
in anahita-web. Finished plans move to [`plans/done/`](plans/done/).

| Plan | Roadmap item | Status |
| --- | --- | --- |
| [Deleting old posts, and vanishing messages](plans/done/old-posts.md) | row 132 | done 2026-12-27: each person may have their old posts deleted, under Settings › Your data, off until they turn it on and nothing gone until a day later; each chat may have a timer, Off, 1 day, 1 week or 4 weeks, set by either of two or a chat's admins, for messages sent after it, ours deleted on the fediverse too and none in Bluesky chats; graph-grpc-service's account-sweeper and message-service each delete their own every ten minutes |
| [Translating messages](plans/done/message-translation.md) | row 254 | done 2026-12-27: a message translated for somebody in its chat, by a translator the server runs itself, never DeepL, nothing kept; its language detected as an About text's; chats encrypted end to end would be translated on the device ([Translation](translation.md#messages)) |
| [Translating profiles](plans/done/profile-translation.md) | row 255 | done 2026-12-27: a profile's About text translated as a post is, under it on its page and its card; the language of a profile, and of a post that says none, detected with lingua-go and kept apart from it ([Translation](translation.md)) |
| [Translating posts](plans/done/translation.md) | row 62 | done 2026-12-27: `translation-service`, with Bergamot, Mozilla's engine run by the server through a Node helper with no key, and DeepL with one, given only what anybody may read; translations kept 30 days; Translate and Show original in the web app; tried on the development stack and on k3d. The recipes take it with the first release that has it ([Translating posts](translation.md)) |
| [Messages over TLS inside the cluster](plans/done/tls-to-the-gateway.md) | row 248 | done 2026-12-26, released in v1.23.0: the ingress controller reaches the gateway, and the gateway message-service, over mutual TLS with the installation's authority, Traefik and ingress-nginx alike; `GATEWAY_TLS`; tried on the development stack, on k3d and on banu.io |
| [Direct messages, and being found on the fediverse](plans/done/direct-messages.md) | 123 | done 2026-12-26, released in v1.20.0 to v1.22.1: found on FediDB and its questions answered; a message-service of its own, each chat a group in waiting, with admins, an invite link and becoming a group; every message kept encrypted under its chat's key, sealed under this server's; private mentions with the fediverse and Bluesky's chat through each person's own account, one network for each chat; reactions both ways; people in a chat suggested to each other, the chat never the reason. Encrypted end to end after the mobile app (row 138); chats that mix the networks are row 230; Sup and Germ left out |
| [A server in numbers](plans/done/server-in-numbers.md) | row 233 | done 2026-12-24: people, groups and events here and on other servers, events coming up, people active this month, what is kept and what was sent, counted every hour by the graph, in NodeInfo's `metadata.stats` and on the default Home; none on a server closed to anybody not signed in |
| [Appealing a moderation decision](plans/done/appeals.md) | row 158 | done 2026-12-24: the administrators' decisions told with their reason, a post they delete held for `APPEAL_DAYS` (20), one appeal each from Settings › Decisions or the sign-in page, answered in Administration › Reports, an accepted one undoing the decision; a group's removal told to its author, never appealed |
| [A moderation log](plans/done/moderation-log.md) | row 232 | done 2026-12-24: what administrators do to profiles, posts, reports, sign-ups and servers, kept for good in `moderation_log`, started from what was recorded already; `GET /moderation-log` for every administrator, and a Log tab under Administration |
| [Unlisted posts from other servers](plans/done/unlisted.md) | row 229 | done 2026-12-24: a post from the fediverse addressed to everybody only in `cc` kept as unlisted; left out of custom feeds, Explore, a hashtag's and a location's posts and search for whoever does not follow its author, and out of trending, related posts and a timeline's gathering for everybody |
| [Captions and subtitles for videos](plans/done/captions.md) | row 231 | done 2026-12-23: the tracks a video carries kept as WebVTT, caption files added in the composer or later from the post's menu, shown by the browser's own controls; sent to and read from Bluesky and the fediverse, as PeerTube sends them; held to Bluesky's 20,000 bytes where a post goes there |
| [Chosen and limited servers](plans/done/chosen-and-limited-servers.md) | rows 209, 210 | done 2026-12-19: a switch by which this server federates only with the servers on a list, Bluesky one entry; limited servers, whose posts reach only those who follow their profiles and whose follows wait for approval; `silence` read and written as a limit |
| [Each person's weights for related posts](plans/done/related-weights.md) | row 216 | done 2026-12-13: five of a related post's reasons weighed by each person in the weights dialog, from a Tune button on Related posts; what is found for a post kept once for everybody and ranked for each viewer |
| [Related posts and similar profiles](plans/done/related.md) | row 215 | done 2026-12-13: related posts of any kind and similar profiles of their own kind, from the graph alone, collected or cited together, rare hashtags, the same location, admins in common; each with its reason, only what anybody may read, kept an hour or a day; liked or followed by the same people still to come |
| [Word filters](plans/done/word-filters.md) | row 211 | done 2026-12-12: each person's filters by name, their words, five places, Warn, Blur or Hide, an end and single posts, as on Mastodon and Pixelfed; matched in `decoratePosts` and notifications, folded with the content warnings' fold, short pages read past in the web app |
| [Events on other servers](plans/done/federated-events.md) | row 200 | done 2026-12-12, released in v1.16.0: an event here goes out with its host, an `Event` on the fediverse and a calendar record on Bluesky, answered going or maybe from both; events of the fediverse kept and answered from here; tried in the lab against Friendica |
| [Groups on the fediverse](plans/done/federated-groups.md) | row 73 | done 2026-12-11, released in v1.15.0: groups on other servers followed, their posts kept here and posted in from their page; a group here on the fediverse from its settings' Federated tab, posted in from both sides, repeating its posts and its admins' removals and bans; FEP-1b12 as written, tried against Pixelfed, Lemmy, Friendica and NodeBB, and real groups followed from banu.io |
| [A profile's link card](plans/done/profile-cards.md) | row 172 | done 2026-12-06, released in v1.12.3: a profile shared as a link shows its cover, its photo and its handle |
| [Mentions, finished](plans/done/mentions.md) | row 199 | done 2026-12-06: Bluesky handles named, links to pages, mentions on Bluesky, admins and hosts told |
| [Verified domains](plans/done/verified-domains.md) | row 63 | done 2026-12-05: a domain proved by a TXT record for a person, a group or a channel, the mark beside the name, looked at daily and lapsed after a week, and a profile link on the fediverse |
| [Refusing servers from a file](plans/done/domain-block-import.md) | row 108 | built 2026-12-05: Mastodon's CSV or one name a line, looked at before it is applied; the list downloaded as the same CSV |
| [Camera details](plans/done/camera-details.md) | row 192 | built 2026-12-05: camera details read at upload, never where it was taken; shown and sent as `exifData` only while its author shares them |
| [Reports sent to other servers](plans/done/report-forwarding.md) | row 177 | done 2026-12-05: a `Flag` sent from the server at the reporter's choice, one from another server opening a case, and Bluesky's reports from the reporter's own account |
| [Following from another server](plans/done/remote-interaction.md) | row 134 | built 2026-11-23 |
| [Search engine indexing](plans/done/search-engines.md) | row 174 | built 2026-11-22 |
| [Recommendation service](plans/done/recommendation-service.md) | 3 | built 2026-10-11 |
| [Content warnings](plans/done/content-warnings.md) | 122 | done 2026-11-16: six kinds, Made with AI the sixth, which starts at Show; an author's or the administrators' (a report's case, `warned`); each reader's Show, Warn or Hide in Settings › Content; both networks in and out |
| [Quotes on their own network](plans/done/quotes-on-their-own-network.md) | row 162 | done 2026-11-19: a quote goes only to the network of the post it quotes; on the fediverse only after its author's Accept, nothing on a Reject; `canQuote` and Bluesky's postgates read for whether Quote is offered |
| [Code health](plans/done/code-health.md) | row 170 | done 2026-11-22: three bugs, the quick wins for speed, dead code, the larger speed work measured on a copy of banu.io (the Following feed not counted, twin indexes dropped, the fan-out), and repeated code shared from `anahita-libs` (post settings, configuration, start-up with a graceful stop, reading a request, event names, the kinds of post, pages of 100 at most); search left for row 141 |
| [Quotes going out](plans/done/quotes-going-out.md) | row 156 | done 2026-11-16: quotes as quotes on the fediverse (FEP-044f, stamps and quote requests both ways) and on Bluesky (record embeds); a line that leads to a quoted post on neither, taken out by row 162; quotes coming in kept as quotes when approved |
| [Custom feeds that match any, or all](plans/done/feeds-any-or-all.md) | row 149 | done 2026-11-16: `match` in a feed's definition, any or all; Any of these and All of these in the web app's form, a new feed starting at Any |
| [Websites become channels](plans/done/channels.md) | row 147 | done 2026-11-16: the rename; Create channel with a group's privacy; its admins post as it, Written by for them alone; its feed in its settings; events hosted by a channel; the docs, anahita.io and the recipes |
| [Who sees your followers and who you follow](plans/done/who-sees-your-follows.md) | row 151 | done 2026-11-15 |
| [Blocking a server yourself](plans/done/blocking-a-server.md) | row 152 | done 2026-11-16 |
| [What is yours, and what you take part in](plans/done/whose-notifications.md) | row 146 | done 2026-11-16 |
| [Notifications: right, then worth acting on](plans/done/notifications.md) | 79, 80 | done 2026-10-19 |
| [Sign in with a code; codes instead of links](plans/done/login-code.md) | 6, 6b | done 2026-10-03 (step-up by code left out by decision) |
| [Notes as replies](plans/done/notes-as-replies.md) | 7 | done 2026-10-05: every comment is a reply, a post's author chooses who can reply, and comment-service is removed |
| [Federation: ActivityPub and AT Protocol](plans/federation.md) | 8 | phase 0 done 2026-10-12; phase 1, ActivityPub, mostly built 2026-10-13: see [Federation](federation.md). AT Protocol built 2026-10-13 as connected accounts: everybody reads Bluesky, and whoever connects their own account posts, replies, likes, reposts and follows there. Hosting Bluesky identities on a PDS of the server's own is [plans/atproto-server.md](plans/atproto-server.md), to be decided |
| [Keeping what comes from other servers within bounds](plans/remote-content-limits.md) | 47 | built 2026-10-13 (`REMOTE_*`); videos built 2026-11-08 in [Audio and video from everywhere](plans/audio-and-video.md) |
| [Anahita as an AT Protocol server](plans/atproto-server.md) | 51 | planned again 2026-12-21 for Q2 2027: a PDS beside the services, moving a Bluesky account here, spaces later |
| [Link previews](plans/done/link-previews.md) | 10 | built 2026-10-11, with the web shell of its part B |
| [Downloading what a post holds](plans/done/downloads.md) | 37 | built 2026-10-11 |
| [Invitations](plans/done/actor-invitations.md) | 11 | done 2026-10-10 |
| [Events](plans/done/events.md) | 12 | done 2026-10-10 |
| [Feed generators (custom feeds)](plans/done/feed-generators.md) | 14 | done 2026-10-11 |
| [Video: video-service and a transcoding worker](plans/done/video-service.md) | 16 | built 2026-10-11 |
| [Licences on posts](plans/content-licences.md) | 19 | planned again 2026-12-06 with FEP-6757 and Flickr as references; not scheduled |
| [Download your data](plans/done/data-export.md) | 21 | built 2026-10-11 |
| [Post insights](plans/post-insights.md) | 22, set aside: a post's activity was built instead | not started |
| [Profile tabs for replies and reposts](plans/done/profile-tabs-and-reposts.md) | 24 | done 2026-10-05 |
| [Quote posts](plans/done/quote-posts.md) | 25 | done 2026-10-05 |
| [Collections](plans/done/collections.md) | 34, row 66 | shape decided 2026-10-06, timelines 2026-11-29, four kinds and federation 2026-12-06, curation-service 2026-12-07; done 2026-12-09, received from other servers too; audio albums are row 205 |
| [Signing in with an organisation's own accounts](plans/organisation-sign-in.md) | row 159 | planned 2026-11-30: OpenID Connect, CAS and LDAP in the first quarter of 2027, SAML when an organisation asks |
| [Signing in with a fediverse or Bluesky account](plans/sign-in-from-other-servers.md) | row 252 | planned 2026-12-26: AT Protocol's OAuth and Mastodon's OAuth API, a linked account under one's own profile, messages first |
| [Lists of profiles](plans/lists.md) | row 189 | kept for later, 2026-11-30; on 2026-12-29, feeds and lists subscribed to, never profiles, mixed as home tabs, both on Bluesky and neither on the fediverse |
| [Sign-ups when many come at once](plans/done/signup-protection.md) | row 190 | done 2026-12-05: email domains and address rules, a daily cap, approval when nobody is about, the queue in bulk, recipes by invitation, a firewall in front, and the load test ([When many come at once](registration.md#when-many-come-at-once)) |
| [Podcasts](plans/podcasts.md) | row 191 | brainstormed 2026-12-01; a channel or a kind of profile, to be decided |
| [TLS to MySQL and RabbitMQ](plans/done/database-and-bus-tls.md) | row 194 | done 2026-12-05, released in v1.10.0: both encrypted by default outside development, the server checked and plain text refused; RabbitMQ 4.4, which agrees `X25519MLKEM768` |
| [TLS to Valkey](plans/done/valkey-tls.md) | row 195 | done 2026-12-06, released in v1.11.0: on by default outside development, the installation's authority trusted beside the public ones; Garage left to the network between machines |
| [HTTP Message Signatures](plans/done/http-message-signatures.md) | row 196 | done 2026-12-06, released in v1.12.1: RFC 9421 read with RSA, ECDSA, Ed25519 and ML-DSA-44 keys and sent after a 400 or 401; each profile publishes an ML-DSA-44 Multikey |
| [Auto-generated timelines](plans/done/generated-timelines.md) | rows 203, 206 | done 2026-12-09: a timeline gathered from a custom feed's terms between a start and an end; recording until its end, row 206, done 2026-12-15; recorded timelines are row 220, the web app's plan |
| [Narrowing a collection by its posts' tags](plans/done/collection-narrowing.md) | row 204 | done 2026-12-08: a post's hashtags, locations and mentions when a list asks for them (`include=tags`); the Narrow card on a collection's page, its own map, several tags chosen together |
| [Focal points](plans/done/focal-points.md) | row 136 | done 2026-12-06: where a picture's subject is, kept in view by every crop; `focalPoint` both ways on the fediverse ([Focal points](photos.md#focal-points)) |
| [Websites: a site's feed as something to follow](plans/done/website.md) | 30 | done 2026-10-17: syndication-service and syndication-worker, a verified domain's feed posted as notes, replies as the website, an Organization on the fediverse, its own Bluesky account; websites became channels in row 147 ([Channels](channels.md)) |
| [One clean schema](plans/done/migration-baseline.md) | 27 | done 2026-10-17: the migrations folded into `init.sql` and `legacy/upgrade.sql`, the PHP upgrade fixed, `make schema_test`, NULL only where it means something ([The database](architecture.md#the-database)) |
| [The API reference, made from the code](plans/done/api-reference.md) | 38 | done 2026-10-15: every route described, `docs/api/index.html`, answers checked in the handler tests |
| [Documentation agents can use, and an MCP server](plans/done/docs-for-agents.md) | 39 | done 2026-10-27: the MCP server is anahita-mcp |
| [Anahita Recipes: a server ready to run, for each purpose](plans/recipes.md) | 40 | planned again 2026-11-07 by purpose: `commons` and `php-migration` first, each a directory that stands alone in `anahita-recipes`; anahita-web's roadmap row 30 |
| [Running Anahita on k3s and on EKS](plans/done/k3s-and-eks.md) | 76 | done 2026-11-18: the `k3s` overlay and its components, tried on k3d; the k3s manual became the recipes, run on banu.io; [Deploying on EKS](deploying-eks.md), an example not run on EKS (our choice) |
| [Sweeping away unused hashtags and locations](plans/done/tag-sweep.md) | 88 | done 2026-10-27: the sweeper removes a hashtag or location no post carries, a day old, but a location a feed names; `sweeper -tags-only` |
| [Sweeping away stored files nothing names](plans/done/file-sweep.md) | 89 | done 2026-11-07: a nightly sweep through file-grpc-service's `Browse` removes what no row names under `assets/v1/`, a day old, kept unless sure; dry until FILE_SWEEP=on |
| [BREAD names in the services' code](plans/done/bread-names.md) | 127 | done 2026-11-07: thirty functions named List, Remove or Update renamed Browse, Delete and Edit; five gRPC methods under both names for one release |
| [Threads that read as threads](plans/done/threads.md) | 126 | done 2026-11-07: a thread's next note and its length in a list, counted when a page is read; the writer's notes first on its page; the composer's count, Add to thread (once a note has words, since 2026-11-08), and Split into a thread |
| [A second profile posting to a Bluesky account](plans/bluesky-posting-only.md) | 92 | planned 2026-10-28: a profile the same person looks after (a blog, a group) connects their Bluesky account to send its posts there, posting only: nothing from Bluesky is kept as it, and the account stays the first profile's |
| [Audio and video from everywhere](plans/audio-and-video.md) | 120, 137 | phases 1 and 2 done 2026-11-08 (videos from Bluesky and the fediverse played here; audio posts), phase 3 next; planned 2026-11-08: videos and sounds from Bluesky and the fediverse copied here on first play, one size, kept for `REMOTE_VIDEO_DAYS`; audio posts, a kind of their own, up to an hour, out to the fediverse as `Audio` |
| [WebP, HEIC and AVIF photos](plans/done/photo-formats.md) | 135 | done 2026-11-09; planned 2026-11-08: taken in and kept as JPEG, WebP by Go, HEIC and AVIF by `heif-convert` in photo-service's image |
| [Pictures, GIFs, videos and sounds in a thread's notes](plans/done/thread-media.md) | 143 | done 2026-11-09: photos in any note, set in the thread's own transaction (2026-11-08); a GIF, a video or a sound in any note, the notes after it kept with its upload and made by the worker once it is ready |
| [Short posts of 500 characters](plans/done/short-posts.md) | 144 | done 2026-11-08: 500 for every short post, articles, topics and events keeping 8,000; a link counted as 23, and shortened for Bluesky; a count like Bluesky's |
| [What a site offers](plans/done/instance-features.md) | 139 | done 2026-11-18; its first part built 2026-11-09: instance.json, the kinds of profile and post a server offers; lists' layouts and the tutorials later |
| [A server's numbers and cost](plans/public-numbers.md) | 171 | planned 2026-11-22: `make stats` for the operator, what the server holds and handles beside what it costs; then a page a server may show, to the public, members or administrators |
| [Moving: who you follow, your followers, and your posts](plans/done/moving.md) | 124 | done 2026-11-18: parts 1 to 3 built 2026-11-08 (lists in and out; following somebody who moved; moving one's own account); part 4, posts, is row 160 of its own; brought forward 2026-11-08, with blocks, mutes and saved posts, from a download or a single CSV; planned 2026-11-03: following out and in as Mastodon's CSV, heeding others' moves, moving oneself between Anahitas and with Mastodon with a signpost left behind, then posts between Anahitas |
| [Muting profiles](plans/done/muting.md) | 133 | done 2026-11-08: a mute hides somebody's posts, reposts and replies from the person who muted, everywhere but their own profile, and their notifications by a tick; for a day, a week, a month or until unmuted; nobody told, nothing sent; Mute in a person's menu and on what they posted, Settings › Privacy › Muted |
| [Asking to follow on the fediverse](plans/done/remote-follow-requests.md) | 130 | done 2026-11-07: following a profile elsewhere that approves its followers is a request, "Request to follow" then "Requested", until their server accepts; tried against mastodon.world |
| [Content Credentials](plans/content-credentials.md) | 131 | planned 2026-11-07: C2PA manifests checked on upload by a small `credentials-service` with the C2PA project's own library; a mark where one checks out, nothing where there is none; part 2, added 2026-12-27, signing the files posted here, gathered to go over later |
| [Testing and scaling Anahita](plans/scaling.md) | 141 | planned 2026-11-07: metrics, a load test of 100,000 and 300,000 people, durable shared queues, a writer and readers, search on an index; feeds written ahead and caches only if the test calls for them |
| [Imports, and moving a WordPress blog](plans/imports.md) | 142 | phase 1 built 2026-11-08, imports in import-export-service; the WordPress plugin and the redirect script later; planned 2026-11-07: imports in import-export-service, no new service, asking the owning services; a WordPress plugin that sends chosen posts with their dates, sent nowhere, then gives an index.php that redirects |
| [Dependency alerts](plans/done/dependency-alerts.md) | 93 | done 2026-11-01, `v1.0.9`: the 744 alerts were 12 packages; Go 1.27.3, gRPC 1.85.0 and the rest in every module, and security updates now one pull request |
| [Refusing an account from another network](plans/done/refused-accounts.md) | 94 | done 2026-10-29: administrators refuse one fediverse or Bluesky account for the server, by its address or DID, and what is here of it is removed; listed in Server settings → Federated → Refused profiles |
| [Animated images: GIF, APNG and animated WebP, through the video service](plans/done/animated-images.md) | 41 | done 2026-10-14: GIFs and animated PNGs (not WebP), and video posts going to other servers and Bluesky |
| [A command-line client for Anahita](plans/cli-client.md) | 42 | planned again 2026-12-21: any server, signing in by row 236 (client ID metadata documents, loopback on any port, the device flow); after row 236 |
| [Research papers, and the citations between them](plans/research-papers.md) | row 237 | to be decided, sketched 2026-12-21: research papers as a kind of post, their references matched here and on other servers, their authors told, and where a paper came from signed |
| [Peer review between servers](plans/peer-review.md) | row 242 | to be decided, sketched 2026-12-21: venues as groups, reviewers on federated servers, a review as a kind of post; open review first, confidential after row 123 |
| [Revue, a recipe for academic departments](plans/revue.md) | row 243 | to be decided, sketched 2026-12-21: papers first, with GROBID and the paper and review services |
| [Anahita AI](plans/anahita-ai.md) | 95 | in progress from 2026-10-29: a service of its own, the model the installation's choice; alt-text drafts first, then statistics and Ask for administrators |
| [Replies of any kind: pictures, a GIF or a video](plans/done/replies-of-any-kind.md) | 53 | done 2026-10-14 |
| [Hiding a reply from others, across servers](plans/done/hiding-replies-across-servers.md) | 44 | done 2026-10-15: a block hides what the blocked person left, for every reader, and is told to the fediverse; a reply hidden here is hidden on Bluesky; a person's block does not reach their groups (item 55 is blocking by a group) |
| [auth-service hardening](plans/auth-service-hardening.md) | 0b, 0c | 0b and 0c done 2026-10-03; the plan's "Not checked" list is still open |
| [Actor profile management](plans/actor-profile-management.md) | — | partly done; the rest is in item 8 |
| [Signup, registration modes, and agreements](plans/done/signup-and-onboarding.md) | — | done |
| [Onboarding](plans/done/onboarding.md) | — | done (phase 3 moved to the recommendation service) |
| [Dissolve `people_people`](plans/done/dissolve-people-people.md) | — | done |
| [Actor lifecycle states](plans/done/actor-lifecycle-states.md) | — | done (archiving media deferred) |
| [Feed access leak](plans/done/feed-access-leak.md) | 0 | done 2026-10-03 |
| [Remove unused legacy node columns](plans/done/remove-unused-node-columns.md) | 0d | done 2026-10-02 |
| [Remove private notes](plans/done/remove-private-notes.md) | 1 | done 2026-10-03 |
| [Abuse reports](plans/done/abuse-report-service.md) | 4b | done 2026-10-03 |
| [Complete hard delete and bulk cleanup](plans/done/actor-hard-delete.md) | 5 | done 2026-10-04 (the web part not yet tried in a browser) |
| [One name for timestamps: `_at`](plans/done/timestamp-names.md) | 28 | done 2026-10-04 |
| [One identity image service: avatars and covers merged](plans/done/identity-image-service.md) | 31 | done 2026-10-05 (nothing needing a signed-in session was tried) |
| [One actor service: people and groups merged](plans/done/actor-service.md) | 29 | done 2026-10-05 (nothing needing a signed-in session was tried) |
| [Several images per photo post; photo sets removed](plans/done/photo-albums.md) | 17, 18 | 18 done 2026-10-03; 17 done 2026-10-05 (posting and the web parts not yet tried in a browser) |
| [Language on posts](plans/done/content-language.md) | 20 | done 2026-10-05 in a smaller form: the author chooses, nothing is detected |
| [Server privacy and the composer audience picker](plans/done/instance-privacy.md) | 13 | done 2026-10-05 (the web parts not yet tried in a browser) |
| [Cloud-neutral storage and deployment](plans/done/cloud-neutral.md) | 9 | done 2026-10-03 (non-AWS providers other than Garage untested) |
