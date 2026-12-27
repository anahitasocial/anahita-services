# Getting started

[Documentation](README.md) › Getting started

How to run the whole stack on your computer with Docker Compose.

## Contents

1. [Requirements](#requirements)
2. [Configure](#configure)
3. [Starting](#starting)
4. [Mail in development](#mail-in-development)
5. [First run](#first-run)
6. [A server to work with](#a-server-to-work-with)
7. [Reachable from outside](#reachable-from-outside)
8. [Developing](#developing)
9. [Tests](#tests)
10. [Other targets](#other-targets)
11. [With an AI agent](#with-an-ai-agent)

## Requirements

- [GNU make](https://www.gnu.org/software/make/)
- A recent [Docker](https://www.docker.com/products/docker-desktop)

The web app is a separate repository, `anahita-web`, with its own README.

## Configure

Create a `.env` file at the project root.
[Configuration](configuration.md) describes every variable.

### Storage for uploads

docker-compose runs [Garage](https://garagehq.deuxfleurs.fr/), a small
S3-compatible object store, so you need no cloud account. To use it, add
these lines to `.env`:

~~~sh
STORAGE_ENDPOINT=http://garage:3900
STORAGE_PUBLIC_ENDPOINT=http://localhost:3900
STORAGE_REGION=garage
STORAGE_BUCKET=anahita
STORAGE_ACCESS_KEY=GKa0b1c2d3e4f5a6b7c8d9e0f1
STORAGE_SECRET_KEY=a0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1
STORAGE_PATH_STYLE=true
~~~

On the first start, `make up` and `make up_build` prepare the store: the
bucket and that access key. They run `scripts/storage-init.sh` to do it,
and it is safe to run again. Garage keeps its files in `db-data/garage/`.

This page and the script publish the key, and Garage's own configuration
(`garage/garage.toml`) holds published secrets too. Use all of it for local
development only.

To use AWS S3 or another provider, see
[Configuration › Storage](configuration.md#storage). To move files from one
store to another, use [rclone](https://rclone.org/): `rclone sync` between
two S3 remotes copies a bucket as it is.

## Starting

Always start the stack with `make`, not with `docker-compose up`. The
services talk to each other over mutual TLS. `make up` and `make up_build`
first make the development certificates in `./grpc-certs`
(`scripts/grpc-certs-init.sh`). Without them, the services stop at start-up
and say why. See [Internal calls](configuration.md#internal-calls).

From the root of the project, run:

~~~sh
make up_build
~~~

If the code has not changed, `make up` is enough for later runs. To stop
everything, run:

~~~sh
make down
~~~

The API is then at `http://localhost:80`. The web app is in a separate
repository, `anahita-web`, and runs at `http://localhost:3000`. nginx's
CORS rules allow that origin.

## Mail in development

The development stack sends no mail to anybody. The `mailpit` service
catches every message, sign-in codes included, whoever it is for. Read them
at <http://localhost:8025>. These lines in `.env` point the mail service at
it:

~~~sh
SMTP_HOST="mailpit"
SMTP_PORT="1025"
SMTP_USER=""
SMTP_PASSWORD=""
SMTP_SECURE="false"
~~~

With no user, the mail service does not sign in to the SMTP server. Mailpit
offers no TLS, so the mail service uses none. Both are fine inside the
stack's own network. A real server uses a real mail relay
([Configuration](configuration.md#mail)).

## First run

On a new database:

1. **Set `SUPER_ADMIN_EMAIL`** before you start the stack. auth-service
   makes the account without a password, and writes a link to set one in
   its log. The link is valid for 48 hours. auth-service also emails the
   link, but the log works before you set up SMTP:

   ~~~sh
   docker compose logs auth-service | grep -i "super admin"
   ~~~

2. **Choose a `REGISTRATION_MODE`.** If it is not set, the server is
   closed: nobody can sign up or accept an invitation.
3. **Replace the placeholder Terms and Privacy Policy** in the web app
   before anybody joins. Each member must accept whatever is there.

## A server to work with

A new database is empty, and you cannot try a feature that lists, ranks or
recommends on nothing. `make dev_seed` fills a running stack with a made-up
server:

| What | How many |
| --- | --- |
| People, twelve from each of five TV shows: Star Trek, Stargate, Doctor Who, The Expanse and The IT Crowd. [Faker](https://github.com/faker-ruby/faker) gives their names. Three are administrators | 60 |
| Groups, and the people who follow them | 8 |
| Locations | 10 |
| Events, some of them over, with who is going | 8 |
| Posts, over three years, with replies, likes and reposts | about 1,600 |

They all have the password you set as `DEV_SEED_PASSWORD` in `.env`, of 16
characters or more. Each one's email address is `<handle>@example.org`.
The administrators are `jeanluc`, `samcarter` and `chrisjen`. Their
pronouns are she/her, he/him or they/them, and some have none. Nobody has a
picture.

`make dev_seed` needs `htpasswd`, which macOS has. On Linux, install
`apache2-utils`.

The seed writes the people straight to the database, so it sends no mail.
Everything else goes through the API, with each person signed in as
themselves. The graph is meant to be even. People follow mostly inside
their groups, and a few people have many followers, but nobody has every
person as a follower. Each person posts from a little to a lot. When it
ends, the seed prints how even the graph came out.

The seed takes about half an hour, and makes the same server each time. It
runs only where `.env` says `ENV=dev`. Each post goes through every service
at once, so the seed raises MySQL's `max_connections` until MySQL next
restarts. To run it again, start from an empty database.

## Reachable from outside

To try federation, other servers must reach your stack, so it must be on
the internet. While the stack is open, anybody who finds its address can
reach it and try to sign in. Use passwords that nobody could guess. Keep
the stack open only while you need it.

Set up [Tailscale Funnel](https://tailscale.com/kb/1223/funnel) on your
machine. Then put this line in `.env`:

~~~sh
DEV_FUNNEL=on
~~~

`make up` and `make up_build` then open port 80 to the internet
(`tailscale funnel --bg 80`). `make down` closes it
(`tailscale funnel --https=443 off`). Without the line, they open nothing.
The address is your machine's own. Put it in `PUBLIC_DOMAIN`,
`PUBLIC_WEB_URL` and `PUBLIC_API_URL` in `.env`.

## Developing

To build one service again while you work on it, run its target:

~~~sh
make auth
~~~

`make auth` stops that service, removes its image, builds the binary again,
and starts the service again. The service targets are:

`activitypub`, `atproto`, `actor`, `auth`, `curation`, `export`, `feed`, `file`, `graph`,
`hashtag`, `identity_image`, `like`, `link_preview`, `location`, `mail`,
`message`, `moderation`, `nginx`, `notification`, `photo`, `recommendation`,
`search`, `socialgraph`, `text`, `video`, `web_shell`

Each has a matching `build_*` target that only compiles the Linux binary.
`make migration` runs the migration job on its own.
[Architecture](architecture.md#the-database) describes how the job makes
the database, and how to change the schema.

1. **`video` and `export` each start two containers:** the service and its
   worker. The video worker's image contains ffmpeg, so you install nothing
   on your machine. Videos are off until you set `VIDEO_UPLOADS=on`: see
   [Videos](videos.md).
2. **`make up` does not start `web_shell`.** The web shell serves the web
   app's build, so it needs one: `make web_shell WEB_BUILD=<the build folder>`.
   You do not need it to develop the web app: see
   [The web shell](web-shell.md).
3. **`make fedi_lab` starts the federation lab,** which `make up` does not
   start either: see [The federation lab](federation-lab.md).
4. **After a change to `anahita-libs` or to a `.proto` file,** build
   everything again with `make up_build`. Every service includes the
   library.

## Tests

Run every test:

~~~sh
make test
~~~

`make test` runs these:

1. Every module's tests.
2. The check of `legacy/upgrade.sql`.
3. `make docs_check`. It fails on a link between the docs to a page that is
   not there, or to a `#heading` that the page does not have. It also fails
   on a list of more than three bullets, which must be numbered.
4. `make schema_test`, which needs Docker. It builds one database from
   `schema/init.sql`, and one from the PHP schema through
   `legacy/upgrade.sql`. It fails on any column or index where the two
   differ.

The modules' tests include the API reference's checks. A route registered
without a description fails by name. So does a reference in `docs/api/`
that does not match what the code describes now. So does a handler test
that gets a status or a field that the reference does not describe.

After you change a route, or a struct it takes or sends, run:

~~~sh
make api_docs
~~~

Commit what it writes with your change
([The API](api.md#describing-a-route)). To read the reference, open
`docs/api/index.html` in a browser.

Tests that need a database or a store skip themselves until you tell them
where one is. That way, no test ever runs against the database you develop
on. Give them a throwaway MySQL with the schema loaded. Remove it when the
tests end:

~~~sh
docker run -d --name anahita-test -e MYSQL_ALLOW_EMPTY_PASSWORD=1 \
  -e MYSQL_DATABASE=fresh -p 13309:3306 mysql:9.6
# once it answers:
docker exec -i anahita-test mysql fresh < migration-job/schema/init.sql

cd graph-grpc-service && \
  ACCESS_TEST_DSN='root@tcp(127.0.0.1:13309)/fresh?parseTime=true' go test -p 1 ./...

docker rm -fv anahita-test
~~~

| Variable | Tests it turns on |
| --- | --- |
| `ACCESS_TEST_DSN` | `graph-grpc-service`: who can see what, a collection's posts, drafts and suggestions, purging, relationships. Run with `-p 1`, and without `-v` |
| `AUTH_TEST_DSN` | `auth-service`: codes |
| `ABUSE_TEST_DSN` | `moderation-service`: cases |
| `RECOMMENDATION_TEST_DSN` | `recommendation-service`: the signals |
| `VIDEO_TEST_DSN` | `video-service`: uploads |
| `EXPORT_TEST_DSN` | `import-export-service`: exports |
| `ACTIVITYPUB_TEST_DSN` | `activitypub-service`: what the sweep finds that the bus lost, quotes, each object kept as its kind |
| `FEDERATION_TEST_DSN` | `anahita-libs/federation`: the queue of what is sent to other servers. It makes and drops a table of its own |
| `STORAGE_TEST_ENDPOINT`, `STORAGE_TEST_PUBLIC_ENDPOINT`, `STORAGE_TEST_REGION`, `STORAGE_TEST_BUCKET`, `STORAGE_TEST_ACCESS_KEY`, `STORAGE_TEST_SECRET_KEY` | `file-grpc-service` and `scripts/s3-migration` against a real bucket: see [Tested stores](configuration.md#tested-stores) |

## Other targets

Run `make help` for the full list. It also covers these:

- Building and pushing the images by hand: `build_dockerfiles` and
  `push_dockerfiles`. A workflow publishes each tagged version: see
  [Images](deploying.md#images).
- Swarm: `swarm_up` and `swarm_down`.
- Local Kubernetes clusters: minikube (`k8s-start`, `k8s-build`,
  `k8s-deploy`, `k8s-cleanup`) and k3d (`k3d-start`, `k3d-build`,
  `k3d-deploy`, `k3d-cleanup`).

The manifests are in `k8s/`. [Deploying](deploying.md) covers them, for
live servers and for trying them locally.

## With an AI agent

Anahita's MCP server gives the AI agent you use these docs and the API
reference. The agent then answers from them, not from memory. In Claude
Code, add it with one of these commands:

```sh
claude mcp add --transport http anahita https://mcp.anahita.io/mcp   # hosted
claude mcp add anahita -- npx -y anahita-mcp                          # on your computer
```

For Claude Desktop, Gemini, Cursor, VS Code and other agents, see
[Anahita MCP](ai-agents.md).
