# TLS to Valkey (roadmap row 195)

anahita-web roadmap row 195, asked for by the user on 2026-12-05 after row
194 ([TLS to MySQL and RabbitMQ](database-and-bus-tls.md)): the
`valkey` component, in the cluster, is the last of the services' own
connections in plain text. Garage is not part of it
([Garage](#garage)).

## Status

| # | What | Status |
| --- | --- | --- |
| 1 | The services: `VALKEY_TLS` on by default outside development, the installation's authority trusted | ✅ |
| 2 | The `valkey` component: TLS alone, its certificate from the authority, reloaded on its own | ✅ |
| 3 | The docs, the changelog, the recipes and banu.io | ✅ |

1. Rows 1 and 2 (2026-12-05): `anahita-libs/sessions` (`valkeyTLSFromEnv`,
   `valkeyAuthorities`: the public authorities and the installation's, or
   `VALKEY_TLS_CA`), `VALKEY_TLS_CA` in the 20 workloads, the `valkey`
   component's Certificate and flags, `VALKEY_TLS=true` in the `k3d` and
   `local` overlays. Tried on k3d: `X25519MLKEM768` agreed, checked with
   `openssl s_client`; plain text reset; 12 clients over TLS; a key kept
   across a restart of Valkey; no errors in any service; the API answering.
2. Row 3: the docs and the changelog done, released in v1.11.0. The
   recipes needed nothing but the version: their `valkey` component and
   `ENV=prod` turn it on. banu.io went from v1.10.0 to v1.12.1 on
   2026-12-06 with nothing changed by hand; still signed in after it.

## Contents

1. [Why](#why)
2. [What there is](#what-there-is)
3. [Proposed](#proposed)
4. [Settled](#settled)
5. [Garage](#garage)
6. [Phases](#phases)
7. [Documentation](#documentation)

## Why

What crosses the wire to Valkey today, in plain text:

1. Valkey's password, at every connection.
2. Every session, sealed with AES-GCM (`SECURE_COOKIE_KEY`), so unreadable,
   but there to be recorded with everything else.
3. The rate limits' counters, and the keys that name who they count.

On one machine this never leaves it; on a cluster of several it crosses
the network between them. With MySQL and RabbitMQ encrypted (row 194),
Valkey is the one left, and it costs little: the image already speaks TLS,
with OpenSSL 3.5.

## What there is

1. **The component:** `valkey/valkey:9.2-alpine`, a StatefulSet on 6379,
   `--requirepass` when `VALKEY_PASSWORD` is set, its data on a volume
   (`--appendonly yes`).
2. **The services:** `anahita-libs/sessions` (`valkey_options.go`).
   `VALKEY_TLS=true` turns TLS on, the server checked against the
   system's public authorities and the host in `VALKEY_ADDR`; unset or
   `false` is plain text. A value that is not true or false is an error.
3. **The settings** reach 20 workloads already: `VALKEY_ADDR`,
   `VALKEY_PASSWORD`, `VALKEY_TLS`. The `aws` overlay sets
   `VALKEY_TLS=true` for ElastiCache.
4. **Tried on 2026-12-05,** in a throwaway container: Valkey 9.2 with
   `--port 0 --tls-port 6379` agreed `X25519MLKEM768` with OpenSSL 3.5.9,
   checked against its authority, refused plain text, and took
   `--tls-auto-reload-interval`, which reads renewed files on its own
   ([Valkey's TLS](https://valkey.io/topics/tls/)).

## Proposed

1. **The services:** `VALKEY_TLS` unset means on, except with `ENV=dev` or
   no `ENV`, as `MYSQL_TLS` and `AMQP_TLS`; `true` and `false` keep their
   meaning. With it on, the server is checked against the system's public
   authorities **and** the installation's own (`/run/secrets/grpc/ca.crt`),
   so that ElastiCache and the `valkey` component both work with nothing
   set. `VALKEY_TLS_CA` names another authority in place of the
   installation's, for a Valkey of one's own with a private one. An
   authority that is named and cannot be read stops the service.
2. **The component:** a Certificate `anahita-valkey` from the authority
   (`valkey`, `valkey.anahita.svc`, `valkey.anahita.svc.cluster.local`,
   ECDSA P-256, 90 days, renewed 30 days early), and Valkey with
   `--port 0 --tls-port 6379`, the certificate, its key and the authority,
   `--tls-auth-clients no` (the password signs in, as before), and
   `--tls-auto-reload-interval 86400`: no reload job, unlike MySQL. Still
   port 6379, so `VALKEY_ADDR` does not change.
3. **The data stays:** the volume is kept, so nobody is signed out.
4. **Development:** `docker-compose.yml` stays in plain text; the `k3d`
   and `local` overlays set `VALKEY_TLS=true`, as they set the other two.

## Settled

Both settled by the user on 2026-12-05: "off (false) on dev stack, and on
(true) outside dev".


1. **`true` and `false`, or `on` and `off`?** `MYSQL_TLS` and `AMQP_TLS`
   say `on` and `off`; `VALKEY_TLS` has said `true` and `false` since row
   165, and the `aws` overlay and servers set it so.
   - **Settled:** both: `true` and `false` keep their meaning, and `on` and
     `off` mean the same, so that nobody's setting breaks and the three
     read alike.
2. **On by default?** A server with a Valkey of its own without TLS, and
   no `VALKEY_TLS` set, stops at the upgrade until it sets
   `VALKEY_TLS=false`.
   - **Settled:** yes. Off (false) on the development stack, `ENV=dev`;
     on (true) everywhere else, failing closed, said in the changelog's
     Upgrading steps, at a minor release.

## Garage

No row for Garage, decided 2026-12-05 (the user). Garage's S3 API has no
TLS of its own: its docs leave it to a proxy in front, one more piece to
run and renew. And Garage runs only in the recipes on one server, where
its traffic never leaves the machine; banu.io and the `aws` overlay use S3
itself, over HTTPS. A cluster of several machines encrypts the traffic
between them instead, which covers Garage, Valkey and everything else at
once: k3s's WireGuard backend, or a service mesh
([Post-quantum encryption](../../post-quantum.md#what-is-not-yet)).

## Phases

1. **All of it** (about 1 session): the setting and its tests (on by
   default, both authorities, `on` and `off`, a missing named authority an
   error); the component; the overlays; tried on k3d with
   `openssl s_client` for the key agreed and `valkey-cli` without TLS
   refused; signed in before and after, still signed in.
2. **Released**, with banu.io's switch written in its own repository, and
   its steps given as commands before `make apply`.

## Documentation

1. `docs/configuration.md`: `VALKEY_TLS` and `VALKEY_TLS_CA` in Shared, and
   a "TLS to Valkey" section beside the other two.
2. `docs/post-quantum.md`: Valkey moved to "What is post-quantum today".
3. `docs/deploying.md`: the managed services table.
4. `CHANGELOG.md`, with an Upgrading step.
5. anahita-web's roadmap: row 195.
