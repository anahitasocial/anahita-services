# Configuration

[Documentation](README.md) › Configuration

Create a `.env` file at the project root before the first run. It is not
committed, and neither are the signing-key and TLS `.pem` files it points at.
`docker-compose.yml` is the reference for which service reads which variable.

On Kubernetes the same variables go in an overlay's `config.env` and
`secrets.env` instead: see [Deploying](deploying.md).

## Contents

1. [Shared](#shared)
2. [Client addresses](#client-addresses)
3. [Internal calls](#internal-calls)
4. [TLS to MySQL](#tls-to-mysql)
5. [TLS to RabbitMQ](#tls-to-rabbitmq)
6. [TLS to Valkey](#tls-to-valkey)
7. [MySQL, RabbitMQ and Garage on the cluster](#mysql-rabbitmq-and-garage-on-the-cluster)
8. [Server identity](#server-identity)
9. [Rules and promises](#rules-and-promises)
10. [Registration](#registration)
11. [Privacy of the installation](#privacy-of-the-installation)
12. [First super administrator](#first-super-administrator)
13. [OAuth signing and encryption](#oauth-signing-and-encryption)
14. [Storage](#storage)
15. [Locations](#locations)
16. [Notifications](#notifications)
17. [Trending](#trending)
18. [Explore](#explore)
19. [Mail](#mail)
20. [Abuse reports](#abuse-reports)
21. [Account cleanup](#account-cleanup)
22. [Appeals](#appeals)
23. [Federation](#federation)
24. [The web shell](#the-web-shell)
25. [Photos](#photos)
26. [Video](#video)
27. [Download your data](#download-your-data)
28. [Recording timelines](#recording-timelines)
29. [Translation](#translation)

## Shared

| Variable | Used by | Value |
| --- | --- | --- |
| `ENV` | all | `dev`, `staging` or `prod`. Decides the default public URLs below, and in `dev` all mail goes to `DEVELOPER_EMAIL` |
| `DSN` | services with a database | MySQL DSN, e.g. `root:root@(mysql:3306)/anahita?parseTime=true` |
| `VALKEY_ADDR`, `VALKEY_PASSWORD` | HTTP services | Valkey, for sessions and rate limits, e.g. `valkey:6379`. Redis answers the same. Their names before Valkey, `REDIS_ADDR`, `REDIS_PASSWORD`, `REDIS_DB` and `REDIS_TLS`, are still read for one release |
| `VALKEY_DB` | HTTP services | Optional. The Valkey database number, `0` when left out. Useful when several installations share one Valkey |
| `VALKEY_TLS` | HTTP services | `true` or `on` for TLS to Valkey, `false` or `off` for plain text. Unset means on, except with `ENV=dev` ([TLS to Valkey](#tls-to-valkey)) |
| `SECURE_COOKIE_KEY` | HTTP services | Key that seals what a session holds, in its cookie or in Valkey (AES-GCM: unreadable, and refused if changed). Changing it signs everybody out. auth-service also derives from it the key that sign-in codes are hashed with, so changing it invalidates the codes outstanding at that moment |
| `AMQP_ADDR` | publishers and consumers | RabbitMQ, e.g. `amqps://anahita:secret@rabbitmq:5671` on Kubernetes, `amqp://rabbitmq:5672` in `docker-compose.yml` ([TLS to RabbitMQ](#tls-to-rabbitmq)) |
| `OAUTH_ISSUER` | all HTTP services | Issuer URL that tokens are signed with and checked against |
| `OAUTH_JWKS_URL` | all HTTP services | Where public signing keys are fetched. Defaults to auth-service inside the network |
| `WEB_ORIGIN` | nginx, actor-service | The web app's origin, e.g. `https://example.org`. For nginx, the one origin allowed to call the API with the session cookie. For actor-service, where the link in an event's calendar file leads; without it the link is left out. Default `http://localhost:3000` |

### Client addresses

auth-service takes a request's address from `X-Forwarded-For`, reading from the
right and skipping proxies, so an entry a client typed is never used. It treats
loopback, link-local and private addresses as proxies. That fits nginx in
docker-compose and an ingress in a cluster. A proxy on a public address in
front of auth-service would be recorded as the client.

Each proxy has to append to the header, which nginx does with
`$proxy_add_x_forwarded_for`. The address keys the per-address rate limits and
is recorded in the sign-in log.

A sign-in's city and country are looked up at ipapi.co, with a 3 second limit,
which means that third party is sent the address of everybody who signs in.
Set `IP_LOCATION_URL=off` to stop the lookup; the sign-in log then shows no
city or country. Set it to another address to use a service of your own that
answers the same way (`GET <url>/<ip>/json/` returning `city` and
`country_name`).

Private addresses are never sent, and are recorded as `localhost`,
`development`. Seeing that in a deployed sign-in log means the address reaching
auth-service is a proxy's, not the client's.

### Internal calls

The HTTP services call graph-grpc-service, file-grpc-service and
mail-grpc-service over gRPC. Those calls use mutual TLS: they are encrypted,
and each side presents a certificate signed by the installation's own
certificate authority. A caller without one is refused.

| Variable | Used by | Value |
| --- | --- | --- |
| `GRPC_TLS` | all, and the gateway | `on` or `off`. Unset means `on`, except with `ENV=dev`. `docker-compose.yml` sets `on` |
| `GRPC_TLS_DIR` | all, and the gateway | The directory holding `tls.crt`, `tls.key` and `ca.crt`. Default `/run/secrets/grpc` |
| `GATEWAY_TLS` | the gateway | `on` or `off`: whether the ingress controller reaches the gateway over mutual TLS. Unset means as `GRPC_TLS`. `docker-compose.yml` sets `off`, for there is no ingress controller in front of it |

1. **In docker-compose** `scripts/grpc-certs-init.sh` makes a development
   authority and one certificate in `./grpc-certs`, which every service
   mounts. `make up` and `make up_build` run it.
2. **On Kubernetes** cert-manager issues a certificate per gRPC service and
   one for the callers: see [Deploying](deploying.md#certificates-between-the-services).
3. **Renewal needs no restart.** A service looks at the files at most once a
   minute and uses a replaced certificate or authority from then on.
4. **With `on` and no certificates,** a gRPC service refuses to start and a
   caller refuses to call. Nothing falls back to plain text.
5. **`off`** is for an installation where a service mesh such as Linkerd
   encrypts and authenticates these calls instead.

The server's certificate must name the host that was dialled, so the names in
`FILE_SERVICE_ADDR`, `GRAPH_SERVICE_ADDR` and `MAIL_SERVICE_ADDR` have to be
on the certificates.

**Calls over HTTP between the services,** where there is no gRPC
(`anahita-libs/servicecalls`), use the same certificates the same way:
`activitypub-service` and `atproto-service` answer on port 8443, which the
gateway never routes: `import-export-worker`, to find somebody or a post on
another server and keep it, for an import (roadmap row 124); and
moderation-service, to send a report to the server of what was reported
([Abuse reports](abuse-reports.md#telling-its-own-server), row 177); and,
activitypub-service alone, message-service, to ask which people here are
on the fediverse ([Messages](messages.md#the-fediverse)); and,
atproto-service alone, message-service, to say who has Anahita open, for
their chats on Bluesky to be read often ([Messages](messages.md#bluesky)). The
callers find them at `ACTIVITYPUB_INTERNAL_HOST` and `ATPROTO_INTERNAL_HOST`,
`activitypub-service` and `atproto-service` unless set.
`moderation-service` answers there too: activitypub-service, with a
report another server sent
([Abuse reports](abuse-reports.md#reports-from-other-servers)), and
auth-service, with an appeal made at sign-in
([Appealing at sign-in](signing-in.md#appealing-at-sign-in)). Both find it at
`MODERATION_INTERNAL_HOST`, `moderation-service` unless set.
`message-service` answers there moderation-service, with the messages
somebody reports ([Messages](messages.md#reports)), at
`MESSAGE_INTERNAL_HOST`, `message-service` unless set; so does
`import-export-worker`, for the chats in a download;
activitypub-service, for the messages that go to other servers and come
from them; and atproto-service, for chats on Bluesky.
`translation-service` answers message-service there, with a message's
words translated and the language of messages, at
`TRANSLATION_INTERNAL_HOST`, `translation-service` unless set
([Translation](translation.md#messages)). With
`GRPC_TLS` off they answer plain HTTP there. Their certificates name them, and the
development certificate is made again by `scripts/grpc-certs-init.sh` when
it does not name every service.

**Messages, from the ingress controller to message-service** (anahita-web
roadmap row 248), go over mutual TLS on both hops inside the cluster, so
that a message crosses no network in the clear:

1. **The ingress controller to the gateway,** with `GATEWAY_TLS` on: the
   gateway answers on port 443 alone, to a caller presenting
   `anahita-grpc-ingress`; Traefik presents it through the
   `ServersTransport` in `k8s/components/traefik`, ingress-nginx through
   the Ingress's `proxy-ssl-secret`. Port 80 then answers `/ping` alone,
   for the probes. Every route goes this way, not only messages.
2. **The gateway to message-service,** with `GRPC_TLS` on: message-service
   answers its API on port 443 alone, to a caller with a certificate from
   the authority; port 80 answers `/ping` alone. docker-compose does
   this too, so it is tried on every developer's machine.

nginx/tls.sh decides both when the gateway starts, and reloads nginx
within a minute of a renewed certificate. With either off, an Ingress
names the gateway's port `http`, and the Traefik component's annotations
and `ServersTransport` come out: what a service mesh that encrypts the
cluster's network needs.

A service written in another language joins in by loading the same three
files in its gRPC library: present `tls.crt` and `tls.key`, trust `ca.crt`,
and, for a server, require a client certificate.

### TLS to MySQL

The services reach MySQL over TLS, and check its certificate against an
authority they trust (anahita-web roadmap row 194). On Kubernetes the
`mysql` component's certificate comes from the installation's own
authority, which every service mounts already, and it refuses a connection
in plain text; there is nothing to configure. A MySQL of your own, such as
RDS, takes its authority in `MYSQL_TLS_CA`
([Database, Valkey and RabbitMQ](deploying.md#database-valkey-and-rabbitmq)).

| Variable | Used by | Value |
| --- | --- | --- |
| `MYSQL_TLS` | services with a database, the migration job | `on` or `off`. Unset means `on`, except with `ENV=dev`, so `docker-compose.yml` stays in plain text. A service with it on and no authority to check MySQL against does not start |
| `MYSQL_TLS_CA` | the same | The authority the server's certificate is checked against. Default `/run/secrets/grpc/ca.crt`, the installation's own; `/run/secrets/mysql-ca/ca.crt` for one an overlay puts in the `anahita-mysql-ca` ConfigMap |

A `DSN` that says `tls=` itself keeps its own choice. The services offer
`X25519MLKEM768`, post-quantum, first; MySQL 9.6 agrees P-256, for only
MySQL 26.x lets the server choose post-quantum key exchanges. The `mysql`
component's server reads a renewed certificate when `mysql-tls-reload`
tells it to, every day at 04:15 UTC.

### TLS to RabbitMQ

The services reach RabbitMQ over TLS in the same way, and check its
certificate against the same authority. On Kubernetes the `rabbitmq`
component's certificate comes from the installation's own authority, and it
listens on 5671, `amqps`, alone: its plain port, 5672, is closed. There is
nothing to configure but `AMQP_ADDR`, which begins `amqps://`.

| Variable | Used by | Value |
| --- | --- | --- |
| `AMQP_TLS` | publishers and consumers | `on` or `off`. Unset means `on`, except with `ENV=dev`, so `docker-compose.yml` stays in plain text. With it on, an `AMQP_ADDR` that begins `amqp://` is refused, and so is a missing authority: the service does not start |
| `AMQP_TLS_CA` | the same | The authority the broker's certificate is checked against. Default `/run/secrets/grpc/ca.crt`, the installation's own |

Keys are agreed with `X25519MLKEM768`, post-quantum: RabbitMQ 4.4 runs on
Erlang 29 and OpenSSL 3.5, and offers it first, as the services do. A
renewed certificate is taken within minutes, by new connections; there is
no reload job.

### TLS to Valkey

The services reach Valkey over TLS too (anahita-web roadmap row 195). On
Kubernetes the `valkey` component's certificate comes from the
installation's own authority, and it listens over TLS alone, still on
6379, so `VALKEY_ADDR` does not change. A managed Valkey, as ElastiCache,
works with nothing set: its certificate is checked against the public
authorities.

| Variable | Used by | Value |
| --- | --- | --- |
| `VALKEY_TLS` | HTTP services | `true` or `on`, `false` or `off`. Unset means on, except with `ENV=dev`, so `docker-compose.yml` stays in plain text. Any other value stops the service |
| `VALKEY_TLS_CA` | the same | An authority to trust beside the public ones, for a Valkey with a private certificate. Default `/run/secrets/grpc/ca.crt`, the installation's own, left out where it is not mounted; one named here that cannot be read stops the service |

The server's name is the host in `VALKEY_ADDR`. Keys are agreed with
`X25519MLKEM768`: the `valkey` image has OpenSSL 3.5. The password still
signs in; Valkey asks for no certificate from the services. It reads a
renewed certificate on its own once a day (`--tls-auto-reload-interval`).

### MySQL, RabbitMQ and Garage on the cluster

Read on Kubernetes only, by the migration job and the components that run a
database, the event bus or a store on the cluster itself, as the `k3s`
overlay does ([Database, Valkey and RabbitMQ](deploying.md#database-valkey-and-rabbitmq)).
The services themselves read `DSN`, `AMQP_ADDR` and the `STORAGE_*`
settings, which repeat the same accounts.

| Variable | Read by | Value |
| --- | --- | --- |
| `MYSQL_HOST`, `MYSQL_DATABASE` | the migration job, `mysql-backup` | The database's host and name. `mysql` and `anahita` in the base's `config.env` |
| `MYSQL_USER`, `MYSQL_PASSWORD` | the migration job, `mysql` | The account the services use, the same as in `DSN`. The `mysql` component creates it at first start |
| `MYSQL_ROOT_PASSWORD` | `mysql`, `mysql-backup` | MySQL's root password, set at first start; the nightly backup signs in with it |
| `RABBITMQ_USER`, `RABBITMQ_PASSWORD` | `rabbitmq` | The event bus's account, the same as in `AMQP_ADDR` |
| `GARAGE_RPC_SECRET` | `garage` | 64 hex characters: `openssl rand -hex 32` |
| `GARAGE_ADMIN_TOKEN` | `garage`, `garage-init` | For `garage-init`, which makes the bucket and the key in `STORAGE_ACCESS_KEY` and `STORAGE_SECRET_KEY`: `openssl rand -base64 32` |

Changing a password here after the first start changes nothing in MySQL or
RabbitMQ, which keep the one they began with: change it there too.

## Server identity

Read by auth-service, and mail-grpc-service for the branding. `PUBLIC_DOMAIN`
and `PUBLIC_API_URL` are for what speaks to other servers
(`anahita-libs/site`): `activitypub-service`, and `import-export-worker`,
which writes each person's handle and ActivityPub ids into a download, so
that another server finds them again; and `message-service`, for the
address of a post shared in a chat whose messages a group keeps.
`activitypub-service`'s other settings and the order to do things in are in [Federation](federation.md#setting-it-up).
`atproto-service` reads and writes Bluesky and needs none of them; its
settings are under [Federation](#federation).

| Variable | Value |
| --- | --- |
| `DOMAIN_NAME` | The installation's domain. Public URLs are derived from it on staging and production |
| `PUBLIC_DOMAIN` | Optional. The domain in a person's handle, `ana@example.org`, as other servers will know them. Left out, it is `DOMAIN_NAME` on a live server, `staging.DOMAIN_NAME` on a staging one, or the host of `PUBLIC_WEB_URL` when that is set. **Not to be changed once anybody here has been spoken of to another server:** they would become somebody else there |
| `FEDERATION_PROTOCOLS` | Optional, read by auth-service. The networks the installation takes part in, with commas between: `activitypub` when `activitypub-service` is run for real, `atproto` when `atproto-service` is. NodeInfo's `protocols` claims the first; both are in `metadata.networks`, which the web app's front page reads to say that the server is part of the fediverse, of Bluesky, or both. Left out, nothing is claimed. See [Federation](federation.md#setting-it-up) |
| `PUBLIC_API_URL` | Optional. The address other servers reach the API at. Left out, `https://api.DOMAIN_NAME` on a live server and `https://api.staging.DOMAIN_NAME` on a staging one. The same warning applies: the address of every person and post, as told to other servers, begins with it |
| `SITE_NAME` | Name shown on auth pages and in email |
| `ANAHITA_INSTANCE_NAME` | How this installation introduces itself to other servers, published as `nodeName` in NodeInfo. Optional — falls back to `SITE_NAME`, then `DOMAIN_NAME` |
| `ANAHITA_INSTANCE_DESCRIPTION` | A sentence about this installation, published as `nodeDescription`. Optional, and left empty rather than generated when unset |
| `SITE_LOGO_URL` | The logo at the top of the sign-in pages and of every email, and, published as NodeInfo's `logoUrl`, of the web app's home page and menu. Optional: unset, the web app shows its theme's logo, and the pages show Anahita's mark (`auth-service/web/static/images/logo.svg`), and emails its PNG, which auth-service serves at `<OAUTH_ISSUER>/static/images/logo.png`. An absolute URL to a PNG, since mail clients drop SVG |
| `SYSTEM_EMAIL` | The From address |
| `SUPPORT_EMAIL`, `SUPPORT_PHONE`, `SUPPORT_WEBSITE` | Contact details on the web app's public `/support` page, published through NodeInfo. Phone and website are optional |
| `TOTP_ISSUER` | Optional. The label authenticator apps show; derived from `DOMAIN_NAME` when unset |
| `FRONTEND_URL` | Optional, not in `docker-compose.yml`. The web app's URL used in links. Defaults to `http://localhost:3000` in dev and `https://DOMAIN_NAME` in production |
| `AUTH_URL` | Optional, not in `docker-compose.yml`. auth-service's public URL. Defaults to `http://localhost` in dev and `https://auth.DOMAIN_NAME` in production |
| `API_URL` | Optional, not in `docker-compose.yml`. The API's public URL, where the web app sends people to sign in, and so a page a passkey is accepted from ([Signing in](signing-in.md#the-ways-in)). Defaults to `http://localhost` in dev and `https://api.DOMAIN_NAME` in production |

## Rules and promises

What the server says about itself to the people who use it (roadmap row 102):
its **rules**, which everybody agrees to by ticking each one; its
**promises**, on its About page under "Our promises to you"; and the
**rule suggestions** a new group's administrators may start from. They are
the operator's, in a JSON file read by auth-service and served on
`GET /site` (package `auth-service/about`).

| Variable | Value |
| --- | --- |
| `SITE_RULES` | `on` unless `off`. On, everybody ticks the server's rules before using it, and again when their version is raised; off, nobody is asked. Whoever installs Anahita makes its creator's pledge either way ([Registration](registration.md#the-servers-rules)). Read by auth-service and published as `metadata.siteRules` in NodeInfo; see [Registration](registration.md#the-servers-rules) |
| `SITE_DEFAULTS_PATH` | Where the file is. `/app/defaults/site.json` in the image, which holds `auth-defaults/site.json`; docker-compose mounts the working tree's copy there. On Kubernetes, mount a ConfigMap over that path to change it |

```json
{
  "rules": {
    "version": "1",
    "items": [
      { "title": { "en-CA": "No hate.", "fr-FR": "Pas de haine." },
        "body": { "en-CA": "Don't attack or put down people for …" } }
    ]
  },
  "promises": [
    { "title": { "en-CA": "Changed your mind?" },
      "body": { "en-CA": "You have {{days}} days to undo deleting your account. Just sign in again." } }
  ],
  "rule_suggestions": [
    { "title": { "en-CA": "Be kind and respectful" } }
  ]
}
```

1. **Every text carries its own translations,** by the web app's language
   names. A language left out falls back to another of its own (`fr-CA` to
   `fr-FR`), then to English, so a file may be written in one language.
2. **Raising the rules' `version` asks everybody to agree again.** A
   correction that leaves it as it is asks nobody. A version is digits and
   dots, up to three parts.
3. **`{{days}}`** is filled in with the days a deleted account can be brought
   back (30), so a promise never says what the server does not do.
4. **At most ten rules and ten promises;** `"items": []` is a server with no
   rules.
5. **It is read again when it changes,** without a restart. What it leaves
   out is as it comes, and a file that cannot be understood is not taken:
   the built-in one is used, and auth-service says so in its log. With
   docker-compose, change the file in place: an editor that writes a new
   file in its place is not seen through a mount of one file until the
   container is started again.
6. The built-in file is `auth-service/about/default.json`, and
   `auth-defaults/site.json` is the same; a test keeps them so.

## Registration

Read by auth-service.

| Variable | Value |
| --- | --- |
| `REGISTRATION_MODE` | `open`, `approval`, `invite` or `closed`. **Unset means `closed`**: no self-serve sign-up, and outstanding invitations stop working |
| `INVITES_FROM` | `registered`, `administrators` (default) or `super-administrators` — the minimum role that may invite. Each admits that role and every role above it. In `approval` mode, an invitation from somebody who is not an administrator goes to the approval queue |
| `GROUPS_FROM` | `registered`, `administrators` (default) or `super-administrators` — the minimum role that may make a group. Read by actor-service, which enforces it, and by auth-service, which publishes it in NodeInfo as `groupsFrom`; give both the same value |
| `CHANNELS_FROM` | `registered`, `administrators` (default) or `super-administrators` — the minimum role that may make a channel and connect a website's feed to it. Read by actor-service and syndication-service, which enforce it, and by auth-service, which publishes it in NodeInfo as `channelsFrom`; give all three the same value. `WEBSITES_FROM`, its old name, is read where it is not set, for one release. See [Channels](channels.md#settings), with `CHANNEL_FEED_HOURLY_CAP` and `CHANNEL_FEED_READ_EVERY` |
| `LOCATIONS_FROM` | `registered`, `administrators` (default) or `super-administrators` — the minimum role that may add a location. Read by location-service, which enforces it, and by auth-service, which publishes it in NodeInfo as `locationsFrom`; give both the same value. Editing and deleting a location stay with administrators. See [Hashtags and locations](hashtags.md#who-may-add-a-location) |
| `EVENTS_FROM` | `registered` (default), `administrators` or `super-administrators` — the minimum role that may make an event of their own. Read by actor-service, which enforces it, and by auth-service, which publishes it in NodeInfo as `eventsFrom`; give both the same value. An event made for a group is for that group's administrators whatever this says |
| `INVITE_PENDING_MAX` | Outstanding invitations one person may have at once. Default `5` |
| `INVITE_PENDING_MAX_ADMIN` | The same for administrators. Default `100` |
| `SIGNUP_DAILY_MAX` | How many accounts the open form makes in a day (UTC) before the rest wait in the approval queue; the administrators are told once that day. Default `200`; `0` for no limit. See [Registration](registration.md#when-many-come-at-once) |
| `SIGNUP_REASON` | Whether "Why do you want to join?" must be answered on the form in `approval` mode: `optional` (default) or `required`. At most 500 letters either way |
| `TOS_URL`, `PRIVACY_URL` | Where the Terms and Privacy Policy are read: a path on the web app or a full URL. Default `/legal/tos` and `/legal/privacy`. Their versions are held by the web app, not here |

## Privacy of the installation

Read by every service, the same way, so they are set once: in `.env` for
docker-compose, in the shared `config.env` for Kubernetes. They take effect on
a restart.

| Variable | Value |
| --- | --- |
| `SITE_READ_ACCESS` | What somebody who is **not signed in** may read: `public` (the default), everything that is public; `preview`, only the start of it; `registered`, nothing, a members-only server |
| `MIN_CONTENT_ACCESS` | The widest audience anything **new** may be given: `public` (the default) or `registered` |

A value that is not understood is treated as `registered`, the strictest, and
the log says so. A typo must not be what makes everything public again.

What each one does, how they combine, and how to check them is in
[Privacy](privacy.md#what-the-installation-allows).

## First super administrator

Read by auth-service.

| Variable | Value |
| --- | --- |
| `SUPER_ADMIN_EMAIL` | Seeds the first super administrator at boot, only when none exists — safe to leave set |
| `SUPER_ADMIN_USERNAME` | Optional. Derived from the email when unset |
| `SUPER_ADMIN_NAME` | Optional display name |

## OAuth signing and encryption

Read by auth-service; the four `CRYPT_` settings by activitypub-service,
atproto-service and message-service too, and by moderation-service,
which cannot take a report of messages without them.

| Variable | Value |
| --- | --- |
| `OAUTH_SIGNER_BACKEND` | `local` (default) or `kms` |
| `OAUTH_PRIVATE_KEY_PATH` | Signing key for `local`, mounted from `./oauth-signing.pem` |
| `OAUTH_KMS_KEY_ALIAS` | Signing key for `kms` |
| `OAUTH_SEED_CLIENT_PATH` | First-party clients seeded at first boot. See [Seeding clients](oauth.md#seeding-clients) |
| `OAUTH_KEY_LIFETIME_DAYS` | Optional, not in `docker-compose.yml`. Signing key rotation, default `90` |
| `CRYPT_BACKEND` | Encryption of secrets at rest: `local` (default) or `kms` |
| `CRYPT_LOCAL_KEY` | Key for `local`: exactly 32 characters. Keep it out of the database and its backups. activitypub-service keeps every person's signing key under it too, message-service each chat's key ([Messages](messages.md#kept-encrypted)), and atproto-service the Bluesky tokens of connected accounts, so both must be given the same value: see [Federation](federation.md#signing-keys-and-signed-requests) |
| `AWS_KMS_KEY_ID` | Key for `kms` |
| `CRYPT_KMS_REGION` | Region of that KMS key. Optional: defaults to the AWS region in the environment (`AWS_DEFAULT_REGION`) |
| `MAX_DB_CONNECTIONS` | Optional database pool size |

**What is encrypted at rest.** Two-factor (TOTP) secrets, the private half
of a locally stored token signing key, and messages, under a key for each
chat. Both use `CRYPT_BACKEND`. With the
signing key sealed, reading the database is not enough to mint tokens: the
reader also needs `CRYPT_LOCAL_KEY` (or access to the KMS key).

A signing key written by a version that stored it in the clear is sealed the
first time auth-service starts, and the log says how many were.

**If `CRYPT_LOCAL_KEY` changes or is lost,** auth-service cannot open the
signing key and refuses to start, and existing TOTP secrets become unreadable.
To recover sign-in, delete the rows in `oauth_signing_keys` and restart: a new
key is created, and everybody signs in again. People with two-factor turned on
need it reset by an administrator. Messages are lost with the key: no
chat can be opened again.

## Storage

Read by file-grpc-service. Stored files (profile and cover photos, posts'
photos, videos, sounds, captions, link previews, chats' photos, the
photos in messages, sealed, and downloads) go to an
object store that speaks the S3 API: AWS S3, another provider's, or one you
run yourself such as [Garage](https://garagehq.deuxfleurs.fr/). There is no
option to store files on the local disk.

| Variable | Value |
| --- | --- |
| `STORAGE_ENDPOINT` | Where file-grpc-service reaches the store, e.g. `https://s3.gra.io.cloud.ovh.net` or `http://garage:3900`. **Leave empty for AWS S3**, whose address follows from the region |
| `STORAGE_PUBLIC_ENDPOINT` | The address written into the links browsers load files from. Set it when it differs from `STORAGE_ENDPOINT`, which it does whenever the store is reached by an internal name. Defaults to `STORAGE_ENDPOINT` |
| `STORAGE_REGION` | The region requests are signed for; `AWS_REGION` or `AWS_DEFAULT_REGION` is read when it is left out. A store without regions still expects one: use whatever it is configured with (Garage: `garage`) |
| `STORAGE_BUCKET` | The bucket. It must exist and be private |
| `STORAGE_ACCESS_KEY`, `STORAGE_SECRET_KEY` | Credentials. Leave both empty on AWS to use a role or profile |
| `STORAGE_PATH_STYLE` | `true` to address files as `endpoint/bucket/key` rather than `bucket.endpoint/key`. Self-hosted stores usually need it. Default `false` |
| `STORAGE_SSE` | `AES256` to ask the store to encrypt each file at rest, or `none`. Default `AES256` on AWS, `none` when `STORAGE_ENDPOINT` is set |
| `STORAGE_SEND_ACL` | `true` to mark each upload private with an ACL header. Default `true` on AWS, `false` when `STORAGE_ENDPOINT` is set. Set `false` for an AWS bucket with ACLs disabled, the default for new buckets: see [A bucket on AWS S3](deploying.md#a-bucket-on-aws-s3) |
| `STORAGE_ALLOWED_TYPES` | Comma-separated content types that may be stored. Default `image/jpeg,image/png` |

The two headers default to off for other stores because a store that does not
implement one refuses the upload. Turn them on if yours supports them.

**What may be stored.** file-grpc-service looks at the bytes of every file
that passes through it, ignores the type the caller declared, and stores
only what is on the allowed list, under its real type. An HTML page or an
SVG named `photo.png` is refused. A store serves a file back with the type
it was given, and a browser acts on that type, so this is what keeps an
upload from running script.

Large files do not pass through it, and are kept safe by where they may go
and what they are stored as (`file-grpc-service/data/services/uploads.go`):

| What | Where | Stored as |
| --- | --- | --- |
| A video a browser uploads | `assets/v1/video-service/uploads/` only, never given to a reader | `application/octet-stream` |
| What a worker makes of it | `assets/v1/video-service/videos/` | `video/mp4`, `image/jpeg`, `audio/mp4` or `text/vtt` |
| A person's download of their data | `assets/v1/export-service/` | `application/zip` |

Three places hold what has nothing to look at in it, stored as
`application/octet-stream` and never given to a browser by a link to the
store:

| What | Where | Opened by |
| --- | --- | --- |
| The photos in messages, each size sealed with its chat's key ([Messages](messages.md#kept-encrypted)) | `assets/v1/message-service/photos/` | message-service |
| The voice notes in messages, each sealed with its chat's key | `assets/v1/message-service/voice-notes/` | message-service |
| A report's copies of both, sealed with the report's own key ([Reports](messages.md#reports)) | `assets/v1/moderation-service/reported/` | moderation-service |

**Links expire.** Files are private. Each link handed to a browser is signed:

| A picture of | Signed | Valid for |
| --- | --- | --- |
| A public profile, or a public post on one, from here or from another server | From the start of the hour, the same link for every request in it, so that a browser keeps the picture | Two hours from the start of the hour: at least one more hour |
| Anything else, a file to download, and a video's ranges | From now | 15 minutes |
| A part of a video being uploaded | From now | One hour |
| A file a worker reads or writes | From now | Two hours |

A picture counts as public only when what it belongs to says `public`, as
read from the database; anything else, an access not read included, gets
the short link. Credentials that run out sooner, as a role's on AWS do,
shorten a link to their own life (`file-grpc-service`, `PresignPublic`; the
sorting in `anahita-libs/data/services/presign_public.go`).

### Earlier AWS names

Before the `STORAGE_*` names existed, the same settings were read from
`AWS_DEFAULT_REGION`, `AWS_FILES_S3_BUCKET`, `AWS_ACCESS_KEY_ID` and
`AWS_SECRET_ACCESS_KEY`. They still work when the `STORAGE_*` one is unset, so
an installation on AWS S3 needs no change. `AWS_FILES_S3_ASSETS_DIR` was
required but never used, and is no longer read.

`AWS_PROFILE`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY` and
`AWS_DEFAULT_REGION` are also read by auth-service when `CRYPT_BACKEND` or
`OAUTH_SIGNER_BACKEND` is `kms`.

### Tested stores

| Store | Settings beyond bucket and keys | Result |
| --- | --- | --- |
| AWS S3 | none (`STORAGE_ENDPOINT` empty) | In use by the reference installation |
| Garage 2.1 | `STORAGE_ENDPOINT`, `STORAGE_REGION=garage`, `STORAGE_PATH_STYLE=true` | Passes the storage test. Also accepts uploads sent with `STORAGE_SSE=AES256` and `STORAGE_SEND_ACL=true` |

To check another store, point the `STORAGE_TEST_*` variables at a bucket on it
and run the test in `file-grpc-service/data/services`
(see `storage_integration_test.go` for the variables):

~~~sh
cd file-grpc-service && STORAGE_TEST_ENDPOINT=https://… go test ./data/services/ -run Real -v
~~~

## Locations

Read by location-service, and by actor-service for an event whose maker asked
for a map of its address. An address is turned into coordinates by Photon
first, then Nominatim, both open-source geocoders built on OpenStreetMap.

| Variable | Value |
| --- | --- |
| `GEOCODER_PHOTON_URL` | Where Photon is reached. Default: the public `https://photon.komoot.io`. `off` leaves it out |
| `GEOCODER_NOMINATIM_URL` | Where Nominatim is reached. Default: the public `https://nominatim.openstreetmap.org`. `off` leaves it out |
| `GEOCODER_CONTACT` | An email address or URL for whoever runs this installation, sent to the geocoders in the `User-Agent`. The public Nominatim's usage policy asks for one |

The public instances are shared services with strict limits, and they see every
address a member types. Both can be self-hosted; point the variables at your
own. At least one has to stay on for location-service, because a location cannot
be saved without coordinates. actor-service starts without either, and events
are then saved with their address and no map. An event's address is sent to
a geocoder only when "Show a map" is ticked on its form.

## Notifications

Read by notification-service. See [Notifications](notifications.md#how-long-they-are-kept).

| Variable | Value |
| --- | --- |
| `NOTIFICATIONS_KEEP_DAYS` | Optional. How many days a notification is kept after it was read. `90` when unset; `0` keeps them for good. An unread one is kept until it is read |

## Trending

Read by hashtag-service and location-service: over what span of time the
hashtags and locations trending are counted. A hashtag or a location trends by
how many profiles used it in that time, each once: the writers of public
posts carrying it, by when the posts were written, and the public profiles
tagged with it, by when they were tagged. See
[Hashtags and locations](hashtags.md#trending).

| Variable | Value |
| --- | --- |
| `TRENDING_WINDOW` | Optional. `daily`, `weekly`, `monthly` or `yearly`. Left out, `daily` when `FEDERATION_PROTOCOLS` names a network, where the fediverse brings enough every day, and `monthly` on an installation only its own members post to |

Whatever it starts from, a window that holds fewer than ten is widened to
the next, a week, a month, then a year, so the list is not empty on a quiet
day; the answer says which window it is of, and the web app shows it. A
client may still ask for a window (`time_window`). See [Hashtags and
locations](hashtags.md).

## Explore

The web app's Explore page, for people deciding whether to join (anahita-web
roadmap row 185). Its Posts tab is what people who chose to be discovered
wrote, here and on other servers, newest first and never ranked, once
others have answered it. See [Custom feeds](feeds.md#explore). Its profiles are those
filled in: a profile photo, and a bio or a cover photo, and followers for
a profile here. See [People](people.md#the-api).

| Variable | Value |
| --- | --- |
| `EXPLORE_PROFILES_MIN_FOLLOWERS` | Optional, read by actor-service. How many followers a person, group or channel here needs to be on Explore, beside being filled in. `3` when unset; `0` for a new and small server. Profiles from other servers and events are asked for no count |
| `EXPLORE_POSTS_MIN_REACTIONS` | Optional, read by feed-service. How many likes, replies and reposts from people other than its author, that this server knows of, a post needs to be on the Posts tab. `1` when unset; `0` lets in every public post by people who chose to be discovered, here and from other servers, so that the tab is the server's federated timeline, for a new and small server; at most `1000` |

## Mail

Read by mail-grpc-service.

| Variable | Value |
| --- | --- |
| `SMTP_HOST`, `SMTP_PORT` | The SMTP server |
| `SMTP_USER`, `SMTP_PASSWORD` | Optional. Leave both empty for a relay that needs no authentication |
| `SMTP_SECURE` | `true` for implicit TLS (port 465); `false` (default) for STARTTLS (port 587) |
| `DEVELOPER_EMAIL` | Where every message goes when `ENV=dev`. Required in development — the service refuses to start without it |

Mail goes out over SMTP and nothing else, so any provider with an SMTP relay
works: SES, Postmark, an internal MTA, or a local sink such as
[Mailpit](https://mailpit.axllent.org/), which the development stack runs. Message templates live in
`mail-grpc-service/templates/`.

## Abuse reports

Read by moderation-service.

| Variable | Value |
| --- | --- |
| `REASONS_PATH` | An installation's own list of reasons people can give when they report something. Optional: unset, the list built into the service is used. See [Using your own reasons](abuse-reports.md#using-your-own-reasons) |
| `SPAM_REMOVAL_MAX_DAYS` | How many days after it was made an account may still be removed as spam. 30 unless said. Read by graph-grpc-service, which refuses an older one, and auth-service, which publishes it as `metadata.spamRemovalMaxDays`. See [Removing as spam](account-lifecycle.md#removing-as-spam) |

Somebody may file at most 20 reports an hour. That limit, like the ones on
signing in, is counted in Valkey by the shared limiter in
`anahita-libs/ratelimit`, and is not enforced while Valkey cannot be reached.

## Account cleanup

Read by auth-service, for the [accounts list](account-lifecycle.md#the-accounts-list)
a super administrator uses to find accounts nobody uses.

| Variable | Value |
| --- | --- |
| `ACCOUNT_DORMANT_DAYS` | How many days without activity make an account `dormant` in that list. Optional: unset, 730 (two years). It only sorts accounts into tiers; nothing is removed because of it |
| `ACCOUNT_GRACE_DAYS` | How many days a deleted profile can be brought back before it is purged: a person by signing in again, a group or an event by an administrator. 30 unless said. Read by auth-service (the dates it tells people, `metadata.accountGraceDays` in NodeInfo, the server's promise), graph-grpc-service and the account sweeper (when it purges); all three must have the same. Not kept per profile: changing it moves the date of every profile already waiting |

Two things about purging are fixed in the code and are not settings: one purge request names
at most 500 accounts, and a purge works through an account 500 posts at a
time. How often the sweeper runs is its CronJob's schedule, in
`k8s/base/jobs/sweeper-cronjob.yml`.

`FILE_SWEEP` is `on` for the nightly file sweep to remove stored files that
no row names. Unset, or anything else, it is a dry run that only counts them
in its log ([The file sweep](account-lifecycle.md#the-file-sweep)). Its
CronJob is `k8s/base/jobs/file-sweeper-cronjob.yml`, once a night.

graph-grpc-service and the sweeper need `FILE_SERVICE_ADDR` to remove a purged
account's uploaded files. Both have it in `docker-compose.yml` and in the
Kubernetes manifests.

Service addresses (`MAIL_SERVICE_ADDR`, `FILE_SERVICE_ADDR`,
`GRAPH_SERVICE_ADDR`) and the defaults directories (`DEFAULTS_PATH`,
`ACTOR_FEATURES_PATH`, `SEARCH_RANKING_PATH`) are set in
`docker-compose.yml` itself and need no entry in `.env`. They default to
`/app/defaults`, `/app/defaults/actor_features` and
`/app/defaults/search_ranking.json`, where the images keep their copies
(what the server offers is a file in the second, `instance.json`: [What a
server offers](instance-features.md));
docker-compose points them at the working tree so an edit shows without a
rebuild. The last is the weights search orders "Most relevant" by; see
[Search](search.md#tuning-it).

## Appeals

Read by graph-grpc-service, moderation-service and auth-service, which
says on the sign-in page until when an appeal can be made (roadmap row
158).

| Variable | Value |
| --- | --- |
| `APPEAL_DAYS` | How many days a decision of the administrators can be appealed ([Appeals](appeals.md)), and how long a post an administrator deleted is held before the sweeper deletes it ([Moderation log](moderation-log.md#a-post-held)). 20 unless said. Each hold keeps the date it reached when it was made: changing it moves only the holds made after |

## Federation

Read by `activitypub-service` and `atproto-service`, the two services that
speak to other servers. How to set either up, in order, is in
[Federation](federation.md#setting-it-up) and, for Bluesky,
[Running it](federation.md#running-it).

| Variable | Value |
| --- | --- |
| `FEDERATION_PROTOCOLS` | Read by auth-service: the networks to announce in NodeInfo, `activitypub`, `atproto`, or both with a comma. Left out, none |
| `ACTIVITYPUB_HTTP_SIGNATURES` | Optional, read by activitypub-service. How requests to other servers are signed: `cavage`, when left out, signs with draft-cavage and again with RFC 9421 after a 400 or 401; `rfc9421` signs with RFC 9421 alone. Anything else stops the service. See [Signing keys and signed requests](federation.md#signing-keys-and-signed-requests) |
| `ACTIVITYPUB_LAB` | Development only, for [the federation lab](federation-lab.md): lets activitypub-service reach the lab's private addresses. Never on a live server |
| `ATPROTO_APPVIEW_URL`, `ATPROTO_JETSTREAM_URL`, `ATPROTO_CDN_URL`, `ATPROTO_PLC_URL` | Where atproto-service reads Bluesky from; all optional, Bluesky's own when left out. See [Running it](federation.md#running-it) |
| `ATPROTO_FOLLOWERS_MOST` | The most of a connected account's followers on Bluesky brought here when it asks, the ones who followed most lately; 1,000 when left out. Each is a profile kept, with its picture |
| `FEDERATION_LOCATIONS` | Read by activitypub-service. Whether a post from another server is tagged with the places it names, Pixelfed's `location` above all: each matched to a location here, or made. `on` unless `off`. See [Federation](federation.md#posts-coming-in) |
| `LINK_PREVIEW_URL` | Where `link-preview-service` is, for the card of a link in a post from elsewhere. Left out, such posts have no card |
| `REMOTE_MEDIA_DAYS` | Optional, read by `activitypub-service` and `atproto-service`. How many days the pictures of a post from another server are kept in storage after the post was last touched; then they are removed, and copied again when somebody asks to see them. Thirty when left out; `0` keeps them for good. See [Pictures that are removed](federation.md#pictures-that-are-removed) |
| `REMOTE_UNFOLLOWED_DAYS` | Optional, read by the same two. How many days the posts of somebody on another server are kept once nobody here follows them and the posts have been left alone; then they are removed, and after them the person, when nothing here refers to them. Thirty when left out; `0` keeps them for good. See [Posts and people that are removed](federation.md#posts-and-people-that-are-removed) |
| `AUDIO_UPLOADS` | Optional, read by `graph-grpc-service`, `video-service` and `auth-service`. `off` lets no sound be posted, chosen or recorded, where videos may be; on unless said. See [Audio posts](audio.md#settings) |
| `AUDIO_RECORDING` | Optional, read by `auth-service`, which tells the web app. `on` offers a microphone in the composer, to record a sound; off unless said, and never where audio posts are off. See [Audio posts](audio.md#settings) |
| `AUDIO_MAX_BYTES`, `AUDIO_MAX_SECONDS` | Optional, read by `video-service` and `video-worker`. The largest file taken to make an audio post, and the longest one: 500 MB and an hour unless said. See [Audio posts](audio.md#settings) |
| `AUDIO_MAX_FILES` | Optional, read by `video-service` and `auth-service`, which tells the web app. How many recordings an audio album may hold: 20 unless said, and never more. See [Audio albums](audio.md#audio-albums) |
| `REMOTE_MEDIA_MAX_BYTES`, `REMOTE_MEDIA_MAX_SECONDS`, `REMOTE_VIDEO_DAYS` | Optional, read by `video-worker`. The largest and the longest video from another server copied here when it is played (100 MB, an hour), and how many days a copy is kept after it was last played (`7`; `0` for good). See [Videos from other servers](videos.md#videos-from-other-servers) |
| `REMOTE_POSTS_DAYS` | Optional, read by the same two, and **off when left out**. Any post from another server that has been left alone this many days is removed, whoever wrote it and whoever follows them. What it removes is not got back by asking |
| `REMOTE_POSTS_KEPT` | Optional, read by the same two, and **off when left out**. The most posts kept of one person on another server, the newest. What it removes is not got back by asking |

Writing to Bluesky also needs `CRYPT_BACKEND` and `CRYPT_LOCAL_KEY` (or
`AWS_KMS_KEY_ID`), the same as auth-service's, and a server open to read
(`SITE_READ_ACCESS`).

## The web shell

Only for an installation that sends the web app through `web-shell`; see
[The web shell](web-shell.md#settings).

| Variable | Value |
| --- | --- |
| `PUBLIC_WEB_URL` | The address people reach the web app at, such as `https://www.example.org`. Left out, the host each request came to is used |
| `WEB_BUILD_PATH` | docker-compose only: the folder on the host with the web app's build in it. Defaults to `web-shell/web` |
| `WEB_BUILD_DIR` | Where web-shell looks for the build inside its container. Defaults to `/app/web`; change it only with a build put elsewhere |

## Photos

| Variable | Value |
| --- | --- |
| `PHOTO_MAX_FILES` | How many images one photo post may hold, from 1 to 20. 20 unless said. Read by auth-service (which tells the web app), photo-service and the two federation services (which keep no more of a post from elsewhere). Posts made before it was lowered keep their images. See [Photo posts](photos.md#one-post-several-images) |

## Video

Only where videos may be posted. What each does, and how they go together,
is in [Videos](videos.md#settings).

| Variable | Value |
| --- | --- |
| `VIDEO_UPLOADS` | `on` to let people post videos. Off unless said |
| `VIDEO_MAX_BYTES` | The largest file taken. 500 MB unless said |
| `VIDEO_MAX_SECONDS` | The longest video taken. Ten minutes unless said |
| `VIDEO_RENDITIONS` | The sizes made, by height: `1080,720,360` unless said, up to `2160` |
| `VIDEO_DAILY_UPLOADS` | How many videos one person may send in a day. 20 unless said |
| `ANIMATION_MAX_BYTES` | The largest GIF or animated PNG taken, posted as a video that loops. 25 MB unless said |
| `ANIMATION_MAX_SECONDS` | The longest one. 30 seconds unless said |

The bucket needs a CORS rule letting the web app's address `PUT` to it:
see [Videos](videos.md#storage).

## Download your data

Only where `import-export-service` and its worker run. See
[Download your data](data-export.md#settings).

| Variable | Value |
| --- | --- |
| `EXPORT_EVERY_DAYS` | Days between one export and the next. 7 unless said; 0 for no wait |
| `EXPORT_KEEP_DAYS` | Days an archive is kept. 7 unless said |
| `SITE_NAME` | The server's name, for the heading of an archive's page |

## Recording timelines

Read by curation-service, which needs `DSN` and the [TLS to
MySQL](#tls-to-mysql) settings for them. What a recorded timeline may ask
for; its maker picks its days within it. See
[Collections](collections.md#recording).

| Variable | Value |
| --- | --- |
| `CURATION_RECORDING_EVERY` | How often a recorded timeline may gather again: `hourly`, `daily`, or both, joined by a comma; hourly where it may. `hourly,daily` unless said; anything else is left out, and nothing left means no recording |
| `CURATION_RECORDING_DAYS` | How many days each Record runs at most. 10 unless said |

## Translation

Read by `translation-service`. What each does is in [Translating
posts](translation.md#settings).

| Variable | Value |
| --- | --- |
| `TRANSLATION_PROVIDERS` | The providers, in the order they are tried: `bergamot`, `deepl`, or both with a comma. Left out, none, and the service answers 404 |
| `DEEPL_API_KEY` | DeepL's key, a secret. Left out, DeepL is not used |
| `BERGAMOT_WORKERS` | How many Bergamot translations run at once, each about 600 MB. 1 unless said |
| `BERGAMOT_DIR`, `BERGAMOT_MODELS_URL` | Where Bergamot's engine and models are kept, and where Mozilla lists them. See [Translation](translation.md#settings) |
