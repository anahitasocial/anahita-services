# Anahita Recipes: a server ready to run, for each purpose

*Roadmap row 30 (item 40). Planned 2026-10-11 by kind of organisation;
**planned again 2026-11-07 by purpose, at the user's word,** after banu.io had
run on one low-cost server for a fortnight. See the
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order.*

## Contents

1. [Why](#why)
2. [Decisions](#decisions)
3. [The recipes](#the-recipes)
4. [What a server is made of](#what-a-server-is-made-of)
5. [What recipes will show is missing](#what-recipes-will-show-is-missing)
6. [Kept true](#kept-true)
7. [Phases](#phases)
8. [Documentation](#documentation)
9. [Status](#status)

## Why

The hardest part of running Anahita is not Anahita: it is Kubernetes and
the knowledge of running servers around it. Somebody who wants a server for
their newsroom or their street should not have to learn either. banu.io
shows what it takes when that knowledge is written down once: one low-cost
machine with k3s, an overlay of a dozen files, and a Makefile in which every
task is one word (`make apply`, `make web`, `make status`, `make logs`).

A recipe is that, ready to copy, for one purpose: the configuration chosen
and explained, the Makefile, and the steps from an empty machine to a server
people use. The microservices are then an advantage, not a burden: what a
server does not need is not run, and what it needs more of is given more.

(The user, 2026-11-07: "The biggest challenge for setting up Anahita is the
knowledge of devops and k8s. If we make it really simple for them with
prewritten config and make files, then they can really benefit from the
microservices architecture.")

## Decisions

1. **Recipes by purpose,** not by kind of organisation (the user,
   2026-11-07). Whether a server is open or for its members only, as a university
   department or a company needs, is one choice inside any recipe.
2. **Their own repository, `anahita-recipes`,** on anahitasocial, public
   (settled 2026-10-26). **Each recipe a directory that stands alone**
   (the user, 2026-11-08): copied out on its own, it is a whole server, with
   its README, Makefile, `k8s/`, `deploy/` and `web/`, laid out the same in
   every one so that a reader knows where to look. What the recipes share is
   copied into each, and a check says when the copies differ. This replaced
   a shared `site/` with each recipe a Kustomize component added to it.
   **Named for a place or a practice** (the user, 2026-11-08), **in
   French** from 2026-11-16 (the user: "the French have the best recipes",
   and Canada speaks it beside English; the descriptions stay in English):
   `classique`, `cafe` (café), `journal`, `galerie`, `videotheque`
   (vidéothèque), `rendez-vous`, `forum`, `quartier`, and `php-migration`
   for the move from Anahita PHP, always last. They were `commons`,
   `coffeehouse`, `journal`, `gallery`, `theatre`, `gathering`, `forum` and
   `neighbourhood`. Folders drop the accents; the READMEs and anahita.io's
   cards keep them. Words that collide with nothing in the code; `stream`,
   `channel` and `bridge` were left for that reason.
3. **One machine first.** The path a recipe documents is banu.io's: one
   machine, k3s, its own MySQL, Redis and RabbitMQ, a bucket for files. A
   larger server's path (EKS, managed databases) is in anahita-services'
   `deploying.md`, as now.
4. **A recipe is a start, not a lock.** Once copied, its `config.env` is
   the server's own; whatever the operator sets wins.
5. **A recipe invents no setting.** It chooses among the ones there are, and
   leaves out the services it does not need, with the line to put one back
   in its README (the user, 2026-10-26). What a purpose needs that no setting
   gives is written down as a gap, to plan on its own.
6. **Not all at once.** The first three first; the others when the web app
   can show a server's purpose (row 139) and their gaps are weighed.
7. **Built on what is there** (found 2026-11-07, before starting):
   anahita-services' `k8s/overlays/k3s` (everything on one machine, Garage
   among it, with commented `config.env` and `secrets.env.example`) and
   banu.io's Makefile, web build and web-shell patch. `docs/deploying-k3s.md`,
   which the k3s overlay names, was never written (row 93's manual): the
   README of each recipe is that path, and the services' docs point to it.
8. **Reaching the machine: `make tunnel` over SSH** (the user, 2026-11-07),
   `ssh -L 16443:127.0.0.1:6443`, so that Kubernetes' port is never open to
   the internet, at any provider. banu.io's tunnel, through AWS's SSM, is
   AWS's alone.
9. **Files in Garage on the same machine** (the user, 2026-11-07): no cloud
   account needed; the README says how to use a provider's S3 store instead.
10. **The web app built by the operator for now** (the user, 2026-11-07):
    `make web`, with Node and yarn, as for banu.io. The first follow-up:
    anahita-web reads its server's address when it starts, not when it is
    built, so that one ready-made build each release serves every server and a
    recipe needs no Node (about a session, in anahita-web).
11. **Three providers written first** (the user, 2026-11-08): AWS in
    `ca-central-1`, which banu.io has proven; OVHcloud in Beauharnois,
    Quebec, which Gander Social runs on; and Hetzner in Europe. OVHcloud and
    Hetzner are widely used by Mastodon servers but untried with Anahita,
    and the docs say so and ask for reports. Other providers in Canada and
    Europe that should work are listed as untried candidates, ThinkOn among
    them for an organisation that needs a Canadian company
    ([providers.md](https://github.com/anahitasocial/anahita-recipes/blob/main/docs/providers.md)).
12. **Purpose first, organisations after** (the user, 2026-11-08): what a
    server does is a purpose recipe; who it is for, a recipe for an
    organisation built on one, in 2027 (phase 6). Organisations need
    configurations, privacy and a web app of their own that anahita-web
    cannot give yet.

## The recipes

| Recipe | What it runs and puts first | Gaps it shows | When |
| --- | --- | --- | --- |
| **classique** | Everything: notes, photos, video, articles, groups, events, federation on both networks. What `generic` is now | | First |
| **cafe** | People and their notes alone (the user, 2026-11-09), and their photos from 2026-11-15 (the user: photo sharing is part of microblogging): groups, events, websites, articles and topics off; no videos, GIFs or sound, so neither `video-service` nor `video-worker` runs | Needed row 139's first part, built 2026-11-09 ([What a server offers](../instance-features.md)) | Written 2026-11-09 |
| **journal** | Articles first: a home of article cards with their covers, notes beside them | RSS feeds; newsletters by email | Written 2026-11-09 with what is built, its home page and these gaps to come |
| **galerie** | People and their photos, and the replies under them (the user, 2026-11-14; replies alone, without notes, from v1.2.8, 2026-11-15): notes, articles, topics, groups, events and websites off; no videos, GIFs or sound | A grid of photos as its home | Written 2026-11-14 with what is built, its home page to come |
| **videotheque** | Video first: a grid of thumbnails, larger uploads, the video worker given more; replies under videos, and no notes, from v1.2.8 (the user, 2026-11-15); no photo posts, so photo-service is not run | Adaptive streaming (HLS); captions came in v1.18.4, playlists with the web app's row 245 | Written 2026-11-09 with what is built, its home page and these gaps to come |
| **rendez-vous** | What is on, first; groups as the organisers | A calendar to subscribe to (iCal). No tickets: nothing is sold | Written 2026-11-09 with what is built, its home page and these gaps to come |
| **forum** | People and groups; topics, and the replies under them (the user, 2026-11-15): groups as boards, made by anybody signed in (`GROUPS_FROM`, from 2026-11-16); notes, articles, photo posts, events and websites off; no videos, GIFs or sound; neither photo-service nor video-service runs | The topics, latest reply first, as its home | Written 2026-11-15 on v1.2.9, its home page to come |
| **quartier** | People, channels and events; notes, photos and videos (the user, 2026-11-16): a channel for each of its local shops, businesses and facilities, the café, the clinic, the library, the park, each posting its news and hosting its events, and reading its website's feed; neighbourhoods follow each other over federation. Groups, articles, topics and sound off; everything runs | A directory of channels by kind; opening hours in a channel's About card: each when a neighbourhood asks | Written 2026-11-16 on v1.3.6 |
| **revue** | Research papers first, for an academic department: papers with their data, the citations between them, venues that review papers from other servers; channels, websites, videos, GIFs and sound off; GROBID, `paper-service`, `paper-worker` and `review-service` run ([revue.md](revue.md)) | Research papers (row 237), peer review (row 242) | To be decided (2026-12-21) |
| **php-migration** | Moving a server from Anahita PHP: row 92, made simple from what was done for banu.io. The move alone: the new server is made first with `classique`, and the old one moved into it (the user, 2026-11-08). Archive the old server and prove the archive; copy the files to a new bucket; `upgrade.sql`; check; the old server retired. One `make` target a step, each one that changes anything shown first with nothing changed (`tidy`, then `tidy-apply`, as banu.io does). Examples of thinning a server, from banu.io's `migration/` (the user, 2026-11-08): inactive accounts purged but a list kept; old posts by kind and date; posts whose author is gone; photos moved to another profile with their files; groups purged; then the file sweep. Each counts first and keeps a copy of what it removes | Each step tried on a copy | First |

## What a server is made of

```
classique/              each recipe a directory; copy one, and it is a server
  README.md             who it is for, what it decides, the three things to
                        decide before the first person joins, and the steps
                        from an empty machine to the first person signed in
  images/what-runs.svg  what it runs and what it leaves out, drawn: shown in
                        the README under What it chooses (the user,
                        2026-11-09)
  Makefile              every task one word; `make` lists them
  scripts/              init.sh and server.sh, what make init and make
                        server run
  k8s/
    kustomization.yml   anahita-services' manifests at a version, and the
                        server's names
    config.env          the settings it chooses, each with a line saying why
    secrets.env.example
    patches/            the services it leaves out, and how to put one back
  deploy/               the machine and its DNS: aws/, ovhcloud/, hetzner/
  web/                  the theme, build.sh and publish.sh, as banu.io's
cafe/                   laid out the same
php-migration/          the move alone: a README and Makefile of its own,
                        and migration/; used on a classique server made first
docs/providers.md       where a recipe runs, tried and untried
```

1. **`make init`** asks for the few things only the operator knows: the
   domain, the email the server sends from, where files are kept.
   It writes `config.env` and `secrets.env`, with keys it makes itself.
2. **The Makefile** is banu.io's, without what was banu.io's alone (the
   old PHP server's clean-up, the archive): `tunnel`, `status`, `apply`, `web`,
   `restart`, `logs`, `tidy`, `mail-off`, `backup`, `upgrade VERSION=`.
3. **Upgrading** is changing one version and `make apply`; the README says
   what each release needs, from the services' `CHANGELOG.md`.

## What recipes will show is missing

1. **Turning kinds of post and of profile off,** and choosing how lists are
   shown: row 139, which `cafe` and the later three need.
2. **Hashtags and places to begin with** (the user, 2026-10-12 and
   2026-10-14): a new server has none, so signing up's Interests step and the
   place picker offer nothing. A seed file each recipe carries, featured
   hashtags filling the Interests list, and a tool that writes the places
   for the operator to read before loading. A row of its own when a recipe
   needs it.
3. **A server-wide default for a new profile's privacy,** and for a reader's
   content warnings (row 122), for a server with minors.
4. **RSS feeds** (`journal`), **HLS and captions** (`videotheque`), **iCal**
   (`rendez-vous`): each a feature to plan when its recipe is reached.
5. **Terms and a privacy policy** to begin from, marked as a start and not
   legal advice.

## Kept true

1. **Every recipe builds:** a check runs `kubectl kustomize` on each
   recipe's `k8s/` with the example secrets, which needs no cluster.
2. **The copies agree:** the same check says when what the recipes share
   (the Makefile's common tasks, `deploy/`, `web/`) differs between them.
3. **Every setting a recipe names exists,** checked against anahita-services'
   `docs/configuration.md` at the version the recipe names, or on main.
4. **Tried by the people who use it** (the user, 2026-11-08): no trial of
   our own, as banu.io was made this way once already. Each recipe says it
   is not tried yet, and asks for reports in an issue; what they find is
   fixed, and a recipe tried end to end says so.

## Phases

1. **`classique`:** banu.io's overlay and Makefile made general,
   `make init`, the README from an empty machine; tried on a new machine:
   about two sessions.
2. **`php-migration`:** row 92's steps as `make` targets, and the examples
   of thinning a server made general from banu.io's scripts, tried on a copy
   of a PHP server's data: about two sessions.
3. **`cafe`,** after row 139: half a session. **Written 2026-11-09,** with its `instance.json`, `not-run.yml` and diagram.
4. **A Recipes page on anahita.io:** half a session.
5. **`journal`, `videotheque`, `rendez-vous`, then `galerie` and `forum`:** each with its gaps weighed first. **Written 2026-11-09**, `galerie` on 2026-11-14, `forum` on 2026-11-15 and `quartier` on 2026-11-16, with what is built (the user, 2026-11-09: "Let's do it"): each offers its kinds and runs only what it needs, and its README says what is still to come, its home page (the rest of row 139) and the gaps above.
6. **Recipes for organisations, through 2027** (the user, 2026-11-08):
   colleges and universities, newsrooms, libraries, research groups and
   non-profits, each
   built on a purpose recipe, with its own configuration, privacy defaults
   and a web app made to look like it: a department's home page, a newsroom's
   front page. They wait for row 139's home pages, themes and layouts, for
   server-wide privacy defaults (gap 3), and for what each needs of its own,
   licences on posts for research (anahita-web's row 70). Their names are
   settled when the phase begins.
7. **Tried by us, not only by those who use them** (the user, 2026-11-15:
   "if we can test them on emulators, that would be better than having to
   rely on people's reports alone"), in three layers:
   1. **`smoke.sh` on GitHub's runners. Done 2026-11-15:** every recipe
      from `make init` to every service ready and offering what its
      `instance.json` says, on every change and every Monday
      (`.github/workflows/smoke.yml`). Its first runs found MySQL never
      starting on kernels 6.17 and after (containerd's AppArmor profile,
      k3s issue 13625): each recipe's `mysql.yml` now runs MySQL as its own
      user and without that profile.
   2. **A local Ubuntu VM, now and then.** Multipass or Lima as the server,
      for what a runner cannot try: `make web`, mail caught by Mailpit, and
      signing in, with local names in `/etc/hosts` and cert-manager's own
      certificates in place of Let's Encrypt's. Later.
   3. **A real server, now and then.** A Hetzner server for an afternoon,
      for `deploy/hetzner/server.sh`, a domain's DNS and Let's Encrypt's
      certificates. Later.
8. **banu.io's MySQL, before its kernel is upgraded.** banu.io runs the
   same MySQL; on kernel 6.17 and after it would not start again. It needs
   what the recipes' `mysql.yml` has (`runAsUser: 999`, `fsGroup: 999`,
   `appArmorProfile: Unconfined`), applied with a backup first. Later.

## Documentation

1. anahita-recipes: its README, and each recipe's.
2. anahita-services: `deploying.md` begins with "choose a recipe";
   `configuration.md` says which recipe chooses what.
3. anahita-web: `docs/customising.md`, what a recipe suggests for the web
   app.
4. anahita.io: a Recipes page.

## Status

| Item | State |
| --- | --- |
| Plan | written 2026-10-11 by kind of organisation; written again 2026-11-07 by purpose; each recipe a directory that stands alone, named, and three providers chosen, 2026-11-08 |
| Implementation | 2026-11-08: phase 1, `classique`, and phase 2, `php-migration`, written in anahita-recipes, with `check.sh` run on every push; not tried end to end, which is left to the people who use them. `php-migration` may find few servers to move: Anahita PHP may have none left but anahita.io ; 2026-11-09: phases 3 and 5, `cafe`, `journal`, `videotheque` and `rendez-vous`, written, on Anahita Services v1.2.6; 2026-11-14: `galerie`, photo sharing, written on v1.2.7, and every recipe's diagram drawn again in colour; 2026-11-15: `forum`, on v1.2.9; phase 7's first layer, `smoke.sh`, green on all seven recipes, and its second and third layers, and phase 8, banu.io's MySQL, for later; 2026-11-16: `neighbourhood` written on v1.3.6, and in every recipe anybody signed in makes the profiles it offers, groups, channels and events (`GROUPS_FROM`, `CHANNELS_FROM`, `EVENTS_FROM` at `registered`; the user, 2026-11-16: "registered people should be able to create actor profiles"), each config.env saying how to keep them to administrators; the same day, every recipe renamed in French (see the names, above) |
