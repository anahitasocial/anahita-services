# Translation

Stays on this server, with Bergamot; a public post or profile may be sent
to DeepL where the server uses it, a message never.

A post in another language can be read in the reader's own: its words, the
title of an article, a topic, a collection or a timeline, and a photo's
descriptions of its pictures. So can a profile's About text: a person's, a
group's, an event's or a channel's, and a message in a chat. The server translates it, so the web app, the
command-line client and a mobile app all have it from one request, and a
translation is made once for everybody who asks for it.

Its routes are in the API reference: [translation-service](api/index.html#translation-service).
Why it is built this way is in the plans, [Translating posts](plans/done/translation.md)
and [Translating profiles](plans/done/profile-translation.md).

## Contents

1. [Why the server translates](#why-the-server-translates)
2. [Providers](#providers)
3. [Which posts go where](#which-posts-go-where)
4. [Endpoints](#endpoints)
5. [A post's own words only](#a-posts-own-words-only)
6. [Detecting a language](#detecting-a-language)
7. [Messages](#messages)
8. [Kept, and limited](#kept-and-limited)
9. [How Bergamot runs](#how-bergamot-runs)
10. [Settings](#settings)
11. [Running it, and not running it](#running-it-and-not-running-it)
12. [Where the code is](#where-the-code-is)
13. [What is not built](#what-is-not-built)

## Why the server translates

Browsers have translators of their own, and a reader may use them, but they
translate a whole page, and that falls short for a social app (2026-12-27):

1. **A feed mixes languages.** A browser judges the page's language as a
   whole and offers to translate all of it, the app's own words with it: one
   post in German among many in English gets no offer. Translate under each
   post, profile or message translates the one that needs it.
2. **Some browsers send the page to their maker's servers** to translate
   it, a chat with it. Here a message goes to a translator this server runs
   itself, the server that keeps it already, and nowhere else.
3. **There is no browser** in the mobile app's web view, in the
   command-line client or in other apps on the API: one route serves them
   all.
4. **Made once:** a post or a profile is translated once for everybody who
   reads it, not again in each reader's browser.

Where a whole page is in one other language, a group's in German, the
browser's translator does well, and the web app marks each post with its
language (`lang`) to help it. A server that runs no translator offers no
Translate, and its people keep their browser's. A chat encrypted end to
end, which the server cannot read, is translated on the device
([Messages](#messages)).

## Providers

| Provider | What it is | Runs on this server |
| --- | --- | --- |
| `bergamot` | The engine of Firefox's translations, with Mozilla's models, fetched from Mozilla the first time each pair of languages is asked for. No key, and nothing leaves the server: [How Bergamot runs](#how-bergamot-runs) | Yes |
| `deepl` | DeepL, a company in Germany, with a key from it. Better translations, and languages Mozilla has no model for. A free key and a paid one both work; the key says which, by `:fx` at its end | No |

`TRANSLATION_PROVIDERS` names them in the order they are tried:
`bergamot,deepl` translates here, and with DeepL what Bergamot cannot;
`deepl,bergamot` with DeepL first, and here when DeepL is out of quota or
the post is not open to everybody. The next is
tried when one does not have the two languages, has used up its quota, has
had too many requests, or cannot be reached. The answer says which one
translated, for the app to say under the translation.

## Which posts go where

1. **Only what the reader may read.** A post the reader may not read is
   answered 404, as one there is none of; so is a profile they may not see,
   or see only the name and picture of.
2. **DeepL gets only what is open to everybody:** a post or a profile
   somebody who is not signed in may read, from this server or from another
   (2026-12-26). A post for followers, a group's, or anything on a
   members-only server (`SITE_READ_ACCESS=registered`) goes to a provider
   that runs on this server alone, or is not translated.
3. **A post is in the language its author gave it.** One that says none,
   as many from other servers do not, is in the language detected, and is
   not translated where that cannot be told
   ([Detecting a language](#detecting-a-language)).
4. **A profile's About text is in the language detected,** and its owner's
   own where that cannot be told: a profile from another server says none,
   and somebody here may write about themselves in another language than
   they post in.
5. **Not into its own language.** A post in `fr-CA` is not translated into
   `fr`: regions of one language are not translated into each other.

## Endpoints

| Method | Path | What it does |
| --- | --- | --- |
| `POST` | `/translations` | `{"post_id", "language"}`: the post in that language |
| `POST` | `/translations/profiles` | `{"profile_id", "language"}`: the profile's About text in that language |
| `GET` | `/translations/detections?ids=` | The language of each post and profile named, at most 50, where it is known |
| `GET` | `/translations/languages` | What may be translated here: `from` and `to`, as tags without a region |

Each needs somebody signed in, and all but the last the `media:read`
scope. A client offers Translate under a post or a profile whose language,
said or detected, is in `from` and is not the reader's, where the reader's
is in `to`.

A translation:

```json
{
  "post_id": 184392,
  "language": "en-CA",
  "from": "fr",
  "provider": "deepl",
  "title": "The title, for an article",
  "content": "Its words, in Markdown as the post's own are",
  "alt_texts": [{ "position": 0, "alt_text": "What the first picture shows" }]
}
```

A profile translated:

```json
{
  "profile_id": 179764,
  "language": "en-CA",
  "from": "de",
  "provider": "bergamot",
  "content": "Its About text, in Markdown as the profile's own is"
}
```

The languages of posts and profiles, one the reader may not see or whose
language is not known left out:

```json
[{ "id": 179764, "language": "de" }, { "id": 184392, "language": "ja" }]
```

| Status | `error` | Why |
| --- | --- | --- |
| 400 | `language_invalid` | The language asked for is not a language tag |
| 404 | | No such post or profile, or the reader may not read it |
| 422 | `language_unknown` | Which language it is in cannot be told |
| 422 | `same_language` | It is in that language already |
| 422 | `pair_unsupported` | No provider here has the two languages, none may be given it, or it has no words to translate |
| 429 | | Too many translations asked for lately |
| 503 | `unavailable` | Every provider that could have failed |

The language asked for is the reader's: the web app asks in its own
language. DeepL is asked for the variant closest to it: `en-US` and `en`
in American English and every other English in British English;
Portuguese in Brazil's but for `pt-PT`; Chinese in simplified characters
but for Taiwan, Hong Kong and Macao; `es-419` and the Americas' Spanish in
Latin American Spanish where DeepL has it.

## A post's own words only

A post is kept as Markdown. The provider is given its words alone, each
paragraph, heading, list item or quoted line as one text, and the post is
put back together from the answer (`translation-service/pieces`):

- **Kept as they are, never sent:** addresses, mentions, hashtags, code,
  pictures, a link's address, and what marks a line (`#`, `-`, `>`). Each
  is a placeholder the provider keeps in its place.
- **Translated, and kept bold or italic:** a link's words, and words in
  bold or italic.
- **Not sent at all:** code blocks, blank lines, and a line with no words
  in it.

Something kept aside that a provider loses is put at the end of its line,
so that no address or mention goes missing. Bergamot puts tags back by
lining up the words of the two languages, and may end a link or bold a
word early, more often through English.

## Detecting a language

Bergamot and DeepL translate; they do not tell which language a text is in.
translation-service does, with lingua-go (`translation-service/detect`), for
a profile's About text and a post that says no language:

1. **Among the languages this server translates from,** in lingua-go's low
   accuracy mode: about 50 MB held, and a millisecond a text. Its high
   accuracy mode holds 900 MB for the same languages.
2. **Only when sure:** 0.95 or more, from 8 letters, and 3 words where it is
   written in the Latin alphabet. "Hi!", "Moin" and "Vancouver, BC" could be
   many languages; a few Chinese characters alone, Japanese as well as
   Chinese.
3. **Never Latin or Esperanto:** lingua-go takes much short English for
   them, and few write in them. A post its author says is in one is still
   translated.
4. **Never kept on the post or the profile.** It only decides whether
   Translate is offered: it hides nothing, and changes no feed
   ([The language of a post](post-language.md)).

Measured on 400 About texts from other servers, nearly all in English, about
one in a hundred is told wrong: short English taken for another language,
under which Translate is then offered. Most short texts in other languages
are told, and a few are not.

## Messages

A message in a chat is translated for somebody in it, of a message they
read (anahita-web row 254). message-service alone opens a chat's messages,
kept sealed under its key ([Kept encrypted](messages.md#kept-encrypted)):

1. **message-service asks, translation-service translates.** The web app
   asks message-service
   (`POST /messages/chats/{id}/messages/{message_id}/translation`), which
   checks that the reader may read the message, opens it, and sends its
   words to translation-service on port 8443, which the gateway never
   routes (`servicecalls.TranslationsPath`), over mutual TLS.
2. **Only a provider that runs on this server:** Bergamot, never DeepL. A
   server with DeepL alone translates no message.
3. **Nothing kept,** in Valkey or anywhere: a translation is made each time
   it is asked for, and nothing of it is logged.
4. **Its language detected** as an About text's is, among the languages a
   provider here translates from. message-service asks once for each of
   the others' messages a chat shows (`servicecalls.LanguagesPath`), keeps
   the answer in its memory alone, by the message, and sends it with the
   message (`language`). When translation-service does not answer, it is
   asked again a minute later.
5. **The reply's words alone.** A reply quotes the message it answers by
   its id, never in its words, so the quote is neither told nor
   translated.

`GET /translations/languages` says what a provider here translates under
`private`: the web app offers Translate under a message by it.

A chat encrypted end to end, once there are such chats (after the mobile
app, roadmap row 138), cannot be read by the server, and is translated on
the device instead ([Translating messages](plans/done/message-translation.md)).

## Kept, and limited

1. **Kept 30 days** in Valkey, by post or profile, the time it was last
   changed, and language. One that is changed is translated again; one that
   is not is never translated twice in that time, whoever asks. The language
   detected is kept as long, by the same.
2. **20 translations a minute** for each person, posts and profiles
   together, and 20 of messages, counted by message-service. One kept
   already is not counted.
3. **60 requests for languages a minute** for each person: a page of a list
   is one.
4. **Every field of a post in one call** to the provider, up to 50 texts in
   each request to DeepL.

## How Bergamot runs

Bergamot is C++, built by Mozilla as WebAssembly for Firefox. A small Node
helper in the service's image runs it (`translation-service/bergamot`):

1. **The engine and the models are fetched** from Mozilla's Remote
   Settings (`translations-wasm-v2` and `translations-models-v2`) the first
   time they are needed, checked against the hashes Mozilla lists, packed
   and unpacked, and kept in `BERGAMOT_DIR`. A pair is about 25 MB to
   fetch and 37 MB kept. The larger model of each pair (`base-memory`) is
   chosen where there are two. Where the catalogue keeps one set for
   desktops and one for Android (Japanese, Korean and Chinese into
   English, English into Korean and Russian), the desktop set is taken.
2. **Nothing from the catalogue is taken on trust.** A file is fetched
   only over HTTPS, from under the attachments' address (over HTTP only
   where `BERGAMOT_MODELS_URL` is itself HTTP, a mirror of one's own); a
   name that becomes a path is letters, digits and dashes, and every path
   stays under `BERGAMOT_DIR`. A file is streamed to disk, hashed as it
   comes, and refused past 256 MB packed or 512 MB unpacked. What is kept
   is readable by the service alone.
3. **Through English** where there is no model between two languages:
   French into German is French into English, then English into German,
   in one call.
4. **One translation at a time** for each worker (`BERGAMOT_WORKERS`).
   One holds about 600 MB with a few pairs in use, and its memory only
   grows: the helper is started again after 15 minutes unused, or once it
   holds 1,000 MB. The models load again from disk in a tenth of a second.
5. **How long it takes,** measured on a laptop with two processors: a post
   in a quarter of a second, an article of 400 words in under two seconds,
   and the first of a pair a second more while it is fetched. A server's
   processors may take twice that.

What it does not have, or a post that has no pair through English, goes to
the next provider. Its languages are in `GET /translations/languages`.

Pixelfed's translator in the browser was our inspiration here, and we thank
it: it showed how to read Mozilla's catalogue, drive the engine and keep a
post's pieces whole.

## Settings

Read by `translation-service` alone.

| Variable | What it does | Default |
| --- | --- | --- |
| `TRANSLATION_PROVIDERS` | The providers, in the order they are tried, separated by commas: `bergamot`, `deepl` | Empty: none. `bergamot,deepl` in `docker-compose.yml` |
| `DEEPL_API_KEY` | DeepL's key, from a secret. Without it DeepL is left out, and the log says so | Empty |
| `DEEPL_URL` | Another address for DeepL's API, for a test | The one the key says |
| `BERGAMOT_WORKERS` | How many Bergamot translations run at once, each about 600 MB | 1 |
| `BERGAMOT_DIR` | Where the engine and the models are kept | `/var/lib/translation`: a volume in `docker-compose.yml`, an `emptyDir` on Kubernetes |
| `BERGAMOT_MODELS_URL` | Mozilla's Remote Settings, where the engine and the models are listed | `https://firefox.settings.services.mozilla.com/v1` |

It also reads the shared settings: `SECURE_COOKIE_KEY`, `VALKEY_*`,
`GRAPH_SERVICE_ADDR`, `OAUTH_ISSUER`, `OAUTH_JWKS_URL`, `GRPC_TLS` and
`SITE_READ_ACCESS` ([Configuration](configuration.md#shared)).

A provider named that there is none of stops the service from starting, so
that a mistake is said at once.

## Running it, and not running it

The gateway always names `translation-service` (`/translations`), so it is
in `docker-compose.yml` and in the Kubernetes base. With no provider that
can run, it answers 404 to both routes, and the web app shows no Translate.
A server that does not run it at all answers 502 at `/translations`, which
the web app takes the same way.

The web app asks for the languages once a page load, signed in only, and
offers Translate under a post, a reply and a feed's card whose language is
not the reader's and that a provider here can translate. The translation
takes the post's place, with "Translated from French" under it, "by DeepL"
when DeepL made it, and Show original. An article or a topic is
translated on its own page, not in a list.

With Docker Compose, Bergamot runs as it comes; put `DEEPL_API_KEY` in
`.env` for DeepL too. On Kubernetes, put `TRANSLATION_PROVIDERS` in
`config.env`, and `DEEPL_API_KEY` in `secrets.env` for DeepL, then apply.
Give the node room for Bergamot's memory, about 700 MB, and 50 MB more for
detecting languages.

It needs no database and no queue; it reads posts from the graph, keeps
translations in Valkey, and goes out to Mozilla for Bergamot's files and to
DeepL. A new pod fetches the models it needs again.

## Where the code is

| Part | Where |
| --- | --- |
| Translating a post, and the languages | `translation-service/cmd/api/handlers/translations.go` |
| Translating a profile, and the languages detected | `translation-service/cmd/api/handlers/profiles.go` |
| Detecting a language | `translation-service/detect/detect.go` |
| A message translated, and messages' languages, for message-service | `translation-service/cmd/api/handlers/internal.go` |
| Asking for them, and the route of a message's translation | `message-service/cmd/api/handlers/translations.go` |
| Providers, the order they are tried, and what they offer | `translation-service/providers/provider.go` |
| DeepL | `translation-service/providers/deepl.go` |
| Bergamot: the catalogue, the files kept, the helpers | `translation-service/providers/bergamot.go` |
| The Node helper, and Mozilla's engine glue (MPL-2.0) | `translation-service/bergamot/` |
| A post taken apart and put back | `translation-service/pieces/pieces.go` |
| Settings | `translation-service/config/config.go` |

## What is not built

- **Translated descriptions of pictures in the web app.** The answer
  carries them; the web app shows a post's title and words only.
- **Models kept in the server's storage,** for a second replica or a new
  pod to share; each fetches its own from Mozilla.
