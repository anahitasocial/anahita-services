# The federation lab

Trying federation on one machine: this installation and another server,
each at a name of its own, speaking to each other over https.

## Contents

1. [Why it is needed](#why-it-is-needed)
2. [What is in it](#what-is-in-it)
3. [Starting it](#starting-it)
4. [Opening it in a browser](#opening-it-in-a-browser)
5. [Somebody to talk to](#somebody-to-talk-to)
6. [Having GoToSocial look somebody up](#having-gotosocial-look-somebody-up)
7. [Turning the fediverse on and off for somebody](#turning-the-fediverse-on-and-off-for-somebody)
8. [Following somebody here from GoToSocial](#following-somebody-here-from-gotosocial)
9. [Following somebody on GoToSocial from here](#following-somebody-on-gotosocial-from-here)
10. [Posts, both ways](#posts-both-ways)
11. [Looking somebody on GoToSocial up from here](#looking-somebody-on-gotosocial-up-from-here)
12. [Asking as another server would](#asking-as-another-server-would)
13. [Somebody moving their account](#somebody-moving-their-account)
14. [Pixelfed and its groups](#pixelfed-and-its-groups)
15. [Lemmy and its communities](#lemmy-and-its-communities)
16. [Friendica and its groups](#friendica-and-its-groups)
17. [NodeBB and its categories](#nodebb-and-its-categories)
18. [Stopping and emptying it](#stopping-and-emptying-it)
19. [Real servers, from the lab](#real-servers-from-the-lab)
20. [What it is not](#what-it-is-not)
21. [Where the code is](#where-the-code-is)

## Why it is needed

Servers that federate find each other by name and speak only over https, and
a server keeps what it is told another is called. None of that can be tried
at `http://localhost`. The lab gives a development stack what a server on the
internet has: names, certificates, and other servers it did not write to
be understood by.

The names end in `.test`, which is set aside for this and can never be a
real server's. Nothing in the lab is reachable from outside your machine,
though it can reach out: see [Real servers, from the lab](#real-servers-from-the-lab).

## What is in it

| Name | What answers | Container |
| --- | --- | --- |
| `https://api.anahita.test` | This installation's API, as other servers reach it | the gateway, `nginx` |
| `https://anahita.test` | The web app's host, where a handle such as `ana@anahita.test` is looked up: the API's answer, given by the front door | `web-shell`, when it is running |
| `https://gts.test` | [GoToSocial](https://gotosocial.org), a small server that speaks ActivityPub as Mastodon does | `gotosocial` |
| `https://pixelfed.test` | [Pixelfed](https://pixelfed.org), with its groups, when started ([below](#pixelfed-and-its-groups)) | `pixelfed` |
| `https://lemmy.test` | [Lemmy](https://join-lemmy.org), with its communities, when started ([below](#lemmy-and-its-communities)) | `lemmy` |
| `https://friendica.test` | [Friendica](https://friendi.ca), with its groups, when started ([below](#friendica-and-its-groups)) | `friendica` |
| `https://nodebb.test` | [NodeBB](https://nodebb.org), a forum whose categories are groups, when started ([below](#nodebb-and-its-categories)) | `nodebb` |

While the lab is up, `activitypub-service` is this installation's part in
it: `make fedi_lab` starts it again as the server `anahita.test`, reached at
`https://api.anahita.test`, trusting the lab's authority and nothing else,
and allowed to fetch from the private addresses the lab's servers are at
(`ACTIVITYPUB_LAB=on`).
`make fedi_lab_down` puts it back as it was.

`fedi-lab-tls` is the front door: an nginx that holds the certificate and is
known on the Docker network by all these names, so each server reaches the
other by name, as two servers on the internet would. The certificate is
signed by an authority made for the lab (`scripts/fedi-lab-certs.sh`, in
`fedi-lab/certs/`, which Git ignores). GoToSocial is told to trust that
authority, and to fetch from the lab's private addresses, which it would
otherwise refuse as any careful server does.

When a name is added to the lab, `make fedi_lab` makes the authority again
with the certificate. Start each of the lab's servers again, so that it
trusts the new one, and trust it again in the browser.

## Starting it

With the stack running (`make up`):

~~~sh
make fedi_lab
~~~

It is not started by `make up`, and takes port 443 on your machine while it
runs. If something else holds that port, give it another, as
`FEDI_LAB_PORT=8443 make fedi_lab`: a browser needs the port, and the
servers, which speak over Docker's network, do not.

A development database built again gives this installation a new key, and
GoToSocial keeps the old one, so it refuses what is signed here with
`authentication NOT PASSED`. `make fedi_lab_reset` empties it.

## Opening it in a browser

Add the names to `/etc/hosts`:

~~~
127.0.0.1 anahita.test api.anahita.test gts.test pixelfed.test lemmy.test friendica.test nodebb.test
~~~

and, to be spared the warnings, trust `fedi-lab/certs/ca.crt` in your
browser or keychain. It signs nothing but the lab; remove it when you are
done with the lab.

## Somebody to talk to

GoToSocial starts with nobody on it. Make somebody:

~~~sh
docker compose --profile fedi-lab exec gotosocial \
  /gotosocial/gotosocial admin account create \
  --username alice --email alice@gts.test --password '<a long password>'
~~~

She is then `@alice@gts.test`, and can sign in at `https://gts.test` with
any Mastodon-compatible client.

## Having GoToSocial look somebody up

The real test of whether this installation is understood: ask the other
server to find somebody here by their handle. `fedi-lab/gts-token.sh` signs
a GoToSocial account in and prints a token of theirs:

~~~sh
run() { docker run --rm --network anahita-services_anahita-network \
  -v "$PWD/fedi-lab:/lab:ro" "$@"; }

TOKEN=$(run --entrypoint sh curlimages/curl /lab/gts-token.sh alice@gts.test '<her password>')

run curlimages/curl -s --cacert /lab/certs/ca.crt -H "Authorization: Bearer $TOKEN" \
  "https://gts.test/api/v2/search?q=@ana@anahita.test&resolve=true&type=accounts"
~~~

GoToSocial then asks `anahita.test` who that is, is sent on to the API,
fetches the person's description and their pictures, and answers with the
account as it understood it. Somebody who has not turned federation on is
not found. Until the web app has the switch, it is turned on for a person
with `PUT /activitypub/settings` ([Federation](federation.md#the-api)).

## Turning the fediverse on and off for somebody

Nobody is signed in when the lab is driven from a terminal, so the switch
in a person's settings has commands that do the same:

~~~sh
docker compose exec activitypub-service /app/app-binary lab-join <username here>
docker compose exec activitypub-service /app/app-binary lab-leave <username here>
~~~

**Leaving cannot be tried twice against the same GoToSocial.** It is told
the person is deleted, marks them suspended, and does not take them back
when they join again: which is what leaving means, and was found out here.
`make fedi_lab_reset` empties it; make its accounts again afterwards.

## Following somebody here from GoToSocial

With a token for alice and the id GoToSocial gave the person here when it
looked them up (the `id` in the search's answer):

~~~sh
G() { run curlimages/curl -s --cacert /lab/certs/ca.crt -H "Authorization: Bearer $TOKEN" "$@"; }

G -X POST "https://gts.test/api/v1/accounts/<id>/follow"            # "requested": true
G "https://gts.test/api/v1/accounts/relationships?id[]=<id>"        # a few seconds on: "following": true
G -X POST "https://gts.test/api/v1/accounts/<id>/unfollow"
~~~

Between the first and the second, GoToSocial sent a signed `Follow` to the
inbox, this installation checked it, made the follow, and sent back a
signed `Accept`, which GoToSocial checked in its turn. If it stays
"requested", the reason is in `docker compose logs activitypub-service`
(a message refused) or in `activitypub_deliveries` (an answer not taken).

## Following somebody on GoToSocial from here

Until the web app can show somebody from another server, the lab has a
command that does what pressing Follow would. It is refused unless
`ACTIVITYPUB_LAB` is on.

~~~sh
docker compose exec activitypub-service /app/app-binary lab-follow <username here> alice@gts.test

G "https://gts.test/api/v1/follow_requests"                         # she approves her followers: the request is waiting
G -X POST "https://gts.test/api/v1/follow_requests/<id>/authorize"  # she says yes

docker compose exec activitypub-service /app/app-binary lab-unfollow <username here> alice@gts.test
~~~

The person here has to be on the fediverse. After her yes,
`activitypub_follows` has the follow as `accepted`; after the unfollow it
is gone, and GoToSocial no longer lists them among her followers.

## Posts, both ways

With alice following somebody here, and somebody here following alice:

~~~sh
# From here to there.
docker compose exec activitypub-service /app/app-binary lab-post <username here> "Hello **fediverse** #anahita"
G "https://gts.test/api/v1/timelines/home?limit=5"                 # it is in her timeline
docker compose exec activitypub-service /app/app-binary lab-unpost <the note's number>
                                                                    # and gone from it

# From there to here.
G -X POST "https://gts.test/api/v1/statuses" --data-urlencode "status=Bonjour" -d visibility=public
G -X DELETE "https://gts.test/api/v1/statuses/<id>"
~~~

What arrived is a note in the development database whose `uri` begins
`https://gts.test/`. A note posted from the web app, by somebody who is on
the fediverse, goes out the same way while the lab is up: `lab-post` is
only for when nobody is signed in.

## Looking somebody on GoToSocial up from here

The other direction, and the test that what this installation signs is
accepted: GoToSocial answers for nobody without a signature it can check.

~~~sh
docker compose exec activitypub-service /app/app-binary lookup @alice@gts.test
~~~

It prints who was found, and keeps her as a person of another server in the
development database.

## Asking as another server would

From inside the network, trusting only the lab's authority:

~~~sh
docker run --rm --network anahita-services_anahita-network \
  -v "$PWD/fedi-lab/certs:/certs:ro" curlimages/curl -s --cacert /certs/ca.crt \
  "https://gts.test/.well-known/webfinger?resource=acct:alice@gts.test"

docker run --rm --network anahita-services_anahita-network \
  -v "$PWD/fedi-lab/certs:/certs:ro" curlimages/curl -s --cacert /certs/ca.crt \
  https://api.anahita.test/nodeinfo/2.1
~~~

A service of ours that is to speak to the lab has to trust the same
authority: mount `./fedi-lab/certs` into it and set `SSL_CERT_FILE` to the
`ca.crt` there, as the `gotosocial` entry in `docker-compose.yml` does.

## Somebody moving their account

What a person here who follows somebody on GoToSocial sees when that
somebody moves ([Federation](federation.md#somebody-who-moved)). With two
accounts there, `naomi` followed from here (as above) and `nagata`, each
with a token:

~~~sh
# nagata names naomi as another of her own. Sent as JSON: GoToSocial
# keeps nothing of the same sent as a form.
G -X POST "https://gts.test/api/v1/accounts/alias" -H "Content-Type: application/json" \
  -d '{"also_known_as_uris":["https://gts.test/users/naomi"]}'

# naomi moves, with her password.
G -X POST "https://gts.test/api/v1/accounts/move" \
  -F "password=<her password>" -F "moved_to_uri=https://gts.test/users/nagata"
~~~

The first as nagata, the second as naomi. GoToSocial sends a `Move` to
every server that follows naomi; here, whoever followed her follows nagata
and is told, and the log says `moving: naomi@gts.test to nagata@gts.test`
with what was carried over. GoToSocial says nagata is not aliased for a
while after the alias is set, and an account moves only once.

The other ways round, with a person here on the fediverse
([Moving one's own account](federation.md#moving-ones-own-account)): in
Settings › Federated they name `naomi@gts.test` under Moving here, and
naomi moves to `https://api.anahita.test/ap/users/<their uuid>`; or nagata
names that address as an alias, and they move to `nagata@gts.test` under
Moving away. GoToSocial moves nobody to an account that says it moved, and
allows no second move within seven days of the last, so coming back cannot
be tried in the same week.

## Pixelfed and its groups

Pixelfed's groups follow FEP-1b12, as Lemmy's communities do, and are what
groups here are tried against (roadmap row 73). Pixelfed has no image of its
groups to pull, so build one from its repository, with its own `Dockerfile`,
and name it:

~~~sh
git clone https://github.com/pixelfed/pixelfed && cd pixelfed
git checkout <the branch with the groups>
docker build -t pixelfed-lab .
cd - && make fedi_lab_pixelfed
~~~

`PIXELFED_LAB_IMAGE` names another image. `make fedi_lab_pixelfed` starts the
lab, then Pixelfed, its queue worker (Horizon), its MySQL and its Redis,
with an application key made once in `fedi-lab/certs/pixelfed.env`. It is
told to trust the lab's authority, to fetch from the lab's private addresses
(`AP_ALLOWED_PRIVATE_ADDRESSES`), to turn groups on, and to allow personal
access tokens (`OAUTH_PAT_ENABLED`), so it can be driven from a script.

1. **Somebody on it:** `docker compose exec pixelfed php artisan user:create`.
2. **A token,** under Settings › Applications at `https://pixelfed.test`.
   Its keys are made again when it starts again, and the tokens with them.
3. **Its group API** is `/api/v1.2/groups`: `search?q=@name@anahita.test`
   finds a group here, `{id}/join` follows it, `{id}/posts` posts in it,
   `DELETE {id}/posts/{post}` removes a post as its admin.
4. **It remembers a failed lookup for an hour.**
   `docker compose exec pixelfed php artisan cache:clear` forgets it.
5. **Its own user 1** is refused a token by Passport, the library its
   tokens come from; use a second account for scripts.

## Lemmy and its communities

Lemmy's communities are most of the groups on the fediverse. The lab runs
the version real servers run, `0.19.21` (`LEMMY_LAB_VERSION` names
another), its server alone: no web app and no pictures, driven through its
API.

~~~sh
make fedi_lab_lemmy
~~~

It starts the lab, then Lemmy and its Postgres. Its settings are in
`fedi-lab/lemmy.hjson`: its admin is `holden`, with the password there, which
is the lab's alone. It is told to trust the lab's authority
(`SSL_CERT_FILE`) and to fetch from the lab's private addresses
(`DANGER_FEDERATION_ALLOW_LOCAL_IP`). `LEMMY_LAB_LOG` says more in its log,
as `warn,lemmy_apub=debug`.

1. **Signing in:** `POST https://lemmy.test/api/v3/user/login` with
   `username_or_email` and `password` gives a token, sent as
   `Authorization: Bearer`.
2. **Somebody else on it:** open sign-ups with `PUT /api/v3/site`
   (`registration_mode` `Open`), then `POST /api/v3/user/register`.
3. **Its community API:** `POST /community` makes one,
   `GET /resolve_object?q=!name@anahita.test` finds a group here,
   `POST /community/follow` follows it, `POST /post` and `POST /comment`
   post, `POST /post/remove` removes as a moderator, `POST /post/delete`
   as the author.
4. **It sends to a server it has just met only after a minute:** what was
   posted before then does not go.
5. **It answers 400 for anything it will not take,** and logs why. Its own
   post or comment repeated back by a group here is one: it has it already.
6. **It lets a few sign-ins through in an hour:** keep the token, and use
   it again. Past that, `/user/login` answers 400, `rate_limit_error`.
7. **A removal and its reason are in its database:** `docker compose
   --profile fedi-lab-lemmy exec lemmy-db psql -U lemmy lemmy -c "select
   post_id, reason from mod_remove_post"`. A removal by a group here is
   taken only from an admin who is on the fediverse (`lab-join`), and
   carries the reason "Removed by the group's admins".

## Friendica and its groups

A group on Friendica is a profile of its own, of the group kind, that
repeats what is posted to it. The lab runs the version real servers run,
`2026.05` (`FRIENDICA_LAB_VERSION` names another), with its cron, which
sends what it posts.

~~~sh
make fedi_lab_friendica
~~~

It starts the lab, then Friendica, its cron and its MariaDB. It trusts the
lab's authority alone, and is told not to check that a server's name
resolves to a public address (`FRIENDICA_NO_VALIDATION`), which none in the
lab does.

1. **Somebody on it:** `bin/console.php user add <name> <nick> <email> en`,
   then `user password <nick> <password>`, run as `www-data` in
   `/var/www/html` in the `friendica` container. A group is somebody made the
   same way and turned into a group under its settings' Account type.
2. **Its API is Mastodon's,** with Basic authentication:
   `GET /api/v1/accounts/search?q=name@anahita.test&resolve=true` finds a
   group here, `POST /api/v1/accounts/<id>/follow` follows it, and
   `POST /api/v1/statuses` posts, replies with `in_reply_to_id`, and posts in
   a group when the text begins with `!name@server`.
3. **Its system account signs what it fetches,** and a new installation may
   have none that works: user 0 with an empty nickname, and a contact named
   `relay` at `https://friendica.test/friendica` with no key. Friendica then
   signs nothing and refuses every signature. In its database, set the
   nickname of user 0 to `friendica`, delete that contact and its
   `account-user` row, then have Friendica make the account again
   (`User::getSystemAccount()`).
4. **It is slow:** its cron runs every minute, and a step from it takes up
   to five minutes to arrive.
5. **What it says of a group's posts:** a group takes back its repeat
   (`Undo{Announce}`) when the author deletes the post, whose `Delete` goes
   to the group alone, and when a moderator removes it.
6. **Events:** `POST /api/friendica/event_create` (`name`, `desc`,
   `start_time`, `end_time`, `place`, `publish=1`; with `id` to change one)
   makes an event that goes to its maker's followers, and
   `POST /api/friendica/activity/attendyes` (`attendmaybe`, `attendno`),
   with the `id` of the event's post, answers one, from there or from here.
   An event from here is put in the calendar of whoever follows its host.
7. **`event_delete` sends nothing:** it takes away the event but leaves its
   post, which can then no longer be deleted, so an event deleted that way
   stays on other servers.

## NodeBB and its categories

A category on NodeBB is a group, and a topic in it a post in that group.
The lab runs the version real servers run, `4.16.9` (`NODEBB_LAB_VERSION`
names another), with its Redis.

~~~sh
make fedi_lab_nodebb
~~~

It starts the lab, then NodeBB and its Redis; its first start installs it,
with `moss` as its admin and the password in `docker-compose.yml`, which is
the lab's alone. It trusts the lab's authority beside the usual ones
(`NODE_EXTRA_CA_CERTS`).

NodeBB refuses to reach a private address, which every server in the lab is
at, and has no setting to allow one. So it reaches the front door on a
network of its own, `fedi-lab-public`, at an address it takes for a public
one, and the lab's names point there for it alone (`extra_hosts`).

1. **Its API** is `/api/v3`, with a token sent as `Authorization: Bearer`.
   A token for somebody is a hash in its Redis: `token:<token>` with their
   `uid`, and the token in the sorted sets `tokens:createtime` and
   `tokens:uid`. `POST /api/v3/users` makes somebody, as its admin.
2. **Its groups:** `POST /api/v3/categories` makes a category, found here by
   `!name@nodebb.test`. A group here is found there at
   `/api/category/<name>@api.anahita.test`, by the API's host (below), and
   followed with `PUT /api/v3/categories/<its address>/watch`, state
   `tracking`. `POST /api/v3/topics`, with the category as `cid`, posts in
   it, and `POST /api/v3/topics/<tid>` replies.
3. **What holds a newcomer back:** its post queue and the wait between
   their posts. `PUT /api/v3/admin/settings/postQueue`, `newbiePostDelay` and
   `postDelay`, each with `value` `0`, lift them.
4. **What it says of a group's posts:** a topic goes as an `Article`, with
   its title as `name`; a reply as a `Note`. Its admin's deletion of a
   topic goes as the topic's `Remove`, the post's `Delete` and the
   category taking back its repeat (`Undo{Announce}`). Its admin's deletion
   of a post from another server is not sent at all.
5. **What it does not take:** a group's repeat of its own post sent back to
   it (424), a group's removal of a post of its own people, whose request it
   leaves unanswered, and a group's `Block`, which it ignores.
6. **It names a group on a server whose handles are on another host by the
   host of its address** (`ceres-station-test@api.anahita.test`), as
   Pixelfed does; it does a person by their handle.

## Stopping and emptying it

~~~sh
make fedi_lab_down             # stop it; what GoToSocial holds is kept
make fedi_lab_reset            # stop it and empty GoToSocial
make fedi_lab_pixelfed_reset   # stop Pixelfed and empty it
make fedi_lab_lemmy_reset      # stop Lemmy and empty it
make fedi_lab_friendica_reset  # stop Friendica and empty it
make fedi_lab_nodebb_reset     # stop NodeBB and empty it
~~~

**Empty it whenever this installation's identity changes** (a fresh
database, different keys). A server remembers who it was told somebody is,
and will refuse the same name with a different key.

## Real servers, from the lab

The lab is not sealed off from the internet, and that is of use: a
containers's requests go out as anybody's do.

- **Reading works.** `lookup @somebody@mastodon.social`, or the same from
  the search page, finds a real person on a real server, with their
  picture. Mastodon answers for a public profile without being able to
  check who asks.
- **Writing does not, on purpose.** The lab calls itself `anahita.test`,
  a name no real server can look up, so nothing it sent could be checked
  there. `activitypub-service` therefore sends nothing from the lab to a
  server whose name does not end in `.test`, and a follow of somebody on a
  real server is undone as soon as it is made. Following and posting to
  real servers is for a server with a real name: see
  [Federation](federation.md#setting-it-up), step 8.

## What it is not

- **Not the internet.** Mastodon itself, Threads and the rest each behave a
  little differently. Before a release, federation is tried against real
  servers through a tunnel to a throwaway name of its own, never one that
  will later be a real server's.
- **Not for Bluesky.** Bluesky needs no lab: reading it and writing to it
  for a connected account both work from a developer's machine.

## Where the code is

| What | Where |
| --- | --- |
| The profile, its two containers and its volume | `docker-compose.yml`, `fedi-lab` |
| Pixelfed's four containers and two volumes | `docker-compose.yml`, `fedi-lab-pixelfed` |
| Lemmy's two containers, its volume and its settings | `docker-compose.yml`, `fedi-lab-lemmy`; `fedi-lab/lemmy.hjson` |
| Friendica's three containers and two volumes | `docker-compose.yml`, `fedi-lab-friendica` |
| NodeBB's two containers, its three volumes and its network | `docker-compose.yml`, `fedi-lab-nodebb`; `fedi-lab-public` |
| The front door | `fedi-lab/nginx.conf` |
| The certificates | `scripts/fedi-lab-certs.sh` → `fedi-lab/certs/` |
| A token for a GoToSocial account | `fedi-lab/gts-token.sh` |
| `fedi_lab`, `fedi_lab_down`, `fedi_lab_reset`, `fedi_lab_pixelfed`, `fedi_lab_pixelfed_reset`, `fedi_lab_lemmy`, `fedi_lab_lemmy_reset`, `fedi_lab_friendica`, `fedi_lab_friendica_reset`, `fedi_lab_nodebb`, `fedi_lab_nodebb_reset` | `Makefile` |
