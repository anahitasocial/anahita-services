# Working on anahita-services

Anahita's Go microservices: a social platform and framework for operators
leaving Meta and X, on ActivityPub and the AT Protocol. This file is for
anybody changing the code, a person or an agent. It holds only what the
code cannot tell you; everything else is in the docs.

1. Website: <https://www.anahita.io>
2. Founder & Core Architect: Rastin Mehr
3. Maintained and developed by rmd Studio, <https://www.rmdstudio.com>
4. Commercial inquiries: <https://www.rmdstudio.com/contact>

## Where to begin

| To learn | Read |
| --- | --- |
| What there is, page by page | [`docs/README.md`](docs/README.md) |
| How the services fit together | [`docs/architecture.md`](docs/architecture.md) |
| Building, running and testing | [`docs/getting-started.md`](docs/getting-started.md) |
| What is planned, and in what order | the roadmap, in anahita-web: `docs/plans/roadmap.md` |
| Why something is as it is | its plan in [`docs/plans/`](docs/plans/) or `docs/plans/done/`: *What was built* and *Different from the plan* |
| Every route, what it takes and sends | [`docs/api/`](docs/api/index.html) |

Roadmap rows are referred to by number. Read the row and its plan before
starting one, and keep the plan's status up to date as work lands.

## Building and testing

| Command | Does |
| --- | --- |
| `make up_build` | Builds and starts the whole stack. Use it after a change to `anahita-libs`, the node entity or a `.proto`, not single services |
| `make <service>` | Rebuilds and restarts one service (`make graph`, `make auth`, …) |
| `make test` | Every module's tests, the order check of `legacy/upgrade.sql`, `make docs_check`, and `make schema_test` (needs Docker) |
| `make docs_check` | Every link between the docs, and every `#heading`, leads somewhere; no list of more than three bullets |
| `make api_docs` | Writes the API reference again; commit it with any change to a route or to what it takes or sends |

Tests that need a database run only when given one, through a
`*_TEST_DSN` variable: a throwaway MySQL, never the database you develop
on ([getting-started.md › Tests](docs/getting-started.md#tests)). Remove a
throwaway container with `docker rm -fv`, which takes its volume too.

People, groups and places made up for a test, an example or the dev seed
are named after characters and places from five shows, as Faker names them
(`faker-ruby/faker`, `tv_shows`): Star Trek, Stargate, Doctor Who, The Expanse
and The IT Crowd, and no others (2026-11-08). She, he and they among
them, and some with no pronouns. Their names and places only: no logos,
insignia or lines quoted from the shows.

## When something does not work

Search the web for it early, as one of the first things to try, not the
last: the error's own words, the software and its versions, the symptom.
Somebody else has often met it already and found why (2026-11-15: MySQL that never started on GitHub's runners was a known
AppArmor bug in containerd, found by one search after six runs spent
narrowing it down). Search with the error and the software's names, never
with anything private: no domains, keys, addresses or people of ours. Then
check what is found against the code and the logs before acting on it.

## Rules that have each been broken once

1. **A schema change is three things in one commit:** a goose migration in
   `migration-job/migrations/`, the same change in
   `migration-job/schema/init.sql`, and the same in
   `migration-job/legacy/upgrade.sql`. Then `make schema_test`
   ([migration-job/migrations/README.md](migration-job/migrations/README.md)).
2. **NULL only where it means something:** no other row, made here, no
   place, a date that has not happened or does not apply, or a unique column
   with nothing in it. Everything else is `NOT NULL` with `''`, `0` or false.
   COALESCE only for those, for a `LEFT JOIN`ed row, an aggregate over no
   rows, or a choice between two values
   ([architecture.md › The database](docs/architecture.md#the-database)).
3. **A single node read from the graph is not access-checked.** Before
   showing a post reached by its id, ask `permissions.CanReadByID`, or
   `permissions.CanReadEach` for many at once (both through
   `GraphNodeGRPC.FilterVisible`). Permissions are named for what they
   allow, as BREAD has it: `CanBrowse`, `CanRead`, `CanEdit`, `CanAdd`,
   `CanDelete`.
4. **An address somebody typed is fetched only through `anahita-libs/safehttp`,**
   which goes to public addresses alone.
5. **Do not run `go mod tidy` on `anahita-libs`.** Add a library with
   `go get` at a pinned version that moves nothing else.
6. **Compare two schemas row by row:** `information_schema.COLUMNS` and
   `STATISTICS`, one row per column, then a diff. `GROUP_CONCAT` cuts at
   1,024 characters. Rehearse a change to data on a copy, and time it.
7. **Remove "not built" from the docs the day it is built,** and grep the
   docs for a feature whenever it changes.

## Code

1. Raw SQL is for people to read: each query a named constant, one clause a
   line, one column a line when there are several, a short comment on
   anything not obvious. Squirrel: one builder call a line.
2. A date with a time ends in `_at`; a date alone in `_on`.
3. Live sites run on Kubernetes; docker-compose is for development.
4. In zsh, write `"${var}:latest"`, not `$var:latest` (`:l` is a modifier).
5. **BREAD** names what is done with a thing, in code and in addresses:
   **Browse, Read, Edit, Add, Delete** (2026-11-07). `Add`, not
   `Create` or `New`; `Edit`, not `Update`; `Browse`, not `List`; `Delete`,
   not `Remove`. What a person does that is not one of the five keeps its
   own verb (`Follow`, `Approve`, `Rsvp`). Go's own forms stay: `NewX` for
   a constructor, and the `GetX` getters protobuf makes. The same in
   anahita-web.
   1. Handlers, repositories, their gRPC calls and the clients in
      `anahita-libs/data/services` use the five: `Edit`, not `Set`, `Save`
      or `Upsert`; `Read`, not `Get`, `Show` or `Fetch`.
   2. Adding or taking away a thing is `Add` and `Delete`, even when a
      person's action has a word of its own: a reaction is added, not
      "reacted" (2026-12-25).
   3. A field of a thing that exists is `Edit` and the field:
      `EditCaptions`, `EditEnabled`.
   4. Two things in one handler or repository take their names, `AddReaction`,
      or better, each main thing has its own, with plain `Add` and `Edit`
      (`ReactionHandler`, `bookmarkHandler`). That is not fixed: several
      things in one repository is fine where it is the more efficient. Speed
      comes first, then what reads well to people and agents alike.
   5. Struct setters, caches and key-value stores keep `Get` and `Set`.
6. **Mobile**, not "phone", in code and the docs (2026-11-07).
   "Phone" only where phone numbers are meant, and what goes with them, as
   text messages (SMS): `SUPPORT_PHONE`, "a verified phone number". Names
   that are not ours stay as they are (iPhone).

## Product principles

1. Fediverse first: ActivityPub and AT Protocol natively; nothing that does
   not federate sensibly. Federation is opt-in for each profile: sharing is
   consented to, never assumed.
2. Sovereignty: S3-compatible storage only, never the local filesystem; no
   service only one cloud has; offline tools where possible.
3. An optional feature is a separate, swappable service behind a small
   contract.
4. The default feed is chronological. There is no server-wide "For You"; a
   ranked feed is one a person makes, and is always called a **custom feed**.
5. Nobody is tracked: no profile analytics, share counts or viewer lists.
6. Old and useful counts as much as new: nothing is pushed down only for
   being old, and how fast the past fades is the operator's choice.
7. The breadth (groups, events, articles, custom feeds) is the product, for
   colleges and universities, newsrooms, libraries, research groups and
   non-profits.
8. Email is off unless a person turns it on. A notification is marked sent
   before its email goes; a failed send never resends the batch; mail has a
   server-wide off switch.
9. Minimal: built for what people do often, not for every case that could
   arise. A rare need is met by what is there already (a username changed,
   not an account moved within the server), or waits until somebody asks for
   it; when in doubt, leave it out (2026-11-08).
10. The composer is a guided, step-by-step workflow for making content,
   which makes sure nothing incomplete goes to other servers: not a CMS
   where things are made bare and filled in later. Every kind of post is
   made there, and goes out once, complete. Curating is not making:
   collections and timelines are formed outside it, where posts are found,
   with Add to collection. A new one is a draft, seen by its owner alone
   and sent nowhere, until Publish (2026-12-07).

## Wording, in anything people read

1. A group has **followers**, never members. "Member" is somebody with an
   account on the server.
2. **Location**, as Instagram has it, for a place posts are tagged with; "Place"
   only for the ActivityStreams type a post from elsewhere carries.
3. **Profile**, not "actor" or "account". "Actor" is the code's word;
   "account" is for signing in.
4. **Account type** for registered, administrator or super administrator,
   never "user type", "person type" or "role"; `person_type` is the code's
   word.
5. **+ Follow**, with no name after it: no "Follow #tag". **+ Follow back**
   for somebody who follows the viewer already.
6. Action labels name no entity: "Delete", not "Delete reply", unless two
   actions in one menu would otherwise read the same.
7. Releases are **Embryo** (the main branch) and **Birth** (a tagged
   release), not alpha and beta.
8. **Server** for one Anahita, the word the fediverse and the Atmosphere
   both use (2026-11-30): **this server** for one's own, never
   "this site", for Anahita is an app, not a website; **other servers**,
   or **federated servers**, where both networks are meant, in place of
   "the fediverse and Bluesky". Never "instance", the fediverse's word
   alone. **Fediverse**, **Atmosphere** or **Bluesky** only for what is
   ActivityPub's or AT Protocol's alone. "Site" stays for real websites
   (a channel's), for the browser and in code and settings
   (`SITE_READ_ACCESS`). The computer it runs on is the **machine** or
   the **VM**; Kubernetes' are **nodes**.
9. **The fediverse** or **ActivityPub servers**, never "Mastodon", where
   any server that speaks ActivityPub is meant (2026-12-11): "Post
   on the fediverse", "people on ActivityPub servers across the
   fediverse". Mastodon is named only for what is its own: its CSV, its
   API, how it shows something. Example handles and servers are
   `social.example` and the like, never a real server.

## Docs

1. One set of docs, for people and agents alike: descriptive, plain and
   current. The same word for the same thing every time; exact paths,
   settings, endpoints and defaults, in tables where there are several.
2. A phase is not finished until its docs match the code. A finished plan
   moves to `docs/plans/done/` in the same commit, with every link to it
   fixed.
3. When a feature, a setting or an endpoint changes, grep the docs of both
   repositories for its name and change every page that says it. Remove "not
   built" the day it is built.
4. A renamed heading breaks the links to it: `make docs_check` names them.
5. A list of more than three items is numbered, so that one can be pointed
   to ("item 4"); three or fewer are bullets. `make docs_check` names a list
   that is not, and `python3 scripts/check_docs_lists.py --fix` numbers it.
6. A page about a feature says first where what it describes goes: the
   first paragraph under its title opens with "On the fediverse and
   Bluesky", "On the fediverse; not on Bluesky", "On Bluesky; not on the
   fediverse" or "Stays on this server", and may go on to say what differs
   within the page. anahita.io shows it with the networks' marks. Each part
   of the API reference says the same (`Federates`, `apidoc.Here` for
   none). `make docs_check` names a page that does not, and
   `scripts/check_docs_federated.py` lists the pages that are not about a
   feature (2026-12-11).
7. Thank those who inspire us. When a design or a feature takes
   inspiration from another person's or project's work, name them and thank
   them in the docs: a line where the feature is described, and in the
   README's "With thanks" (made when first needed). Sincere and specific;
   in the docs, not code comments; and a credit, once given, is never
   removed (2026-12-27).

## Steps, in docs people follow

Some pages are followed one step at a time: getting started, deploying,
upgrading, configuration, each recipe's README, and a release's steps to do
by hand. Many who read them read English as a second language, or through a
translator. Those pages follow these rules, taken from ASD-STE100
(Simplified Technical English) without its dictionary. Nothing else is
written to them; anahita.io keeps the tone above.

1. One instruction in each sentence, in the imperative: "Run `make
   apply`." What it does is a sentence of its own after it.
2. At most 20 words in an instruction, and 25 in a sentence that
   describes; at most six sentences in a paragraph. A command, a path or a
   setting counts as one word.
3. The active voice: "`make backup` copies the database", not "the database
   is copied".
4. One verb, not a phrasal verb: "start", not "spin up"; "remove", not "get
   rid of"; "publish", not "put live".
5. A warning comes before the step it is about, never after it.

## Commits and branches

- One branch per milestone or feature, from an up-to-date `main`
  (`git fetch` first); one commit per item.
- A commit message is a short subject line, a blank line, then one line per
  change, each beginning with its kind: `- added:`, `- changed:`,
  `- removed:`, `- fixed:` or `- note:` (what stays the same, what it goes
  with). Only the kinds that apply.
- A change that a server, an app or somebody running it would notice adds
  its line to `CHANGELOG.md`, under Embryo, in the same commit; a docs or
  plan commit does not need one.
