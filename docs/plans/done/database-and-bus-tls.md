# TLS to MySQL and RabbitMQ (roadmap row 194)

*Asked for by the user on 2026-12-05, after the post-quantum audit of that
day found the calls between the services encrypted and these two
connections not encrypted at all. Its four open points settled by the
user the same day, as proposed; begun the same day. See anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order.*

## Status

| # | What | Status |
| --- | --- | --- |
| 1 | MySQL: the services, the jobs and the server, in the cluster and on RDS | ✅ |
| 2 | RabbitMQ: 4.x on Erlang 28, then TLS, and the services through it | ✅ |
| 3 | banu.io, the recipes, the docs and the changelog | ✅ |

1. Phase 1 (2026-12-05): `anahita-libs/data` (`tls.go`: `MYSQL_TLS`,
   `MYSQL_TLS_CA`, a connector with the server checked), the settings and
   an optional `anahita-mysql-ca` volume in the 20 workloads that read
   `DSN`, the `mysql` component's Certificate, flags and
   `mysql-tls-reload`, the migration and backup jobs, and RDS's bundle in
   the `aws` overlay. Tried on k3d: 20 connections from the services, all
   TLS 1.3; plain text refused (3159); the migration job (its `mysql` and
   goose), the backup and the reload connected; every overlay builds.
2. Phase 2 (2026-12-05): `anahita-libs/event` (`tls.go`: `AMQP_TLS`,
   `AMQP_TLS_CA`, `amqps://` required with TLS on, `DialTLS`), the two
   settings in the 15 workloads that read `AMQP_ADDR`, and the `rabbitmq`
   component on `rabbitmq:4.4-alpine` (Erlang 29, OpenSSL 3.5.10) with its
   Certificate and `30-tls.conf`. A fresh broker, not an upgrade through
   3.13: every queue is a service's own, exclusive and not durable, so
   nothing kept is lost. `docker-compose.yml` runs 4.4 too, in plain text,
   in `db-data/rabbitmq4/`. Tried on k3d: 13 connections, all TLS 1.3 on
   5671; `X25519MLKEM768` agreed, checked with `openssl s_client`; 5672
   closed; no bus errors in any service.
3. Phase 3 (2026-12-05):
   1. The recipes and banu.io kept MySQL's size in a list of arguments,
      which replaced the component's and would have dropped its TLS: now a
      patch that adds them after it (`mysql-args.yml`; anahita-recipes
      `7b1a064`), built the same as before with v1.9.10, and with every TLS
      flag with `main`.
   2. banu.io's plan for the switch: its `docs/plans/database-and-bus-tls.md`.
   3. `docs/grpc.md`: the authority checks MySQL and RabbitMQ too.
   4. Released as v1.10.0 (anahita-web v1.3.14); the recipes moved to it
      with `AMQP_ADDR` as `amqps://…:5671` (anahita-recipes `e3e74b4`).
   5. banu.io switched the same evening. `make apply` ran before
      `AMQP_ADDR` was changed and the old broker removed: RabbitMQ 4.4
      would not boot on 3.12's volume (a required feature flag), the new
      services refused `amqp://`, as they should, and the old ones could
      not reach MySQL, which refused them plain text; the API answered 500
      for a few minutes, until the two steps were taken and applied again.
      Then: every service `database: TLS true`, plain text refused, 13 bus
      connections all TLS 1.3, `X25519MLKEM768` agreed with RabbitMQ.

## Contents

1. [Why](#why)
2. [What there is](#what-there-is)
3. [Settled](#settled)
4. [Proposed](#proposed)
5. [Left for later](#left-for-later)
6. [Phases](#phases)
7. [Documentation](#documentation)

## Why

The calls between the services are mutual TLS since row 5b, because any
pod in a cluster can reach any other ([gRPC](../../grpc.md)). The same pods
reach MySQL and RabbitMQ in plain text: every query and its answer, every
event on the bus, and both passwords. On AWS the services reach RDS across
the network in plain text too, for the MySQL driver encrypts only when
asked (`tls`, default `false`).

The audit of 2026-12-05 also found what TLS would give here: the services
are built with Go 1.27, which agrees keys with the hybrid post-quantum
`X25519MLKEM768` whenever the other side can, as the gRPC calls already
do (`TestTheKeyIsAgreedWithMLKEM` in `anahita-libs/grpctls`). Traffic
recorded now could not be read later.

## What there is

1. **The installation's own authority** (`k8s/base/grpc-tls.yml`):
   cert-manager issues every service a certificate from it, and every
   service but the migration job mounts `ca.crt` with it at
   `/run/secrets/grpc`.
2. **`anahita-libs/grpctls`:** `GRPC_TLS` on or off, unset meaning on
   except with `ENV=dev`; it fails closed, and follows renewed files
   within a minute.
3. **Valkey** already has TLS where it is managed (`VALKEY_TLS=true` on
   ElastiCache, `anahita-libs/sessions`).
4. **MySQL:** `mysql:9.6` in the cluster (`k8s/components/mysql`), RDS on
   AWS; every service opens it through `anahita-libs/data.Open` with
   `DSN`. The migration job uses Debian's `mysql` client and `goose`'s
   command; the backup job `mysqldump` from `mysql:9.6`.
5. **RabbitMQ:** `rabbitmq:3.12-alpine`, in the cluster on every overlay,
   AWS's too; out of community support since 2024. The services dial
   `AMQP_ADDR` with `amqp091-go` (`anahita-libs/event`).
6. **The recipes** are k3s overlays built from these k8s files, and get
   whatever they get.

## Settled

The user, 2026-12-05: "I'm ok with your proposed yes", for all four.


1. **Passwords alone, or certificates too?** The services hold client
   certificates from the installation's authority already, and both
   servers can ask for one.
   - **Settled:** TLS with the server checked, and the passwords as now.
     Client certificates can come later, as one more setting, if somebody
     asks (minimal).
2. **RabbitMQ's upgrade in this row?** Post-quantum key agreement needs
   Erlang 28, which RabbitMQ supports fully from 4.3.6 and 4.4.0.
   - **Settled:** yes, first in phase 2: 3.12 is out of support anyway.
3. **On by default?**
   - **Settled:** yes, everywhere but development, as `GRPC_TLS` is, and
     failing closed: a service that is told to use TLS and cannot does not
     fall back to plain text.
4. **RDS's authority:** AWS's bundle is in no system's trust store.
   - **Settled:** the AWS overlay makes a ConfigMap from the bundle the
     operator downloads (`global-bundle.pem`, kustomize's
     `configMapGenerator`), mounted where `MYSQL_TLS_CA` points; not baked
     into the images.

## Proposed

**Settings,** read the same way by every service, beside `GRPC_TLS`:

| Setting | What | Default |
| --- | --- | --- |
| `MYSQL_TLS` | `on` or `off` | On, except with `ENV=dev` |
| `MYSQL_TLS_CA` | The authority the server's certificate is checked against | `/run/secrets/grpc/ca.crt`, the installation's |
| `AMQP_TLS` | `on` or `off` | On, except with `ENV=dev` |
| `AMQP_TLS_CA` | As `MYSQL_TLS_CA`, for RabbitMQ | `/run/secrets/grpc/ca.crt` |

1. **`data.Open`** reads the DSN with `mysql.ParseDSN`, sets its `TLS` to
   a configuration checking the server against `MYSQL_TLS_CA` under the
   DSN's host name, and opens it through `mysql.NewConnector`: no
   registered name in the DSN to keep in step. A DSN that says `tls=`
   itself is left as it is, so an operator can still choose.
2. **`anahita-libs/event`** dials with `amqp.DialTLS` when `AMQP_TLS` is
   on, and asks for `amqps://` in `AMQP_ADDR`: an `amqp://` address with
   TLS on is refused at start, not quietly sent in plain text.
3. **The servers in the cluster:** two more Certificates from the
   installation's authority, naming `mysql` and `rabbitmq` as the
   services dial them, with their full names.
   - MySQL: `--ssl-cert`, `--ssl-key`, `--ssl-ca`,
     `--require_secure_transport=ON`, TLS 1.2 and 1.3 only.
   - RabbitMQ: a TLS listener on 5671, `listeners.tcp = none`, and
     `ssl_options.supported_groups.1 = x25519mlkem768` on Erlang 28.
4. **Renewal:** cert-manager replaces the files; MySQL reads them only on
   `ALTER INSTANCE RELOAD TLS`, and RabbitMQ keeps them in a cache.
   - **Built:** a CronJob of the `mysql` component, `mysql-tls-reload`,
     tells MySQL each day at 04:15 UTC: in the component, not the backup
     job, for the `generic` overlay runs MySQL with no backup. The
     certificates live 90 days and renew 30 days early, so a daily reload
     is in time. RabbitMQ needs nothing: Erlang notices renewed files on
     its own within minutes, and new connections take them.
5. **The jobs:** the migration job's `mysql` takes the CA in `--ssl-ca`
   with `--ssl-verify-server-cert`, and goose in its own `-certfile`: goose
   3.6.1 drops any `tls=` from its DSN. The migration job mounts the
   installation's CA, which it did not. `mysqldump` with
   `--ssl-mode=VERIFY_IDENTITY`.
6. **On RDS:** `require_secure_transport` set in its parameter group, so
   that a forgotten setting fails rather than sending in plain text.
7. **Post-quantum:** the services offer `X25519MLKEM768` first. MySQL
   9.6 agrees only P-256 and P-384, though its image's OpenSSL is 3.5.1:
   its key exchanges are its own choice, set by `tls_kex` only from MySQL
   26.x (Left for later, 4). RabbitMQ with Erlang 28 and the setting
   above.

## Left for later

1. Client certificates for MySQL and RabbitMQ (Settled, 1).
2. Development with TLS: `docker compose` stays plain, as gRPC does
   there; k3d is where it is tried.
3. Amazon MQ in place of RabbitMQ in the cluster on AWS.
4. **Post-quantum MySQL:** `tls_kex=X25519MLKEM768:…` needs MySQL 26.x,
   an upgrade of the database of its own, with banu.io's data; RDS
   whenever AWS offers it. Until then the connections are TLS 1.3 with
   P-256, checked and encrypted, not post-quantum.

## Phases

1. **MySQL** (about 1 session): the settings and `data.Open`, with tests
   that a service refuses plain text when TLS is on; the server's
   Certificate and flags; the jobs; the reload; the AWS overlay's
   ConfigMap. Tried on k3d: a service, the migration job and the backup
   job connected, a plain connection refused, the agreed key looked at.
2. **RabbitMQ** (about 1 session): 3.12 to 4.x first, through 3.13 with
   every feature flag on, or a fresh broker once the bus is drained, as
   its docs advise; then the TLS listener and `DialTLS`. Tried on k3d as
   MySQL is.
3. **banu.io, the recipes and the docs** (about ½ session): banu.io's
   own plan for the switch, in its repository; the recipes' smoke tests;
   the changelog's Upgrading steps, for both settings and RDS.

## Documentation

1. `docs/configuration.md`: the four settings, and `DSN` and `AMQP_ADDR`
   with TLS.
2. `docs/deploying.md` and `docs/deploying-eks.md`: the certificates, the
   RDS bundle and its parameter group.
3. `docs/grpc.md`: the installation's authority, now also for MySQL and
   RabbitMQ.
4. `CHANGELOG.md`, with Upgrading steps.
5. anahita-web's roadmap: row 194.
