# Deploying

[Documentation](README.md) › Deploying

How to run a live server on Kubernetes, on any provider. For development on
your own machine, use docker-compose instead: see
[Getting started](getting-started.md).

**Choose a recipe first.** [Anahita Recipes](https://github.com/anahitasocial/anahita-recipes)
are servers ready to run on one machine, each a folder to copy with its
settings chosen and explained, and every task one `make` word: `classique`,
everything Anahita does, and `php-migration`, to move a server from Anahita
PHP into it. They need no knowledge of Kubernetes. This page is for what
they do not cover: a cluster of your own, a larger server, or a provider's
managed database.

## Contents

1. [What you need](#what-you-need)
2. [How the manifests are laid out](#how-the-manifests-are-laid-out)
3. [Hostnames](#hostnames)
4. [First deployment](#first-deployment)
5. [Certificates between the services](#certificates-between-the-services)
6. [Object storage](#object-storage)
7. [Database, Valkey and RabbitMQ](#database-valkey-and-rabbitmq)
8. [On AWS](#on-aws)
9. [A firewall in front](#a-firewall-in-front)
10. [Joining the fediverse](#joining-the-fediverse)
11. [Images](#images)
12. [Upgrading](#upgrading)
13. [Running more than one copy of a service](#running-more-than-one-copy-of-a-service)
14. [Turning mail off](#turning-mail-off)
15. [Trying it on your own machine](#trying-it-on-your-own-machine)
16. [One machine without Kubernetes](#one-machine-without-kubernetes)

## What you need

| What | Notes |
| --- | --- |
| A Kubernetes cluster | Any provider's, or your own. A default StorageClass, unless the database, Valkey and RabbitMQ all run elsewhere |
| An ingress controller | A maintained one. The base names the `nginx` class; the `traefik` component changes it to Traefik, which comes with k3s and which the `aws` overlay uses too. ingress-nginx itself was retired in March 2026 |
| [cert-manager](https://cert-manager.io/) | Gets and renews the Let's Encrypt certificate, and issues the certificates the services use between themselves |
| Two DNS names | `api.` and `auth.` under your domain, both pointing at the ingress controller's address |
| A bucket | On any S3-compatible object store. Private. See [Object storage](#object-storage) |
| An SMTP account | Any provider |
| The images | Published to GitHub's registry for each version: see [Images](#images). Or your own builds: `make build_dockerfiles` builds them all |

Nothing here depends on one cloud. AWS is one option among several, and its
overlay only differs in how it signs in to S3, where the database lives,
and how mail goes out.

## How the manifests are laid out

~~~
k8s/
  base/                 every Anahita service, and nothing a server decides
    services/           one file per HTTP service
    grpc/               file, graph and mail
    jobs/               the migration job and the account sweeper
    gateway.yml         nginx: routing, CORS, cookie-to-token
    ingress.yml         the way in; sends everything to the gateway
    grpc-tls.yml        certificates for the calls between the services
    config.env          how the services find each other
  components/           optional, each added by an overlay
    mysql/ valkey/ rabbitmq/   the backing services in the cluster
    mysql-backup/       a nightly dump of that MySQL to the bucket
    garage/             an S3-compatible store in the cluster
    traefik/            the Ingresses through Traefik
    mailpit/            catches every message, sends none on
  overlays/
    generic/            any cluster, any S3-compatible store
    k3s/                one server running k3s, at any provider
    aws/                EKS with S3, RDS and ElastiCache, through Traefik
    local/              minikube, for trying the manifests
    k3d/                k3d, for trying the k3s overlay's components
  k3s/
    traefik-config.yml  for a k3s cluster itself: keeps visitors' addresses
  eks/                  an example EKS cluster, for the aws overlay
    cluster.yml         the cluster, for eksctl
    storage-class.yml   gp3 as the default disk
    traefik.yml         Traefik behind a Network Load Balancer
~~~

It is built with [Kustomize](https://kustomize.io/), which is part of
`kubectl`: `kubectl --kubeconfig ~/.kube/<your-site>.yaml apply -k <overlay>`.
The base is not applied on its own.

Every `kubectl` in these pages names the server's own kubeconfig. A terminal's
current context may be another cluster, and a command that names none acts
there. `<your-site>` is the name of that file; left as it is, the command
fails rather than going anywhere.
An overlay adds what a server decides: its hostnames, settings and secrets, and
which backing services run inside the cluster.

Each manifest gives its service the same variables `docker-compose.yml` does,
taken from two objects the overlay generates:

| Object | From | Holds |
| --- | --- | --- |
| ConfigMap `anahita-config` | `config.env` | Settings that are not secret |
| Secret `anahita-secrets` | `secrets.env` | Passwords and keys. Git ignores this file |

Every variable is described in [Configuration](configuration.md). The gateway
is the same nginx, with the same `nginx/nginx.conf`, that docker-compose runs,
so a path is routed the same way in both.

## Hostnames

With `ENV=prod`, auth-service works out its addresses from `DOMAIN_NAME`:

| Address | What is there |
| --- | --- |
| `https://DOMAIN_NAME` | The web app, hosted separately: see anahita-web's `docs/deploying.md`. Change it with `FRONTEND_URL` |
| `https://auth.DOMAIN_NAME` | The sign-in pages, and the address tokens are issued under (`OAUTH_ISSUER`) |
| `https://api.DOMAIN_NAME` | The API, which the web app is built to call (`REACT_APP_API_BASE_URL`) |

`auth.` and `api.` reach the same gateway. Three settings have to agree with
these, or signing in fails:

- `WEB_ORIGIN` in `config.env` is the web app's address. The gateway lets that
  one origin call the API with the session cookie.
- `OAUTH_ISSUER` in `config.env` is the `auth.` address.
- `oauth_seed_clients.json` holds the web app's `/oauth/callback` address.
  It is only read at first start. Afterwards, change it in the app under
  **Settings › OAuth clients**.

## First deployment

1. Copy `k8s/overlays/generic` (or `aws`) somewhere of your own, such as a
   private repository. If you move it, fix the `../../base` and
   `../../components` paths in its `kustomization.yml`.
2. Fill in `config.env`.
3. Copy `secrets.env.example` to `secrets.env` and replace every `CHANGE_ME`.
   `SECURE_COOKIE_KEY` and `CRYPT_LOCAL_KEY` are 32 characters each:
   `openssl rand -hex 16` makes one. Keep a copy of `CRYPT_LOCAL_KEY`
   somewhere safe. Without it nobody can sign in.
4. Put your hostnames in `ingress.yml`, your address in `issuer.yml`, and the
   web app's callback address in `oauth_seed_clients.json`.
5. In `kustomization.yml`, set the image tag to the release you are deploying.
6. Check what will be applied, then apply it:

   ~~~sh
   kubectl kustomize k8s/overlays/generic | less
   kubectl --kubeconfig ~/.kube/<your-site>.yaml apply -k k8s/overlays/generic
   kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita get pods --watch
   ~~~

The migration job creates the schema on an empty database. Services that
start before it finishes restart until it has, which is expected.

auth-service creates the first super administrator from `SUPER_ADMIN_EMAIL`
and mails a link to set a password. The link is also in its log, which is the
way to it before mail works:

~~~sh
kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita logs deployment/auth-service | grep -i password
~~~

If you keep secrets in a tool such as Sealed Secrets or External Secrets,
drop the `secretGenerator` from `kustomization.yml` and have the tool create
a Secret called `anahita-secrets` with the same keys.

### Addresses behind a load balancer

auth-service reads a visitor's address from `X-Forwarded-For`, skipping
private addresses. That works when the ingress controller sees the visitor's
real address. Behind a cloud load balancer it often sees the balancer's
instead: turn on PROXY protocol, or `use-forwarded-headers`, in ingress-nginx
as your provider documents. The sign-in log showing `localhost`,
`development` for everybody is the sign that it is not set up.

On k3s, its built-in load balancer gives every connection the node's own
address unless told otherwise. Apply `k8s/k3s/traefik-config.yml` to the
cluster once, before the overlay:

~~~sh
kubectl --kubeconfig ~/.kube/<your-site>.yaml apply -f k8s/k3s/traefik-config.yml
~~~

It sets Traefik's Service to `externalTrafficPolicy: Local`, which keeps the
visitor's address. Traefik drops an `X-Forwarded-For` sent by a visitor, so
it cannot be forged. The EKS example's `k8s/eks/traefik.yml` does the same
([Deploying on EKS](deploying-eks.md#traefik-and-cert-manager)).

## Certificates between the services

The calls from the HTTP services to graph-grpc, file-grpc and mail-grpc use
mutual TLS, described under
[Internal calls](configuration.md#internal-calls). `k8s/base/grpc-tls.yml`
sets it up, and there is nothing to configure:

1. cert-manager creates an authority for this installation alone, a
   certificate for each gRPC service, one each for activitypub-service,
   atproto-service, moderation-service, message-service and
   translation-service, which also answer the other services' calls on
   port 8443
   ([Internal calls](configuration.md#internal-calls)), and one that every
   other caller presents.
2. Two more carry every request over TLS inside the cluster:
   `anahita-grpc-gateway`, the gateway's, and `anahita-grpc-ingress`, which
   the ingress controller presents to it. An Ingress names the gateway's
   port `https`; Traefik learns how to reach it from `k8s/components/traefik`,
   ingress-nginx from the annotations in `base/ingress.yml`, which name the
   `anahita` namespace. The gateway reaches message-service over TLS too
   ([Internal calls](configuration.md#internal-calls)).
3. Each is valid for 90 days and renewed 30 days before it ends. The services and the gateway
   pick up a renewed certificate within a minute or two, without a restart.
4. A pod waits to start until its certificate exists, which takes a few
   seconds on the first deployment.

To see them: `kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita get certificates`.

The certificates name the services as `base/config.env` dials them, such as
`graph-grpc-service`. If you change those addresses, change `dnsNames` in
`grpc-tls.yml` to match.

Any holder of a certificate from the authority may call any gRPC service.
There is no rule yet about which service may call which.

If a service mesh such as Linkerd already encrypts traffic between pods, set
`GRPC_TLS=off` in `config.env` and leave this to the mesh. The gateway is
then reached in plain HTTP too: name its port `http` in your Ingresses, and
take out the Traefik component's `ServersTransport` and its annotations
on the gateway's Service.

On a cluster of several machines, encrypt the network between them as a
whole, for what is not encrypted on its own: the `garage` component, whose
S3 API has no TLS. A
service mesh does it, or k3s's WireGuard backend
(`--flannel-backend=wireguard-native`). On one machine, as the recipes run,
that traffic never leaves it
([Post-quantum encryption](post-quantum.md#what-is-not-yet)).

The same authority gives the `mysql` component its certificate, so that the
services reach the database over TLS, and it refuses them in plain text
([TLS to MySQL](configuration.md#tls-to-mysql)); and the `rabbitmq` and
`valkey` components, which listen over TLS alone
([TLS to RabbitMQ](configuration.md#tls-to-rabbitmq),
[TLS to Valkey](configuration.md#tls-to-valkey)).

## Object storage

Uploads go to a bucket on any store that speaks the S3 API, set with the
`STORAGE_*` variables. The settings are described under
[Storage](configuration.md#storage).

| Store | `STORAGE_ENDPOINT` | `STORAGE_REGION` | `STORAGE_PATH_STYLE` | Checked |
| --- | --- | --- | --- | --- |
| AWS S3 | leave unset | e.g. `ca-central-1` | `false` | In use by the reference installation |
| Garage 2.1 | your Garage's S3 address | `garage`, or what `s3_region` says | `true` | Passes the storage test; the `garage` component, on k3d |
| MinIO | your MinIO's address | `us-east-1` unless configured | `true` | Not tested |
| OVHcloud | `https://s3.<region>.io.cloud.ovh.net` | e.g. `gra` | `false` | Not tested |
| Scaleway | `https://s3.<region>.scw.cloud` | e.g. `fr-par` | `false` | Not tested |
| Hetzner | `https://<location>.your-objectstorage.com` | e.g. `fsn1` | `false` | Not tested |

The rows marked not tested follow each provider's documentation. Before
relying on one, run the storage test against a bucket on it, as
[Tested stores](configuration.md#tested-stores) shows. It uploads, reads,
signs a link and deletes, in under a minute.

Where the provider sells no store, the `garage` component runs Garage in the
cluster, as the `k3s` overlay does. Its `garage-init` Job gives the node its
role, imports `STORAGE_ACCESS_KEY` and `STORAGE_SECRET_KEY`, makes
`STORAGE_BUCKET`, and lets `WEB_ORIGIN` `PUT` to it. Browsers fetch uploads
from it through signed links, so it has a public name of its own, `files.`,
set as `STORAGE_PUBLIC_ENDPOINT`. Its data is on one volume: back up the
server's disk.

Set `STORAGE_PUBLIC_ENDPOINT` when browsers reach the store at a different
address than the cluster does, which is the case for a store running inside
the cluster.

To move existing files from one store to another, copy the bucket with
[rclone](https://rclone.org/): `rclone sync old:bucket new:bucket`. The paths
inside the bucket stay the same, so nothing in the database changes.

### What is in the bucket

The bucket is private. Nothing in it is read except through an address the
file service signs for a few minutes.

Everything is under `assets/v1/`, in a folder named for the service that
looks after it.

| Folder | What | Written by |
| --- | --- | --- |
| `assets/v1/identity-image-service/avatars/` and `…/covers/` | Avatars and covers | `identity-image-service` |
| `assets/v1/photo-service/` | The images of photo posts | `photo-service` |
| `assets/v1/video-service/videos/` | Each video's sizes and poster | `video-worker` |
| `assets/v1/video-service/uploads/` | Videos as they were uploaded, until the worker has made them. Never read by a viewer | Browsers, through signed addresses |
| `assets/v1/export-service/` | People's copies of their own data, kept a week | `import-export-worker` |
| `assets/v1/link-preview-service/` | The pictures of link cards | `link-preview-service` |

A file that no row names any more, a replaced avatar's old sizes or a
purged profile's photo whose removal failed, is removed by the nightly file
sweep, once `FILE_SWEEP` is `on`
([The file sweep](account-lifecycle.md#the-file-sweep)).

Two rules on the bucket itself are worth setting:

- **CORS**, letting the web app's address `PUT`, where videos are posted:
  see [Videos](videos.md#storage).
- **A lifecycle rule that aborts unfinished multipart uploads** after a few
  days, which catches any upload the video worker could not abort itself.

On AWS, every setting is in the next section.

### A bucket on AWS S3

In the S3 console, in the region the rest of the server runs in, choose
**Create bucket**:

| Field | Choose | Why |
| --- | --- | --- |
| Bucket type | General purpose | Directory buckets (S3 Express One Zone) keep files in one data centre, for speed |
| Namespace and name | Global, a name with no dots, e.g. `example-org` | AWS's addresses for a bucket, and their certificates, do not take dots. The account regional namespace works too: its names end in the account ID and region, and no other account can ever take them |
| Copy settings from an existing bucket | No | |
| Object Ownership | ACLs disabled (recommended) | Then set `STORAGE_SEND_ACL=false`: a bucket with ACLs disabled accepts uploads that carry no ACL, and AWS documents the `private` ACL anahita-services sends by default on AWS as refused |
| Block Public Access | All four on | The bucket is private; files are read only through addresses file-grpc-service signs for a few minutes |
| Bucket Versioning | Enable | A file deleted or overwritten by mistake can be brought back, for as long as the lifecycle rule below keeps it |
| Tags | Optional, e.g. `project` | The bucket's cost shows on its own on the bill |
| Default encryption | SSE-S3 | file-grpc-service asks for it on every upload (`STORAGE_SSE`) |
| Object Lock | Off | Deleting a post, and purging a profile, delete its files |

Then, on the bucket:

1. **Permissions → Cross-origin resource sharing (CORS):** `PUT` from the
   web app's address, as [Videos](videos.md#storage) shows. List both
   addresses if the app answers at `www.` and without it.
2. **Management → Create lifecycle rule**, one rule for everything:
   1. **Name** `tidy-up`; **scope** all objects in the bucket, with its
      acknowledgement ticked; **object size** empty.
   2. **Actions:** tick only *Permanently delete noncurrent versions of
      objects* and *Delete expired object delete markers or incomplete
      multipart uploads*. Nothing under Transition or *Expire current
      versions*, which would delete the live files.
   3. **Noncurrent versions:** `7` days after objects become noncurrent;
      newer versions to retain empty. A file deleted or replaced can be
      brought back for a week, then it is gone; without this, everything a
      purge deletes would stay in the bucket as old versions. A week is
      enough to catch a mistake: a deleted account waits its 30 days
      before its purge, with its files in place, so the days here only
      begin after that. More days are the operator's choice.
   4. **Delete expired object delete markers** ticked; **delete incomplete
      multipart uploads** ticked, after `7` days.

No other rule is needed: the export worker deletes each archive itself after
`EXPORT_KEEP_DAYS`. No keys are needed on AWS either: see
[On AWS](#on-aws) for the role. Before the first deployment, run the storage
test against the new bucket ([Tested stores](configuration.md#tested-stores)).

### Moving a bucket to the v1 layout

Pictures are under `assets/v1/`. A bucket from before the first release has
them somewhere else, and `scripts/s3-migration` moves them:

| The bucket has | From | Run with |
| --- | --- | --- |
| `assets/public/n<id>/com_…/` | The PHP application, "v0". The file half of an upgrade from it; the database half is `migration-job/legacy/upgrade.sql` | `-from v0` |
| `assets/v2/`, with `avatar-service` and `cover-service` folders | This platform while it was being built | `-from v2` |

From `scripts/s3-migration`, with the same `STORAGE_*` settings the file
service has, or `AWS_PROFILE` for a profile on AWS:

~~~sh
# 1. What would be copied. Changes nothing.
STORAGE_BUCKET=my-bucket STORAGE_REGION=ca-central-1 go run . -from v2

# 2. Copy. The old files stay.
STORAGE_BUCKET=my-bucket STORAGE_REGION=ca-central-1 go run . -from v2 -apply

# 3. Deploy the services, and look at the server: avatars, covers, photos.

# 4. Remove the old files.
STORAGE_BUCKET=my-bucket STORAGE_REGION=ca-central-1 go run . -from v2 -apply -delete-old
~~~

**Copy before deploying.** Services that read the v1 layout find no
pictures in a bucket that has not been copied. Until step 4 both layouts
are in the bucket, so going back means deploying the services from before.

The store copies the files itself, two dozen at a time: tens of thousands
take minutes, and nothing is downloaded. Each step can be run again. An old
file is deleted only when its copy is in place and the same size, and a
file the script does not recognise is left and listed.

The script's own [README](../scripts/s3-migration/README.md) has every
option.

## Database, Valkey and RabbitMQ

The `generic` overlay runs all three inside the cluster, from
`k8s/components`, each with one replica and a volume from the default
StorageClass. That is enough for a small server. **Nothing in `generic`
backs them up.** The `mysql-backup` component, which the `k3s` overlay has,
dumps the database at 03:30 UTC to `backups/mysql/` in the server's bucket and
keeps the newest 14; add it to `components:` in any overlay that runs the
`mysql` component. To take one now:

~~~sh
kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita create job --from=cronjob/mysql-backup mysql-backup-now
~~~

A dump is restored into an empty database with
`gunzip -c <dump>.sql.gz | mysql <database>`. Try one before a server opens:
nothing else proves a backup.

To use a managed service instead, remove its line from `components:` in
`kustomization.yml` and point the settings at it:

| Service | In `config.env` | In `secrets.env` |
| --- | --- | --- |
| MySQL 8 or later | `MYSQL_HOST`, `MYSQL_TLS_CA` | `DSN`, `MYSQL_USER`, `MYSQL_PASSWORD` |
| Valkey, or Redis | `VALKEY_ADDR`; `VALKEY_TLS=false` for one without TLS, `VALKEY_TLS_CA` for one with a private certificate | `VALKEY_PASSWORD` |
| RabbitMQ 4 | `AMQP_TLS_CA=/etc/ssl/certs/ca-certificates.crt`, the public authorities, for a broker with a public certificate | `AMQP_ADDR`, beginning `amqps://` |

**From Redis to Valkey** (roadmap row 165). Until Valkey took its place,
the component was `redis` and the settings `REDIS_*`. The old names are read
for one release, so nothing breaks on the way, but the new component starts
empty: everybody signs in once. Rename `REDIS_PASSWORD` to `VALKEY_PASSWORD`
in `secrets.env` (and `REDIS_ADDR` to `VALKEY_ADDR` where it is set), apply,
then remove what `kubectl apply` leaves behind:

~~~sh
kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita delete statefulset/redis service/redis pvc/data-redis-0
~~~

**A MySQL of your own is reached over TLS.** Put its authority in an
`anahita-mysql-ca` ConfigMap, as the `aws` overlay does from RDS's bundle,
and set `MYSQL_TLS_CA=/run/secrets/mysql-ca/ca.crt`; have the server refuse
plain text (`require_secure_transport`). `MYSQL_TLS=off` only for one that
has no TLS ([TLS to MySQL](configuration.md#tls-to-mysql)).

The database account needs every right on its own database, including
creating and dropping stored procedures, which the upgrade from the PHP
application uses.

To put a volume on a StorageClass other than the default, add a patch to the
overlay:

~~~yaml
patches:
  - target:
      kind: StatefulSet
      name: mysql
    patch: |-
      - op: add
        path: /spec/volumeClaimTemplates/0/spec/storageClassName
        value: fast-ssd
~~~

### MySQL's own settings

The `mysql` component starts MySQL with three settings the services need. A
MySQL of your own, RDS included, needs them too, in its configuration or
its parameter group:

| Setting | Why |
| --- | --- |
| `group_concat_max_len=64000` | Lists gathered in one column (a post's photos, a reason's profiles) are cut at 1,024 bytes otherwise |
| `optimizer_switch=index_merge_intersection=off` | MySQL would otherwise join the indexes of columns that are NULL on nearly every row, as `deleted_at`, `root_id` and `archived_at` are, and read the whole table where one index reads a few rows |
| `innodb_ft_enable_stopword=OFF` | The full-text index on handles cuts them into pieces of two letters. A table rebuilt with stopwords on leaves out every piece with "a" or "i" in it, and search then finds the wrong profiles |

The second was found on banu.io on 2026-12-13, with the slow query log on:
no query got slower without index merge intersection, and the
slow ones together took less than half the time (1.76 s to 0.77 s); a
profile's feed was twice as fast, and the count Explore asks for went from
0.82 s to 6 ms. To look for slow queries on a server of your own, turn the
log on for a day, then off again; it needs MySQL's root account, and lasts
until MySQL restarts:

~~~sh
kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita exec mysql-0 -- sh -c \
  'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e "SET GLOBAL slow_query_log=ON; SET GLOBAL long_query_time=0.1; SET GLOBAL log_queries_not_using_indexes=ON; SET GLOBAL log_throttle_queries_not_using_indexes=60;"'
kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita exec mysql-0 -- cat /var/lib/mysql/mysql-0-slow.log
~~~

`EXPLAIN ANALYZE` on a query from the log says which indexes it read and
how many rows.

A profile's feed says how long each of its steps took, in a
`Server-Timing` header that a browser's network panel and `curl -i` show:
reading the profile (`actor`), reading the
page (`browse`), the posts it quotes (`quotes`), signing its pictures
(`presign`), what the viewer may do with each post (`flags`), and making
the answer (`map`). One that took 0.2 s or longer logs the same, as
`slow actor feed`:

~~~sh
kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita logs deployment/feed-service | grep 'slow actor feed'
~~~

A hashtag's or a location's posts do the same, logged by hashtag-service
or location-service as `slow tagged posts`: reading the tag (`tag`),
counting its posts and reading the page (`browse`), signing the posts'
pictures (`presign`), finding each photo post's images (`photos`),
signing those (`photosign`), and making the answer (`map`).

## On AWS

[Deploying on EKS](deploying-eks.md) is an example of the whole of it, from
an empty account: the cluster, the bucket, the database, Valkey and mail.
`k8s/overlays/aws` differs from `generic` in four ways:

1. **S3 without keys.** file-grpc-service runs as a service account tied to an
   IAM role (`service-accounts.yml`). Put your role's ARN there. The role needs
   `s3:GetObject`, `s3:PutObject` and `s3:DeleteObject` on the bucket's
   objects, and `s3:ListBucket` on the bucket.
2. **RDS and ElastiCache** in place of the MySQL and Valkey components.
3. **SES** as the SMTP relay.
4. **Traefik** as the Ingress class, as on k3s. The example installs it
   behind a Network Load Balancer, with no Helm.

The key services are optional. To seal secrets and sign tokens with KMS, set
`CRYPT_BACKEND=kms`, `AWS_KMS_KEY_ID`, `OAUTH_SIGNER_BACKEND=kms` and
`OAUTH_KMS_KEY_ALIAS` in `config.env`, and give auth-service a service
account with a role that may use those keys, the same way.

This overlay has been checked to build. It has not been run on EKS, and
neither has the example.

## A firewall in front

A server that opens its sign-ups may be sent thousands of them in a day,
many by scripts. Anahita refuses throwaway addresses, limits each address
and network, and turns a flood into a queue
([When many come at once](registration.md#when-many-come-at-once)), but
every one of those requests still reaches auth-service. A firewall in front
turns most of them away before they do. It is yours to set up, at your
provider or on your machine, and Anahita does not need one: it is worth it
before a server is `open` or `approval` and talked about.

What to ask of it, whatever it is:

| Rule | Where | Why |
| --- | --- | --- |
| A limit for each address | `auth.<domain>/signup`, its form and what follows it (`/signup/confirm`) | A person loads the form a few times; a script, hundreds. Anahita's own limit counts accounts, three an hour; this one counts requests, and costs nothing to refuse |
| The provider's rules for bots and for addresses known for abuse | Every name | Lists kept by people who see far more traffic than one server |
| Nothing on `api.<domain>` and the federation paths that a server elsewhere would trip | `api.<domain>`, `/.well-known/`, `/ap/` | Other servers deliver posts in bursts, from few addresses; a limit made for people would refuse them |

Keep the visitor's address in front of Anahita too
([Addresses behind a load balancer](#addresses-behind-a-load-balancer)), or
its own limits count the firewall's address for everybody.

**On AWS:** AWS WAF, with a rate-based rule on the sign-up page, for
example 100 requests in 5 minutes from one address, scoped down to a URI
path that starts with `/signup` and the `auth.` host, and AWS's managed
rule groups for bots and for known bad addresses. WAF attaches to an
Application Load Balancer, not to the Network Load Balancer the
[EKS example](deploying-eks.md) puts in front of Traefik: put an Application
Load Balancer in front to use it. CloudFront takes WAF too, but its rules
are made in `us-east-1`. Neither has been tried with Anahita.

**On one machine,** as the recipes run, where the provider's firewall
(Hetzner's, OVHcloud's, a security group) only opens and closes ports:
Traefik, which is in front already, limits requests for each address with
its `RateLimit` middleware. Apply this once, with your domain:

~~~yaml
# A limit for each address on the sign-up pages: 10 a minute on each of
# the two paths below, in bursts of up to 10. Traefik sees the visitor's
# address (traefik-config.yml).
apiVersion: traefik.io/v1alpha1
kind: Middleware
metadata:
  name: signup-limit
  namespace: anahita
spec:
  rateLimit:
    average: 10
    period: 1m
    burst: 10
---
# The sign-up pages alone, through the limit, put before the anahita
# Ingress's "/" (router.priority).
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: signup-limit
  namespace: anahita
  annotations:
    traefik.ingress.kubernetes.io/router.middlewares: anahita-signup-limit@kubernetescrd
    traefik.ingress.kubernetes.io/router.priority: "1000"
spec:
  ingressClassName: traefik
  tls:
    - hosts:
        - auth.example.org
      secretName: anahita-tls
  rules:
    - host: auth.example.org
      http:
        paths:
          - path: /signup
            pathType: Exact
            backend:
              service:
                name: gateway
                port:
                  name: https
          - path: /signup/confirm
            pathType: Prefix
            backend:
              service:
                name: gateway
                port:
                  name: https
~~~

`/signup` exactly, and `/signup/confirm` with what is under it: not
`/signup` as a `Prefix`, which Traefik reads as any path that begins so,
`/signup-requests` too, which administrators use. Traefik ranks routes by
the length of their rule, and `Path(/signup)` is as long as
`PathPrefix(/)`: without the priority, either may win. Past the limit,
Traefik answers 429. Tried on k3s with Traefik 3.6.

## Joining the fediverse

Being found and followed from the fediverse is its own piece of
setting up, with names that cannot be changed afterwards. It has a page of
its own, in the order to do it: [Federation](federation.md#setting-it-up).
Reading Bluesky, and writing to it for people who connect their own
account, needs much less: see [Bluesky](federation.md#bluesky).

## Images

Each version of anahita-services is published to GitHub's container
registry, for amd64 and arm64 under one name, when it is tagged
(`.github/workflows/images.yml`). A tagged version is a **Birth** release;
the main branch is always the **Embryo**, and is not published as images:
[Releases](releases.md).

~~~
ghcr.io/anahitasocial/<image>:<version>
~~~

`<image>` is the name of its file in `dockerfiles/`, except `nginx`, which
is published as `gateway`. Each also has `latest`, the newest Birth release, for
trying Anahita out; a server names the version it runs, in the `images:` of
its overlay, so that it changes only when its operator changes it. The tags
ending in `-amd64` and `-arm64` are the two halves the workflow joins, not
for use.

To publish a Birth release: `make release v1.0.0`.
Only the images that changed since the release before are built; the rest
are that release's images, tagged again ([What is rebuilt](releases.md#what-is-rebuilt)). The
workflow builds each architecture natively, on its own runner.

## Upgrading

~~~sh
kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita delete job migration-job --ignore-not-found
kubectl --kubeconfig ~/.kube/<your-site>.yaml apply -k k8s/overlays/generic
~~~

A finished Job cannot be changed, which is why the old one is deleted first.
The new one applies whatever migrations have not run. Changing `config.env`
or `secrets.env` and applying again restarts the services that read them.

## Running more than one copy of a service

Every Deployment starts with one replica. The services that only answer
requests can be given more:

export, feed, identity-image, like, link-preview, location, photo, search,
socialgraph, syndication, text, translation, video, web-shell, the gateway, and the
three gRPC services, file-grpc, graph-grpc and mail-grpc.

graph-grpc-service runs two copies from the start, with a
PodDisruptionBudget that keeps one up while the other is upgraded or its
node drained: every other service asks it something on nearly every
request. A gRPC client keeps one connection open, so a gRPC service's
copies share the work only because its Service is headless
(`clusterIP: None`): the cluster's DNS answers with every copy's address,
and each client spreads its calls over all of them in turn (`round_robin`,
`anahita-libs/data/services/connections.go`). Each gRPC server closes a
connection after five minutes, gently, letting calls on it finish
(`anahita-libs/grpctls`, `ServerOptions`), so that a client asks the DNS
again and finds a copy started since.

More copies make a server faster only when its machine is busy. On one
machine they share the same cores; and a request that waits on a slow
query waits as long with ten copies as with one. Look first at
`kubectl top nodes` and at the slow queries ([MySQL's own
settings](#mysqls-own-settings)). MySQL itself runs as one copy: read
replicas on the same machine would share its cores and memory, every write
would still go to one of them, and a replica a moment behind would show
somebody a page without the post they had just made.

The three workers, import-export-worker, video-worker and syndication-worker, take their
jobs from a table one at a time, so any number of copies share the work
without doing it twice.

These listen for events on the bus, and each copy receives every event, so
two copies would do the work twice (two notifications, two emails, two
posts sent to another server). Keep them at one until the event bus has
durable queues:

abuse-report, activitypub, actor, atproto, auth, hashtag, notification,
recommendation.

An event is acknowledged as it arrives and is never delivered twice, even
when its handler fails part way: what a handler wrote or sent is never
written or sent again. Its error is logged, a panic in it is caught, and
when the bus closes the channel the service says so and stops, to be
started again (anahita-libs/event/consumer.go). An event published while a
service is down is not heard by it.

## Turning mail off

Every email the server sends is auth-service's, each about one thing that
happened to one person: a code, a reset, an invitation, a notice about an
account ([Notifications](notifications.md#no-email): notifications are
never emailed, and a test keeps it so). Each is handed to mail-grpc-service
once, with a minute to go; one that fails is logged and is not sent again,
so no batch is ever resent. With `SMTP_HOST` or `SMTP_PORT` unset,
mail-grpc-service refuses to start, and nothing is sent at all.

To stop every email at once, for a mail server misbehaving or anything
being sent that should not be, take mail-grpc-service down:

~~~sh
kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita scale deployment mail-grpc-service --replicas=0   # off
kubectl --kubeconfig ~/.kube/<your-site>.yaml -n anahita scale deployment mail-grpc-service --replicas=1   # on again
~~~

While it is off, auth-service is refused at once and sends nothing, and
nothing is kept to be sent later. Somebody asking for a sign-in code is not
told: the page answers as it always does, so that it never says whether
there is such an account, and the log says `login code: email failed`.
Applying the manifests again turns it back on, as they ask for one copy.

## Trying it on your own machine

The `local` overlay runs the whole stack on
[minikube](https://minikube.sigs.k8s.io/), over plain HTTP with `ENV=dev`. It
is for checking the manifests, not for daily work.

~~~sh
make k8s-start     # a cluster with the ingress controller and cert-manager
make k8s-build     # builds every image and loads it into the cluster
make k8s-deploy    # applies k8s/overlays/local
kubectl --context minikube -n anahita get pods
~~~

`make k8s-start` starts minikube with `--keep-context`, so `kubectl` keeps
talking to the cluster it was, and stops if that changed. The `make k8s-*`
targets always name the minikube cluster, so they cannot touch another
one.

Uploads go to the Garage that docker-compose runs, so `make up` first if you
want them to work. To reach the API, either forward a port:

~~~sh
kubectl --context minikube -n ingress-nginx port-forward service/ingress-nginx-controller 8080:80
curl http://localhost:8080/nodeinfo/2.1
~~~

or stop docker-compose, which uses port 80, and run `make k8s-tunnel` to
serve it at `http://localhost`. `make k8s-cleanup` deletes the cluster.

### With k3d

The `k3d` overlay runs the `k3s` overlay's components (Traefik, MySQL and
its backup, Valkey, RabbitMQ, Garage) on [k3d](https://k3d.io/), which is
k3s in Docker, with a mailpit that catches every message. It needs k3d and
nothing else from docker-compose, which can keep running.

~~~sh
make k3d-start     # the cluster, with traefik-config.yml and cert-manager
make k3d-build     # builds every image and imports it into the cluster
make k3d-deploy    # applies k8s/overlays/k3d
kubectl --kubeconfig ~/.config/k3d/kubeconfig-anahita.yaml -n anahita get pods
~~~

The cluster's kubeconfig is its own file, `~/.config/k3d/kubeconfig-anahita.yaml`:
`~/.kube/config` is never written, `kubectl`'s current context is left
alone, and every target names that file, so none can reach another cluster.

| Address | What is there |
| --- | --- |
| `http://api.localhost:8088` | The API |
| `http://auth.localhost:8088` | The sign-in and sign-up pages |
| `http://files.localhost:8088` | Garage, where signed links to uploads point |

Sign-up codes and every other message are in mailpit (the `mailpit`
component), which a server can also use before it opens, so that nobody is
mailed by mistake:
`kubectl --kubeconfig ~/.config/k3d/kubeconfig-anahita.yaml -n anahita port-forward deploy/mailpit 8025`,
then `http://localhost:8025`. `make k3d-cleanup` deletes the cluster and its
kubeconfig.

## One machine without Kubernetes

There is no production docker-compose file. The one in the repository is for
development: it publishes every service's port and uses development
passwords.
