# Translating posts

Stays on this server, but for a public post sent to DeepL where the server
uses it.

A post in another language can be read in the reader's own: its words, the
title of an article, a topic, a collection or a timeline, and a photo's
descriptions of its pictures. The server translates it, so the web app, the
command-line client and a mobile app all have it from one request, and a
translation is made once for everybody who asks for it.

Its routes are in the API reference: [translation-service](api/index.html#translation-service).
Why it is built this way is in the plan, [Translating posts](plans/translation.md).

## Contents

1. [Providers](#providers)
2. [Which posts go where](#which-posts-go-where)
3. [Endpoints](#endpoints)
4. [A post's own words only](#a-posts-own-words-only)
5. [Kept, and limited](#kept-and-limited)
6. [Settings](#settings)
7. [Running it, and not running it](#running-it-and-not-running-it)
8. [Where the code is](#where-the-code-is)
9. [What is not built](#what-is-not-built)

## Providers

| Provider | What it is | Runs on this server |
| --- | --- | --- |
| `deepl` | DeepL, a company in Germany, with a key from it. A free key and a paid one both work; the key says which, by `:fx` at its end | No |
| `bergamot` | The engine of Firefox's translations, with Mozilla's models. Not built yet: [What is not built](#what-is-not-built) | Yes |

`TRANSLATION_PROVIDERS` names them in the order they are tried. The next is
tried when one does not have the two languages, has used up its quota, has
had too many requests, or cannot be reached. The answer says which one
translated, for the app to say under the translation.

## Which posts go where

1. **Only what the reader may read.** A post the reader may not read is
   answered 404, as one there is none of.
2. **DeepL gets only what is open to everybody:** a post somebody who is not
   signed in may read, from this server or from another (the user,
   2026-12-26). A post for followers, a group's, or any post on a
   members-only server (`SITE_READ_ACCESS=registered`) goes to a provider
   that runs on this server alone, or is not translated.
3. **A post that does not say its language is not translated.** Nothing
   guesses a post's language ([The language of a post](post-language.md)).
4. **Not into its own language.** A post in `fr-CA` is not translated into
   `fr`: regions of one language are not translated into each other.

## Endpoints

| Method | Path | What it does |
| --- | --- | --- |
| `POST` | `/translations` | `{"post_id", "language"}`: the post in that language |
| `GET` | `/translations/languages` | What may be translated here: `from` and `to`, as tags without a region |

Both need somebody signed in. `POST /translations` needs the `media:read`
scope.

A translation:

```json
{
  "post_id": 184392,
  "language": "en-CA",
  "from": "fr",
  "provider": "deepl",
  "name": "The title, for an article",
  "body": "Its words, in Markdown as the post's own are",
  "alt_texts": [{ "position": 0, "alt_text": "What the first picture shows" }]
}
```

| Status | `error` | Why |
| --- | --- | --- |
| 400 | `language_invalid` | The language asked for is not a language tag |
| 404 | | No such post, or the reader may not read it |
| 422 | `language_unknown` | The post does not say its language |
| 422 | `same_language` | The post is in that language already |
| 422 | `pair_unsupported` | No provider here has the two languages, or none may be given this post |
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
so that no address or mention goes missing.

## Kept, and limited

- **Kept 30 days** in Valkey, by post, the time the post was last changed,
  and language. A post that is changed is translated again; one that is
  not is never translated twice in that time, whoever asks.
- **20 translations a minute** for each person. One kept already is not
  counted.
- **Every field of a post in one call** to the provider, up to 50 texts in
  each request to DeepL.

## Settings

Read by `translation-service` alone.

| Variable | What it does | Default |
| --- | --- | --- |
| `TRANSLATION_PROVIDERS` | The providers, in the order they are tried, separated by commas: `deepl` | Empty: none. `deepl` in `docker-compose.yml` |
| `DEEPL_API_KEY` | DeepL's key, from a secret. Without it DeepL is left out, and the log says so | Empty |
| `DEEPL_URL` | Another address for DeepL's API, for a test | The one the key says |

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

With Docker Compose, put `DEEPL_API_KEY` in `.env`. On Kubernetes, put
`TRANSLATION_PROVIDERS` in `config.env` and `DEEPL_API_KEY` in
`secrets.env`, then apply.

It needs no database and no queue; it reads posts from the graph, and keeps
translations in Valkey.

## Where the code is

| Part | Where |
| --- | --- |
| The two routes | `translation-service/cmd/api/handlers/translations.go` |
| Providers, the order they are tried, and what they offer | `translation-service/providers/provider.go` |
| DeepL | `translation-service/providers/deepl.go` |
| A post taken apart and put back | `translation-service/pieces/pieces.go` |
| Settings | `translation-service/config/config.go` |

## What is not built

- **Bergamot,** run by this server, with no key: the recipes' default once
  it is built (plans, phase 3).
- **Translate in the web app,** and the recipes (plans, phase 4).
