<img src="docs/images/server.svg" alt="A server" width="120" align="right">
<img src="docs/images/anahita-logo.svg" alt="Anahita" width="33%">

# anahita-services

[Anahita](https://www.anahita.io) is a federated social networking platform
& framework that connects to the fediverse and Bluesky. It is bilingual,
fluent in both ActivityPub and the AT Protocol, and delivers a seamless social
networking experience across both networks, with consent built in: each
person chooses whether their profile federates. Its architecture is a graph of
nodes and edges, implemented as Go microservices for building social networks
of every kind, with recipes to get you started.

This repository holds those services: the Go rewrite of the Anahita social
networking platform.

The project is a Go workspace (`go.work`, Go 1.27) of loosely coupled
services plus one shared library. Everything is fronted by nginx, which is
the single public entry point; there is no broker service and no etcd —
service addresses are plain DNS names inside the Docker/Kubernetes network,
injected as environment variables.

The web app lives in a separate repository,
[anahita-web](https://github.com/anahitasocial/anahita-web).

Changing the code, as a person or with an agent: begin with
[AGENTS.md](AGENTS.md), the project's working rules.

## Quick start

Requires GNU make and a recent Docker.

1. Create a `.env` at the project root — see [Configuration](docs/configuration.md).
2. Set `SUPER_ADMIN_EMAIL` and `REGISTRATION_MODE` in it.
3. Start everything:

   ~~~sh
   make up_build
   ~~~

4. Find the link to set the first super administrator's password:

   ~~~sh
   docker compose logs auth-service | grep "super admin seed"
   ~~~

The API is at `http://localhost`, and the web app at `http://localhost:3000`.
The full walk-through is in [Getting started](docs/getting-started.md).

## Documentation

1. [Getting started](docs/getting-started.md) — running the stack locally, first run, developing, tests
2. [Configuration](docs/configuration.md) — every environment variable
3. [Architecture](docs/architecture.md) — services, ports, routing and anahita-libs
4. [OAuth scopes and clients](docs/oauth.md) — how scopes are enforced and clients seeded
5. [Registration and agreements](docs/registration.md) — registration modes, invitations, the approval queue, bot protection, Terms and Privacy Policy

Those are the first five. The [documentation index](docs/README.md) lists
every page: permissions, privacy, signing in, feeds, photos, videos,
deploying and the rest. It also lists the design documents in
[docs/plans](docs/plans/).

## Resources

- Anahita nodes and entities examples on the Go playground: https://go.dev/play/p/96bs5YHt84x
- Website: https://www.anahita.io

## Using Anahita responsibly

Anahita is built to create safe online spaces. The people who join your
online space will trust you with their words, their pictures and their
communities. Whoever installs Anahita makes this pledge, item by item, when
they set their first password:

**I won't use Anahita to:**

1. Spread hate or organize hate groups, including against women, LGBTQIA+ people, or marginalized communities.
2. Harm or exploit children.
3. Harass, threaten, or expose the private data (dox) of anyone.
4. Promote violent extremism or terrorism.
5. Spread misinformation about health or science.
6. Abuse the system through spam, malware, financial scams, or data harvesting.

It is a pledge to the people who will trust you, from Anahita's creator,
Rastin Mehr; not a term of the licences.

## Security

To report a vulnerability, see [SECURITY.md](SECURITY.md). Please don't open
a public issue.

## With thanks

Pixelfed, the photo-sharing server for the fediverse made by Daniel
Supernault and its contributors, has been a generous inspiration. It showed
us how to run Mozilla's Bergamot for translation, from reading Mozilla's
catalogue of models to keeping a post's mentions and links whole; how a
photo's camera details travel between servers (`exifData`); and how photo
collections and groups are shared across the fediverse, which is what we
checked ours against. It is open source under the AGPL-3.0, as Anahita is,
and it is made with real care for the people who share their pictures there.
We are grateful for it.

Signal, the private messenger made by the Signal Foundation and its
contributors, keeps its code open, and so showed us how a voice message is
made: AAC, mono, at 32 kbit/s and 44.1 kHz, small enough to send anywhere
and clear enough for a voice. Our voice notes are made the same way
([Messages](docs/messages.md#what-a-message-holds)). Thank you.

## Licences

| What | Licence |
| --- | --- |
| The services and `anahita-libs` | [GNU AGPL-3.0](LICENSE): anyone may run, change and share them; whoever runs a changed version for others offers those people its source |
| The gRPC and protocol buffer definitions, `anahita-libs/proto` | [Apache 2.0](anahita-libs/proto/LICENSE): talk to Anahita's services from your own, in any language, under any licence |
| The API reference, `docs/api` | [Apache 2.0](docs/api/LICENSE): make a client from it under any licence |
| The documentation, `docs/` and these pages | [CC BY 4.0](LICENSE-DOCS): copy, translate and adapt it, crediting rmd studio; the commands and code in it also under Apache 2.0 |

[Licensing](docs/licensing.md) says what this means for running a server and
for building on Anahita. Copyright 2008–2026 Rastin Mehr Design Studio Inc.
(rmd studio); see [NOTICE](NOTICE). Anahita is a registered trademark of
Rastin Mehr Design Studio Inc. in Canada.
