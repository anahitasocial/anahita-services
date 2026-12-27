# A command-line client for Anahita

*Roadmap row 67 of anahita-web (item 42), recorded 2026-10-12 for later and
planned again on 2026-12-21. The user has long wanted one. See the
[roadmap](https://github.com/anahitasocial/anahita-web/blob/main/docs/plans/roadmap.md)
for order and dependencies.*

## Context

Some people cannot use the web app, or a mobile app when there is one: a
very slow connection, a terminal over SSH, a screen reader that does better
with text, or simply a liking for the command line. A client that asks only
for text gives them Anahita in a few kilobytes. Scripts, and AI agents that
run commands, can use it as easily as a person can.

**What people will use it for** (the user, 2026-12-21):

1. **Reading and posting on a poor connection.** A rural college, a field
   researcher on satellite, or somebody on a metered mobile plan reads the
   feed and replies in a few kilobytes: text only, kept pages,
   `--offline`, and an outbox that sends once the connection is back.
2. **With a screen reader.** A thread comes as plain text, in order, with
   nothing drawn that cannot be read aloud.
3. **Posts at a set time,** with nothing new on the server.
   `echo "The library opens at 10 today" | anahita post` in cron, or in
   Windows' Task Scheduler, posts it every morning. Anahita has no
   scheduled posts ([Features](../features.md)); the CLI is a way for
   whoever is at ease with cron.
4. **Publishing from where people write already.** A newsroom or a research
   group keeps its articles as Markdown in Git, and
   `anahita post --article --title "…" story.md` publishes one when it is
   ready, from a laptop or a CI job; a project's release notes can go out
   the same way when it tags a version.
5. **Research and archives.** `anahita search "#climate" --json | jq` gives
   a research group or a library the posts on a subject as data, for a
   spreadsheet or to keep: only what the person can see already, so
   nobody is tracked.
6. **AI agents and scripts.** An assistant runs
   `anahita notifications --json`, sums up what came in, and drafts replies
   for the person to send. With `--json` on every command, the same
   commands serve a person and a script.
7. **Over SSH, on any machine.** An operator or a developer signed in to a
   server, or anybody at a terminal with no browser, signs in with the
   device flow, a short code typed on their mobile, and reads and posts
   without leaving the terminal.

**The clients that exist for Mastodon and Bluesky will not do.** Federation
is how servers speak to each other; a client speaks to its own server by
that server's API. Mastodon's command-line clients (`toot`, `tut`) speak
Mastodon's client API, which Anahita does not offer. A Bluesky client
pointed at the Bluesky account somebody has connected would show them
Bluesky, not Anahita, and what they posted there would pass Anahita by.

**What exists (checked 2026-12-21):**

1. **The API reference** ([api-reference.md](done/api-reference.md), done):
   `docs/api/anahita.json`, OpenAPI 3.1, 410 paths with their schemas, and
   one file for each service beside it.
2. **OAuth 2.0 with PKCE,** clients that hold no secret, and scopes for each
   kind of thing (`actors:read`, `media:write`, `notifications:read` and
   the rest; [OAuth](../oauth.md#scopes)).
3. **A client must be seeded on each server** (`oauth_seed_clients.json`),
   and its return address is matched exactly
   (`OAuthClient.AllowsRedirectURI`).
4. **No way to sign in without a browser on the same machine:** auth-service
   has no device flow.

Items 3 and 4 are the sign-in work this client shares with the mobile app
(row 138): roadmap row 236, [Signing in from any client](#signing-in).

## Decisions

1. **Our own client, against Anahita's API, and not a Mastodon-compatible
   API on the server** (the user, 2026-10-12). See *Considered* below.
2. **Made from the API reference.** Its calls and types are generated from
   `docs/api/anahita.json`, which is most of what makes it small, and the
   first real test of that reference by a client.
3. **A repository of its own, `anahita-cli`** (the user, 2026-10-12): a
   client, as anahita-web is and `anahita-mobile` will be, with its own
   releases. The server work is row 236's.
4. **One program, in Go,** with nothing to install beside it, for Linux,
   macOS and Windows.
5. **Any Anahita server,** with no setting on the server for it: its
   client ID is an address that describes it (row 236), as the mobile
   app's is.
6. **The mobile app is anahita-web in Capacitor** (the user, 2026-11-07),
   built at a hackathon in Q1 2027 (row 138). The two share the sign-in
   work of row 236, and nothing else: the web app's code is not the CLI's.
7. **Text only unless asked.** Nothing is fetched that was not asked for:
   no pictures, no profile photos, no previews.
8. **Encrypted chats, end to end, in the CLI too** (the user, 2026-12-27),
   as in the mobile app: each install a device of its own, and messages
   translated on the machine. See
   [A conversation encrypted end to end](#a-conversation-encrypted-end-to-end).

## Design

### What it does

| Command | Does |
| --- | --- |
| `anahita login <server>` / `logout` / `whoami` | Signs in to a server, and out |
| `anahita feed [--custom <name>] [-n 20]` | Home, or one of the person's custom feeds, newest first |
| `anahita feeds` | The person's custom feeds |
| `anahita read <post> [--translate]` | A post and its replies, as a thread; an article's title and text; translated when asked, once row 62 is built |
| `anahita post [--to followers] [--lang fr]` | A note, from an argument, a file or standard input |
| `anahita post --article --title <title> <file>` | An article, from a Markdown file |
| `anahita reply <post>` | A reply |
| `anahita like` / `unlike` / `repost` / `save <post>` | The one thing each says |
| `anahita follow` / `unfollow <handle>` | People, groups and events |
| `anahita events` / `rsvp <event> yes\|no\|maybe` | Events coming up, and answering one |
| `anahita collections` / `add <post> <collection>` | The person's collections and timelines, and adding a post to one |
| `anahita messages` / `message <handle> [--translate]` | Conversations, and writing in one; encrypted ones too, once row 123's phase 4 is built |
| `anahita notifications` | What is new, and marks it read when asked |
| `anahita profile [<handle>]` | A profile, or the person's own |
| `anahita search <words>` | People and posts |
| `anahita open <post>` | Prints its web address, or opens it where there is a browser |

1. **Everything is also plain data:** `--json` on any command, one object a
   line, so it can be piped and scripted.
2. **Posts are numbered in what is shown,** so `anahita reply 3` answers the
   third one listed; the numbers are remembered until the next list.
3. **A picture is a line saying there is one,** with its description and
   its address. `--images` draws it in a terminal that can (the kitty
   graphics protocol, or sixel); left out by default.
4. **A sound or a video is a line** with its title, its length and its
   address; `--play` hands the address to `mpv` where it is installed.
5. **Long text goes through the pager;** Markdown is shown as plain text,
   with its links listed underneath.
6. **A conversation encrypted end to end** (row 123, phase 4) is read and
   written in the CLI, as below.
7. **Only what the server offers:** a command for something the server has
   not got (direct messages, translation) says so, from its NodeInfo, as
   the web app does.

### A conversation encrypted end to end

Decided by the user on 2026-12-27, for when row 123's phase 4 is built,
after the mobile app (row 138):

1. **Each install is a device of its own.** MLS makes each device its own
   member of a chat, so the CLI joins as a second mobile would, with keys
   of its own; nothing is copied from the mobile app.
2. **The same MLS as the mobile app's:** OpenMLS built to WebAssembly, run
   inside the Go program by wazero, a WebAssembly runtime written in Go.
   The CLI stays one program with nothing beside it, and needs no Rust or
   C to build for three systems.
3. **Keys sealed by the system's own store:** the macOS Keychain, the
   Windows Credential Manager or the Secret Service on Linux. Over SSH,
   or on a machine with none of them, by a passphrase asked for when the
   CLI opens a chat.
4. **Translated on the machine, with Bergamot,** as the mobile app does
   it: Mozilla's WebAssembly engine run by wazero, with the same models
   as translation-service, so a message reads the same translated wherever
   it is read. A pair's model is fetched the first time it is needed and
   kept. The server never translates these messages.
5. **Measured first:** Bergamot under wazero, on a laptop of a few years
   ago. If it is too slow, `--translate` hands the text to translateLocally
   where it is installed, a desktop translator built on Bergamot, as
   `--play` hands a video to `mpv`.

### Signing in

Built in anahita-services by row 236, and used by this client and the
mobile app alike:

1. **A client ID that is an address** (OAuth's client ID metadata
   documents, an IETF draft that AT Protocol's OAuth also uses): the CLI's
   is `https://anahita.io/clients/cli.json`, a small JSON document that
   says its name, its return addresses and that it holds no secret.
   auth-service fetches it the first time it sees it, checks it, and keeps
   it a while. Nothing is seeded on any server; any client anybody makes can
   do the same.
2. **A browser on the same machine:** OAuth with PKCE. The client opens the
   server's sign-in page and listens on `127.0.0.1` for the answer, on
   whatever port is free; auth-service accepts a loopback address on any
   port, as RFC 8252 asks.
3. **No browser there** (SSH, a console): **the device flow** (RFC 8628).
   The client shows a short code and an address; the person opens that
   address on any device, signs in as they always do and types the code;
   the client, which has been asking meanwhile, is given its tokens.

Tokens are kept in the system's keychain (`zalando/go-keyring`: macOS's
Keychain, Windows' Credential Manager, Linux's Secret Service), and where
there is none, in a file only the person can read. The client asks for the
scopes it uses and no more.

### For a slow connection

1. Small pages by default (`-n 20`), and the next page only when asked.
2. Compression asked for on every request.
3. What was last fetched is kept and shown at once, with a mark saying how
   old it is, while the new is fetched; `--offline` shows only what is kept.
4. A post written while offline waits in an outbox and is sent by
   `anahita send`.

### Building and releasing

1. **The calls and types** generated from `docs/api/anahita.json` by
   `ogen`, which reads OpenAPI 3.1 as the reference is written
   (`oapi-codegen` the other choice), and made again when the reference
   changes.
2. **Releases** by GoReleaser from one tag: Linux, macOS and Windows, on
   GitHub's releases, a Homebrew tap, Scoop, and `.deb` and `.rpm`
   packages. Versioned on its own, as the clients are.
3. **A full-screen face later,** if wanted, on the same code, with Bubble
   Tea. Plain commands come first: they work over the worst connections
   and with screen readers.

## Considered and not chosen

1. **Offering Mastodon's client API on the server,** as GoToSocial and
   Pixelfed do, so that every existing Mastodon client works. Much the
   larger piece of work, and those clients would show only what Mastodon
   has a place for: no groups, no events, no articles, none of the
   audiences beyond Mastodon's four. **Decided against by the user on
   2026-10-12:** Anahita's clients are built for Anahita, and show all of
   it.
2. **Seeding our clients on every server,** in each server's defaults, in
   place of client ID metadata documents: simpler, but for our own clients
   alone, and a change to every server whenever one of them changes.
3. **Running Bergamot in the CLI for every post:** the server translates
   posts, profiles and chats it keeps sealed (row 62). Bergamot runs in
   the CLI only for chats encrypted end to end, which the server cannot
   read.

## Estimate

| Part | Time |
| --- | --- |
| The client: generated calls, signing in both ways, keeping tokens | 1 day |
| The commands above, `--json`, the pager, numbering | 1½–2 days |
| Kept pages, `--offline`, the outbox | ½ day |
| GoReleaser, packages, its own docs | ½–1 day |
| **In all** | **about 4–5 days**, after row 236 |
| Later, encrypted chats and translating them, with row 123's phase 4 | 2–3 days |

## Verification

1. On a machine with no browser, `anahita login` over SSH signs in with a
   code typed on a mobile.
2. `anahita login` works against a server that has never heard of the CLI,
   with nothing seeded there.
3. With the connection held to a few kilobytes a second, `anahita feed`
   shows what it has kept at once and the new within seconds; nothing but
   JSON is fetched.
4. `anahita feed --json | jq` works; `echo "hello" | anahita post` posts.
5. A post made followers-only from the command line is followers-only in
   the web app.
6. A screen reader reads a thread in order, with nothing drawn that it
   cannot say.

## Dependencies

1. **Hard:** row 236, signing in from any client.
2. **Done:** [api-reference.md](done/api-reference.md), item 38.
3. **For their commands:** direct messages (row 123) and translation
   (row 62); the CLI is released without them when they are not built yet.
   Encrypted chats come with row 123's phase 4, after the mobile app.

## Documentation

1. **services `oauth.md`:** client ID metadata documents, loopback on any
   port and the device flow (row 236's).
2. **`anahita-cli`'s own docs:** installing, signing in, each command.
3. **anahita.io:** a page for the CLI when it is released, with the seven
   uses under [Context](#context) (the user, 2026-12-21).

## Status

| Item | Where it stands |
| --- | --- |
| Idea | ✅ recorded 2026-10-12 |
| Plan | ✅ written again 2026-12-21 |
| Signing in from any client (row 236) | ⬜ |
| The client | ⬜ after row 236 |
| Encrypted chats in the CLI | ⬜ with row 123's phase 4 (decided 2026-12-27) |
