# Messages over TLS inside the cluster (roadmap row 248)

*Asked for by the user on 2026-12-26, after direct messages (row 123):
"messages over TLS seems critical". Planned and built the same day, with
both hops inside the cluster (the user); released in v1.23.0. See anahita-web's
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order.*

## Contents

1. [Why](#why)
2. [Where a message goes](#where-a-message-goes)
3. [Decided by the user](#decided-by-the-user)
4. [What is built](#what-is-built)
5. [Settings](#settings)
6. [Upgrading](#upgrading)
7. [How it is checked](#how-it-is-checked)
8. [Documentation](#documentation)
9. [Status](#status)

## Why

A message is kept encrypted under its chat's key, and travels to the
server over HTTPS. Inside the cluster, two hops carried it in plain text:
from the ingress controller to the gateway, and from the gateway to
message-service. On one machine those hops never leave it; on a cluster of
several nodes, as on EKS, they cross the network between them. Until both
are encrypted, the docs can say a message is encrypted at rest, but not in
transit all the way.

## Where a message goes

| # | From | To | Before | After |
| --- | --- | --- | --- | --- |
| 1 | The app | The ingress controller (Traefik, or ingress-nginx) | HTTPS, the site's certificate | The same |
| 2 | The ingress controller | The gateway (nginx) | Plain HTTP | Mutual TLS, the installation's authority |
| 3 | The gateway | message-service | Plain HTTP | Mutual TLS, the installation's authority |
| 4 | message-service | MySQL, Valkey, RabbitMQ | TLS, outside development | The same |
| 5 | message-service | activitypub-service, atproto-service, moderation-service, import-export-worker | Mutual TLS on port 8443 (`servicecalls`) | The same |

Events about chats (hop 4, RabbitMQ) carry ids only, never words.

## Decided by the user

1. **Both hops,** 2 and 3, not hop 3 alone, so that "encrypted in transit"
   holds on a cluster of several nodes too (2026-12-26).
2. **Encrypted in transit and at rest, not end to end:** what the docs
   say afterwards. End to end is phase 4 of row 123, after the mobile
   app (row 138).

## What is built

1. **The authority is the one the gRPC calls use** (`anahita-grpc-ca`,
   `k8s/base/grpc-tls.yml`), with two certificates more:
   `anahita-grpc-gateway` (server and client: it answers the ingress
   controller and calls message-service) and `anahita-grpc-ingress`
   (client: what the ingress controller presents to the gateway).
2. **message-service** answers its API on port 443 over mutual TLS when
   `GRPC_TLS` is on, with its own certificate, `anahita-grpc-message`:
   only a caller holding a certificate from the authority is answered.
   Port 80 then answers `/ping` alone, for the probes. With `GRPC_TLS`
   off, the API is on port 80 as before (`anahita-libs/server`,
   `RunOverTLS`).
3. **The gateway** calls message-service over mutual TLS, checking its
   certificate against the authority and presenting its own; and answers
   on port 443 alone, over mutual TLS: only the ingress controller,
   holding `anahita-grpc-ingress`, is answered. docker-compose's gateway,
   with no ingress controller in front of it, answers on port 80
   (`GATEWAY_TLS=off`). What it does is written at start-up by
   `nginx/tls.sh`, from `GRPC_TLS` and `GATEWAY_TLS`, into files
   nginx.conf includes. nginx reads a renewed certificate when it is reloaded:
   `tls.sh` reloads it within a minute of cert-manager renewing one, as
   the services notice theirs.
4. **Traefik** (`k8s/components/traefik`, the k3s overlay, the AWS
   overlay and every recipe) is told by annotations on the gateway's
   Service to reach it over HTTPS, through a `ServersTransport` that
   checks the gateway's certificate against the authority, by the name
   `gateway`, and presents `anahita-grpc-ingress`.
5. **ingress-nginx** (the generic overlay) is told the same by
   annotations on the Ingress: `backend-protocol: HTTPS`,
   `proxy-ssl-secret`, `proxy-ssl-verify` and `proxy-ssl-name`.
6. **The gateway's Service** has one port, `https` (443). An Ingress names
   it as its backend's port.
7. **Development** (docker-compose): the gateway mounts `grpc-certs`, as
   the services do, and calls message-service over mutual TLS, so that the
   path is tried on every developer's machine. Its own port stays 80.

## Settings

| Setting | Where | What |
| --- | --- | --- |
| `GRPC_TLS` | `anahita-config`, read by message-service and now the gateway | On (the default outside development): hops 2 and 3 over mutual TLS. Off: plain HTTP, for a cluster that encrypts its network itself |
| `GATEWAY_TLS` | `anahita-config`, read by the gateway | On: hop 2 over mutual TLS. Unset: as `GRPC_TLS`. docker-compose sets it off, for the web app on localhost |
| `GRPC_TLS_DIR` | The gateway, message-service | Where the certificates are mounted, `/run/secrets/grpc` by default |

## Upgrading

The release that brings it changes how the ingress reaches the gateway, so
an installation's own `ingress.yml` changes with it:

1. In every Ingress that leads to the gateway, change the backend's port
   from `name: http` to `name: https`.
2. Apply. cert-manager issues the two new certificates; Traefik or
   ingress-nginx reaches the gateway over TLS from then on.

The recipes and banu.io change in the commit that moves them to that
release, as the base and the image tags do.

## How it is checked

1. `anahita-libs/server`: a test that the API is answered over TLS only
   to a client with a certificate from the authority, and that port 80
   answers `/ping` and nothing else.
2. The development stack: messages sent and read through the gateway,
   message-service's log saying TLS; a plain request to its port 443
   refused.
3. A throwaway k3d cluster, with its own kubeconfig: cert-manager, the
   certificates, the gateway image and Traefik's `ServersTransport`, a
   request through Traefik answered, and one to the gateway's port 443
   without the certificate refused. Removed afterwards.
4. `kubectl kustomize` of every overlay and recipe.

## Documentation

1. `docs/messages.md`, Kept encrypted: in transit and at rest, hop by hop.
2. `docs/security.md` or the page that says what is encrypted, and
   `docs/README.md` where it says the same.
3. `docs/deploying.md`, `docs/deploying-eks.md`, `docs/configuration.md`:
   the Ingress's port, the two certificates, `GRPC_TLS` on the gateway.
4. `CHANGELOG.md`: the change, and the upgrade step above.

## Status

| Item | What | Where it stands |
| --- | --- | --- |
| 1 | Plan | ✅ 2026-12-26 |
| 2 | message-service over TLS (`RunOverTLS`) | ✅ 2026-12-26, with a test of who is answered on each port |
| 3 | The gateway: calls message-service over TLS | ✅ 2026-12-26, `nginx/tls.sh` |
| 4 | The gateway: answered over TLS, Traefik and ingress-nginx | ✅ 2026-12-26; `GATEWAY_TLS` its own setting, so that the overlays for development (`ENV=dev`, `GRPC_TLS=on`) go the same way as a live site, and docker-compose, with no ingress controller, sets it off |
| 5 | Tried on dev and on k3d | ✅ 2026-12-26: on dev a message sent and deleted through the gateway, message-service refusing a caller with no certificate and plain text, `X25519MLKEM768` agreed; on k3d (k3s v1.35, Traefik 3.6.13, cert-manager, ingress-nginx 1.13) a request through each controller answered by the gateway's TLS server, one with no certificate refused, and a reissued certificate taken up by a reload; every combination of the settings through `tls.sh` and `nginx -t` |
| 6 | Docs | ✅ 2026-12-26: messages.md, configuration.md, deploying.md, post-quantum.md, CHANGELOG |
| 7 | Recipes and banu.io | ✅ 2026-12-26, released in v1.23.0: every Ingress to the gateway names port `https`, in the recipes and on banu.io, where both hops answer over TLS |
