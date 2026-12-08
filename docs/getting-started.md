# Getting started

[Documentation](README.md) › Getting started

Running the whole stack locally with Docker Compose.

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

Create a `.env` file at the project root. Every variable is described in [Configuration](configuration.md).

### Storage for uploads

docker-compose runs [Garage](https://garagehq.deuxfleurs.fr/), a small
S3-compatible object store, so no cloud account is needed. Add these lines to
`.env` to use it:

~~~sh
STORAGE_ENDPOINT=http://garage:3900
STORAGE_PUBLIC_ENDPOINT=http://localhost:3900
STORAGE_REGION=garage
STORAGE_BUCKET=anahita
STORAGE_ACCESS_KEY=GKa0b1c2d3e4f5a6b7c8d9e0f1
STORAGE_SECRET_KEY=a0b1c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1
STORAGE_PATH_STYLE=true
~~~

`make up` and `make up_build` prepare the store on first start (the bucket and
that access key) by running `scripts/storage-init.sh`, which is safe to repeat.
Its files are kept in `db-data/garage/`.

The key is published here and in the script, and Garage's own configuration
(`garage/garage.toml`) holds published secrets too. All of it is for local
development only.

To use AWS S3 or another provider instead, see
[Configuration › Storage](configuration.md#storage). Moving files from one
store to another is a job for [rclone](https://rclone.org/): `rclone sync`
between two S3 remotes copies a bucket as it is.

## Starting

From the root of the project:

~~~sh
make up_build
~~~

If the code has not changed, subsequent runs can just be `make up`. To stop
everything:

~~~sh
make down
~~~

The API is then at `http://localhost:80`. The front end lives in a separate
repository (`anahita-web`) and runs at `http://localhost:3000`, which is
the origin nginx allows for CORS.

Start with `make`, not with `docker-compose up` directly. The services talk
to each other over mutual TLS, and `make up` and `make up_build` first create
the development certificates in `./grpc-certs` (`scripts/grpc-certs-init.sh`).
Without them the services stop at start-up and say so. See
[Internal calls](configuration.md#internal-calls).

## Mail in development

The development stack sends no mail anywhere. Every message, sign-in codes
included, is caught by the `mailpit` service and read at
<http://localhost:8025>, whoever it was addressed to. `.env` points the
mail service at it:

~~~sh
SMTP_HOST="mailpit"
SMTP_PORT="1025"
SMTP_USER=""
SMTP_PASSWORD=""
SMTP_SECURE="false"
~~~

With no user, the mail service does not sign in to the SMTP server, and
Mailpit offers no TLS, so none is used: both are fine inside the stack's
own network. A real installation uses a real relay
([Configuration](configuration.md#mail)).

## First run

On a fresh database:

1. **Set `SUPER_ADMIN_EMAIL`** before starting. auth-service creates the
   account with no usable password and prints a set-password link, valid for
   48 hours, to its log. It also emails it, but the log works before SMTP is
   configured:

   ~~~sh
   docker compose logs auth-service | grep -i "super admin"
   ~~~

2. **Choose a `REGISTRATION_MODE`.** Unset, the installation is closed and
   nobody can sign up or accept an invitation.
3. **Replace the placeholder Terms and Privacy Policy** in the web app before
   anyone joins — every member is asked to accept whatever is there.

## A server to work with

A new database is empty, and a feature that lists, ranks or recommends cannot
be tried on nothing. `make dev_seed` fills a running stack with a made-up server:

| What | How many |
| --- | --- |
| People, twelve from each of five TV shows, by the names [Faker](https://github.com/faker-ruby/faker) gives them: Star Trek, Stargate, Doctor Who, The Expanse and The IT Crowd; three of them administrators | 60 |
| Groups, and the people who follow them | 8 |
| Locations | 10 |
| Events, some of them over, with who is going | 8 |
| Posts, over three years, with replies, likes and reposts | about 1,600 |

Their password is one you choose, of 16 characters or more, as
`DEV_SEED_PASSWORD` in `.env`, and their address is `<handle>@example.org`:
`jeanluc`, `samcarter` and `chrisjen` are the administrators. Their pronouns
are she/her, he/him or they/them, and some have none. Nobody has a picture. It needs `htpasswd`, which macOS has; on Linux, `apache2-utils`.

The people are written to the database, so no mail is sent, and everything else
goes through the API, each person signed in as themselves. The graph is meant to
be even: people follow mostly inside their groups, a few people are followed
widely and none by everybody, and what each person posts runs from a little to a
lot. It prints how even it came out when it ends.

It takes about half an hour, makes the same server each time, and runs
only where `.env` says `ENV=dev`. It raises MySQL's `max_connections` until
MySQL next restarts, since each post goes through every service at once. To run
it again, start from an empty database.

## Reachable from outside

Another server can only reach a stack that is on the internet, which trying
federation needs. With [Tailscale Funnel](https://tailscale.com/kb/1223/funnel)
set up on your machine, put this in `.env`:

~~~sh
DEV_FUNNEL=on
~~~

`make up` and `make up_build` then open port 80 to the internet (`tailscale
funnel --bg 80`), and `make down` closes it (`tailscale funnel --https=443 off`).
Without the line nothing is opened. The address is your machine's own: put it in
`PUBLIC_DOMAIN`, `PUBLIC_WEB_URL` and `PUBLIC_API_URL` in `.env`.

While it is open, anybody who finds the address reaches the stack, and can try
to sign in to it. Use passwords nobody could guess, and keep it open only while
you need it.

## Developing

Rebuild a single service while working on it:

~~~sh
make auth
~~~

which stops that service, removes its image, rebuilds the binary, and
starts it again. Available service targets:

`abuse_report`, `activitypub`, `atproto`, `actor`, `auth`, `curation`, `export`, `feed`, `file`, `graph`,
`hashtag`, `identity_image`, `like`, `link_preview`, `location`, `mail`,
`nginx`, `notification`, `photo`, `recommendation`, `search`, `socialgraph`,
`text`, `video`, `web_shell`

Each has a matching `build_*` target that only compiles the Linux binary,
and `make migration` runs the migration job on its own. How the job makes
the database, and how to change the schema, are in
[Architecture](architecture.md#the-database).

1. **`video` and `export` each start two containers,** the service and its
   worker. The video worker's image has ffmpeg in it, so nothing is installed
   on your machine. Videos are off until `VIDEO_UPLOADS=on`: see
   [Videos](videos.md).
2. **`web_shell` is not started by `make up`.** It sends the web app's build,
   so it has to be given one: `make web_shell WEB_BUILD=<the build folder>`.
   Developing the web app does not need it; see [The web shell](web-shell.md).
3. **`make fedi_lab` starts the federation lab,** which is not part of `make up`
   either: see [The federation lab](federation-lab.md).
4. **After a change to `anahita-libs` or to a `.proto` file,** rebuild
   everything with `make up_build`: every service is built with the library.

## Tests

~~~sh
make test
~~~

That runs every module's tests, the check of `legacy/upgrade.sql`,
`make docs_check`, which fails on a link between the docs that leads nowhere
(a page that is not there, or a `#heading` it does not have) and on a list
of more than three bullets, which is to be numbered, and
`make schema_test`, which needs Docker: it builds a database from
`schema/init.sql` and one from the PHP schema through `legacy/upgrade.sql`,
and fails on any column or index where the two differ. Among
them are the API reference's checks: a route registered without a
description fails by name, a reference in `docs/api/` that is not what the
code describes now fails, and so does a handler test that gets an answer the
reference does not describe: a status it does not list, or a field it does
not name. After changing a route, or a struct it takes or sends, run

~~~sh
make api_docs
~~~

and commit what it writes with the change ([The API](api.md#describing-a-route)).
To read the reference, open `docs/api/index.html` in a browser.

Tests that need a database or a store are skipped unless they are told where
one is, so that nothing is ever run against the database you develop on. Give
them a throwaway MySQL with the schema loaded, and take it away afterwards:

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
| `ABUSE_TEST_DSN` | `abuse-report-service`: cases |
| `RECOMMENDATION_TEST_DSN` | `recommendation-service`: the signals |
| `VIDEO_TEST_DSN` | `video-service`: uploads |
| `EXPORT_TEST_DSN` | `import-export-service`: exports |
| `ACTIVITYPUB_TEST_DSN` | `activitypub-service`: what the sweep finds that the bus lost, quotes, each object kept as its kind |
| `FEDERATION_TEST_DSN` | `anahita-libs/federation`: the queue of what is sent to other servers. It makes and drops a table of its own |
| `STORAGE_TEST_ENDPOINT`, `STORAGE_TEST_PUBLIC_ENDPOINT`, `STORAGE_TEST_REGION`, `STORAGE_TEST_BUCKET`, `STORAGE_TEST_ACCESS_KEY`, `STORAGE_TEST_SECRET_KEY` | `file-grpc-service` and `scripts/s3-migration` against a real bucket: see [Tested stores](configuration.md#tested-stores) |

## Other targets

Run `make help` for the full list, which also covers building and pushing
the images by hand (`build_dockerfiles`, `push_dockerfiles`; a tagged
version is published by a workflow: [Images](deploying.md#images)), Swarm (`swarm_up`,
`swarm_down`), and local Kubernetes clusters: minikube (`k8s-start`,
`k8s-build`, `k8s-deploy`, `k8s-cleanup`) and k3d (`k3d-start`, `k3d-build`,
`k3d-deploy`, `k3d-cleanup`). The manifests are in `k8s/`, and
[Deploying](deploying.md) covers them, for live servers and for trying them
locally.

## With an AI agent

Anahita's MCP server puts these docs and the API reference in the AI agent
you use, so that it answers from them, not from memory. In Claude Code,
either:

```sh
claude mcp add --transport http anahita https://mcp.anahita.io/mcp   # hosted
claude mcp add anahita -- npx -y anahita-mcp                          # on your computer
```

Claude Desktop, Gemini, Cursor, VS Code and the rest: [Anahita MCP](ai-agents.md).
